package protocol

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/xiaofeng/im/sdk/core/transport"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
)

const (
	DefaultRequestTimeout = 10 * time.Second
	defaultEventBuffer    = 1024
)

var ErrClosed = errors.New("protocol: 连接已关闭")

// Transport 是 protocol 所需的二进制传输能力，*transport.WSConn 满足。
type Transport interface {
	Read(ctx context.Context) ([]byte, error)
	Write(ctx context.Context, data []byte) error
	Close(code transport.CloseCode, reason string) error
	CloseNow() error
}

// RPCError 是服务端返回的非零业务错误码。
type RPCError struct {
	Cmd  framev1.Cmd
	Code commonv1.Code
	Msg  string
}

func (e *RPCError) Error() string {
	return fmt.Sprintf("protocol: cmd %d(%s) 失败: code=%d(%s) msg=%s",
		uint32(e.Cmd), e.Cmd.String(), int32(e.Code), e.Code.String(), e.Msg)
}

// Options 配置连接级协议状态机。
type Options struct {
	RequestTimeout time.Duration
	ReadLimit      int
	EventBuffer    int
}

type pendingRequest struct {
	cmd framev1.Cmd
	ch  chan rpcResult
}

type rpcResult struct {
	frame *framev1.Frame
	err   error
}

// Conn 管理一条连接上的请求、响应与服务端推送。
// 每个实例有独立的 req_id 序列和 pending 表；重连必须创建新实例。
type Conn struct {
	transport Transport
	timeout   time.Duration
	readLimit int

	nextReqID atomic.Uint64
	pendingMu sync.Mutex
	pending   map[uint64]*pendingRequest
	closed    bool
	loopErr   error

	events chan *framev1.Frame
	done   chan struct{}

	closeOnce    sync.Once
	shutdownOnce sync.Once
	closeErr     error
}

// NewConn 启动协议读循环。transport 不能为 nil。
func NewConn(tr Transport, opts Options) (*Conn, error) {
	if tr == nil {
		return nil, errors.New("protocol: Transport 不能为 nil")
	}
	if opts.RequestTimeout == 0 {
		opts.RequestTimeout = DefaultRequestTimeout
	}
	if opts.RequestTimeout < 0 {
		return nil, errors.New("protocol: RequestTimeout 不能为负数")
	}
	if opts.EventBuffer == 0 {
		opts.EventBuffer = defaultEventBuffer
	}
	if opts.EventBuffer < 0 {
		return nil, errors.New("protocol: EventBuffer 不能为负数")
	}
	c := &Conn{
		transport: tr,
		timeout:   opts.RequestTimeout,
		readLimit: opts.ReadLimit,
		pending:   make(map[uint64]*pendingRequest),
		events:    make(chan *framev1.Frame, opts.EventBuffer),
		done:      make(chan struct{}),
	}
	go c.readLoop()
	return c, nil
}

// Events 返回服务端主动推送的原始帧，包括 EVENT_PUSH 与 KICK。
func (c *Conn) Events() <-chan *framev1.Frame { return c.events }

// Done 在读循环结束且全部 pending 请求被唤醒后关闭。
func (c *Conn) Done() <-chan struct{} { return c.done }

// Err 返回连接结束原因；尚未结束时返回 nil。
func (c *Conn) Err() error {
	if c == nil {
		return ErrClosed
	}
	c.pendingMu.Lock()
	defer c.pendingMu.Unlock()
	return c.loopErr
}

func (c *Conn) readLoop() {
	for {
		data, err := c.transport.Read(context.Background())
		if err != nil {
			c.shutdown(err)
			return
		}
		f, err := UnmarshalLimit(data, c.readLimit)
		if err != nil {
			closeErr := &transport.CloseError{Code: transport.CloseProtocolError, Reason: err.Error()}
			_ = c.transport.Close(transport.CloseProtocolError, "无法解析帧")
			c.shutdown(closeErr)
			return
		}
		if err := c.dispatch(f); err != nil {
			_ = c.transport.Close(transport.CloseProtocolError, "事件队列已满")
			c.shutdown(err)
			return
		}
	}
}

func (c *Conn) dispatch(f *framev1.Frame) error {
	if f == nil {
		return nil
	}
	if f.Flags&uint32(framev1.FrameFlag_FLAG_RESPONSE) != 0 || f.ReqId != 0 {
		c.pendingMu.Lock()
		pending, ok := c.pending[f.ReqId]
		if ok {
			delete(c.pending, f.ReqId)
		}
		c.pendingMu.Unlock()
		if ok {
			if framev1.Cmd(f.Cmd) != pending.cmd {
				pending.ch <- rpcResult{err: fmt.Errorf("protocol: 响应 cmd 不匹配: got %d want %d", f.Cmd, pending.cmd)}
			} else {
				pending.ch <- rpcResult{frame: f}
			}
			return nil
		}
		if f.Flags&uint32(framev1.FrameFlag_FLAG_RESPONSE) != 0 {
			// 超时后到达或旧连接的响应直接丢弃。
			return nil
		}
	}
	select {
	case c.events <- f:
		return nil
	default:
		return errors.New("protocol: 服务端推送队列已满")
	}
}

// Request 发送请求并等待同连接、同 req_id、同 cmd 的响应。
// 调用方未设置 deadline 时使用 RequestTimeout；超时后到达的响应会被丢弃。
func (c *Conn) Request(ctx context.Context, cmd framev1.Cmd, reqMsg, respMsg proto.Message) error {
	if c == nil || c.transport == nil {
		return ErrClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Deadline(); !ok && c.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.timeout)
		defer cancel()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	var body []byte
	if reqMsg != nil {
		var err error
		body, err = proto.Marshal(reqMsg)
		if err != nil {
			return fmt.Errorf("protocol: 序列化请求: %w", err)
		}
	}

	reqID := c.nextReqID.Add(1)
	pending := &pendingRequest{cmd: cmd, ch: make(chan rpcResult, 1)}
	c.pendingMu.Lock()
	if c.closed {
		err := c.loopErr
		c.pendingMu.Unlock()
		if err == nil {
			err = ErrClosed
		}
		return err
	}
	c.pending[reqID] = pending
	c.pendingMu.Unlock()

	data, err := Marshal(&framev1.Frame{Cmd: uint32(cmd), ReqId: reqID, Body: body})
	if err == nil {
		err = c.transport.Write(ctx, data)
	}
	if err != nil {
		c.pendingMu.Lock()
		delete(c.pending, reqID)
		c.pendingMu.Unlock()
		return err
	}

	select {
	case <-ctx.Done():
		c.pendingMu.Lock()
		delete(c.pending, reqID)
		c.pendingMu.Unlock()
		return ctx.Err()
	case result := <-pending.ch:
		if result.err != nil {
			return result.err
		}
		if result.frame == nil {
			return errors.New("protocol: 收到空响应")
		}
		if result.frame.Code != 0 {
			return &RPCError{Cmd: cmd, Code: commonv1.Code(result.frame.Code), Msg: result.frame.Msg}
		}
		if respMsg != nil && len(result.frame.Body) > 0 {
			if err := proto.Unmarshal(result.frame.Body, respMsg); err != nil {
				return fmt.Errorf("protocol: 解析响应: %w", err)
			}
		}
		return nil
	}
}

// Close 发送正常关闭帧并唤醒全部未完成请求。
func (c *Conn) Close() error {
	if c == nil || c.transport == nil {
		return nil
	}
	c.closeOnce.Do(func() {
		c.closeErr = c.transport.Close(transport.CloseNormal, "bye")
		if c.closeErr != nil {
			c.shutdown(c.closeErr)
		} else {
			c.shutdown(ErrClosed)
		}
	})
	return c.closeErr
}

// CloseNow 立即关闭底层连接并唤醒全部未完成请求。
func (c *Conn) CloseNow() error {
	if c == nil || c.transport == nil {
		return nil
	}
	err := c.transport.CloseNow()
	c.shutdown(ErrClosed)
	return err
}

func (c *Conn) shutdown(err error) {
	if err == nil {
		err = ErrClosed
	}
	c.shutdownOnce.Do(func() {
		c.pendingMu.Lock()
		c.closed = true
		c.loopErr = err
		for id, pending := range c.pending {
			delete(c.pending, id)
			pending.ch <- rpcResult{err: err}
		}
		close(c.done)
		close(c.events)
		c.pendingMu.Unlock()
	})
}
