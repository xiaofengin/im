package message_test

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/logic"
	msgpkg "github.com/xiaofeng/im/server/internal/logic/message"
	"github.com/xiaofeng/im/server/internal/logic/seqgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

func editText(t *testing.T, svc *msgpkg.Service, sender, cid string, seq uint64, text string) (*messagev1.EditMsgResp, error) {
	t.Helper()
	return svc.Edit(context.Background(), sender, &messagev1.EditMsgReq{
		Cid: cid, Seq: seq, Content: textContent(t, text),
	})
}

func TestEditMessagePersistsVersionsAndEvents(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	sent, err := sendText(t, env.svc, "alice", cid, "c1", "original")
	if err != nil {
		t.Fatalf("发送原消息: %v", err)
	}
	for i, text := range []string{"first edit", "second edit"} {
		resp, err := editText(t, env.svc, "alice", cid, sent.Seq, text)
		if err != nil {
			t.Fatalf("第 %d 次编辑: %v", i+1, err)
		}
		if resp.Cid != cid || resp.Seq != sent.Seq || resp.Version != uint32(i+1) || resp.EditedAt != testNow.UnixMilli() {
			t.Fatalf("第 %d 次编辑响应 = %+v", i+1, resp)
		}
	}
	if env.ids.callCount() != 1 {
		t.Fatalf("编辑不应生成新 msg_id，calls=%d", env.ids.callCount())
	}
	msgs := env.fdb.messagesOf(cid)
	if len(msgs) != 1 {
		t.Fatalf("消息数 = %d, want 1", len(msgs))
	}
	m := msgs[0]
	if m.content.String != string(textContent(t, "second edit")) || m.version != 2 ||
		m.editedAt != testNow.UnixMilli() || m.createdAt != testNow.UnixMilli() || m.status != 1 {
		t.Fatalf("编辑后的消息 = %+v", m)
	}
	ch, _ := env.fdb.channel(cid)
	if ch.maxSeq != 4 || ch.msgCount != 1 || ch.lastMsgSeq != sent.Seq || ch.lastMsgAt != testNow.UnixMilli() {
		t.Fatalf("编辑错误推进频道消息统计: %+v", ch)
	}
	events := env.fdb.eventsOf(cid)
	if len(events) != 3 {
		t.Fatalf("事件数 = %d, want 3", len(events))
	}
	for i, seq := range []uint64{3, 4} {
		row := events[i+1]
		var event eventv1.Event
		if err := proto.Unmarshal(row.payload, &event); err != nil {
			t.Fatalf("解码编辑事件: %v", err)
		}
		edited := event.GetMessageEdited()
		if event.GetType() != eventv1.EventType_EVENT_MESSAGE_EDITED || event.GetChannelSeq() != seq ||
			event.GetOperatorUid() != "alice" || event.GetCreatedAt() != testNow.UnixMilli() {
			t.Fatalf("编辑事件元数据 = %+v", &event)
		}
		if edited.GetSeq() != sent.Seq || edited.GetVersion() != uint32(i+1) ||
			edited.GetEditedAt() != testNow.UnixMilli() || string(edited.GetContent()) != string(textContent(t, []string{"first edit", "second edit"}[i])) {
			t.Fatalf("编辑事件载荷 = %+v", edited)
		}
		if event.GetMsgIndex() != 0 {
			t.Fatalf("编辑事件不应携带 msg_index: %d", event.GetMsgIndex())
		}
	}
}

func TestEditMessageValidation(t *testing.T) {
	ctx := context.Background()
	cid := "s:alice:bob"
	validReq := func() *messagev1.EditMsgReq {
		return &messagev1.EditMsgReq{Cid: cid, Seq: 1, Content: textContent(t, "new")}
	}

	t.Run("参数", func(t *testing.T) {
		env := newTestEnv(t, nil)
		seedSingle(env.fdb, cid, "alice", "bob")
		env.fdb.seedMessage(cid, 1, 1001, "c1", "alice")
		cases := []struct {
			name   string
			sender string
			req    *messagev1.EditMsgReq
		}{
			{"nil", "alice", nil},
			{"空 sender", "", validReq()},
			{"空 cid", "alice", &messagev1.EditMsgReq{Seq: 1, Content: textContent(t, "x")}},
			{"cid 过长", "alice", &messagev1.EditMsgReq{Cid: strings.Repeat("c", 141), Seq: 1, Content: textContent(t, "x")}},
			{"cid 控制字符", "alice", &messagev1.EditMsgReq{Cid: "s:a\x01:b", Seq: 1, Content: textContent(t, "x")}},
			{"seq 为零", "alice", &messagev1.EditMsgReq{Cid: cid, Content: textContent(t, "x")}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := env.svc.Edit(ctx, tc.sender, tc.req)
				wantCode(t, err, commonv1.Code_CODE_INVALID_PARAM)
			})
		}
	})

	t.Run("会话或消息不存在", func(t *testing.T) {
		env := newTestEnv(t, nil)
		if _, err := env.svc.Edit(ctx, "alice", validReq()); !errs.IsCode(err, commonv1.Code_CODE_CONV_NOT_FOUND) {
			t.Fatalf("会话不存在 err = %v", err)
		}
		seedSingle(env.fdb, cid, "alice", "bob")
		if _, err := env.svc.Edit(ctx, "alice", validReq()); !errs.IsCode(err, commonv1.Code_CODE_MSG_NOT_FOUND) {
			t.Fatalf("消息不存在 err = %v", err)
		}
	})

	t.Run("非作者", func(t *testing.T) {
		env := newTestEnv(t, nil)
		seedSingle(env.fdb, cid, "alice", "bob")
		env.fdb.seedMessage(cid, 1, 1001, "c1", "bob")
		_, err := env.svc.Edit(ctx, "alice", validReq())
		wantCode(t, err, commonv1.Code_CODE_MSG_FORBIDDEN)
	})

	t.Run("已撤回", func(t *testing.T) {
		env := newTestEnv(t, nil)
		seedSingle(env.fdb, cid, "alice", "bob")
		env.fdb.seedMessage(cid, 1, 1001, "c1", "alice")
		env.fdb.setFail(func(d *msgFakeDB) { d.messages[msgKey{cid, 1}].status = 2 })
		_, err := env.svc.Edit(ctx, "alice", validReq())
		wantCode(t, err, commonv1.Code_CODE_MSG_GONE)
	})

	t.Run("图片不可编辑", func(t *testing.T) {
		env := newTestEnv(t, nil)
		seedSingle(env.fdb, cid, "alice", "bob")
		env.fdb.seedMessage(cid, 1, 1001, "c1", "alice")
		env.fdb.setFail(func(d *msgFakeDB) { d.messages[msgKey{cid, 1}].typ = int16(messagev1.MsgType_MSG_IMAGE) })
		_, err := env.svc.Edit(ctx, "alice", validReq())
		wantCode(t, err, commonv1.Code_CODE_MSG_TYPE_NOT_EDITABLE)
	})

	t.Run("编辑窗口关闭", func(t *testing.T) {
		env := newTestEnv(t, func(c *config.Config) { c.Gateway.Client.EditWindowSec = 0 })
		seedSingle(env.fdb, cid, "alice", "bob")
		if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
			t.Fatal(err)
		}
		_, err := editText(t, env.svc, "alice", cid, 2, "new")
		wantCode(t, err, commonv1.Code_CODE_EDIT_WINDOW_EXPIRED)
	})

	t.Run("内容非法且状态不变", func(t *testing.T) {
		env := newTestEnv(t, nil)
		seedSingle(env.fdb, cid, "alice", "bob")
		if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
			t.Fatal(err)
		}
		_, err := env.svc.Edit(ctx, "alice", &messagev1.EditMsgReq{
			Cid: cid, Seq: 2, Content: marshalContent(t, &messagev1.TextContent{Extra: []byte("x")}),
		})
		wantCode(t, err, commonv1.Code_CODE_MSG_INVALID)
		m := env.fdb.messagesOf(cid)[0]
		if m.version != 0 || m.content.String != string(textContent(t, "old")) || len(env.fdb.eventsOf(cid)) != 1 {
			t.Fatalf("非法编辑改变了状态: %+v", m)
		}
	})

	t.Run("查询消息失败", func(t *testing.T) {
		env := newTestEnv(t, nil)
		seedSingle(env.fdb, cid, "alice", "bob")
		env.fdb.setFail(func(d *msgFakeDB) { d.failGetMessage = errors.New("db down") })
		_, err := env.svc.Edit(ctx, "alice", validReq())
		wantCode(t, err, commonv1.Code_CODE_INTERNAL_ERROR)
	})
}

func TestEditCustomMessageHotReload(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	content := marshalContent(t, &messagev1.CustomContent{CustomType: "card", Data: []byte("old")})
	resp, err := env.svc.Send(context.Background(), "alice", &messagev1.SendMsgReq{
		Cid: cid, Type: messagev1.MsgType_MSG_CUSTOM, Content: content, ClientMsgId: "custom-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	newContent := marshalContent(t, &messagev1.CustomContent{CustomType: "card", Data: []byte("new")})
	req := &messagev1.EditMsgReq{Cid: cid, Seq: resp.Seq, Content: newContent}
	if _, err := env.svc.Edit(context.Background(), "alice", req); !errs.IsCode(err, commonv1.Code_CODE_MSG_TYPE_NOT_EDITABLE) {
		t.Fatalf("默认编辑自定义消息 err = %v", err)
	}
	cfg := config.Default()
	cfg.Gateway.Client.CustomEditEnabled = true
	env.cfg.set(cfg)
	edited, err := env.svc.Edit(context.Background(), "alice", req)
	if err != nil || edited.Version != 1 {
		t.Fatalf("启用自定义编辑后 resp=%+v err=%v", edited, err)
	}
	cfg.Gateway.Client.EditWindowSec = 0
	env.cfg.set(cfg)
	if _, err := env.svc.Edit(context.Background(), "alice", req); !errs.IsCode(err, commonv1.Code_CODE_EDIT_WINDOW_EXPIRED) {
		t.Fatalf("热更新关闭窗口后 err = %v", err)
	}
}

func TestEditMessageRollback(t *testing.T) {
	for _, tc := range []struct {
		name string
		fail func(*msgFakeDB)
	}{
		{"更新消息失败", func(d *msgFakeDB) { d.failEditMessage = errors.New("disk full") }},
		{"写事件失败", func(d *msgFakeDB) { d.failInsertEvent = errors.New("disk full") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newTestEnv(t, nil)
			cid := "s:alice:bob"
			seedSingle(env.fdb, cid, "alice", "bob")
			if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
				t.Fatal(err)
			}
			env.fdb.setFail(tc.fail)
			_, err := editText(t, env.svc, "alice", cid, 2, "new")
			wantCode(t, err, commonv1.Code_CODE_INTERNAL_ERROR)
			m := env.fdb.messagesOf(cid)[0]
			ch, _ := env.fdb.channel(cid)
			if m.version != 0 || m.editedAt != 0 || m.content.String != string(textContent(t, "old")) ||
				ch.maxSeq != 2 || ch.msgCount != 1 || len(env.fdb.eventsOf(cid)) != 1 {
				t.Fatalf("编辑事务未回滚: message=%+v channel=%+v", m, ch)
			}
		})
	}
}

func TestEditMessageConcurrentVersions(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
		t.Fatal(err)
	}
	const count = 8
	responses := make(chan uint32, count)
	errsCh := make(chan error, count)
	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := editText(t, env.svc, "alice", cid, 2, "concurrent")
			if err != nil {
				errsCh <- err
				return
			}
			responses <- resp.Version
		}()
	}
	wg.Wait()
	close(responses)
	close(errsCh)
	for err := range errsCh {
		t.Errorf("并发编辑失败: %v", err)
	}
	var versions []int
	for version := range responses {
		versions = append(versions, int(version))
	}
	sort.Ints(versions)
	if len(versions) != count {
		t.Fatalf("成功编辑数 = %d, want %d", len(versions), count)
	}
	for i, version := range versions {
		if version != i+1 {
			t.Fatalf("版本序列 = %v", versions)
		}
	}
	if got := len(env.fdb.eventsOf(cid)); got != count+1 {
		t.Fatalf("事件数 = %d, want %d", got, count+1)
	}
}

func TestEditMessageAsyncSinks(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
		t.Fatal(err)
	}
	pub := &fakePublisher{calls: make(chan pubCall, 1)}
	producer := &fakeChannelProducer{}
	svc := env.withSinks(t, pub, producer)
	if _, err := editText(t, svc, "alice", cid, 2, "new"); err != nil {
		t.Fatal(err)
	}
	select {
	case call := <-pub.calls:
		if len(call.recipients) != 2 || call.event.GetType() != eventv1.EventType_EVENT_MESSAGE_EDITED ||
			call.event.GetMessageEdited().GetVersion() != 1 {
			t.Fatalf("在线扩散 = %+v", call)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("等待编辑在线扩散超时")
	}
	waitKafka(t, 2*time.Second, func() bool { return producer.count() == 1 })
	stored := env.fdb.eventsOf(cid)[1]
	if string(producer.snapshot()[0].event.GetMessageEdited().GetContent()) != string(textContent(t, "new")) {
		t.Fatal("Kafka 编辑事件内容不一致")
	}
	var event eventv1.Event
	if err := proto.Unmarshal(stored.payload, &event); err != nil || !proto.Equal(&event, producer.snapshot()[0].event) {
		t.Fatalf("Kafka 与落库事件不一致: %v", err)
	}
}

type editErrStore struct {
	*msgpkg.MySQLStore
	err error
}

func (s *editErrStore) EditMessage(context.Context, msgpkg.EditInput) (*msgpkg.EditOutput, error) {
	return nil, s.err
}

func TestEditMessageHandlerAndStoreErrors(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	if _, err := env.svc.HandleEdit(context.Background(), nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("nil HandleEdit err = %v", err)
	}
	if _, err := env.svc.HandleEdit(context.Background(), &logic.Request{UID: "alice", Body: []byte{0xff}}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("非法 HandleEdit body err = %v", err)
	}
	svc := env.withStore(t, &editErrStore{MySQLStore: env.store, err: seqgen.ErrChannelNotFound}, nil, nil)
	if _, err := svc.Edit(context.Background(), "alice", &messagev1.EditMsgReq{Cid: cid, Seq: 1, Content: textContent(t, "x")}); !errs.IsCode(err, commonv1.Code_CODE_MSG_NOT_FOUND) {
		t.Fatalf("缺消息时应先返回消息不存在: %v", err)
	}
	if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Edit(context.Background(), "alice", &messagev1.EditMsgReq{Cid: cid, Seq: 2, Content: textContent(t, "x")}); !errs.IsCode(err, commonv1.Code_CODE_CONV_NOT_FOUND) {
		t.Fatalf("会话竞态删除 err = %v", err)
	}
	body := marshalContent(t, &messagev1.EditMsgReq{Cid: cid, Seq: 2, Content: textContent(t, "via handle")})
	pb, err := env.svc.HandleEdit(context.Background(), &logic.Request{UID: "alice", Body: body})
	if err != nil {
		t.Fatalf("HandleEdit: %v", err)
	}
	resp, ok := pb.(*messagev1.EditMsgResp)
	if !ok || resp.Version != 1 || resp.Seq != 2 {
		t.Fatalf("HandleEdit 响应 = %T %+v", pb, resp)
	}
	var nilSvc *msgpkg.Service
	if _, err := nilSvc.Edit(context.Background(), "alice", &messagev1.EditMsgReq{}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Fatalf("nil Service err = %v", err)
	}
}

func TestMySQLStoreEditVersionOverflow(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	env.fdb.seedMessage(cid, 1, 1001, "c1", "alice")
	env.fdb.setFail(func(d *msgFakeDB) {
		m := d.messages[msgKey{cid, 1}]
		m.version = 1<<31 - 1
		m.createdAt = testNow.UnixMilli()
		m.content = sql.NullString{String: string(textContent(t, "old")), Valid: true}
	})
	_, err := env.store.EditMessage(context.Background(), msgpkg.EditInput{
		CID: cid, Seq: 1, SenderUID: "alice", Content: textContent(t, "new"),
		Now: testNow.UnixMilli(), EditWindowSec: 900,
	})
	wantCode(t, err, commonv1.Code_CODE_INTERNAL_ERROR)
	if got := env.fdb.messagesOf(cid)[0].version; got != 1<<31-1 {
		t.Fatalf("版本溢出后 version = %d", got)
	}
}

func TestEditWindowBoundary(t *testing.T) {
	for _, tc := range []struct {
		name      string
		createdAt int64
		wantCode  commonv1.Code
	}{
		{"恰好窗口边界允许", testNow.UnixMilli() - 900_000, 0},
		{"超过窗口一毫秒拒绝", testNow.UnixMilli() - 900_001, commonv1.Code_CODE_EDIT_WINDOW_EXPIRED},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newTestEnv(t, nil)
			cid := "s:alice:bob"
			seedSingle(env.fdb, cid, "alice", "bob")
			env.fdb.seedMessage(cid, 1, 1001, "c1", "alice")
			env.fdb.setFail(func(d *msgFakeDB) {
				m := d.messages[msgKey{cid, 1}]
				m.createdAt = tc.createdAt
				m.content = sql.NullString{String: string(textContent(t, "old")), Valid: true}
			})
			_, err := editText(t, env.svc, "alice", cid, 1, "new")
			if tc.wantCode == 0 && err != nil {
				t.Fatalf("窗口边界编辑失败: %v", err)
			}
			if tc.wantCode != 0 {
				wantCode(t, err, tc.wantCode)
			}
		})
	}
}
