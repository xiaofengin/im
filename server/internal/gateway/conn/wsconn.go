package conn

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/internal/gateway/framecode"
	"github.com/xiaofeng/im/server/pkg/metrics"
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

	metaMu sync.RWMutex
	meta   Meta

	lastActive atomic.Int64 // UnixNano

	// 写队列深度，指标用。
	queueDepth int64
}

// WSConfig 配置 WSConn。
type WSConfig struct {
	// SendQueueSize 是写队列深度。256 意味着客户端最多积压 256 帧，
	// 满则判定慢消费者断开。
	SendQueueSize int
	// WriteTimeout 是单次写操作的超时。
	WriteTimeout time.Duration
	// MaxFrameBytes 是单帧大小上限（含 WebSocket 帧头）。
	MaxFrameBytes int64
}

// DefaultWSConfig 返回生产默认值。
func DefaultWSConfig() WSConfig {
	return WSConfig{
		SendQueueSize: 256,
		WriteTimeout:  10 * time.Second,
		MaxFrameBytes: 64 << 10,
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

	c := &WSConn{
		ws:       ws,
		id:       id,
		addr:     addr,
		handler:  handler,
		onClose:  onClose,
		sendCh:   make(chan *framev1.Frame, cfg.SendQueueSize),
		done:     make(chan struct{}),
		finished: make(chan struct{}),
	}
	c.lastActive.Store(time.Now().UnixNano())
	c.closeReason.Store("")

	// 控制消息（ping/pong/close）也走读循环。
	ws.SetReadLimit(cfg.MaxFrameBytes)

	go c.writeLoop(cfg.WriteTimeout)
	go c.readLoop()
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
		return nil
	case <-c.done:
		return ErrClosed
	default:
		// 队列满：不阻塞调用方，直接判定慢消费者。
		// 触发关闭走异步，避免在调用方 goroutine 里做网络操作。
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
		close(c.done)
	})
}

// readLoop 读循环：解码帧 → 调 handler → handler 出错则关闭。
func (c *WSConn) readLoop() {
	defer func() {
		// readLoop 退出意味着底层连接已断；触发整体关闭并等待清理完成。
		c.Close(int(StatusNormalClosure), "")
		<-c.finished
	}()

	for {
		typ, data, err := c.ws.Read(context.Background())
		if err != nil {
			return
		}
		c.touch()

		if typ != websocket.MessageBinary {
			// Text 帧违反协议，直接断开。
			c.Close(4007, "只支持二进制帧")
			return
		}

		f, err := framecode.Unmarshal(data)
		if err != nil {
			if errors.Is(err, framecode.ErrTooLarge) {
				c.Close(4007, "帧过大")
			} else {
				c.Close(4007, "无法解析")
			}
			return
		}

		metrics.IncFrames("in", f.Cmd)
		if err := c.handler(context.Background(), c, f); err != nil {
			c.Close(4007, err.Error())
			return
		}
	}
}

// writeLoop 写循环：从队列取帧 → 编码 → 写出。
func (c *WSConn) writeLoop(timeout time.Duration) {
	defer func() {
		// 写循环退出时关闭底层连接，唤醒 readLoop。
		// 必须在 ws.Close 之前完成清理：ws.Close 会让 readLoop 立刻返回，
		// 而 readLoop 的 defer 会等待 finished channel，形成「先清理、后唤醒」的顺序。
		c.finOnce.Do(c.finishClose)
		_ = c.ws.Close(websocket.StatusCode(c.closeCode.Load()), c.closeReason.Load().(string))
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
	close(c.finished)
	if metrics.ConnsActive != nil {
		metrics.ConnsActive.Sub(1)
	}
	if c.onClose != nil {
		c.onClose(c)
	}
}

// Done 返回关闭完成的 channel（两个循环都退出、清理已完成）。
func (c *WSConn) Done() <-chan struct{} { return c.finished }

// StatusNormalClosure 是正常关闭码。
const StatusNormalClosure = 1000
