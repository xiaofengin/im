//go:build integration

package main

import (
	"context"
	"fmt"
	"testing"
	"time"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/config"
)

func TestM1GroupReadReceipt(t *testing.T) {
	for _, large := range []bool{false, true} {
		t.Run(fmt.Sprintf("large=%v", large), func(t *testing.T) {
			var env *m1Env
			if large {
				env = newM1EnvConfig(t, func(c *config.Config) { c.ChannelTypes.Group.FullPushThreshold = 2 })
			} else {
				env = newM1Env(t)
			}
			owner, admin := env.uidBase+"o", env.uidBase+"d"
			alice, bob := env.uidBase+"a", env.uidBase+"b"
			cid := fmt.Sprintf("g:%d", time.Now().UnixNano())
			m1SeedGroup(t, env, cid, owner, admin, alice, bob)
			ownerClient := env.dial(t, owner, "owner-pc", commonv1.Platform_PLATFORM_WINDOWS)
			aliceClient := env.dial(t, alice, "alice-phone", commonv1.Platform_PLATFORM_IOS)
			_ = env.dial(t, bob, "bob-phone", commonv1.Platform_PLATFORM_IOS)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()

			ack, err := ownerClient.SendText(ctx, cid, "receipt", "receipt-1")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := aliceClient.MarkRead(ctx, cid, ack.GetSeq()); err != nil {
				t.Fatal(err)
			}
			env.waitRead(t, cid, alice, ack.GetSeq(), 1)
			resp := &messagev1.GetReadReceiptResp{}
			if err := ownerClient.Request(ctx, framev1.Cmd_CMD_GET_READ_RECEIPT, &messagev1.GetReadReceiptReq{
				Cid: cid, Seq: ack.GetSeq(),
			}, resp); err != nil {
				t.Fatal(err)
			}
			if resp.GetReadCount() != 2 || resp.GetUnreadCount() != 2 {
				t.Fatalf("回执人数 = %+v", resp)
			}
			if large && len(resp.GetReadUids()) != 0 {
				t.Fatalf("大群不应返回名单: %v", resp.GetReadUids())
			}
			if !large && (len(resp.GetReadUids()) != 2 || resp.GetReadUids()[0] != alice || resp.GetReadUids()[1] != owner) {
				t.Fatalf("小群已读名单 = %v", resp.GetReadUids())
			}
		})
	}
}
