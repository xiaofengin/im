package uplink

import (
	"context"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	internalv1 "github.com/xiaofeng/im/server/gen/proto/im/rpc/v1"
)

// pendingKey 标识一条已发出、等待响应的请求。
// req_id 只在单个连接内唯一，所以键里必须同时带 conn_id。
type pendingKey struct {
	connID string
	reqID  uint64
}

type pendingReq struct {
	cmd uint32
}

// stream 是一条到 Logic 实例的 gRPC 上行双向流。
//
// 并发模型：
//   - writeLoop 是唯一的 Send 调用者（gRPC 不允许并发 Send）；
//   - readLoop 是唯一的 Recv 调用者，把 DownlinkFrame 投递给对应连接；
//   - enqueue 可被任意连接 goroutine 并发调用，非阻塞（队列满返回错误）。
//
// 生命周期：shutdown 只执行一次——取消流、通知在途请求失败（10006）、
// 唤醒排空等待者，并让 instanceClient 进入重连。
type stream struct {
	mgr    *Manager
	cl     *instanceClient
	ctx    context.Context
	cancel context.CancelFunc
	grpc   internalv1.Gateway_UplinkClient
	sendCh chan *internalv1.UplinkFrame
	done   chan struct{}
	dead   atomic.Bool

	mu            sync.Mutex
	draining      bool
	pending       map[pendingKey]pendingReq
	drained       chan struct{}
	drainedClosed bool
	shutdownOnce  sync.Once
}

// enqueue 把一帧放入发送队列并登记为在途请求。
//
// 返回：
//   - nil：已受理（或流在竞态中关闭并已替客户端回了 10006）；
//   - errStreamBusy：队列满（或同连接重复 req_id），调用方回 10006；
//   - errStreamClosed：流正在排空/已断开，调用方应重读实例表再试。
func (s *stream) enqueue(uf *internalv1.UplinkFrame) error {
	key := pendingKey{connID: uf.ConnId, reqID: uf.ReqId}
	s.mu.Lock()
	if s.dead.Load() || s.draining {
		s.mu.Unlock()
		return errStreamClosed
	}
	if _, dup := s.pending[key]; dup {
		// 同一连接复用未完成的 req_id：客户端违反协议，拒绝而不是覆盖在途记录。
		s.mu.Unlock()
		return errStreamBusy
	}
	s.pending[key] = pendingReq{cmd: uf.Cmd}
	s.mu.Unlock()

	select {
	case s.sendCh <- uf:
		return nil
	default:
		s.mu.Lock()
		_, stillPending := s.pending[key]
		if stillPending {
			delete(s.pending, key)
			s.checkDrainedLocked()
		}
		s.mu.Unlock()
		if stillPending {
			return errStreamBusy
		}
		// 加锁期间流已 shutdown 并替这条请求回了 10006；不再重复回错。
		return nil
	}
}

// writeLoop 顺序发送队列里的上行帧。
func (s *stream) writeLoop() {
	for {
		select {
		case uf := <-s.sendCh:
			if err := s.grpc.Send(uf); err != nil {
				s.shutdown()
				return
			}
		case <-s.ctx.Done():
			return
		}
	}
}

// readLoop 接收 Logic 的下行帧（响应与推送）并投递给客户端连接。
func (s *stream) readLoop() {
	for {
		d, err := s.grpc.Recv()
		if err != nil {
			s.shutdown()
			return
		}
		s.deliver(d)
	}
}

// deliver 投递一条 DownlinkFrame 到对应连接。
// req_id 非 0 视为请求的响应（清在途计数、置 FLAG_RESPONSE）；
// req_id 为 0 视为服务端主动推送（如 EVENT_PUSH），不置响应标志。
func (s *stream) deliver(d *internalv1.DownlinkFrame) {
	if d.ReqId != 0 {
		key := pendingKey{connID: d.ConnId, reqID: d.ReqId}
		s.mu.Lock()
		if _, ok := s.pending[key]; ok {
			delete(s.pending, key)
			s.checkDrainedLocked()
		}
		s.mu.Unlock()
	}

	connID, err := strconv.ParseInt(d.ConnId, 10, 64)
	if err != nil {
		return
	}
	c, ok := s.mgr.conns.Get(connID)
	if !ok {
		return // 连接已断开，响应丢弃
	}
	f := &framev1.Frame{
		Cmd:   d.Cmd,
		ReqId: d.ReqId,
		Code:  d.Code,
		Msg:   d.Msg,
		Body:  d.Body,
	}
	if d.ReqId != 0 {
		f.Flags = uint32(framev1.FrameFlag_FLAG_RESPONSE)
	}
	_ = c.Send(context.Background(), f)
}

// drain 让流进入排空：拒绝新帧，等待在途请求全部收到响应（最多 timeout），
// 然后关闭流。超时仍未完成的请求由 shutdown 回 10006。
func (s *stream) drain(timeout time.Duration) {
	s.mu.Lock()
	s.draining = true
	s.checkDrainedLocked()
	drained := s.drained
	s.mu.Unlock()

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-drained:
	case <-s.done:
	case <-timer.C:
	}
	s.shutdown()
}

// shutdown 关闭流（幂等）：在途请求回 10006、取消 gRPC 流、唤醒重连循环。
func (s *stream) shutdown() {
	s.shutdownOnce.Do(func() {
		s.mu.Lock()
		s.draining = true
		s.dead.Store(true)
		pending := s.pending
		s.pending = nil
		if !s.drainedClosed {
			s.drainedClosed = true
			close(s.drained)
		}
		s.mu.Unlock()

		s.cancel()
		close(s.done)
		s.cl.clearStream(s)

		for key, req := range pending {
			s.replyBusy(key, req)
		}
	})
}

// checkDrainedLocked 在排空状态下没有在途请求时关闭 drained。调用方持锁。
func (s *stream) checkDrainedLocked() {
	if s.draining && len(s.pending) == 0 && !s.drainedClosed {
		s.drainedClosed = true
		close(s.drained)
	}
}

// replyBusy 给尚未收到响应的请求回 10006（服务繁忙）。
func (s *stream) replyBusy(key pendingKey, req pendingReq) {
	connID, err := strconv.ParseInt(key.connID, 10, 64)
	if err != nil {
		return
	}
	c, ok := s.mgr.conns.Get(connID)
	if !ok {
		return
	}
	_ = c.Send(context.Background(), &framev1.Frame{
		Cmd:   req.cmd,
		ReqId: key.reqID,
		Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE),
		Code:  int32(commonv1.Code_CODE_BUSY),
		Msg:   "服务繁忙，请稍后重试",
	})
}
