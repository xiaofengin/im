//go:build integration

package main

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/xiaofeng/im/server/internal/push"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

func TestM1PushBadgeExcludesMutedConversations(t *testing.T) {
	env := newM1Env(t)
	alice, bob, charlie := env.uidBase+"ba", env.uidBase+"bb", env.uidBase+"bc"
	cid1 := env.seedSingle(t, alice, bob)
	cid2 := env.seedSingle(t, charlie, bob)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ac := env.dial(t, alice, "badge-ac", 1)
	cc := env.dial(t, charlie, "badge-cc", 1)

	// alice 在 cid1 给 bob 发 3 条；charlie 在 cid2 给 bob 发 5 条
	for i := 0; i < 3; i++ {
		if _, err := ac.SendText(ctx, cid1, "m1", fmt.Sprintf("b1-%d-%s", i, cid1)); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 5; i++ {
		if _, err := cc.SendText(ctx, cid2, "m2", fmt.Sprintf("b2-%d-%s", i, cid2)); err != nil {
			t.Fatal(err)
		}
	}

	q := sqlcgen.New(env.db)
	bc, err := push.NewBadgeCalculator(q)
	if err != nil {
		t.Fatal(err)
	}
	// 未读未设置免打扰：总角标 = 3 + 5 = 8
	b0, err := bc.Compute(ctx, bob)
	if err != nil || b0 != 8 {
		t.Fatalf("初始总角标 = %d, err=%v, 期望 8", b0, err)
	}

	// 把 cid2 设为免打扰：角标应只剩 cid1 的 3 条
	if _, err := env.db.ExecContext(ctx, "UPDATE user_conversations SET muted = 1 WHERE uid = ? AND cid = ?", bob, cid2); err != nil {
		t.Fatal(err)
	}
	b1, err := bc.Compute(ctx, bob)
	if err != nil || b1 != 3 {
		t.Fatalf("排除免打扰后角标 = %d, err=%v, 期望 3", b1, err)
	}

	// cid1 部分已读（read_msg_index 推进到 msg_count-1）→ 角标剩 1
	var msgCount int
	if err := env.db.QueryRowContext(ctx, "SELECT msg_count FROM channels WHERE cid = ?", cid1).Scan(&msgCount); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.ExecContext(ctx, "UPDATE user_conversations SET read_msg_index = ? WHERE uid = ? AND cid = ?", msgCount-1, bob, cid1); err != nil {
		t.Fatal(err)
	}
	b2, err := bc.Compute(ctx, bob)
	if err != nil || b2 != 1 {
		t.Fatalf("部分已读后角标 = %d, err=%v, 期望 1", b2, err)
	}
}
