//go:build integration

package main

import (
	"context"
	"testing"
	"time"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/tools/imcli/internal/client"
)

func TestM1AdminJWTPermissions(t *testing.T) {
	env := newM1Env(t)
	alice, bob := env.uidBase+"a", env.uidBase+"b"
	cid := env.seedSingle(t, alice, bob)
	aliceClient := env.dial(t, alice, "alice-phone", commonv1.Platform_PLATFORM_IOS)
	adminUID := env.uidBase + "admin"
	token, _, err := env.keys.Issue(adminUID, auth.IssueOptions{Role: auth.RoleAdmin})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	adminClient, err := client.Dial(ctx, client.Config{
		URL: env.wsURL, Token: token, DeviceID: "admin-pc", Platform: commonv1.Platform_PLATFORM_WINDOWS,
		RequestTimeout: 5 * time.Second, DialTimeout: 5 * time.Second, Logger: env.log,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer adminClient.Close()

	ack, err := aliceClient.SendText(ctx, cid, "admin recall", "admin-recall-1")
	if err != nil {
		t.Fatal(err)
	}
	recallResp := &messagev1.RecallMsgResp{}
	if err := adminClient.Request(ctx, framev1.Cmd_CMD_RECALL_MSG, &messagev1.RecallMsgReq{
		Cid: cid, Seq: ack.GetSeq(),
	}, recallResp); err != nil {
		t.Fatalf("admin 撤回他人消息: %v", err)
	}

	gid := "g:" + env.uidBase
	owner, admin := alice, env.uidBase+"d"
	m1SeedGroup(t, env, gid, owner, admin, bob, env.uidBase+"c")
	groupMsg, err := aliceClient.SendText(ctx, gid, "admin delete", "admin-delete-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := adminClient.Request(ctx, framev1.Cmd_CMD_DELETE_MSG, &messagev1.DeleteMsgReq{
		Cid: gid, Seq: []uint64{groupMsg.GetSeq()}, Scope: messagev1.DeleteScope_DELETE_SCOPE_ALL,
	}, &messagev1.DeleteMsgResp{}); err != nil {
		t.Fatalf("admin 对所有人删除: %v", err)
	}
	if err := adminClient.Request(ctx, framev1.Cmd_CMD_UPDATE_GROUP, &channelv1.UpdateGroupReq{
		Cid: gid, Name: "admin renamed",
	}, nil); err != nil {
		t.Fatalf("admin 非成员修改群资料: %v", err)
	}
	if err := adminClient.Request(ctx, framev1.Cmd_CMD_DISMISS_GROUP, &channelv1.DismissGroupReq{Cid: gid}, nil); err != nil {
		t.Fatalf("admin 非成员解散群: %v", err)
	}
	var status int
	if err := env.db.QueryRowContext(ctx, "SELECT status FROM channels WHERE cid = ?", gid).Scan(&status); err != nil || status != 2 {
		t.Fatalf("admin 解散状态 = %d, err=%v", status, err)
	}
}
