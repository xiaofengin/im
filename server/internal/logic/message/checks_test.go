package message_test

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/perm"
	"github.com/xiaofeng/im/server/pkg/errs"

	msgpkg "github.com/xiaofeng/im/server/internal/logic/message"
)

func sendPlain(t *testing.T, ctx context.Context, svc *msgpkg.Service, uid, cid, cmID string) error {
	t.Helper()
	_, err := svc.Send(ctx, uid, &messagev1.SendMsgReq{
		Cid: cid, Type: messagev1.MsgType_MSG_TEXT,
		Content: mustMarshalText(t, cmID), ClientMsgId: cmID,
	})
	return err
}

func mustMarshalText(t *testing.T, s string) []byte {
	t.Helper()
	b, err := proto.Marshal(&messagev1.TextContent{Text: s})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestDisabledAndMutedChecks(t *testing.T) {
	env := newTestEnv(t, nil)
	seedSingle(env.fdb, "s:alice:bob", "alice", "bob")

	// 未导入 users 表的用户默认可发
	if err := sendPlain(t, context.Background(), env.svc, "alice", "s:alice:bob", "m0"); err != nil {
		t.Fatalf("未建档用户默认应允许发送: %v", err)
	}
	// status=1 可发；status=2 拒绝 11003
	env.fdb.seedUser("alice", 1)
	if err := sendPlain(t, context.Background(), env.svc, "alice", "s:alice:bob", "m1"); err != nil {
		t.Fatalf("status=1 应允许发送: %v", err)
	}
	env.fdb.seedUser("alice", 2)
	if err := sendPlain(t, context.Background(), env.svc, "alice", "s:alice:bob", "m2"); !errs.IsCode(err, commonv1.Code_CODE_ACCOUNT_DISABLED) {
		t.Fatalf("禁用用户应返回 11003, got %v", err)
	}
	// 被禁用用户也不能绕过幂等产生新消息（已发送过的幂等键仍直接返回原 ACK，不重复落库）
	if _, err := env.svc.Send(context.Background(), "alice", &messagev1.SendMsgReq{
		Cid: "s:alice:bob", Type: messagev1.MsgType_MSG_TEXT, Content: mustMarshalText(t, "m1"), ClientMsgId: "m1",
	}); err != nil {
		t.Fatalf("已落库消息幂等重试应直接返回原 ACK: %v", err)
	}
	// users 查询失败时 fail-closed 返回内部错误
	env.fdb.seedUser("carol", 1)
	seedSingle(env.fdb, "s:carol:dan", "carol", "dan")
	env.fdb.failGetUser = errors.New("mysql down")
	if err := sendPlain(t, context.Background(), env.svc, "carol", "s:carol:dan", "m3"); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Fatalf("查询用户失败应 fail-closed 拒绝发送: %v", err)
	}
	env.fdb.failGetUser = nil

	// 群禁言测试
	gid := "g:perm"
	env.fdb.seedChannel(gid, 2, 1, 1, 0)
	env.fdb.channels[gid].owner = "owner"
	for _, u := range []string{"owner", "gadmin", "bob", "cmuted"} {
		env.fdb.addMember(gid, u)
	}
	env.fdb.members[memberKey{cid: gid, uid: "owner"}].role = 3
	env.fdb.members[memberKey{cid: gid, uid: "gadmin"}].role = 2
	nowMs := testNow.UnixMilli()
	// 个人禁言未到期：普通成员与群管理员均 30005；全局 admin 豁免
	env.fdb.members[memberKey{cid: gid, uid: "bob"}].mutedUntil = nowMs + 60_000
	if err := sendPlain(t, context.Background(), env.svc, "bob", gid, "mute1"); !errs.IsCode(err, commonv1.Code_CODE_YOU_ARE_MUTED) {
		t.Fatalf("个人禁言应返回 30005, got %v", err)
	}
	env.fdb.members[memberKey{cid: gid, uid: "gadmin"}].mutedUntil = nowMs + 60_000
	if err := sendPlain(t, context.Background(), env.svc, "gadmin", gid, "mute2"); !errs.IsCode(err, commonv1.Code_CODE_YOU_ARE_MUTED) {
		t.Fatalf("被个人禁言的群管理员仍应返回 30005, got %v", err)
	}
	if err := sendPlain(t, perm.WithRole(context.Background(), auth.RoleAdmin), env.svc, "gadmin", gid, "mute3"); err != nil {
		t.Fatalf("全局 admin 豁免禁言失败: %v", err)
	}
	// 个人禁言已到期：恢复可发
	env.fdb.members[memberKey{cid: gid, uid: "bob"}].mutedUntil = nowMs - 1
	env.fdb.members[memberKey{cid: gid, uid: "gadmin"}].mutedUntil = 0
	if err := sendPlain(t, context.Background(), env.svc, "bob", gid, "mute4"); err != nil {
		t.Fatalf("禁言到期后应恢复发送: %v", err)
	}

	// 全员禁言：普通成员 30006；群主与群管理员豁免；全局 admin 豁免
	env.fdb.channels[gid].muteAll = 1
	if err := sendPlain(t, context.Background(), env.svc, "bob", gid, "ma1"); !errs.IsCode(err, commonv1.Code_CODE_GROUP_MUTED) {
		t.Fatalf("全员禁言普通成员应返回 30006, got %v", err)
	}
	if err := sendPlain(t, context.Background(), env.svc, "owner", gid, "ma2"); err != nil {
		t.Fatalf("全员禁言群主应豁免: %v", err)
	}
	if err := sendPlain(t, context.Background(), env.svc, "gadmin", gid, "ma3"); err != nil {
		t.Fatalf("全员禁言群管理员应豁免: %v", err)
	}
	if err := sendPlain(t, perm.WithRole(context.Background(), auth.RoleAdmin), env.svc, "nonmember-admin", gid, "ma4"); err != nil {
		t.Fatalf("全员禁言全局 admin 非成员应豁免: %v", err)
	}

	// 校验链顺序与 ExtraChecks 扩展点
	var names []string
	for _, c := range env.svc.Checks() {
		names = append(names, c.Name())
	}
	wantNames := []string{"ChannelCheck", "DisabledCheck", "MutedCheck", "RateLimitCheck", "ModerationCheck"}
	if len(names) != len(wantNames) {
		t.Fatalf("默认校验链 = %v", names)
	}
	for i := range names {
		if names[i] != wantNames[i] {
			t.Fatalf("默认校验链顺序 = %v, want %v", names, wantNames)
		}
	}
	customSvc, err := msgpkg.New(optsForExtraCheck(env, failExtraCheck{}))
	if err != nil {
		t.Fatal(err)
	}
	if err := sendPlain(t, context.Background(), customSvc, "owner", gid, "extra1"); !errs.IsCode(err, commonv1.Code_CODE_MSG_FORBIDDEN) {
		t.Fatalf("ExtraChecks 拦截未生效: %v", err)
	}
	cNames := []string{}
	for _, c := range customSvc.Checks() {
		cNames = append(cNames, c.Name())
	}
	if cNames[len(cNames)-1] != "ModerationCheck" || cNames[len(cNames)-2] != "ExtraDemo" {
		t.Fatalf("ExtraChecks 位置应在 ModerationCheck 之前: %v", cNames)
	}
}

type failExtraCheck struct{}

func (failExtraCheck) Name() string { return "ExtraDemo" }
func (failExtraCheck) Check(_ context.Context, sc *msgpkg.SendContext) error {
	return errs.New(commonv1.Code_CODE_MSG_FORBIDDEN, "自定义拦截")
}

func optsForExtraCheck(env *testEnv, extra msgpkg.Check) msgpkg.Options {
	return msgpkg.Options{
		Store: env.store, IDs: env.ids, Config: env.cfg, Types: env.types,
		ExtraChecks: []msgpkg.Check{extra},
	}
}
