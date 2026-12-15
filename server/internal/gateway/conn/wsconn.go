package conn

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/internal/gateway/framecode"
	"github.com/xiaofeng/im/server/pkg/metrics"
	"github.com/xiaofeng/im/server/pkg/ratelimit"
)

// WSConn 基于 coder/websocket 的 Conn 实现。
type WSConn struct {
	ws          *websocket.Conn
	id          int64
	addr        string
	handler     FrameHandler
	onClose     CloseCallback
	closeCode   atomic.Int64
	closeReason atomic.Value // string

	sendCh chan *framev1.Frame

	// done 是关闭信号：Close 关闭它，读/写循环 select 它退出。
	// sendCh 永不关闭——向已关闭 channel 发送会 panic，
	// 「关闭 done + select」是避免 send/close 竞态的标准做法。
	done     chan struct{}
	doneOnce sync.Once
	// finished 在清理（指标、onClose 回调）完成后关闭。
	finished chan struct{}
	finOnce  sync.Once
	// wsClosed 在底层 WebSocket 的关闭帧写出、关闭握手结束（ws.Close 返回）后关闭。
	// finished 早于 ws.Close（readLoop 的 defer 等待 finished），而优雅下线
	// 需要确认 4011 关闭帧已经送达客户端、不会出现 1006，因此单独暴露 WaitClosed。
	wsClosed  chan struct{}
	closeOnce sync.Once

	metaMu sync.RWMutex
	meta   Meta

	lastActive atomic.Int64 // UnixNano

	// slowOnce 保证同一连接只在首次写队列满时上报慢消费者指标。
	slowOnce sync.Once
}

// WSConfig 配置 WSConn。
type WSConfig struct {
	// SendQueueSize 是写队列深度。256 意味着客户端最多积压 256 帧，
	// 满则判定慢消费者断开。
	SendQueueSize int
	// WriteTimeout 是单次写操作的超时。
	WriteTimeout time.Duration
	// MaxFrameBytes 是单帧大小上限（含 WebSocket 帧头），同时作用于
	// WebSocket 读上限与 protobuf/解压后的帧上限。
	MaxFrameBytes int64
	// FrameRate 是单连接入站帧速率上限（帧/秒，所有帧，含 PING/AUTH）。
	// 0 使用默认 50。
	FrameRate float64
	// FrameBurst 是单连接令牌桶容量（瞬时允许的突发帧数）。
	// 0 使用默认值（等于 FrameRate 取整，至少 1）。
	FrameBurst int
	// FrameRejectLimit 是连续被限流拒绝多少帧后断开连接（4007）。
	// 任一帧被放行会把连续计数清零；0 使用默认 20。
	FrameRejectLimit int
	// Now 注入时钟，仅供测试令牌桶补充。
	Now func() time.Time
}

// DefaultWSConfig 返回生产默认值。
func DefaultWSConfig() WSConfig {
	return WSConfig{
		SendQueueSize:    256,
		WriteTimeout:     10 * time.Second,
		MaxFrameBytes:    64 << 10,
		FrameRate:        50,
		FrameBurst:       50,
		FrameRejectLimit: 20,
	}
}

// NewWSConn 包装一个已升级的 WebSocket 连接，开始读循环。
// handler 在每个收到的帧上串行调用；返回 error 会触发关闭。
// onClose 在两个循环都退出后调用，可为 nil。
func NewWSConn(ws *websocket.Conn, id int64, addr string, cfg WSConfig,
	handler FrameHandler, onClose CloseCallback) (*WSConn, error) {
	if ws == nil {
		return nil, errors.New("conn: ws 不能为 nil")
	}
	if handler == nil {
		return nil, errors.New("conn: handler 不能为 nil")
	}
	if cfg.SendQueueSize <= 0 {
		cfg.SendQueueSize = 256
	}
	if cfg.WriteTimeout <= 0 {
		cfg.WriteTimeout = 10 * time.Second
	}
	if cfg.MaxFrameBytes <= 0 {
		cfg.MaxFrameBytes = 64 << 10
	}
	if cfg.FrameRate <= 0 {
		cfg.FrameRate = 50
	}
	if cfg.FrameBurst <= 0 {
		cfg.FrameBurst = int(cfg.FrameRate)
		if cfg.FrameBurst < 1 {
			cfg.FrameBurst = 1
		}
	}
	if cfg.FrameRejectLimit <= 0 {
		cfg.FrameRejectLimit = 20
	}

	c := &WSConn{
		ws:       ws,
		id:       id,
		addr:     addr,
		handler:  handler,
		onClose:  onClose,
		sendCh:   make(chan *framev1.Frame, cfg.SendQueueSize),
		done:     make(chan struct{}),
		finished: make(chan struct{}),
		wsClosed: make(chan struct{}),
	}
	c.lastActive.Store(time.Now().UnixNano())
	c.closeReason.Store("")

	// 控制消息（ping/pong/close）也走读循环。
	ws.SetReadLimit(cfg.MaxFrameBytes)

	// 在启动读写循环前计入在线连接数，保证 finishClose 的 ConnDec 不会先于 ConnInc。
	metrics.ConnInc()

	go c.writeLoop(cfg.WriteTimeout)
	go c.readLoop(cfg)
	return c, nil
}

// ID 实现 Conn。
func (c *WSConn) ID() int64 { return c.id }

// RemoteAddr 实现 Conn。
func (c *WSConn) RemoteAddr() string { return c.addr }

// Closed 实现 Conn。
func (c *WSConn) Closed() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

// LastActive 实现 Conn。
func (c *WSConn) LastActive() time.Time {
	return time.Unix(0, c.lastActive.Load())
}

func (c *WSConn) touch() {
	c.lastActive.Store(time.Now().UnixNano())
}

// Meta 实现 Conn。
func (c *WSConn) Meta() Meta {
	c.metaMu.RLock()
	defer c.metaMu.RUnlock()
	return c.meta
}

// SetMeta 实现 Conn。
func (c *WSConn) SetMeta(m Meta) {
	c.metaMu.Lock()
	defer c.metaMu.Unlock()
	c.meta = m
}

// Send 实现 Conn。
func (c *WSConn) Send(ctx context.Context, f *framev1.Frame) error {
	select {
	case <-c.done:
		return ErrClosed
	default:
	}
	select {
	case c.sendCh <- f:
		metrics.IncFrames("out", f.Cmd)
		metrics.ObserveSendQueueLength(len(c.sendCh))
		return nil
	case <-c.done:
		return ErrClosed
	default:
		// 队列满：不阻塞调用方，直接判定慢消费者。
		// 触发关闭走异步，避免在调用方 goroutine 里做网络操作。
		c.slowOnce.Do(metrics.SlowConsumerInc)
		metrics.ObserveSendQueueLength(len(c.sendCh))
		go c.Close(4007, "慢消费者")
		return ErrQueueFull
	}
}

// Close 实现 Conn。code 是 WebSocket 关闭码，reason 是关闭原因。
// 只发信号，不直接操作 sendCh；真正的 ws.Close 由写循环完成。
func (c *WSConn) Close(code int, reason string) {
	c.doneOnce.Do(func() {
		c.closeCode.Store(int64(code))
		c.closeReason.Store(reason)
		metrics.CloseCodeInc(code)
		close(c.done)
	})
}

// readLoop 读循环：解码帧 → 限流 → 调 handler → handler 出错则关闭。
func (c *WSConn) readLoop(cfg WSConfig) {
	defer func() {
		// readLoop 退出意味着底层连接已断；触发整体关闭并等待清理完成。
		c.Close(int(StatusNormalClosure), "")
		<-c.finished
	}()

	gate := newFrameGate(cfg)
	maxBytes := int(cfg.MaxFrameBytes)

	for {
		typ, data, err := c.ws.Read(context.Background())
		if err != nil {
			// 超过 WebSocket 读上限时 coder/websocket 已自行发出 1009 关闭帧；
			// 这里补记协议关闭码 4007，保证服务端状态与关闭原因一致。
			if errors.Is(err, websocket.ErrMessageTooBig) {
				c.Close(4007, "帧过大")
			}
			return
		}
		c.touch()

		if typ != websocket.MessageBinary {
			// Text 帧违反协议，直接断开。
			c.Close(4007, "只支持二进制帧")
			return
		}

		f, err := framecode.UnmarshalLimit(data, maxBytes)
		if err != nil {
			if errors.Is(err, framecode.ErrTooLarge) {
				c.Close(4007, "帧过大")
			} else {
				c.Close(4007, "无法解析")
			}
			return
		}

		metrics.IncFrames("in", f.Cmd)

		// 单连接限流：所有帧（含 PING/AUTH）统一计数。
		// 超限回 10003 错误帧且不交给 handler；连续超限达到阈值则断开，
		// 防止客户端无视 10003 持续刷帧。
		if !gate.allow() {
			if gate.reject() >= cfg.FrameRejectLimit {
				c.Close(4007, "持续超出限流")
				return
			}
			_ = c.Send(context.Background(), &framev1.Frame{
				Cmd:     f.Cmd,
				ReqId:   f.ReqId,
				Flags:   uint32(framev1.FrameFlag_FLAG_RESPONSE),
				Code:    int32(commonv1.Code_CODE_RATE_LIMITED),
				Msg:     "请求过于频繁",
				TraceId: f.TraceId,
			})
			continue
		}

		if err := c.handler(context.Background(), c, f); err != nil {
			c.Close(4007, err.Error())
			return
		}
	}
}

// frameGate 是一条连接的帧速率闸门：令牌桶放行，连续拒绝计数决定是否断开。
// 只在 readLoop goroutine 中调用，无需加锁；令牌桶本身并发安全。
type frameGate struct {
	bucket      *ratelimit.Bucket
	consecutive int
}

func newFrameGate(cfg WSConfig) *frameGate {
	var opts []ratelimit.Option
	if cfg.Now != nil {
		opts = append(opts, ratelimit.WithClock(cfg.Now))
	}
	return &frameGate{bucket: ratelimit.New(cfg.FrameRate, int64(cfg.FrameBurst), opts...)}
}

// allow 取令牌。放行时清零连续拒绝计数。
func (g *frameGate) allow() bool {
	if g.bucket.Allow() {
		g.consecutive = 0
		return true
	}
	return false
}

// reject 记录一次拒绝并返回新的连续拒绝次数。
func (g *frameGate) reject() int {
	g.consecutive++
	return g.consecutive
}

// writeLoop 写循环：从队列取帧 → 编码 → 写出。
func (c *WSConn) writeLoop(timeout time.Duration) {
	defer func() {
		// 写循环退出时关闭底层连接，唤醒 readLoop。
		// 必须在 ws.Close 之前完成清理：ws.Close 会让 readLoop 立刻返回，
		// 而 readLoop 的 defer 会等待 finished channel，形成「先清理、后唤醒」的顺序。
		c.finOnce.Do(c.finishClose)
		_ = c.ws.Close(websocket.StatusCode(c.closeCode.Load()), c.closeReason.Load().(string))
		c.closeOnce.Do(func() { close(c.wsClosed) })
	}()

	for {
		select {
		case f := <-c.sendCh:
			if !c.writeOne(f, timeout) {
				// 写失败：底层连接已断，readLoop 会感知到。
				return
			}
		case <-c.done:
			// 关闭信号：先把队列里已接受的帧写完再退出。
			// 已接受的帧必须送达——KICK 等流程是「先发通知帧、后关连接」，
			// 直接丢弃会让客户端永远收不到通知。
			// Send 在 done 关闭后不会再入队，所以排空必然终止。
			for {
				select {
				case f := <-c.sendCh:
					if !c.writeOne(f, timeout) {
						return
					}
				default:
					return
				}
			}
		}
	}
}

// writeOne 编码并写出一帧；出错返回 false（底层连接已不可写）。
func (c *WSConn) writeOne(f *framev1.Frame, timeout time.Duration) bool {
	data, err := framecode.Marshal(f)
	if err != nil {
		return true // 编码失败不是连接问题，继续排下一帧
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	err = c.ws.Write(ctx, websocket.MessageBinary, data)
	cancel()
	if err != nil {
		return false
	}
	c.touch()
	return true
}

// finishClose 只做一次：发 finished 信号、上报指标、回调 onClose。
// 必须在 ws.Close 之前调用，否则 onClose 里读到的连接状态不一致。
func (c *WSConn) finishClose() {
	metrics.ConnDec()
	if c.onClose != nil {
		c.onClose(c)
	}
	close(c.finished)
}

// Done 返回关闭完成的 channel（两个循环都退出、清理已完成）。
func (c *WSConn) Done() <-chan struct{} { return c.finished }

// WaitClosed 返回底层 WebSocket 关闭完成（关闭帧已发送、关闭握手结束）后
// 关闭的 channel。比 Done 更晚：Done 在 onClose 回调完成时关闭，WaitClosed
// 在 ws.Close 返回后关闭。优雅下线应等待它，确保 4011 关闭帧已写出，
// 进程退出时客户端不会收到 1006。
func (c *WSConn) WaitClosed() <-chan struct{} { return c.wsClosed }

// StatusNormalClosure 是正常关闭码。
const StatusNormalClosure = 1000
