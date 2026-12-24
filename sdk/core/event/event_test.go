package event

import (
	"context"
	"fmt"
	"sync"
	"testing"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	userv1 "github.com/xiaofeng/im/server/gen/proto/im/user/v1"
	"google.golang.org/protobuf/proto"

	"github.com/xiaofeng/im/sdk/core/store"
)

func newEventTest(t *testing.T) (*StoreApplier, *store.Store) {
	t.Helper()
	st, err := store.Open(context.Background(), t.TempDir(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	a, err := NewStoreApplier(st, "alice")
	if err != nil {
		t.Fatal(err)
	}
	return a, st
}

func textContent(t *testing.T, text string) []byte {
	t.Helper()
	data, err := proto.Marshal(&messagev1.TextContent{Text: text})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func messageEvent(seq uint64, content []byte) *eventv1.Event {
	return &eventv1.Event{Type: eventv1.EventType_EVENT_MESSAGE_NEW, Cid: "g:1", ChannelSeq: seq,
		Payload: &eventv1.Event_MessageNew{MessageNew: &messagev1.Message{
			Cid: "g:1", Seq: seq, MsgId: seq, ClientMsgId: fmt.Sprintf("client-%d", seq), SenderUid: "bob", Type: 1,
			Content: content, Status: 1, CreatedAt: int64(seq * 100),
		}}}
}

func TestBusDedupAndListenerOrder(t *testing.T) {
	a, st := newEventTest(t)
	var mu sync.Mutex
	var calls []string
	var panics []error
	bus := NewBus(a, func(err error) { panics = append(panics, err) })
	bus.Subscribe([]eventv1.EventType{eventv1.EventType_EVENT_MESSAGE_NEW}, func(context.Context, *eventv1.Event) {
		mu.Lock()
		calls = append(calls, "typed")
		mu.Unlock()
	})
	cancel := bus.Subscribe(nil, func(context.Context, *eventv1.Event) {
		mu.Lock()
		calls = append(calls, "wildcard")
		mu.Unlock()
	})
	bus.Subscribe(nil, func(context.Context, *eventv1.Event) {
		panic("listener failed")
	})
	bus.Subscribe(nil, func(context.Context, *eventv1.Event) {
		if _, err := st.GetMessage(context.Background(), "g:1", 1); err != nil {
			t.Error("监听器应看到已落库消息", err)
		}
		mu.Lock()
		calls = append(calls, "last")
		mu.Unlock()
	})

	ev := messageEvent(1, textContent(t, "hello"))
	if err := bus.Publish(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	if err := bus.Publish(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	got := append([]string(nil), calls...)
	mu.Unlock()
	if len(got) != 3 || got[0] != "typed" || got[1] != "wildcard" || got[2] != "last" {
		t.Fatalf("监听顺序 = %v", got)
	}
	if len(panics) != 1 {
		t.Fatalf("panic 数 = %d", len(panics))
	}
	conv, _ := st.GetConversation(context.Background(), "g:1")
	if conv.SyncedSeq != 1 {
		t.Fatalf("频道游标 = %d", conv.SyncedSeq)
	}
	if len(panics) != 1 {
		t.Fatal("重复事件不应再次触发 panic")
	}
	cancel()
	if err := bus.Publish(context.Background(), messageEvent(2, textContent(t, "second"))); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if len(calls) != 5 {
		t.Fatalf("取消订阅后调用数 = %v", calls)
	}
	mu.Unlock()
}

func TestBusConcurrentDuplicate(t *testing.T) {
	a, _ := newEventTest(t)
	var mu sync.Mutex
	count := 0
	bus := NewBus(a, nil)
	bus.Subscribe(nil, func(context.Context, *eventv1.Event) {
		mu.Lock()
		count++
		mu.Unlock()
	})
	ev := messageEvent(1, textContent(t, "hello"))
	var wg sync.WaitGroup
	errCh := make(chan error, 32)
	for range 32 {
		wg.Go(func() { errCh <- bus.Publish(context.Background(), ev) })
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Error(err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if count != 1 {
		t.Fatalf("并发重复分发 = %d", count)
	}
}

func TestUserEventDedupAndInstant(t *testing.T) {
	a, st := newEventTest(t)
	count := 0
	bus := NewBus(a, nil)
	bus.Subscribe(nil, func(context.Context, *eventv1.Event) { count++ })
	read := &eventv1.Event{Type: eventv1.EventType_EVENT_CONVERSATION_READ, UserSeq: 1,
		Payload: &eventv1.Event_ConversationRead{ConversationRead: &eventv1.ConversationRead{Cid: "g:1", ReadSeq: 4, ReadMsgIndex: 2}}}
	if err := bus.Publish(context.Background(), read); err != nil {
		t.Fatal(err)
	}
	if err := bus.Publish(context.Background(), read); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("用户事件重复分发 = %d", count)
	}
	if got, _ := st.Meta(context.Background(), "user_seq"); got != "1" {
		t.Fatalf("user_seq = %q", got)
	}
	conv, _ := st.GetConversation(context.Background(), "g:1")
	if conv.ReadSeq != 4 || conv.ReadMsgIndex != 2 {
		t.Fatalf("已读状态 = %+v", conv)
	}
	peer := &eventv1.Event{Type: eventv1.EventType_EVENT_PEER_READ,
		Payload: &eventv1.Event_PeerRead{PeerRead: &eventv1.PeerRead{Cid: "g:1", Uid: "bob", ReadSeq: 4}}}
	if err := bus.Publish(context.Background(), peer); err != nil {
		t.Fatal(err)
	}
	if err := bus.Publish(context.Background(), peer); err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("瞬时事件应每次分发 = %d", count)
	}
}

func TestMessageLifecycle(t *testing.T) {
	a, st := newEventTest(t)
	if err := a.ApplyChannelEvent(context.Background(), messageEvent(1, textContent(t, "old"))); err != nil {
		t.Fatal(err)
	}
	if err := a.ApplyChannelEvent(context.Background(), &eventv1.Event{
		Type: eventv1.EventType_EVENT_MESSAGE_EDITED, Cid: "g:1", ChannelSeq: 2,
		Payload: &eventv1.Event_MessageEdited{MessageEdited: &eventv1.MessageEdited{Seq: 1, Content: textContent(t, "new"), Version: 2, EditedAt: 200}},
	}); err != nil {
		t.Fatal(err)
	}
	msg, err := st.GetMessage(context.Background(), "g:1", 1)
	if err != nil || msg.Version != 2 || msg.EditedAt != 200 {
		t.Fatalf("编辑后 = %+v, %v", msg, err)
	}
	if err := a.ApplyChannelEvent(context.Background(), &eventv1.Event{
		Type: eventv1.EventType_EVENT_MESSAGE_RECALLED, Cid: "g:1", ChannelSeq: 3,
		Payload: &eventv1.Event_MessageRecalled{MessageRecalled: &eventv1.MessageRecalled{Seq: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ApplyChannelEvent(context.Background(), &eventv1.Event{
		Type: eventv1.EventType_EVENT_MESSAGE_DELETED, Cid: "g:1", ChannelSeq: 4,
		Payload: &eventv1.Event_MessageDeleted{MessageDeleted: &eventv1.MessageDeleted{Seq: []uint64{1}}},
	}); err != nil {
		t.Fatal(err)
	}
	msg, _ = st.GetMessage(context.Background(), "g:1", 1)
	if msg.Status != 3 || msg.Content != nil {
		t.Fatalf("删除后 = %+v", msg)
	}

	if err := a.ApplyUserEvent(context.Background(), &eventv1.Event{
		Type: eventv1.EventType_EVENT_MESSAGE_HIDDEN, UserSeq: 1,
		Payload: &eventv1.Event_MessageHidden{MessageHidden: &eventv1.MessageHidden{Cid: "g:1", Seq: []uint64{1}}},
	}); err != nil {
		t.Fatal(err)
	}
	msg, _ = st.GetMessage(context.Background(), "g:1", 1)
	if !msg.Hidden {
		t.Fatal("消息未隐藏")
	}
}

func TestConversationAndProfileEvents(t *testing.T) {
	a, st := newEventTest(t)
	if err := a.ApplyUserEvent(context.Background(), &eventv1.Event{
		Type: eventv1.EventType_EVENT_CONVERSATION_SETTINGS, UserSeq: 1,
		Payload: &eventv1.Event_ConversationSettings{ConversationSettings: &eventv1.ConversationSettings{
			Cid: "g:1", Pinned: true, PinnedAt: 100, Muted: true,
		}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ApplyUserEvent(context.Background(), &eventv1.Event{
		Type: eventv1.EventType_EVENT_CONVERSATION_CLEARED, UserSeq: 2,
		Payload: &eventv1.Event_ConversationCleared{ConversationCleared: &eventv1.ConversationCleared{Cid: "g:1", ClearSeq: 5}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ApplyUserEvent(context.Background(), &eventv1.Event{
		Type: eventv1.EventType_EVENT_CONVERSATION_LEFT, UserSeq: 3,
		Payload: &eventv1.Event_ConversationLeft{ConversationLeft: &eventv1.ConversationLeft{Cid: "g:1", Reason: 2}},
	}); err != nil {
		t.Fatal(err)
	}
	conv, _ := st.GetConversation(context.Background(), "g:1")
	if !conv.Pinned || !conv.Muted || conv.ClearSeq != 5 || !conv.Left {
		t.Fatalf("会话状态 = %+v", conv)
	}
	if err := a.ApplyUserEvent(context.Background(), &eventv1.Event{
		Type: eventv1.EventType_EVENT_USER_PROFILE_UPDATED, UserSeq: 4,
		Payload: &eventv1.Event_UserProfileUpdated{UserProfileUpdated: &userv1.User{Uid: "bob", Nickname: "Bob", UpdatedAt: 100}},
	}); err != nil {
		t.Fatal(err)
	}
	profile, err := st.GetUser(context.Background(), "bob")
	if err != nil || profile.Nickname != "Bob" {
		t.Fatalf("用户资料 = %+v, %v", profile, err)
	}
}

func TestGroupAndMemberEvents(t *testing.T) {
	a, st := newEventTest(t)
	if err := a.ApplyChannelEvent(context.Background(), &eventv1.Event{
		Type: eventv1.EventType_EVENT_CHANNEL_CREATED, Cid: "g:1", ChannelSeq: 1,
		Payload: &eventv1.Event_ChannelCreated{ChannelCreated: &channelv1.GroupInfo{
			Cid: "g:1", Name: "group", OwnerUid: "owner", Status: 1, MemberCount: 2, InviteMode: 1,
		}},
	}); err != nil {
		t.Fatal(err)
	}
	name, avatar, notice := "new", "avatar", "notice"
	mute := true
	if err := a.ApplyChannelEvent(context.Background(), &eventv1.Event{
		Type: eventv1.EventType_EVENT_CHANNEL_UPDATED, Cid: "g:1", ChannelSeq: 2,
		Payload: &eventv1.Event_ChannelUpdated{ChannelUpdated: &eventv1.ChannelUpdated{
			Name: &name, Avatar: &avatar, Notice: &notice, MuteAll: &mute, Extra: []byte("extra"),
		}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ApplyChannelEvent(context.Background(), &eventv1.Event{
		Type: eventv1.EventType_EVENT_CHANNEL_OWNER_TRANSFERRED, Cid: "g:1", ChannelSeq: 3,
		Payload: &eventv1.Event_ChannelOwnerTransferred{ChannelOwnerTransferred: &eventv1.OwnerTransferred{OldOwnerUid: "owner", NewOwnerUid: "alice"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ApplyChannelEvent(context.Background(), &eventv1.Event{
		Type: eventv1.EventType_EVENT_MEMBER_ADDED, Cid: "g:1", ChannelSeq: 4,
		Payload: &eventv1.Event_MembersAdded{MembersAdded: &eventv1.MembersAdded{Members: []*channelv1.GroupMember{{Uid: "alice", Role: 1, InviterUid: "owner", JoinedAt: 100}}}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ApplyChannelEvent(context.Background(), &eventv1.Event{
		Type: eventv1.EventType_EVENT_MEMBER_UPDATED, Cid: "g:1", ChannelSeq: 5,
		Payload: &eventv1.Event_MemberUpdated{MemberUpdated: &eventv1.MemberUpdated{Uid: "alice", Role: 2, MutedUntil: 300}},
	}); err != nil {
		t.Fatal(err)
	}
	members, _ := st.ListGroupMembers(context.Background(), "g:1")
	if len(members) != 1 || members[0].Role != 2 || members[0].MutedUntil != 300 {
		t.Fatalf("群成员 = %+v", members)
	}
	conv, _ := st.GetConversation(context.Background(), "g:1")
	if conv.MyRole != 2 || conv.MyMutedUntil != 300 || conv.OwnerUID != "alice" || conv.Name != "new" || !conv.MuteAll {
		t.Fatalf("群资料 = %+v", conv)
	}
	if err := a.ApplyChannelEvent(context.Background(), &eventv1.Event{
		Type: eventv1.EventType_EVENT_MEMBER_REMOVED, Cid: "g:1", ChannelSeq: 6,
		Payload: &eventv1.Event_MembersRemoved{MembersRemoved: &eventv1.MembersRemoved{Uids: []string{"alice"}, Reason: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	conv, _ = st.GetConversation(context.Background(), "g:1")
	if !conv.Left {
		t.Fatal("被移除后应标记 left")
	}
	if version, _ := st.MemberVersion(context.Background(), "g:1"); version != 6 {
		t.Fatalf("成员版本 = %d, want 6", version)
	}
	if err := a.ApplyChannelEvent(context.Background(), &eventv1.Event{
		Type: eventv1.EventType_EVENT_CHANNEL_DISMISSED, Cid: "g:1", ChannelSeq: 7,
		Payload: &eventv1.Event_ChannelDismissed{ChannelDismissed: &eventv1.ChannelDismissed{}},
	}); err != nil {
		t.Fatal(err)
	}
	conv, _ = st.GetConversation(context.Background(), "g:1")
	if conv.Status != 2 {
		t.Fatalf("解散状态 = %d", conv.Status)
	}
}

func TestApplyErrorDoesNotAdvanceOrNotify(t *testing.T) {
	a, st := newEventTest(t)
	count := 0
	bus := NewBus(a, nil)
	bus.Subscribe(nil, func(context.Context, *eventv1.Event) { count++ })
	ev := &eventv1.Event{Type: eventv1.EventType_EVENT_MESSAGE_NEW, Cid: "g:1", ChannelSeq: 1,
		Payload: &eventv1.Event_MessageNew{MessageNew: &messagev1.Message{
			Cid: "g:1", Seq: 1, MsgId: 1, ClientMsgId: "bad", SenderUid: "bob", Type: 1,
			Content: []byte{0xff, 0xfe}, Status: 1,
		}}}
	if err := bus.Publish(context.Background(), ev); err == nil {
		t.Fatal("非法内容应返回错误")
	}
	if count != 0 {
		t.Fatal("失败事件不应通知监听器")
	}
	conv, _ := st.GetConversation(context.Background(), "g:1")
	if conv != nil && conv.SyncedSeq != 0 {
		t.Fatalf("失败后游标 = %d", conv.SyncedSeq)
	}
}

func TestValidation(t *testing.T) {
	if _, err := NewStoreApplier(nil, "alice"); err == nil {
		t.Fatal("nil Store 应报错")
	}
	a, _ := newEventTest(t)
	if err := a.ApplyChannelEvent(context.Background(), nil); err == nil {
		t.Fatal("nil 事件应报错")
	}
	if err := a.ApplyUserEvent(context.Background(), &eventv1.Event{}); err == nil {
		t.Fatal("缺少 user_seq 应报错")
	}
	if err := a.ApplyInstantEvent(context.Background(), &eventv1.Event{Type: 99}); err == nil {
		t.Fatal("未知瞬时事件应报错")
	}
	var bus *Bus
	if err := bus.Publish(nil, nil); err == nil {
		t.Fatal("nil Bus 应报错")
	}
	if cancel := (*Bus)(nil).Subscribe(nil, nil); cancel == nil {
		t.Fatal("nil Subscribe 应返回取消函数")
	}
}
