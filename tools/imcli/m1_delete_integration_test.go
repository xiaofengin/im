//go:build integration

package main

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/tools/imcli/internal/client"
)

func m1SeedGroup(t *testing.T, env *m1Env, cid, owner, admin, alice, bob string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tx, err := env.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().UnixMilli()
	if _, err := tx.ExecContext(ctx, `INSERT INTO channels
		(cid, type, owner_uid, member_count, status, min_seq, created_at, updated_at)
		VALUES (?, 2, ?, 4, 1, 1, ?, ?)`, cid, owner, now, now); err != nil {
		t.Fatalf("预建群: %v", err)
	}
	for _, member := range []struct {
		uid  string
		role int
	}{{owner, 3}, {admin, 2}, {alice, 1}, {bob, 1}} {
		if _, err := tx.ExecContext(ctx, `INSERT INTO channel_members
			(cid, uid, role, joined_seq, joined_at) VALUES (?, ?, ?, 1, ?)`, cid, member.uid, member.role, now); err != nil {
			t.Fatalf("预建群成员: %v", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO user_conversations
			(uid, cid, conv_type, joined_seq, created_at, updated_at) VALUES (?, ?, 2, 1, ?, ?)`, member.uid, cid, now, now); err != nil {
			t.Fatalf("预建群会话关系: %v", err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("提交预建群: %v", err)
	}
}

func TestM1DeleteMessagesByGroupAdmin(t *testing.T) {
	env := newM1Env(t)
	owner, admin := env.uidBase+"o", env.uidBase+"d"
	alice, bob := env.uidBase+"a", env.uidBase+"b"
	cid := fmt.Sprintf("g:%d", time.Now().UnixNano())
	m1SeedGroup(t, env, cid, owner, admin, alice, bob)
	adminClient := env.dial(t, admin, "admin-pc", commonv1.Platform_PLATFORM_WINDOWS)
	aliceClient := env.dial(t, alice, "alice-phone", commonv1.Platform_PLATFORM_IOS)
	bobClient := env.dial(t, bob, "bob-phone", commonv1.Platform_PLATFORM_IOS)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	send := func(clientMsgID string, waitOnline bool) *messagev1.SendMsgResp {
		t.Helper()
		ack, err := aliceClient.SendText(ctx, cid, "group message", clientMsgID)
		if err != nil {
			t.Fatalf("群成员发消息: %v", err)
		}
		if waitOnline {
			m1WaitEvent(t, bobClient, func(ev *eventv1.Event) bool {
				return ev.GetType() == eventv1.EventType_EVENT_MESSAGE_NEW && ev.GetChannelSeq() == ack.GetSeq()
			})
		}
		return ack
	}
	deleteByAdmin := func(seqs ...uint64) *messagev1.DeleteMsgResp {
		t.Helper()
		resp := &messagev1.DeleteMsgResp{}
		if err := adminClient.Request(ctx, framev1.Cmd_CMD_DELETE_MSG, &messagev1.DeleteMsgReq{
			Cid: cid, Seq: seqs, Scope: messagev1.DeleteScope_DELETE_SCOPE_ALL,
		}, resp); err != nil {
			t.Fatalf("管理员删除: %v", err)
		}
		return resp
	}

	first, second := send("delete-batch-1", true), send("delete-batch-2", true)
	forbidden := &messagev1.DeleteMsgResp{}
	err := bobClient.Request(ctx, framev1.Cmd_CMD_DELETE_MSG, &messagev1.DeleteMsgReq{
		Cid: cid, Seq: []uint64{first.GetSeq()}, Scope: messagev1.DeleteScope_DELETE_SCOPE_ALL,
	}, forbidden)
	var rpcErr *client.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_MSG_FORBIDDEN {
		t.Fatalf("普通成员删除错误 = %v, want CODE_MSG_FORBIDDEN", err)
	}
	resp := deleteByAdmin(second.GetSeq(), first.GetSeq())
	if len(resp.GetSeq()) != 2 || resp.GetSeq()[0] != first.GetSeq() || resp.GetSeq()[1] != second.GetSeq() {
		t.Fatalf("删除 ACK = %+v", resp)
	}
	online := m1WaitEvent(t, bobClient, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_MESSAGE_DELETED
	})
	if online.GetOperatorUid() != admin || len(online.GetMessageDeleted().GetSeq()) != 2 {
		t.Fatalf("在线删除事件 = %+v", online)
	}

	third := send("delete-offline", true)
	if err := bobClient.Close(); err != nil {
		t.Fatalf("Bob 离线: %v", err)
	}
	deleteByAdmin(third.GetSeq())
	bobClient = env.dial(t, bob, "bob-phone", commonv1.Platform_PLATFORM_IOS)
	syncResp, err := bobClient.SyncChannelEvents(ctx, cid, 0, 50)
	if err != nil {
		t.Fatalf("离线恢复删除事件: %v", err)
	}
	var batches [][]uint64
	for _, ev := range syncResp.GetEvents() {
		if ev.GetType() == eventv1.EventType_EVENT_MESSAGE_DELETED {
			batches = append(batches, ev.GetMessageDeleted().GetSeq())
		}
	}
	if len(batches) != 2 || len(batches[0]) != 2 || len(batches[1]) != 1 || batches[1][0] != third.GetSeq() {
		t.Fatalf("恢复删除事件 = %v", batches)
	}
	for _, seq := range []uint64{first.GetSeq(), second.GetSeq(), third.GetSeq()} {
		var status int8
		var content []byte
		if err := env.db.QueryRowContext(ctx,
			"SELECT status, content FROM messages WHERE cid = ? AND seq = ?", cid, seq,
		).Scan(&status, &content); err != nil {
			t.Fatalf("查询软删除消息: %v", err)
		}
		if status != int8(messagev1.MsgStatus_MSG_STATUS_DELETED) || content != nil {
			t.Fatalf("消息 seq=%d 删除状态 = status:%d content:%x", seq, status, content)
		}
	}
}
