package transport

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sync"

	"github.com/coder/websocket"
)

// WSConn 是一条只传输二进制消息的 WebSocket 连接。
// Read 应由单个 goroutine 调用；Write、Close 和 CloseNow 可并发调用。
type WSConn struct {
	ws       *websocket.Conn
	writeMu  sync.Mutex
	closeMu  sync.Mutex
	closed   bool
	closeErr error
}

// Dial 建立 WebSocket 连接并协商 im.v1 子协议。
// 未设置调用方 deadline 时，ws 默认最多 10 秒、wss 默认最多 15 秒。
func (d *Dialer) Dial(ctx context.Context, rawURL string) (*WSConn, error) {
	if d == nil || d.httpClient == nil {
		return nil, errors.New("transport: Dialer 未初始化")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("transport: 解析 WebSocket 地址: %w", err)
	}
	if u.Host == "" || (u.Scheme != "ws" && u.Scheme != "wss") {
		return nil, fmt.Errorf("transport: 非法 WebSocket 地址 %q，只支持 ws/wss 且必须包含 host", rawURL)
	}

	total := d.cfg.TCPTimeout + d.cfg.HandshakeTimeout
	if u.Scheme == "wss" {
		total += d.cfg.TLSTimeout
	}
	if _, ok := ctx.Deadline(); !ok && total > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, total)
		defer cancel()
	}
	ws, _, err := websocket.Dial(ctx, rawURL, &websocket.DialOptions{
		HTTPClient:      d.httpClient,
		HTTPHeader:      d.cfg.HTTPHeader,
		Subprotocols:    []string{Subprotocol},
		CompressionMode: websocket.CompressionDisabled,
	})
	if err != nil {
		return nil, fmt.Errorf("transport: 连接 %s: %w", rawURL, err)
	}
	ws.SetReadLimit(d.cfg.ReadLimit)
	return &WSConn{ws: ws}, nil
}

// Read 读取一条二进制消息。Text 帧和超大帧按协议错误 4007 处理。
func (c *WSConn) Read(ctx context.Context) ([]byte, error) {
	if c == nil || c.ws == nil {
		return nil, errors.New("transport: WSConn 未初始化")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	typ, data, err := c.ws.Read(ctx)
	if err != nil {
		return nil, ClassifyClose(err)
	}
	if typ != websocket.MessageBinary {
		reason := "只支持二进制帧"
		_ = c.Close(CloseProtocolError, reason)
		return nil, &CloseError{Code: CloseProtocolError, Reason: reason}
	}
	return data, nil
}

// Write 写入一条二进制消息。多次并发写入会串行执行。
func (c *WSConn) Write(ctx context.Context, data []byte) error {
	if c == nil || c.ws == nil {
		return errors.New("transport: WSConn 未初始化")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := c.ws.Write(ctx, websocket.MessageBinary, data); err != nil {
		return ClassifyClose(err)
	}
	return nil
}

// Close 发送关闭帧。重复调用返回第一次关闭的结果。
func (c *WSConn) Close(code CloseCode, reason string) error {
	if c == nil || c.ws == nil {
		return nil
	}
	c.closeMu.Lock()
	defer c.closeMu.Unlock()
	if c.closed {
		return c.closeErr
	}
	c.closeErr = c.ws.Close(websocket.StatusCode(code), reason)
	c.closed = true
	return c.closeErr
}

// CloseNow 立即释放底层连接，不等待关闭握手，用于网络错误后的清理。
func (c *WSConn) CloseNow() error {
	if c == nil || c.ws == nil {
		return nil
	}
	return c.ws.CloseNow()
}
