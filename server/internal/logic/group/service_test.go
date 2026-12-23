package group

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	"github.com/xiaofeng/im/server/internal/logic/channeltype"
	"github.com/xiaofeng/im/server/internal/logic/seqgen"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

type fakeTypes struct {
	typ channeltype.Type
	ok  bool
}

func (f fakeTypes) Get(string) (channeltype.Type, bool) { return f.typ, f.ok }

type fakeIDs struct {
	next int64
	err  error
}

func (f *fakeIDs) Next() (int64, error) {
	if f.err != nil {
		return 0, f.err
	}
	f.next++
	return f.next, nil
}

type fakeStore struct{}

func (fakeStore) GroupByCreateReq(context.Context, string, string) (*sqlcgen.Channel, error) {
	return nil, nil
}
func (fakeStore) Channel(_ context.Context, cid string) (*sqlcgen.Channel, error) {
	return &sqlcgen.Channel{Cid: cid, Type: 2, Status: 1}, nil
}
func (fakeStore) ChannelMember(context.Context, string, string) (*sqlcgen.ChannelMember, error) {
	return nil, nil
}
func (fakeStore) ListChannelMemberUIDs(context.Context, string) ([]string, error) {
	return nil, nil
}
func (fakeStore) MemberVersion(context.Context, string) (uint64, error) { return 0, nil }
func (fakeStore) ListMembers(context.Context, string, int, int) ([]sqlcgen.ChannelMember, error) {
	return nil, nil
}
func (fakeStore) CreateGroup(_ context.Context, in CreateInput) (*CreateResult, error) {
	return &CreateResult{Created: true, Channel: &sqlcgen.Channel{
		Cid: in.CID, Type: 2, Name: in.Name, OwnerUid: in.OwnerUID, Status: 1,
		MemberCount: int32(len(in.MemberUIDs) + 1), MaxSeq: 2, InviteMode: 1,
	}}, nil
}
func (fakeStore) UpdateGroup(context.Context, UpdateInput) (*EventResult, error) {
	return &EventResult{}, nil
}
func (fakeStore) DismissGroup(context.Context, AdminInput) (*EventResult, error) {
	return &EventResult{}, nil
}
func (fakeStore) TransferGroup(context.Context, TransferInput) (*EventResult, error) {
	return &EventResult{}, nil
}
func (fakeStore) AddMembers(context.Context, AddMembersInput) (*AddMembersResult, error) {
	return &AddMembersResult{}, nil
}
func (fakeStore) RemoveMember(context.Context, RemoveMemberInput) (*RemoveMemberResult, error) {
	return &RemoveMemberResult{}, nil
}
func (fakeStore) SetMemberRole(context.Context, MemberRoleInput) (*EventResult, error) {
	return &EventResult{}, nil
}
func (fakeStore) MuteMember(context.Context, MuteMemberInput) (*EventResult, error) {
	return &EventResult{}, nil
}
func (fakeStore) MuteAll(context.Context, MuteAllInput) (*EventResult, error) {
	return &EventResult{}, nil
}

func newTestService(t *testing.T) (*Service, *fakeIDs) {
	t.Helper()
	ids := &fakeIDs{}
	svc, err := New(Options{
		Store: fakeStore{}, IDs: ids,
		Types: fakeTypes{typ: channeltype.Type{Enabled: true, MaxMembers: 2}, ok: true},
		Clock: func() time.Time { return time.UnixMilli(1000) },
	})
	if err != nil {
		t.Fatal(err)
	}
	return svc, ids
}

func TestGroupConstructors(t *testing.T) {
	ids := &fakeIDs{}
	types := fakeTypes{typ: channeltype.Type{Enabled: true}, ok: true}
	if _, err := New(Options{IDs: ids, Types: types}); err == nil {
		t.Fatal("缺 Store 应报错")
	}
	if _, err := New(Options{Store: fakeStore{}, Types: types}); err == nil {
		t.Fatal("缺 IDs 应报错")
	}
	if _, err := New(Options{Store: fakeStore{}, IDs: ids}); err == nil {
		t.Fatal("缺 Types 应报错")
	}
	if _, err := NewMySQLStore(nil, nil); err == nil {
		t.Fatal("nil db 应报错")
	}
}

func TestCreateGroupValidation(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	valid := func() *channelv1.CreateGroupReq {
		return &channelv1.CreateGroupReq{Name: "group", MemberUids: []string{"bob"}}
	}
	cases := []struct {
		name string
		uid  string
		req  *channelv1.CreateGroupReq
		code commonv1.Code
	}{
		{"nil", "owner", nil, commonv1.Code_CODE_INVALID_PARAM},
		{"uid 非法", "bad uid", valid(), commonv1.Code_CODE_INVALID_PARAM},
		{"空名称", "owner", &channelv1.CreateGroupReq{}, commonv1.Code_CODE_INVALID_PARAM},
		{"名称过长", "owner", &channelv1.CreateGroupReq{Name: strings.Repeat("群", maxGroupNameLen+1)}, commonv1.Code_CODE_INVALID_PARAM},
		{"控制字符", "owner", &channelv1.CreateGroupReq{Name: "bad\nname"}, commonv1.Code_CODE_INVALID_PARAM},
		{"公告过长", "owner", &channelv1.CreateGroupReq{Name: "group", Notice: strings.Repeat("n", maxNoticeLen+1)}, commonv1.Code_CODE_INVALID_PARAM},
		{"extra 过长", "owner", &channelv1.CreateGroupReq{Name: "group", Extra: make([]byte, maxExtraLen+1)}, commonv1.Code_CODE_INVALID_PARAM},
		{"成员非法", "owner", &channelv1.CreateGroupReq{Name: "group", MemberUids: []string{"bad uid"}}, commonv1.Code_CODE_INVALID_PARAM},
		{"人数超限", "owner", &channelv1.CreateGroupReq{Name: "group", MemberUids: []string{"alice", "bob"}}, commonv1.Code_CODE_GROUP_FULL},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.CreateGroup(ctx, tc.uid, tc.req)
			if !errs.IsCode(err, tc.code) {
				t.Fatalf("err = %v, want %v", err, tc.code)
			}
		})
	}

	resp, err := svc.CreateGroup(ctx, "owner", &channelv1.CreateGroupReq{
		Name: "group", MemberUids: []string{"owner", "bob", "bob"},
	})
	if err != nil || resp.MemberCount != 2 || resp.MyRole != 3 || resp.MaxSeq != 2 {
		t.Fatalf("合法建群 resp=%+v err=%v", resp, err)
	}
}

func TestCreateGroupTypeAndIDErrors(t *testing.T) {
	ids := &fakeIDs{}
	if _, err := New(Options{Store: fakeStore{}, IDs: ids, Types: fakeTypes{typ: channeltype.Type{Enabled: false}, ok: true}}); err != nil {
		t.Fatal(err)
	}
	svc, err := New(Options{Store: fakeStore{}, IDs: ids, Types: fakeTypes{typ: channeltype.Type{Enabled: false}, ok: true}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateGroup(context.Background(), "owner", &channelv1.CreateGroupReq{Name: "group"}); !errs.IsCode(err, commonv1.Code_CODE_MSG_FORBIDDEN) {
		t.Fatalf("禁用群类型 err = %v", err)
	}

	svc, ids2 := newTestService(t)
	ids2.err = errors.New("etcd down")
	if _, err := svc.CreateGroup(context.Background(), "owner", &channelv1.CreateGroupReq{Name: "group"}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Fatalf("ID 错误 err = %v", err)
	}
	ids2.err = nil
	ids2.next = -1
	if _, err := svc.CreateGroup(context.Background(), "owner", &channelv1.CreateGroupReq{Name: "group"}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Fatalf("非正 ID err = %v", err)
	}
}

func TestGroupOperationValidation(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if err := svc.UpdateGroup(ctx, "owner", nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("nil update err = %v", err)
	}
	if err := svc.UpdateGroup(ctx, "owner", &channelv1.UpdateGroupReq{Cid: "g:1", InviteMode: 3}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("invite_mode err = %v", err)
	}
	if err := svc.UpdateGroup(ctx, "owner", &channelv1.UpdateGroupReq{Cid: "g:1", Name: strings.Repeat("n", maxGroupNameLen+1)}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("更新名称过长 err = %v", err)
	}
	if err := svc.DismissGroup(ctx, "owner", nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("nil dismiss err = %v", err)
	}
	if err := svc.DismissGroup(ctx, "owner", &channelv1.DismissGroupReq{}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("空 cid dismiss err = %v", err)
	}
	if err := svc.TransferGroup(ctx, "owner", nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("nil transfer err = %v", err)
	}
	if err := svc.TransferGroup(ctx, "owner", &channelv1.TransferGroupReq{Cid: "g:1", NewOwnerUid: "bad uid"}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("新群主非法 err = %v", err)
	}
	for name, call := range map[string]func() error{
		"nil create handle":   func() error { _, err := svc.HandleCreateGroup(ctx, nil); return err },
		"nil update handle":   func() error { _, err := svc.HandleUpdateGroup(ctx, nil); return err },
		"nil dismiss handle":  func() error { _, err := svc.HandleDismissGroup(ctx, nil); return err },
		"nil transfer handle": func() error { _, err := svc.HandleTransferGroup(ctx, nil); return err },
	} {
		t.Run(name, func(t *testing.T) {
			if !errs.IsCode(call(), commonv1.Code_CODE_INVALID_PARAM) {
				t.Fatal("nil handler 请求应返回参数错误")
			}
		})
	}
	var nilSvc *Service
	if _, err := nilSvc.CreateGroup(ctx, "owner", &channelv1.CreateGroupReq{}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Fatalf("nil Service err = %v", err)
	}
}

func TestInternalErrorMapping(t *testing.T) {
	if got := wrapInternal(seqgen.ErrChannelNotFound); !errs.IsCode(got, commonv1.Code_CODE_CONV_NOT_FOUND) {
		t.Fatalf("seqgen 映射 = %v", got)
	}
	if got := wrapInternal(context.Canceled); !errors.Is(got, context.Canceled) {
		t.Fatalf("context 错误被改变: %v", got)
	}
	if got := wrapInternal(errors.New("db down")); !errs.IsCode(got, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Fatalf("普通错误映射 = %v", got)
	}
	if optionalString("") != nil || optionalString("x") == nil {
		t.Fatal("optionalString 空值语义错误")
	}
}
