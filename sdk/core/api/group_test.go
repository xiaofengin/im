package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/xiaofeng/im/sdk/core/store"
	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
)

func startGroupMethodServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"im.v1"}})
		if err != nil {
			return
		}
		defer ws.CloseNow()
		for {
			_, data, err := ws.Read(context.Background())
			if err != nil {
				return
			}
			var frame framev1.Frame
			if err := proto.Unmarshal(data, &frame); err != nil {
				return
			}
			var body proto.Message
			switch framev1.Cmd(frame.Cmd) {
			case framev1.Cmd_CMD_AUTH:
				body = &framev1.AuthResp{Uid: "alice", HeartbeatSec: 30}
			case framev1.Cmd_CMD_SYNC_USER_EVENTS:
				body = &syncv1.SyncUserEventsResp{}
			case framev1.Cmd_CMD_SYNC_CONVERSATIONS:
				body = &syncv1.SyncConversationsResp{}
			case framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS:
				body = &syncv1.SyncChannelEventsResp{}
			case framev1.Cmd_CMD_CREATE_GROUP:
				body = &channelv1.Conversation{Cid: "g:1", Type: channelv1.ConvType_CONV_TYPE_GROUP, Name: "created",
					Status: 1, OwnerUid: "alice", MemberCount: 2, MyRole: 3, StartSeq: 1, MaxSeq: 2}
			case framev1.Cmd_CMD_ADD_MEMBERS:
				var req channelv1.AddMembersReq
				_ = proto.Unmarshal(frame.Body, &req)
				added := make([]string, 0, len(req.Uids))
				for _, uid := range req.Uids {
					if uid != "bad" {
						added = append(added, uid)
					}
				}
				body = &channelv1.AddMembersResp{AddedUids: added, FailedUids: []string{"bad"}}
			case framev1.Cmd_CMD_GET_GROUP:
				body = &channelv1.GroupInfo{Cid: "g:1", Name: "server group", OwnerUid: "bob", MemberCount: 3,
					Status: 1, InviteMode: 1, MemberVersion: 9}
			case framev1.Cmd_CMD_GET_MEMBERS:
				var req channelv1.GetMembersReq
				_ = proto.Unmarshal(frame.Body, &req)
				if req.Cursor == "" {
					body = &channelv1.GetMembersResp{MemberVersion: 9, NextCursor: "2",
						Members: []*channelv1.GroupMember{{Uid: "a", Role: 1}, {Uid: "b", Role: 2}}}
				} else {
					body = &channelv1.GetMembersResp{MemberVersion: 9,
						Members: []*channelv1.GroupMember{{Uid: "c", Role: 1}}}
				}
			case framev1.Cmd_CMD_GET_READ_RECEIPT:
				body = &messagev1.GetReadReceiptResp{ReadCount: 2, UnreadCount: 1, ReadUids: []string{"a", "b"}}
			default:
				body = &emptypb.Empty{}
			}
			payload, _ := proto.Marshal(body)
			resp, _ := proto.Marshal(&framev1.Frame{Cmd: frame.Cmd, ReqId: frame.ReqId,
				Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE), Body: payload})
			if err := ws.Write(context.Background(), websocket.MessageBinary, resp); err != nil {
				return
			}
		}
	}))
}

func TestGroupExportMethodsAndCache(t *testing.T) {
	srv := startGroupMethodServer(t)
	defer srv.Close()
	cfg, _ := proto.Marshal(&framev1.SDKConfig{WsUrls: []string{"ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"}})
	c, err := NewClient(cfg, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c.SetTokenProvider(tokenProvider("token"))
	loginCB := newTestCallback()
	c.Login("alice", loginCB)
	_ = loginCB.wait(t)

	ctx := context.Background()
	call := func(name string, fn func([]byte, Callback), req proto.Message) []byte {
		t.Helper()
		cb := newTestCallback()
		fn(mustPB(t, req), cb)
		return cb.wait(t)
	}
	createResp := &channelv1.Conversation{}
	if err := proto.Unmarshal(call("create", c.CreateGroup, &channelv1.CreateGroupReq{Name: "x"}), createResp); err != nil || createResp.Cid != "g:1" {
		t.Fatalf("CreateGroup = %+v, %v", createResp, err)
	}
	_ = call("update", c.UpdateGroup, &channelv1.UpdateGroupReq{Cid: "g:1", Name: "local group", Notice: "notice"})
	conv, err := c.store.GetConversation(ctx, "g:1")
	if err != nil || conv.Name != "local group" || conv.Notice != "notice" {
		t.Fatalf("UpdateGroup 本地缓存 = %+v, %v", conv, err)
	}

	addResp := &channelv1.AddMembersResp{}
	_ = proto.Unmarshal(call("add", c.AddMembers, &channelv1.AddMembersReq{Cid: "g:1", Uids: []string{"new", "bad"}}), addResp)
	if len(addResp.AddedUids) != 1 || addResp.AddedUids[0] != "new" || len(addResp.FailedUids) != 1 {
		t.Fatalf("AddMembers = %+v", addResp)
	}
	_ = call("role", c.SetMemberRole, &channelv1.SetMemberRoleReq{Cid: "g:1", Uid: "new", Role: 2})
	_ = call("mute", c.MuteMember, &channelv1.MuteMemberReq{Cid: "g:1", Uid: "new", DurationSec: 30})
	members, _ := c.store.ListGroupMembers(ctx, "g:1")
	if len(members) != 1 || members[0].Role != 2 || members[0].MutedUntil == 0 {
		t.Fatalf("角色/禁言本地缓存 = %+v", members)
	}
	_ = call("remove", c.RemoveMembers, &channelv1.RemoveMembersReq{Cid: "g:1", Uids: []string{"new"}})
	members, _ = c.store.ListGroupMembers(ctx, "g:1")
	if len(members) != 0 {
		t.Fatalf("RemoveMembers 本地缓存 = %+v", members)
	}
	_ = call("muteAll", c.MuteAll, &channelv1.MuteAllReq{Cid: "g:1", MuteAll: true})
	conv, _ = c.store.GetConversation(ctx, "g:1")
	if !conv.MuteAll {
		t.Fatal("MuteAll 本地缓存未更新")
	}
	_ = call("transfer", c.TransferGroup, &channelv1.TransferGroupReq{Cid: "g:1", NewOwnerUid: "bob"})
	conv, _ = c.store.GetConversation(ctx, "g:1")
	if conv.OwnerUID != "bob" {
		t.Fatalf("TransferGroup 本地缓存 = %+v", conv)
	}

	if err := c.store.UpsertGroupMembers(ctx, []store.GroupMember{{CID: "g:1", UID: "stale", Role: 1}}); err != nil {
		t.Fatal(err)
	}
	groupResp := &channelv1.GroupInfo{}
	_ = proto.Unmarshal(call("group", c.GetGroup, &channelv1.GetGroupReq{Cid: "g:1"}), groupResp)
	version, err := c.store.MemberVersion(ctx, "g:1")
	if err != nil || version != 9 {
		t.Fatalf("GetGroup 成员版本 = %d, %v", version, err)
	}
	page1 := &channelv1.GetMembersResp{}
	_ = proto.Unmarshal(call("members1", c.GetMembers, &channelv1.GetMembersReq{Cid: "g:1"}), page1)
	page2 := &channelv1.GetMembersResp{}
	_ = proto.Unmarshal(call("members2", c.GetMembers, &channelv1.GetMembersReq{Cid: "g:1", Cursor: page1.NextCursor}), page2)
	members, _ = c.store.ListGroupMembers(ctx, "g:1")
	if len(members) != 3 || members[0].UID != "a" || members[2].UID != "c" {
		t.Fatalf("分页替换后的成员缓存 = %+v", members)
	}
	receipt := &messagev1.GetReadReceiptResp{}
	_ = proto.Unmarshal(call("receipt", c.GetReadReceipt, &messagev1.GetReadReceiptReq{Cid: "g:1", Seq: 1}), receipt)
	if receipt.ReadCount != 2 || receipt.UnreadCount != 1 {
		t.Fatalf("GetReadReceipt = %+v", receipt)
	}
	_ = call("quit", c.QuitGroup, &channelv1.QuitGroupReq{Cid: "g:1"})
	conv, _ = c.store.GetConversation(ctx, "g:1")
	if !conv.Left {
		t.Fatal("QuitGroup 本地状态未更新")
	}
	_ = call("dismiss", c.DismissGroup, &channelv1.DismissGroupReq{Cid: "g:1"})
	conv, _ = c.store.GetConversation(ctx, "g:1")
	if conv.Status != 2 {
		t.Fatal("DismissGroup 本地状态未更新")
	}
	badCB := newTestCallback()
	c.GetGroup([]byte{0xff}, badCB)
	if err := <-badCB.failure; err == nil {
		t.Fatal("错误内容不应为空")
	}
}
