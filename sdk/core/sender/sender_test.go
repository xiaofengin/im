package sender

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/xiaofeng/im/sdk/core/protocol"
	"github.com/xiaofeng/im/sdk/core/store"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
)

type fakeStore struct {
	mu        sync.Mutex
	messages  map[string]*store.Message
	insertErr error
	updateErr error
}

func newFakeStore() *fakeStore {
	return &fakeStore{messages: make(map[string]*store.Message)}
}

func key(m *store.Message) string { return m.CID + "/" + m.SenderUID + "/" + m.ClientMsgID }

func (s *fakeStore) InsertMessages(_ context.Context, messages []store.Message) error {
	if s.insertErr != nil {
		return s.insertErr
	}
	s.mu.Lock()
	for i := range messages {
		m := messages[i]
		s.messages[key(&m)] = &m
	}
	s.mu.Unlock()
	return nil
}

func (s *fakeStore) UpdateMessage(_ context.Context, m *store.Message) error {
	if s.updateErr != nil {
		return s.updateErr
	}
	s.mu.Lock()
	s.messages[key(m)] = m
	s.mu.Unlock()
	return nil
}

func (s *fakeStore) get(cid, id string) *store.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.messages[cid+"/u1/"+id]
}

type fakeRequester struct {
	mu         sync.Mutex
	err        error
	requestErr error
	calls      int
	started    chan string
	release    chan struct{}
}

func (r *fakeRequester) Err() error { return r.err }

func (r *fakeRequester) Request(ctx context.Context, _ framev1.Cmd, reqMsg, respMsg proto.Message) error {
	r.mu.Lock()
	r.calls++
	r.mu.Unlock()
	req := reqMsg.(*messagev1.SendMsgReq)
	if r.started != nil {
		r.started <- req.Cid
	}
	if r.release != nil && req.Cid == "g:1" {
		select {
		case <-r.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if r.requestErr != nil {
		return r.requestErr
	}
	resp := respMsg.(*messagev1.SendMsgResp)
	resp.Seq = 42
	resp.MsgId = 99
	resp.CreatedAt = 12345
	resp.ClientMsgId = req.ClientMsgId
	return nil
}

func (r *fakeRequester) callCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

func newTestSender(r Requester, st *fakeStore) *Sender {
	s, _ := New(r, st, "u1")
	s.newID = func() (string, error) { return "fixed-id", nil }
	s.now = func() int64 { return 100 }
	return s
}

func request(content string) Request {
	return Request{CID: "g:1", Type: messagev1.MsgType_MSG_TEXT, Content: []byte(content)}
}

func TestSendACK(t *testing.T) {
	st := newFakeStore()
	r := &fakeRequester{}
	s := newTestSender(r, st)
	result := s.Send(context.Background(), request("hello"))
	if result.Err != nil || result.SendStatus != 0 || result.Code != 0 || result.Seq != 42 || result.MsgID != 99 {
		t.Fatalf("result = %+v", result)
	}
	local := st.get("g:1", "fixed-id")
	if local == nil || local.Seq != 42 || local.MsgID != 99 || local.CreatedAt != 12345 || local.SendStatus != 0 {
		t.Fatalf("本地消息 = %+v", local)
	}
	result = s.Send(context.Background(), request("hello"))
	if result.Err != nil || result.Seq != 42 || r.callCount() != 2 || len(st.messages) != 1 {
		t.Fatalf("同 ID 重试 = %+v calls=%d records=%d", result, r.callCount(), len(st.messages))
	}
}

func TestSendNoConnectionAndBusinessError(t *testing.T) {
	st := newFakeStore()
	r := &fakeRequester{err: errors.New("closed")}
	s := newTestSender(r, st)
	result := s.Send(context.Background(), request("hello"))
	if result.Code != CodeNetworkUnavailable || result.SendStatus != 2 || r.callCount() != 0 {
		t.Fatalf("无连接 = %+v calls=%d", result, r.callCount())
	}

	r = &fakeRequester{requestErr: &protocol.RPCError{Code: commonv1.Code_CODE_CONV_NOT_FOUND, Msg: "not found"}}
	s = newTestSender(r, st)
	result = s.Send(context.Background(), request("hello"))
	if result.Code != int(commonv1.Code_CODE_CONV_NOT_FOUND) || result.SendStatus != 2 || r.callCount() != 1 {
		t.Fatalf("业务错误 = %+v", result)
	}
}

func TestSendTimeoutUnknownAndCancel(t *testing.T) {
	st := newFakeStore()
	r := &fakeRequester{requestErr: errors.New("connection reset")}
	s := newTestSender(r, st)
	result := s.Send(context.Background(), request("hello"))
	if result.Code != CodeNetworkUnavailable || result.SendStatus != 1 || r.callCount() != 1 {
		t.Fatalf("断线未知 = %+v calls=%d", result, r.callCount())
	}

	r = &fakeRequester{requestErr: context.DeadlineExceeded}
	s = newTestSender(r, st)
	result = s.Send(context.Background(), request("hello"))
	if result.Code != CodeTimeout || result.SendStatus != 1 || r.callCount() != 1 {
		t.Fatalf("超时未知 = %+v calls=%d", result, r.callCount())
	}
	if got := st.get("g:1", "fixed-id"); got.SendStatus != 1 {
		t.Fatalf("本地状态 = %d", got.SendStatus)
	}

	r = &fakeRequester{requestErr: context.Canceled}
	s = newTestSender(r, st)
	result = s.Send(context.Background(), request("hello"))
	if result.Code != CodeCanceled || result.SendStatus != 2 {
		t.Fatalf("主动取消 = %+v", result)
	}
}

func TestSendDatabaseErrors(t *testing.T) {
	st := newFakeStore()
	st.insertErr = errors.New("insert failed")
	r := &fakeRequester{}
	s := newTestSender(r, st)
	result := s.Send(context.Background(), request("hello"))
	if result.Code != CodeDatabase || result.SendStatus != 2 || r.callCount() != 0 {
		t.Fatalf("初始 DB 失败 = %+v", result)
	}

	st = newFakeStore()
	st.updateErr = errors.New("update failed")
	s = newTestSender(r, st)
	result = s.Send(context.Background(), request("hello"))
	if result.Code != CodeDatabase || result.SendStatus != 1 || result.Seq != 42 {
		t.Fatalf("ACK DB 失败 = %+v", result)
	}

	r = &fakeRequester{err: errors.New("closed")}
	s = newTestSender(r, st)
	result = s.Send(context.Background(), request("hello"))
	if result.Code != CodeDatabase {
		t.Fatalf("失败状态 DB 错误 = %+v", result)
	}
}

func TestSendSerialByCIDAndParallelAcrossCID(t *testing.T) {
	st := newFakeStore()
	r := &fakeRequester{started: make(chan string, 8), release: make(chan struct{})}
	s := newTestSender(r, st)
	firstDone := make(chan Result, 1)
	secondDone := make(chan Result, 1)
	otherDone := make(chan Result, 1)
	go func() { firstDone <- s.Send(context.Background(), request("first")) }()
	if cid := <-r.started; cid != "g:1" {
		t.Fatalf("首个 CID = %q", cid)
	}
	go func() { secondDone <- s.Send(context.Background(), request("second")) }()
	select {
	case cid := <-r.started:
		t.Fatalf("同 CID 第二次发送未串行: %q", cid)
	case <-time.After(50 * time.Millisecond):
	}
	go func() {
		otherDone <- s.Send(context.Background(), Request{CID: "g:2", Type: messagev1.MsgType_MSG_TEXT, Content: []byte("other")})
	}()
	if cid := <-r.started; cid != "g:2" {
		t.Fatalf("不同 CID 未并行: %q", cid)
	}
	close(r.release)
	for _, done := range []chan Result{firstDone, secondDone, otherDone} {
		if result := <-done; result.Err != nil {
			t.Fatal(result.Err)
		}
	}
	s.locksMu.Lock()
	locks := len(s.locks)
	s.locksMu.Unlock()
	if locks != 0 {
		t.Fatalf("CID 锁未回收: %d", locks)
	}
}

func TestSendValidationAndNilSender(t *testing.T) {
	if _, err := New(nil, nil, "u1"); err == nil {
		t.Fatal("nil Store 应报错")
	}
	if _, err := New(nil, newFakeStore(), ""); err == nil {
		t.Fatal("空 uid 应报错")
	}
	st := newFakeStore()
	s := newTestSender(nil, st)
	result := s.Send(context.Background(), Request{})
	if result.Code != CodeInvalidArgument || result.SendStatus != 2 {
		t.Fatalf("参数错误 = %+v", result)
	}
	var nilSender *Sender
	result = nilSender.Send(context.Background(), request("x"))
	if result.Code != CodeDatabase {
		t.Fatalf("nil Sender = %+v", result)
	}
}
