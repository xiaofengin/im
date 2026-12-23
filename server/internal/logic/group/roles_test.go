package group

import (
	"context"
	"testing"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	"github.com/xiaofeng/im/server/pkg/errs"
)

func TestRoleAndMuteValidation(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if err := svc.SetMemberRole(ctx, "owner", nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("nil role err = %v", err)
	}
	for _, role := range []uint32{0, 3, 99} {
		if err := svc.SetMemberRole(ctx, "owner", &channelv1.SetMemberRoleReq{Cid: "g:1", Uid: "bob", Role: role}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
			t.Fatalf("role=%d err = %v", role, err)
		}
	}
	if err := svc.SetMemberRole(ctx, "owner", &channelv1.SetMemberRoleReq{Cid: "g:1", Uid: "owner", Role: 2}); !errs.IsCode(err, commonv1.Code_CODE_CANNOT_SELF) {
		t.Fatalf("自己设置角色 err = %v", err)
	}
	if err := svc.MuteMember(ctx, "owner", nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("nil mute err = %v", err)
	}
	if err := svc.MuteMember(ctx, "owner", &channelv1.MuteMemberReq{Cid: "g:1", Uid: "bob", DurationSec: -1}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("负禁言时长 err = %v", err)
	}
	if err := svc.MuteMember(ctx, "owner", &channelv1.MuteMemberReq{Cid: "g:1", Uid: "owner", DurationSec: 1}); !errs.IsCode(err, commonv1.Code_CODE_CANNOT_SELF) {
		t.Fatalf("自己禁言 err = %v", err)
	}
	if err := svc.MuteAll(ctx, "owner", nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("nil mute all err = %v", err)
	}
	if err := svc.MuteAll(ctx, "bad uid", &channelv1.MuteAllReq{Cid: "g:1"}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("非法 uid err = %v", err)
	}
	for name, call := range map[string]func() error{
		"role handler":     func() error { _, err := svc.HandleSetMemberRole(ctx, nil); return err },
		"mute handler":     func() error { _, err := svc.HandleMuteMember(ctx, nil); return err },
		"mute all handler": func() error { _, err := svc.HandleMuteAll(ctx, nil); return err },
	} {
		t.Run(name, func(t *testing.T) {
			if !errs.IsCode(call(), commonv1.Code_CODE_INVALID_PARAM) {
				t.Fatal("nil handler 请求应返回参数错误")
			}
		})
	}
	var nilSvc *Service
	if err := nilSvc.SetMemberRole(ctx, "owner", &channelv1.SetMemberRoleReq{}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Fatalf("nil Service role err = %v", err)
	}
	if err := nilSvc.MuteMember(ctx, "owner", &channelv1.MuteMemberReq{}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Fatalf("nil Service mute err = %v", err)
	}
	if err := nilSvc.MuteAll(ctx, "owner", &channelv1.MuteAllReq{}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Fatalf("nil Service mute all err = %v", err)
	}
}
