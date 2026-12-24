package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"google.golang.org/protobuf/proto"
)

const stressExtraMagic = "IMSTRS01" // TextContent.extra 前 8 字节魔数，后 8 字节毫秒发送时间戳

type closeHintError struct {
	status int
	reason string
	err    error
}

func (e *closeHintError) Error() string {
	return fmt.Sprintf("dial/auth close=%d err=%v", e.status, e.err)
}

type connMetrics struct {
	Connected     *atomic.Int64 // 当前在线连接数
	Admit4010     atomic.Int64
	PeakConnected atomic.Int64
	ConnectTotal  *atomic.Int64 // 累计成功鉴权连接数
	ConnectFails  *atomic.Int64
	Reconnects    *atomic.Int64
	ClosedBy4011  *atomic.Int64
	ClosedBy4010  *atomic.Int64
	ClosedBy4002  *atomic.Int64
	OtherCloses   *atomic.Int64
	MsgsReceived  *atomic.Int64 // 接收到的 message.new 事件条数（含群聊扩散扇出）
	Attempted     atomic.Int64
	AckOK         atomic.Int64
	SendBizFail   atomic.Int64
	SendTimeout   atomic.Int64
	SendWriteErr  atomic.Int64
	bizCodes      sync.Map      // code(int32) -> *atomic.Int64
	inflightSem   chan struct{} // 非 nil 时，每在途请求持有 1 个 token，ACK/超时归还
	ackHist       *LatencyHist
	e2eHist       *LatencyHist
}

type pendingSend struct {
	start time.Time
	done  chan error // 同步调用方专用，异步发送为 nil
}

func releaseInflight(m *connMetrics) {
	if m != nil && m.inflightSem != nil {
		select {
		case <-m.inflightSem:
		default:
		}
	}
}

func (m *connMetrics) addConnected(delta int64) {
	cur := m.Connected.Add(delta)
	for {
		p := m.PeakConnected.Load()
		if cur <= p || m.PeakConnected.CompareAndSwap(p, cur) {
			return
		}
	}
}

func (m *connMetrics) bizCodeMap() map[string]int64 {
	out := map[string]int64{}
	m.bizCodes.Range(func(k, v any) bool {
		out[fmt.Sprint(k)] = v.(*atomic.Int64).Load()
		return true
	})
	return out
}

func newConnMetrics() *connMetrics {
	return &connMetrics{
		Connected: new(atomic.Int64), ConnectTotal: new(atomic.Int64), ConnectFails: new(atomic.Int64),
		Reconnects: new(atomic.Int64), ClosedBy4011: new(atomic.Int64), ClosedBy4010: new(atomic.Int64),
		ClosedBy4002: new(atomic.Int64), OtherCloses: new(atomic.Int64), MsgsReceived: new(atomic.Int64),
		ackHist: &LatencyHist{}, e2eHist: &LatencyHist{},
	}
}

// StressConn 是一条低内存占用的压测 WS 连接（每连接仅 1 个读 goroutine）。
type StressConn struct {
	ws          *websocket.Conn
	uid         string
	devID       string
	reqID       atomic.Uint64
	writeMu     sync.Mutex
	sendMu      sync.Mutex
	pending     sync.Map // reqID(uint64) -> *pendingSend
	done        chan struct{}
	closeStatus int
	closeReason string
	m           *connMetrics

	closeOnce sync.Once
}

func sharedHTTPClient(maxConns int) *http.Client {
	return sharedHTTPClientForIP(maxConns, "")
}

func sharedHTTPClientForIP(maxConns int, localIP string) *http.Client {
	if maxConns <= 0 {
		maxConns = 200000
	}
	d := &net.Dialer{Timeout: 15 * time.Second}
	if localIP != "" {
		d.LocalAddr = &net.TCPAddr{IP: net.ParseIP(localIP)}
	}
	return &http.Client{Transport: &http.Transport{
		MaxIdleConns: maxConns, MaxIdleConnsPerHost: maxConns,
		DisableCompression: true, DialContext: d.DialContext,
	}}
}

func dialAuth(ctx context.Context, wsURL, token, uid, devID string, hc *http.Client, m *connMetrics, localIP string, localPort int) (*StressConn, error) {
	dialCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	client := hc
	var tr *http.Transport
	if localIP != "" {
		// 每连接指定源 IP（及可选固定源端口），显式源端口落在外部临时段之外，不与内部服务出向抢临时端口
		tr = &http.Transport{DisableCompression: true, MaxIdleConns: 2, MaxIdleConnsPerHost: 2}
		tr.DialContext = func(dctx context.Context, network, addr string) (net.Conn, error) {
			d := net.Dialer{Timeout: 12 * time.Second, LocalAddr: &net.TCPAddr{IP: net.ParseIP(localIP), Port: localPort}}
			c, err := d.DialContext(dctx, network, addr)
			if err != nil && localPort != 0 {
				d2 := net.Dialer{Timeout: 12 * time.Second, LocalAddr: &net.TCPAddr{IP: net.ParseIP(localIP), Port: 0}}
				return d2.DialContext(dctx, network, addr)
			}
			return c, err
		}
		client = &http.Client{Transport: tr}
		defer tr.CloseIdleConnections()
	}
	ws, _, err := websocket.Dial(dialCtx, wsURL, &websocket.DialOptions{
		HTTPClient: client, Subprotocols: []string{"im.v1"},
		CompressionMode: websocket.CompressionDisabled,
	})
	if err != nil {
		return nil, err
	}
	ws.SetReadLimit(4 << 20)
	c := &StressConn{
		ws: ws, uid: uid, devID: devID,
		done: make(chan struct{}), m: m,
	}
	// 鉴权在启动读循环前同步完成
	body, _ := proto.Marshal(&framev1.AuthReq{
		Token: token, DeviceId: devID, Platform: commonv1.Platform_PLATFORM_IOS,
		DeviceName: "stress-client", AppVersion: "0.1.0", SdkVersion: "0.1.0", ProtoVersion: 1,
	})
	if err := c.writeFrame(ctx, &framev1.Frame{Cmd: uint32(framev1.Cmd_CMD_AUTH), ReqId: 1, Body: body}); err != nil {
		_ = ws.CloseNow()
		return nil, err
	}
	authCtx, authCancel := context.WithTimeout(ctx, 10*time.Second)
	defer authCancel()
	for {
		typ, raw, err := ws.Read(authCtx)
		if err != nil {
			status := int(websocket.CloseStatus(err))
			reason := ""
			var ce websocket.CloseError
			if errors.As(err, &ce) {
				reason = ce.Reason
			}
			_ = ws.CloseNow()
			return nil, &closeHintError{status: status, reason: reason, err: err}
		}
		if typ != websocket.MessageBinary {
			continue
		}
		var f framev1.Frame
		if proto.Unmarshal(raw, &f) != nil {
			continue
		}
		if f.Cmd == uint32(framev1.Cmd_CMD_AUTH) {
			if f.Code != 0 {
				_ = ws.CloseNow()
				return nil, fmt.Errorf("AUTH code=%d msg=%s", f.Code, f.Msg)
			}
			break
		}
	}

	m.addConnected(1)
	m.ConnectTotal.Add(1)
	go c.readLoop()
	return c, nil
}

func (c *StressConn) writeFrame(ctx context.Context, f *framev1.Frame) error {
	raw, err := proto.Marshal(f)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return c.ws.Write(wctx, websocket.MessageBinary, raw)
}

func (c *StressConn) readLoop() {
	defer c.finish()
	for {
		typ, raw, err := c.ws.Read(context.Background())
		if err != nil {
			c.closeStatus = int(websocket.CloseStatus(err))
			var ce websocket.CloseError
			if errors.As(err, &ce) {
				c.closeReason = ce.Reason
			} else {
				c.closeReason = err.Error()
			}
			switch c.closeStatus {
			case 4011:
				c.m.ClosedBy4011.Add(1)
			case 4010:
				c.m.ClosedBy4010.Add(1)
			case 4002:
				c.m.ClosedBy4002.Add(1)
			default:
				c.m.OtherCloses.Add(1)
			}
			return
		}
		if typ != websocket.MessageBinary {
			continue
		}
		var f framev1.Frame
		if proto.Unmarshal(raw, &f) != nil {
			continue
		}
		if f.Cmd == uint32(framev1.Cmd_CMD_EVENT_PUSH) {
			var push eventv1.EventPush
			if proto.Unmarshal(f.Body, &push) == nil {
				for _, ev := range push.Events {
					if ev == nil {
						continue
					}
					c.m.MsgsReceived.Add(1)
					if msg := ev.GetMessageNew(); msg != nil {
						var tc messagev1.TextContent
						if proto.Unmarshal(msg.Content, &tc) == nil && len(tc.Extra) >= 16 && string(tc.Extra[:8]) == stressExtraMagic {
							sentMs := int64(binary.BigEndian.Uint64(tc.Extra[8:16]))
							lat := time.Now().UnixMilli() - sentMs
							if lat >= 0 {
								c.m.e2eHist.Observe(time.Duration(lat) * time.Millisecond)
							}
						}
					}
				}
			}
			continue
		}
		if f.ReqId != 0 {
			if v, ok := c.pending.LoadAndDelete(f.ReqId); ok {
				ps := v.(*pendingSend)
				releaseInflight(c.m)
				if f.Code == 0 {
					c.m.AckOK.Add(1)
					c.m.ackHist.Observe(time.Since(ps.start))
				} else {
					c.m.SendBizFail.Add(1)
					v, _ := c.m.bizCodes.LoadOrStore(int32(f.Code), new(atomic.Int64))
					v.(*atomic.Int64).Add(1)
				}
				if ps.done != nil {
					if f.Code == 0 {
						ps.done <- nil
					} else {
						ps.done <- &sendCodeError{code: f.Code, msg: f.Msg}
					}
				}
			}
		}
	}
}

// Ping 发送一次轻量心跳帧。
func (c *StressConn) Ping() {
	_ = c.writeFrame(context.Background(), &framev1.Frame{Cmd: uint32(framev1.Cmd_CMD_PING), ReqId: c.reqID.Add(1)})
}

func (c *StressConn) Done() <-chan struct{} { return c.done }

type sendCodeError struct {
	code int32
	msg  string
}

func (e *sendCodeError) Error() string { return fmt.Sprintf("SEND_MSG code=%d msg=%s", e.code, e.msg) }

// SendMsg 同步发送一条文本消息并等待匹配 req_id 的 ACK，返回 RTT（用于小规模测试）。
func (c *StressConn) SendMsg(ctx context.Context, cid, text string) (time.Duration, error) {
	done := make(chan error, 1)
	reqID, start, err := c.startSend(cid, text, done)
	if err != nil {
		return 0, err
	}
	waitCtx := ctx
	if _, ok := waitCtx.Deadline(); !ok {
		var cancel context.CancelFunc
		waitCtx, cancel = context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
	}
	select {
	case err := <-done:
		return time.Since(start), err
	case <-c.done:
		return 0, errors.New("连接已关闭")
	case <-waitCtx.Done():
		c.pending.Delete(reqID)
		return 0, waitCtx.Err()
	}
}

func (c *StressConn) startSend(cid, text string, done chan error) (uint64, time.Time, error) {
	extra := make([]byte, 16)
	copy(extra[:8], stressExtraMagic)
	binary.BigEndian.PutUint64(extra[8:16], uint64(time.Now().UnixMilli()))
	content, _ := proto.Marshal(&messagev1.TextContent{Text: text, Extra: extra})
	reqID := c.reqID.Add(1) + 1000
	body, _ := proto.Marshal(&messagev1.SendMsgReq{
		Cid: cid, Type: messagev1.MsgType_MSG_TEXT, Content: content,
		ClientMsgId: fmt.Sprintf("stress-%s-%d", c.devID, reqID),
	})
	ps := &pendingSend{start: time.Now(), done: done}
	c.pending.Store(reqID, ps)
	c.m.Attempted.Add(1)
	if err := c.writeFrame(context.Background(), &framev1.Frame{Cmd: uint32(framev1.Cmd_CMD_SEND_MSG), ReqId: reqID, Body: body}); err != nil {
		c.pending.Delete(reqID)
		releaseInflight(c.m)
		c.m.SendWriteErr.Add(1)
		return reqID, ps.start, err
	}
	return reqID, ps.start, nil
}

// SendAsync 发起一条不阻塞等待 RTT 的流水线发送；若超过 inflight 超时时间未收到 ACK，由 SweepExpired 清扫回收。
func (c *StressConn) SendAsync(cid, text string) {
	_, _, _ = c.startSend(cid, text, nil)
}

// SweepExpired 清理超过 maxAge 未收到 ACK 的在途请求并释放 inflight token，返回清理条数。
func (c *StressConn) SweepExpired(maxAge time.Duration) int {
	now := time.Now()
	n := 0
	c.pending.Range(func(k, v any) bool {
		ps := v.(*pendingSend)
		if now.Sub(ps.start) > maxAge {
			c.pending.Delete(k)
			releaseInflight(c.m)
			c.m.SendTimeout.Add(1)
			n++
		}
		return true
	})
	return n
}

func (c *StressConn) finish() {
	c.closeOnce.Do(func() {
		close(c.done)
		// 释放所有未完成 pending 的 inflight token 并唤醒同步等待者，避免连接断开后 token 永久泄漏
		c.pending.Range(func(k, v any) bool {
			c.pending.Delete(k)
			ps := v.(*pendingSend)
			releaseInflight(c.m)
			if ps.done != nil {
				ps.done <- errors.New("连接关闭")
			}
			return true
		})
		c.m.addConnected(-1)
		_ = c.ws.CloseNow()
	})
}

func (c *StressConn) Close() {
	_ = c.ws.Close(websocket.StatusNormalClosure, "stress done")
	c.finish()
}

func (c *StressConn) Drop() {
	_ = c.ws.CloseNow()
	c.finish()
}

// CloseCodeHintDelay 解析 4010/4011 的 JSON 原因（retry_after / spread）作为重连延迟提示。
func CloseCodeHintDelay(closeStatus int, reason string, randFloat func() float64) (time.Duration, bool) {
	if closeStatus != 4010 && closeStatus != 4011 {
		return 0, false
	}
	var m map[string]int64
	if json.Unmarshal([]byte(reason), &m) != nil {
		return 0, true
	}
	if closeStatus == 4010 && m["retry_after"] > 0 {
		return time.Duration(m["retry_after"]) * time.Second, true
	}
	if closeStatus == 4011 && m["spread"] > 0 {
		if randFloat == nil {
			return 0, true
		}
		sec := float64(m["spread"]) * randFloat()
		return time.Duration(sec * float64(time.Second)), true
	}
	return 0, true
}

func splitWSURLs(s string) []string {
	parts := strings.Split(s, ",")
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
