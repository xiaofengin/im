package logic

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime/debug"
	"time"

	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	internalv1 "github.com/xiaofeng/im/server/gen/proto/im/rpc/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/perm"
	"github.com/xiaofeng/im/server/pkg/errs"
	"github.com/xiaofeng/im/server/pkg/metrics"
)

// Uplink 实现 internal.Gateway.Uplink：接收网关上行帧，按 cmd 分发并写回响应。
//
// 每条流有独立读循环（Recv）与写循环（Send）。读到帧后提交给按 uid 串行的
// 执行器，因此不同用户并发处理、同一用户保持顺序。流结束或服务停止时取消
// 流上下文，等待写循环退出后返回。
func (s *Server) Uplink(stream internalv1.Gateway_UplinkServer) error {
	s.streamWG.Add(1)
	defer s.streamWG.Done()

	ctx, cancel := context.WithCancel(stream.Context())
	defer cancel()
	stopLife := context.AfterFunc(s.lifeCtx, cancel)
	defer stopLife()

	out := make(chan *internalv1.DownlinkFrame, streamSendBuffer)
	sendDone := make(chan struct{})
	go func() {
		defer close(sendDone)
		for {
			select {
			case <-ctx.Done():
				return
			case f := <-out:
				if f == nil {
					continue
				}
				if err := stream.Send(f); err != nil {
					cancel()
					return
				}
			}
		}
	}()

	var recvErr error
	for {
		uf, err := stream.Recv()
		if err != nil {
			if !errors.Is(err, io.EOF) && ctx.Err() == nil && s.lifeCtx.Err() == nil {
				recvErr = err
			}
			break
		}
		s.accept(ctx, out, uf)
	}

	cancel()
	<-sendDone
	if recvErr != nil {
		s.log.Debug("Logic 上行流结束", "err", recvErr)
	}
	return recvErr
}

// accept 把一条上行帧提交到按 uid 串行的执行器。
// 队列已满或服务关闭时立即回 10006，不阻塞读流。
func (s *Server) accept(ctx context.Context, out chan<- *internalv1.DownlinkFrame, uf *internalv1.UplinkFrame) {
	if uf == nil {
		return
	}
	req := &Request{
		UID:      uf.GetUid(),
		DeviceID: uf.GetDeviceId(),
		ConnID:   uf.GetConnId(),
		Cmd:      framev1.Cmd(uf.GetCmd()),
		ReqID:    uf.GetReqId(),
		Body:     uf.GetBody(),
		TraceID:  uf.GetTraceId(),
		Role:     uf.GetRole(),
	}
	key := req.UID
	if key == "" {
		key = "conn:" + req.ConnID
	}
	if err := s.exec.Submit(key, func() { s.process(ctx, req, out) }); err != nil {
		s.log.WarnContext(ctx, "Logic 请求排队被拒绝",
			"uid", req.UID, "conn", req.ConnID, "cmd", uint32(req.Cmd), "err", err)
		metrics.ObserveLogicRequest(uint32(req.Cmd), "rejected", -1)
		s.send(ctx, out, errFrame(req, errs.ErrBusy))
	}
}

// process 在对应 uid 的串行 worker 中执行一条请求。
func (s *Server) process(streamCtx context.Context, req *Request, out chan<- *internalv1.DownlinkFrame) {
	start := time.Now()
	if req.UID == "" || req.ConnID == "" {
		metrics.ObserveLogicRequest(uint32(req.Cmd), "error", time.Since(start).Seconds())
		f := errFrame(req, errs.New(commonv1.Code_CODE_INVALID_PARAM, "缺少 uid 或 conn_id"))
		s.send(streamCtx, out, f)
		return
	}
	h := s.handler(req.Cmd)
	if h == nil {
		s.log.DebugContext(streamCtx, "Logic 收到未注册命令",
			"trace_id", req.TraceID, "uid", req.UID, "conn", req.ConnID, "cmd", uint32(req.Cmd))
		s.send(streamCtx, out, errFrame(req, errs.ErrUnsupportedCmd))
		return
	}

	hctx, cancel := context.WithTimeout(streamCtx, s.requestTimeout())
	defer cancel()
	hctx = perm.WithRole(hctx, auth.Role(req.Role))

	resp, err := s.invoke(hctx, req, h)
	frame := s.buildResponse(streamCtx, req, resp, err)
	result := "error"
	if frame != nil && frame.Code == 0 {
		result = "ok"
	}
	metrics.ObserveLogicRequest(uint32(req.Cmd), result, time.Since(start).Seconds())
	if req.Cmd == framev1.Cmd_CMD_SEND_MSG {
		metrics.SendMsgInc(result)
	}
	s.send(streamCtx, out, frame)
}

// invoke 调用 handler 并把 panic 转成普通错误，保证 worker 与流不受影响。
func (s *Server) invoke(ctx context.Context, req *Request, h Handler) (resp proto.Message, err error) {
	defer func() {
		if r := recover(); r != nil {
			s.log.ErrorContext(ctx, "Logic handler panic",
				"trace_id", req.TraceID, "uid", req.UID, "conn", req.ConnID,
				"cmd", uint32(req.Cmd), "req_id", req.ReqID,
				"panic", fmt.Sprint(r), "stack", string(debug.Stack()))
			resp = nil
			err = fmt.Errorf("logic: handler panic: %v", r)
		}
	}()
	return h(ctx, req)
}

// buildResponse 把 handler 结果编码为 DownlinkFrame。
// 错误统一经 errs.From 归一化：*errs.Error 保留码与安全文案，
// 其他错误变 10001/10004，内部原因只进日志。
func (s *Server) buildResponse(streamCtx context.Context, req *Request, resp proto.Message, err error) *internalv1.DownlinkFrame {
	if err != nil {
		e := errs.From(err)
		s.logHandlerError(streamCtx, req, e, err)
		return errFrame(req, e)
	}
	frame := &internalv1.DownlinkFrame{
		ConnId: req.ConnID,
		Cmd:    uint32(req.Cmd),
		ReqId:  req.ReqID,
	}
	if resp == nil {
		return frame
	}
	body, mErr := proto.Marshal(resp)
	if mErr != nil {
		e := errs.From(mErr)
		s.log.ErrorContext(streamCtx, "Logic 响应序列化失败",
			"trace_id", req.TraceID, "uid", req.UID, "conn", req.ConnID,
			"cmd", uint32(req.Cmd), "req_id", req.ReqID, "err", mErr)
		return errFrame(req, e)
	}
	frame.Body = body
	return frame
}

func (s *Server) logHandlerError(ctx context.Context, req *Request, e *errs.Error, cause error) {
	switch e.Code() {
	case commonv1.Code_CODE_INVALID_PARAM,
		commonv1.Code_CODE_UNSUPPORTED_CMD,
		commonv1.Code_CODE_TIMEOUT:
		s.log.DebugContext(ctx, "Logic 请求被拒绝",
			"trace_id", req.TraceID, "uid", req.UID, "conn", req.ConnID,
			"cmd", uint32(req.Cmd), "req_id", req.ReqID, "code", int32(e.Code()), "err", cause)
	default:
		s.log.WarnContext(ctx, "Logic 请求处理失败",
			"trace_id", req.TraceID, "uid", req.UID, "conn", req.ConnID,
			"cmd", uint32(req.Cmd), "req_id", req.ReqID, "code", int32(e.Code()), "err", cause)
	}
}

func errFrame(req *Request, e *errs.Error) *internalv1.DownlinkFrame {
	if e == nil {
		e = errs.ErrInternal
	}
	return &internalv1.DownlinkFrame{
		ConnId: req.ConnID,
		Cmd:    uint32(req.Cmd),
		ReqId:  req.ReqID,
		Code:   int32(e.Code()),
		Msg:    e.Message(),
	}
}

func (s *Server) send(ctx context.Context, out chan<- *internalv1.DownlinkFrame, f *internalv1.DownlinkFrame) {
	select {
	case out <- f:
	case <-ctx.Done():
	}
}
