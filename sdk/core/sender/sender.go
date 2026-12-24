// Package sender 实现同会话串行发送与发送结果判定，不维护发件箱。
package sender

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	"github.com/xiaofeng/im/sdk/core/protocol"
	"github.com/xiaofeng/im/sdk/core/store"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
)

// ErrConversationNotFound 表示目标会话尚未创建（服务端 30001）。
// UI 可捕获该错误或直接判断错误码 30001，引导用户先调用 CreateConversation 创建会话，
// 随后使用同一 client_msg_id 重发（服务端幂等，不会产生重复消息）。
var ErrConversationNotFound = errors.New("会话不存在，请先创建会话（调用 CreateConversation）")

const (
	CodeNetworkUnavailable = 1001
	CodeTimeout            = 1002
	CodeAuth               = 1003
	CodeServiceUnavailable = 1004
	CodeDatabase           = 1005
	CodeCanceled           = 1006
	CodeInvalidArgument    = 1007
)

// Requester 是 protocol.Conn 的请求与连接状态能力。
type Requester interface {
	Request(ctx context.Context, cmd framev1.Cmd, reqMsg, respMsg proto.Message) error
	Err() error
}

// MessageStore 是发送状态持久化能力。
type MessageStore interface {
	InsertMessages(ctx context.Context, messages []store.Message) error
	UpdateMessage(ctx context.Context, m *store.Message) error
}

// Request 是一次消息发送请求。
type Request struct {
	CID         string
	Type        messagev1.MsgType
	Content     []byte
	ClientMsgID string
	LocalExtra  []byte
}

// Result 包含客户端幂等 ID、服务端 ACK 与本地发送状态。
type Result struct {
	ClientMsgID string
	Seq         uint64
	MsgID       uint64
	CreatedAt   int64
	SendStatus  int
	Code        int
	Err         error
}

// Sender 按 CID 串行发送，不同 CID 可并行。
type Sender struct {
	requester Requester
	store     MessageStore
	uid       string
	newID     func() (string, error)
	now       func() int64

	locksMu sync.Mutex
	locks   map[string]*cidLock
}

type cidLock struct {
	mu   sync.Mutex
	refs int
}

// New 创建发送器。requester 为 nil 时所有发送按无连接处理。
func New(r Requester, st MessageStore, uid string) (*Sender, error) {
	if st == nil {
		return nil, errors.New("sender: MessageStore 不能为 nil")
	}
	if uid == "" {
		return nil, errors.New("sender: uid 不能为空")
	}
	return &Sender{
		requester: r, store: st, uid: uid,
		newID: func() (string, error) {
			id, err := uuid.NewV7()
			if err != nil {
				return "", err
			}
			return id.String(), nil
		},
		now:   func() int64 { return time.Now().UnixMilli() },
		locks: make(map[string]*cidLock),
	}, nil
}

// Send 发送消息。网络超时或断线保持发送中，由调用方决定是否用同一 client_msg_id 重试。
func (s *Sender) Send(ctx context.Context, req Request) (result Result) {
	result.ClientMsgID = req.ClientMsgID
	result.Code = 0
	if s == nil || s.store == nil {
		result.SendStatus = 2
		result.Code = CodeDatabase
		result.Err = errors.New("sender: 未初始化")
		return result
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if req.CID == "" || req.Type == messagev1.MsgType_MSG_TYPE_UNSPECIFIED || len(req.Content) == 0 {
		result.SendStatus = 2
		result.Code = CodeInvalidArgument
		result.Err = errors.New("sender: cid、消息类型与内容不能为空")
		return result
	}
	if result.ClientMsgID == "" {
		id, err := s.newID()
		if err != nil {
			result.SendStatus = 2
			result.Code = CodeInvalidArgument
			result.Err = fmt.Errorf("sender: 生成 client_msg_id: %w", err)
			return result
		}
		result.ClientMsgID = id
	}

	unlock := s.lockCID(req.CID)
	defer unlock()
	local := &store.Message{
		CID: req.CID, ClientMsgID: result.ClientMsgID, SenderUID: s.uid,
		Type: int(req.Type), Content: req.Content, Status: int(messagev1.MsgStatus_MSG_STATUS_NORMAL),
		SendStatus: 1, LocalExtra: req.LocalExtra, CreatedAt: s.now(),
	}
	if err := s.store.InsertMessages(ctx, []store.Message{*local}); err != nil {
		result.SendStatus = 2
		result.Code = CodeDatabase
		result.Err = fmt.Errorf("sender: 写入本地消息: %w", err)
		return result
	}
	if s.requester == nil || s.requester.Err() != nil {
		return s.finish(local, 2, CodeNetworkUnavailable, errors.New("sender: 网络不可用"))
	}

	resp := &messagev1.SendMsgResp{}
	err := s.requester.Request(ctx, framev1.Cmd_CMD_SEND_MSG, &messagev1.SendMsgReq{
		Cid: req.CID, Type: req.Type, Content: req.Content, ClientMsgId: result.ClientMsgID,
	}, resp)
	if err == nil {
		local.Seq = resp.Seq
		local.MsgID = resp.MsgId
		local.CreatedAt = resp.CreatedAt
		local.SendStatus = 0
		result.Seq, result.MsgID, result.CreatedAt = resp.Seq, resp.MsgId, resp.CreatedAt
		if err := s.store.UpdateMessage(ctx, local); err != nil {
			result.SendStatus = 1
			result.Code = CodeDatabase
			result.Err = fmt.Errorf("sender: 更新 ACK: %w", err)
			return result
		}
		return result
	}

	var rpcErr *protocol.RPCError
	if errors.As(err, &rpcErr) {
		if rpcErr.Code == commonv1.Code_CODE_CONV_NOT_FOUND {
			return s.finish(local, 2, int(rpcErr.Code), fmt.Errorf("%w（服务端提示：%s）", ErrConversationNotFound, rpcErr.Msg))
		}
		return s.finish(local, 2, int(rpcErr.Code), rpcErr)
	}
	if errors.Is(err, context.Canceled) {
		return s.finish(local, 2, CodeCanceled, err)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		result.SendStatus = 1
		result.Code = CodeTimeout
		result.Err = err
		return result
	}
	result.SendStatus = 1
	result.Code = CodeNetworkUnavailable
	result.Err = err
	return result
}

func (s *Sender) finish(local *store.Message, status, code int, cause error) Result {
	local.SendStatus = status
	result := Result{ClientMsgID: local.ClientMsgID, SendStatus: status, Code: code, Err: cause}
	if err := s.store.UpdateMessage(context.Background(), local); err != nil {
		result.Code = CodeDatabase
		result.Err = errors.Join(cause, fmt.Errorf("sender: 更新失败状态: %w", err))
	}
	return result
}

func (s *Sender) lockCID(cid string) func() {
	s.locksMu.Lock()
	lock := s.locks[cid]
	if lock == nil {
		lock = &cidLock{}
		s.locks[cid] = lock
	}
	lock.refs++
	s.locksMu.Unlock()
	lock.mu.Lock()
	return func() {
		lock.mu.Unlock()
		s.locksMu.Lock()
		lock.refs--
		if lock.refs == 0 {
			delete(s.locks, cid)
		}
		s.locksMu.Unlock()
	}
}
