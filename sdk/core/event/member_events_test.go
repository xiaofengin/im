package event

import (
	"context"
	"testing"

	"github.com/xiaofeng/im/sdk/core/store"
	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
)

func TestMemberCacheCountsAndVersion(t *testing.T) {
	a, st := newEventTest(t)
	ctx := context.Background()
	if err := st.UpsertConversation(ctx, &store.Conversation{CID: "g:1", Type: 2, StartSeq: 1, MemberCount: 2}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertGroupMembers(ctx, []store.GroupMember{{CID: "g:1", UID: "a", Role: 3}, {CID: "g:1", UID: "b", Role: 1}}); err != nil {
		t.Fatal(err)
	}
	apply := func(ev *eventv1.Event) {
		t.Helper()
		if err := a.ApplyChannelEvent(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	apply(&eventv1.Event{Type: eventv1.EventType_EVENT_MEMBER_ADDED, Cid: "g:1", ChannelSeq: 4,
		Payload: &eventv1.Event_MembersAdded{MembersAdded: &eventv1.MembersAdded{Members: []*channelv1.GroupMember{{Uid: "c", Role: 1}}}}})
	apply(&eventv1.Event{Type: eventv1.EventType_EVENT_MEMBER_UPDATED, Cid: "g:1", ChannelSeq: 5,
		Payload: &eventv1.Event_MemberUpdated{MemberUpdated: &eventv1.MemberUpdated{Uid: "b", Role: 2, MutedUntil: 500}}})
	apply(&eventv1.Event{Type: eventv1.EventType_EVENT_CHANNEL_OWNER_TRANSFERRED, Cid: "g:1", ChannelSeq: 6,
		Payload: &eventv1.Event_ChannelOwnerTransferred{ChannelOwnerTransferred: &eventv1.OwnerTransferred{OldOwnerUid: "a", NewOwnerUid: "b"}}})
	conv, err := st.GetConversation(ctx, "g:1")
	if err != nil || conv.MemberCount != 3 || conv.OwnerUID != "b" {
		t.Fatalf("会话成员信息 = %+v, %v", conv, err)
	}
	version, err := st.MemberVersion(ctx, "g:1")
	if err != nil || version != 5 {
		t.Fatalf("成员版本 = %d, %v", version, err)
	}
	members, err := st.ListGroupMembers(ctx, "g:1")
	if err != nil || len(members) != 3 {
		t.Fatalf("成员缓存 = %+v, %v", members, err)
	}
	roles := make(map[string]int)
	for _, member := range members {
		roles[member.UID] = member.Role
	}
	if roles["a"] != 1 || roles["b"] != 3 || roles["c"] != 1 {
		t.Fatalf("角色缓存 = %v", roles)
	}
}
