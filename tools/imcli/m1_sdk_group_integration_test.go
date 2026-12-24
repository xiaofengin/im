//go:build integration

package main

import (
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/xiaofeng/im/sdk/core/api"
	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/internal/auth"
)

type m1TokenProvider struct {
	env *m1Env
	uid string
}

func (p m1TokenProvider) FetchToken() (string, error) {
	token, _, err := p.env.keys.Issue(p.uid, auth.IssueOptions{})
	return token, err
}

type m1SDKCallback struct {
	ch  chan []byte
	err chan error
}

func newM1SDKCallback() *m1SDKCallback {
	return &m1SDKCallback{ch: make(chan []byte, 1), err: make(chan error, 1)}
}

func (c *m1SDKCallback) OnSuccess(data []byte) { c.ch <- data }
func (c *m1SDKCallback) OnError(code int, msg string) {
	c.err <- &m1SDKError{code: code, msg: msg}
}
func (c *m1SDKCallback) wait(t *testing.T) []byte {
	t.Helper()
	select {
	case data := <-c.ch:
		return data
	case err := <-c.err:
		t.Fatal(err)
		return nil
	case <-time.After(10 * time.Second):
		t.Fatal("SDK 回调超时")
		return nil
	}
}

type m1SDKError struct {
	code int
	msg  string
}

func (e *m1SDKError) Error() string { return e.msg }

type m1GroupListener struct {
	mu     sync.Mutex
	events []string
}

func (l *m1GroupListener) OnConnectionState(int, int) {}
func (l *m1GroupListener) OnEvent(eventType string, _ []byte) {
	l.mu.Lock()
	l.events = append(l.events, eventType)
	l.mu.Unlock()
}
func (l *m1GroupListener) has(eventType string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, item := range l.events {
		if item == eventType {
			return true
		}
	}
	return false
}

func newM1SDKClient(t *testing.T, env *m1Env, uid string) (*api.Client, *m1GroupListener) {
	t.Helper()
	cfg, err := proto.Marshal(&framev1.SDKConfig{WsUrls: []string{env.wsURL}})
	if err != nil {
		t.Fatal(err)
	}
	c, err := api.NewClient(cfg, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	listener := &m1GroupListener{}
	c.SetListener(listener)
	c.SetTokenProvider(m1TokenProvider{env: env, uid: uid})
	probe := env.dial(t, uid, "sdk-probe", commonv1.Platform_PLATFORM_IOS)
	_ = probe.Close()
	cb := newM1SDKCallback()
	c.Login(uid, cb)
	_ = cb.wait(t)
	t.Cleanup(func() {
		cb := newM1SDKCallback()
		c.Logout(cb)
		_ = cb.wait(t)
	})
	return c, listener
}

func sdkCall(t *testing.T, method func([]byte, api.Callback), req proto.Message) []byte {
	t.Helper()
	data, err := proto.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	cb := newM1SDKCallback()
	method(data, cb)
	return cb.wait(t)
}

func TestM1SDKGroupMethodsAndEvents(t *testing.T) {
	env := newM1Env(t)
	ownerUID, peerUID := env.uidBase+"o", env.uidBase+"p"
	newOwnerUID := env.uidBase + "n"
	owner, ownerEvents := newM1SDKClient(t, env, ownerUID)
	_, _ = newM1SDKClient(t, env, peerUID)

	created := &channelv1.Conversation{}
	if err := proto.Unmarshal(sdkCall(t, owner.CreateGroup, &channelv1.CreateGroupReq{
		Name: "sdk group", MemberUids: []string{peerUID, newOwnerUID},
	}), created); err != nil || created.GetCid() == "" {
		t.Fatalf("SDK CreateGroup = %+v, %v", created, err)
	}
	cid := created.GetCid()
	sdkCall(t, owner.UpdateGroup, &channelv1.UpdateGroupReq{Cid: cid, Name: "sdk updated", Notice: "sdk notice"})
	sdkCall(t, owner.SetMemberRole, &channelv1.SetMemberRoleReq{Cid: cid, Uid: peerUID, Role: 2})
	sdkCall(t, owner.MuteMember, &channelv1.MuteMemberReq{Cid: cid, Uid: peerUID, DurationSec: 60})

	info := &channelv1.GroupInfo{}
	if err := proto.Unmarshal(sdkCall(t, owner.GetGroup, &channelv1.GetGroupReq{Cid: cid}), info); err != nil {
		t.Fatal(err)
	}
	if info.GetName() != "sdk updated" || info.GetMemberVersion() != 5 {
		t.Fatalf("SDK GetGroup = %+v", info)
	}
	members := &channelv1.GetMembersResp{}
	if err := proto.Unmarshal(sdkCall(t, owner.GetMembers, &channelv1.GetMembersReq{Cid: cid, Limit: 1}), members); err != nil {
		t.Fatal(err)
	}
	for members.GetNextCursor() != "" {
		next := &channelv1.GetMembersResp{}
		if err := proto.Unmarshal(sdkCall(t, owner.GetMembers, &channelv1.GetMembersReq{
			Cid: cid, Cursor: members.GetNextCursor(), Limit: 1,
		}), next); err != nil {
			t.Fatal(err)
		}
		members.Members = append(members.Members, next.Members...)
		members.NextCursor = next.NextCursor
		members.MemberVersion = next.MemberVersion
	}
	if members.GetMemberVersion() != 5 || len(members.Members) != 3 {
		t.Fatalf("SDK GetMembers = %+v", members)
	}

	sdkCall(t, owner.MuteAll, &channelv1.MuteAllReq{Cid: cid, MuteAll: true})
	sdkCall(t, owner.MuteAll, &channelv1.MuteAllReq{Cid: cid, MuteAll: false})
	extraUID := env.uidBase + "x"
	nowMs := time.Now().UnixMilli()
	if _, err := env.db.Exec(`INSERT INTO users (uid, created_at, updated_at) VALUES (?, ?, ?)`, extraUID, nowMs, nowMs); err != nil {
		t.Fatal(err)
	}
	added := &channelv1.AddMembersResp{}
	if err := proto.Unmarshal(sdkCall(t, owner.AddMembers, &channelv1.AddMembersReq{
		Cid: cid, Uids: []string{extraUID},
	}), added); err != nil || len(added.AddedUids) != 1 {
		t.Fatalf("SDK AddMembers = %+v, %v", added, err)
	}
	sdkCall(t, owner.RemoveMembers, &channelv1.RemoveMembersReq{Cid: cid, Uids: []string{extraUID}})
	sdkCall(t, owner.TransferGroup, &channelv1.TransferGroupReq{Cid: cid, NewOwnerUid: newOwnerUID})
	if !ownerEvents.has("EVENT_CHANNEL_CREATED") {
		t.Fatal("SDK 事件总线未收到建群事件")
	}

	newOwner, _ := newM1SDKClient(t, env, newOwnerUID)
	if err := proto.Unmarshal(sdkCall(t, newOwner.GetGroup, &channelv1.GetGroupReq{Cid: cid}), info); err != nil {
		t.Fatal(err)
	}
	if info.GetOwnerUid() != newOwnerUID || info.GetMemberVersion() != 9 {
		t.Fatalf("转让后新群主 = %+v", info)
	}
	sdkCall(t, newOwner.DismissGroup, &channelv1.DismissGroupReq{Cid: cid})
}
