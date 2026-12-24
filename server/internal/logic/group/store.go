// Package group 实现群创建、资料管理、解散与群主转让。
package group

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/logic/seqgen"
	"github.com/xiaofeng/im/server/internal/perm"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

type Store interface {
	GroupByCreateReq(ctx context.Context, ownerUID, createReqID string) (*sqlcgen.Channel, error)
	Channel(ctx context.Context, cid string) (*sqlcgen.Channel, error)
	ChannelMember(ctx context.Context, cid, uid string) (*sqlcgen.ChannelMember, error)
	ListChannelMemberUIDs(ctx context.Context, cid string) ([]string, error)
	MemberVersion(ctx context.Context, cid string) (uint64, error)
	ListMembers(ctx context.Context, cid string, limit, offset int) ([]sqlcgen.ChannelMember, error)
	CreateGroup(ctx context.Context, in CreateInput) (*CreateResult, error)
	UpdateGroup(ctx context.Context, in UpdateInput) (*EventResult, error)
	DismissGroup(ctx context.Context, in AdminInput) (*EventResult, error)
	TransferGroup(ctx context.Context, in TransferInput) (*EventResult, error)
	AddMembers(ctx context.Context, in AddMembersInput) (*AddMembersResult, error)
	RemoveMember(ctx context.Context, in RemoveMemberInput) (*RemoveMemberResult, error)
	SetMemberRole(ctx context.Context, in MemberRoleInput) (*EventResult, error)
	MuteMember(ctx context.Context, in MuteMemberInput) (*EventResult, error)
	MuteAll(ctx context.Context, in MuteAllInput) (*EventResult, error)
}

type CreateInput struct {
	CID         string
	OwnerUID    string
	Name        string
	Avatar      string
	Notice      string
	Extra       []byte
	MaxMembers  int32
	InviteMode  int8
	CreateReqID string
	MemberUIDs  []string
	Now         int64
}

type CreateResult struct {
	Created bool
	Channel *sqlcgen.Channel
	Events  []*eventv1.Event
}

type UpdateInput struct {
	CID           string
	OperatorUID   string
	PrincipalRole auth.Role
	Name          *string
	Avatar        *string
	Notice        *string
	InviteMode    int8
	Extra         []byte
	ExtraSet      bool
	Now           int64
}

type AdminInput struct {
	CID           string
	OperatorUID   string
	PrincipalRole auth.Role
	Now           int64
}

type TransferInput struct {
	CID           string
	OperatorUID   string
	PrincipalRole auth.Role
	NewOwnerUID   string
	Now           int64
}

type EventResult struct {
	Event *eventv1.Event
}

type AddMembersInput struct {
	CID           string
	OperatorUID   string
	PrincipalRole auth.Role
	UIDs          []string
	Now           int64
}

type AddMembersResult struct {
	AddedUIDs  []string
	FailedUIDs []string
	Event      *eventv1.Event
}

type RemoveMemberInput struct {
	CID           string
	OperatorUID   string
	PrincipalRole auth.Role
	TargetUIDs    []string
	Reason        uint32
	Now           int64
}

type RemoveMemberResult struct {
	ChannelEvent *eventv1.Event
	UserEvents   []*eventv1.Event
	TargetUIDs   []string
}

type MemberRoleInput struct {
	CID           string
	OperatorUID   string
	PrincipalRole auth.Role
	TargetUID     string
	Role          int8
	Now           int64
}

type MuteMemberInput struct {
	CID           string
	OperatorUID   string
	PrincipalRole auth.Role
	TargetUID     string
	MutedUntil    int64
	Now           int64
}

type MuteAllInput struct {
	CID           string
	OperatorUID   string
	PrincipalRole auth.Role
	Muted         bool
	Now           int64
}

type MySQLStore struct {
	db    *sql.DB
	alloc *seqgen.Allocator
}

func NewMySQLStore(db *sql.DB, alloc *seqgen.Allocator) (*MySQLStore, error) {
	if db == nil {
		return nil, errors.New("group: db 不能为 nil")
	}
	if alloc == nil {
		alloc = seqgen.New()
	}
	return &MySQLStore{db: db, alloc: alloc}, nil
}

func (s *MySQLStore) GroupByCreateReq(ctx context.Context, ownerUID, createReqID string) (*sqlcgen.Channel, error) {
	ch, err := sqlcgen.New(s.db).GetGroupByCreateReq(ctx, sqlcgen.GetGroupByCreateReqParams{OwnerUid: ownerUID, CreateReqID: sql.NullString{String: createReqID, Valid: true}})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("group: 查询建群幂等键: %w", err)
	}
	return &ch, nil
}

func (s *MySQLStore) Channel(ctx context.Context, cid string) (*sqlcgen.Channel, error) {
	ch, err := sqlcgen.New(s.db).GetChannel(ctx, cid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("group: 查询群 %s: %w", cid, err)
	}
	return &ch, nil
}

func (s *MySQLStore) ChannelMember(ctx context.Context, cid, uid string) (*sqlcgen.ChannelMember, error) {
	m, err := sqlcgen.New(s.db).GetChannelMember(ctx, sqlcgen.GetChannelMemberParams{Cid: cid, Uid: uid})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("group: 查询群成员(%s, %s): %w", cid, uid, err)
	}
	return &m, nil
}

func (s *MySQLStore) ListChannelMemberUIDs(ctx context.Context, cid string) ([]string, error) {
	uids, err := sqlcgen.New(s.db).ListChannelMemberUIDs(ctx, cid)
	if err != nil {
		return nil, fmt.Errorf("group: 查询群成员列表 %s: %w", cid, err)
	}
	return uids, nil
}

func (s *MySQLStore) MemberVersion(ctx context.Context, cid string) (uint64, error) {
	value, err := sqlcgen.New(s.db).GetChannelMemberVersion(ctx, cid)
	if err != nil {
		return 0, fmt.Errorf("group: 查询成员版本 %s: %w", cid, err)
	}
	switch v := value.(type) {
	case int64:
		if v < 0 {
			return 0, fmt.Errorf("group: 成员版本为负数 %d", v)
		}
		return uint64(v), nil
	case uint64:
		return v, nil
	case []byte:
		parsed, err := strconv.ParseUint(string(v), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("group: 解析成员版本 %q: %w", string(v), err)
		}
		return parsed, nil
	case string:
		parsed, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("group: 解析成员版本 %q: %w", v, err)
		}
		return parsed, nil
	default:
		return 0, fmt.Errorf("group: 成员版本类型异常 %T", value)
	}
}

func (s *MySQLStore) ListMembers(ctx context.Context, cid string, limit, offset int) ([]sqlcgen.ChannelMember, error) {
	members, err := sqlcgen.New(s.db).ListChannelMembers(ctx, sqlcgen.ListChannelMembersParams{
		Cid: cid, Limit: int32(limit), Offset: int32(offset),
	})
	if err != nil {
		return nil, fmt.Errorf("group: 分页查询成员 %s: %w", cid, err)
	}
	return members, nil
}

func (s *MySQLStore) CreateGroup(ctx context.Context, in CreateInput) (*CreateResult, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("group: 开启建群事务: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := sqlcgen.New(tx)
	if in.CreateReqID != "" {
		existing, err := q.GetGroupByCreateReq(ctx, sqlcgen.GetGroupByCreateReqParams{
			OwnerUid: in.OwnerUID, CreateReqID: sql.NullString{String: in.CreateReqID, Valid: true},
		})
		if err == nil {
			return &CreateResult{Channel: &existing}, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("group: 查询建群幂等键: %w", err)
		}
	}
	createReqID := sql.NullString{}
	if in.CreateReqID != "" {
		createReqID = sql.NullString{String: in.CreateReqID, Valid: true}
	}
	if _, err := q.CreateGroupChannel(ctx, sqlcgen.CreateGroupChannelParams{
		Cid: in.CID, Name: in.Name, Avatar: in.Avatar, Notice: in.Notice,
		Extra:    sql.NullString{String: string(in.Extra), Valid: in.Extra != nil},
		OwnerUid: in.OwnerUID, MemberCount: int32(len(in.MemberUIDs) + 1), MaxMembers: in.MaxMembers,
		InviteMode: in.InviteMode, CreateReqID: createReqID, CreatedAt: in.Now, UpdatedAt: in.Now,
	}); err != nil {
		return nil, fmt.Errorf("group: 创建群: %w", err)
	}
	if in.CreateReqID != "" {
		existing, err := q.GetGroupByCreateReq(ctx, sqlcgen.GetGroupByCreateReqParams{
			OwnerUid: in.OwnerUID, CreateReqID: createReqID,
		})
		if err != nil {
			return nil, fmt.Errorf("group: 建群后读取幂等结果: %w", err)
		}
		if existing.Cid != in.CID {
			return &CreateResult{Channel: &existing}, nil
		}
	}
	createdSeq, err := s.alloc.AllocChannelSeq(ctx, tx, in.CID)
	if err != nil {
		return nil, err
	}
	info := &channelv1.GroupInfo{
		Cid: in.CID, Name: in.Name, Avatar: in.Avatar, Notice: in.Notice, OwnerUid: in.OwnerUID,
		MemberCount: uint32(len(in.MemberUIDs) + 1), MaxMembers: uint32(in.MaxMembers),
		InviteMode: uint32(in.InviteMode), Status: 1, Extra: in.Extra, CreatedAt: in.Now,
	}
	created := &eventv1.Event{
		Type: eventv1.EventType_EVENT_CHANNEL_CREATED, Cid: in.CID, ChannelSeq: createdSeq,
		OperatorUid: in.OwnerUID, CreatedAt: in.Now,
		Payload: &eventv1.Event_ChannelCreated{ChannelCreated: info},
	}
	if err := insertEvent(ctx, q, created); err != nil {
		return nil, err
	}
	memberSeq, err := s.alloc.AllocChannelSeq(ctx, tx, in.CID)
	if err != nil {
		return nil, err
	}
	members := &eventv1.MembersAdded{Members: []*channelv1.GroupMember{{
		Uid: in.OwnerUID, Role: 3, InviterUid: in.OwnerUID, JoinedAt: in.Now,
	}}}
	if err := addMember(ctx, q, in.CID, in.OwnerUID, in.OwnerUID, 3, createdSeq, 0, in.Now); err != nil {
		return nil, err
	}
	for _, uid := range in.MemberUIDs {
		members.Members = append(members.Members, &channelv1.GroupMember{
			Uid: uid, Role: 1, InviterUid: in.OwnerUID, JoinedAt: in.Now,
		})
		if err := addMember(ctx, q, in.CID, in.OwnerUID, uid, 1, memberSeq, 0, in.Now); err != nil {
			return nil, err
		}
	}
	added := &eventv1.Event{
		Type: eventv1.EventType_EVENT_MEMBER_ADDED, Cid: in.CID, ChannelSeq: memberSeq,
		OperatorUid: in.OwnerUID, CreatedAt: in.Now,
		Payload: &eventv1.Event_MembersAdded{MembersAdded: members},
	}
	if err := insertEvent(ctx, q, added); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("group: 提交建群事务: %w", err)
	}
	ch, err := s.Channel(ctx, in.CID)
	if err != nil {
		return nil, err
	}
	return &CreateResult{Created: true, Channel: ch, Events: []*eventv1.Event{created, added}}, nil
}

func addMember(ctx context.Context, q *sqlcgen.Queries, cid, inviter, uid string, role int8, joinedSeq, msgCount uint64, now int64) error {
	if err := q.AddChannelMember(ctx, sqlcgen.AddChannelMemberParams{
		Cid: cid, Uid: uid, Role: role, InviterUid: inviter, JoinedSeq: joinedSeq, JoinedAt: now,
	}); err != nil {
		return fmt.Errorf("group: 添加群成员 %s: %w", uid, err)
	}
	if err := q.UpsertUserConversation(ctx, sqlcgen.UpsertUserConversationParams{
		Uid: uid, Cid: cid, ConvType: 2, JoinedSeq: joinedSeq,
		ReadSeq: joinedSeq, ReadMsgIndex: msgCount, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		return fmt.Errorf("group: 写入成员会话 %s: %w", uid, err)
	}
	return nil
}

func insertEvent(ctx context.Context, q *sqlcgen.Queries, event *eventv1.Event) error {
	payload, err := proto.Marshal(event)
	if err != nil {
		return fmt.Errorf("group: 序列化事件 %s: %w", event.GetType(), err)
	}
	if err := q.InsertChannelEvent(ctx, sqlcgen.InsertChannelEventParams{
		Cid: event.GetCid(), Seq: event.GetChannelSeq(), Type: int16(event.GetType()),
		OperatorUid: event.GetOperatorUid(), Payload: payload, CreatedAt: event.GetCreatedAt(),
	}); err != nil {
		return fmt.Errorf("group: 写入频道事件 %s: %w", event.GetType(), err)
	}
	return nil
}

func (s *MySQLStore) UpdateGroup(ctx context.Context, in UpdateInput) (*EventResult, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("group: 开启资料更新事务: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := sqlcgen.New(tx)
	ch, err := lockActiveGroup(ctx, q, in.CID)
	if err != nil {
		return nil, err
	}
	member, err := q.GetChannelMember(ctx, sqlcgen.GetChannelMemberParams{Cid: in.CID, Uid: in.OperatorUID})
	memberPtr := &member
	if errors.Is(err, sql.ErrNoRows) {
		if in.PrincipalRole != auth.RoleAdmin {
			return nil, errs.ErrNotMember
		}
		memberPtr = nil
	} else if err != nil {
		return nil, fmt.Errorf("group: 更新时查询操作人角色: %w", err)
	}
	if err := checkGroupAction(in.PrincipalRole, ch, memberPtr, in.OperatorUID, perm.ActionGroupUpdate); err != nil {
		return nil, err
	}
	updated := &eventv1.ChannelUpdated{}
	params := sqlcgen.UpdateChannelParams{
		Name: ch.Name, Avatar: ch.Avatar, Notice: ch.Notice, Extra: ch.Extra,
		InviteMode: ch.InviteMode, UpdatedAt: in.Now, Cid: in.CID,
	}
	if in.Name != nil && *in.Name != ch.Name {
		updated.Name = in.Name
		params.Name = *in.Name
	}
	if in.Avatar != nil && *in.Avatar != ch.Avatar {
		updated.Avatar = in.Avatar
		params.Avatar = *in.Avatar
	}
	if in.Notice != nil && *in.Notice != ch.Notice {
		updated.Notice = in.Notice
		params.Notice = *in.Notice
	}
	if in.InviteMode != 0 && in.InviteMode != ch.InviteMode {
		mode := uint32(in.InviteMode)
		updated.InviteMode = &mode
		params.InviteMode = in.InviteMode
	}
	if in.ExtraSet && (!ch.Extra.Valid || ch.Extra.String != string(in.Extra)) {
		updated.Extra = in.Extra
		params.Extra = sql.NullString{String: string(in.Extra), Valid: true}
	}
	if updated.Name == nil && updated.Avatar == nil && updated.Notice == nil && updated.InviteMode == nil && updated.Extra == nil {
		return &EventResult{}, nil
	}
	if err := q.UpdateChannel(ctx, params); err != nil {
		return nil, fmt.Errorf("group: 更新群资料: %w", err)
	}
	result, err := allocEvent(ctx, s.alloc, tx, in.CID, in.OperatorUID, in.Now,
		eventv1.EventType_EVENT_CHANNEL_UPDATED, &eventv1.Event_ChannelUpdated{ChannelUpdated: updated})
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("group: 提交资料更新: %w", err)
	}
	return result, nil
}

func (s *MySQLStore) DismissGroup(ctx context.Context, in AdminInput) (*EventResult, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("group: 开启解散事务: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := sqlcgen.New(tx)
	ch, err := lockActiveGroup(ctx, q, in.CID)
	if err != nil {
		return nil, err
	}
	if err := checkGroupAction(in.PrincipalRole, ch, nil, in.OperatorUID, perm.ActionGroupDismiss); err != nil {
		return nil, err
	}
	result, err := allocEvent(ctx, s.alloc, tx, in.CID, in.OperatorUID, in.Now,
		eventv1.EventType_EVENT_CHANNEL_DISMISSED, &eventv1.Event_ChannelDismissed{ChannelDismissed: &eventv1.ChannelDismissed{}})
	if err != nil {
		return nil, err
	}
	if err := q.DismissChannel(ctx, sqlcgen.DismissChannelParams{UpdatedAt: in.Now, Cid: in.CID}); err != nil {
		return nil, fmt.Errorf("group: 解散群: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("group: 提交解散: %w", err)
	}
	return result, nil
}

func (s *MySQLStore) TransferGroup(ctx context.Context, in TransferInput) (*EventResult, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("group: 开启转让事务: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := sqlcgen.New(tx)
	ch, err := lockActiveGroup(ctx, q, in.CID)
	if err != nil {
		return nil, err
	}
	if err := checkGroupAction(in.PrincipalRole, ch, nil, in.OperatorUID, perm.ActionGroupTransfer); err != nil {
		return nil, err
	}
	if ch.OwnerUid == in.NewOwnerUID {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "新群主不能与当前群主相同")
	}
	target, err := q.GetChannelMember(ctx, sqlcgen.GetChannelMemberParams{Cid: in.CID, Uid: in.NewOwnerUID})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errs.ErrNotMember
	}
	if err != nil {
		return nil, fmt.Errorf("group: 查询新群主: %w", err)
	}
	if err := q.TransferChannelOwner(ctx, sqlcgen.TransferChannelOwnerParams{
		OwnerUid: in.NewOwnerUID, UpdatedAt: in.Now, Cid: in.CID,
	}); err != nil {
		return nil, fmt.Errorf("group: 转让群主: %w", err)
	}
	if err := q.SetChannelMemberRole(ctx, sqlcgen.SetChannelMemberRoleParams{Role: 1, Cid: in.CID, Uid: in.OperatorUID}); err != nil {
		return nil, fmt.Errorf("group: 降级原群主: %w", err)
	}
	if err := q.SetChannelMemberRole(ctx, sqlcgen.SetChannelMemberRoleParams{Role: 3, Cid: in.CID, Uid: target.Uid}); err != nil {
		return nil, fmt.Errorf("group: 提升新群主: %w", err)
	}
	result, err := allocEvent(ctx, s.alloc, tx, in.CID, in.OperatorUID, in.Now,
		eventv1.EventType_EVENT_CHANNEL_OWNER_TRANSFERRED, &eventv1.Event_ChannelOwnerTransferred{
			ChannelOwnerTransferred: &eventv1.OwnerTransferred{OldOwnerUid: in.OperatorUID, NewOwnerUid: in.NewOwnerUID},
		})
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("group: 提交群主转让: %w", err)
	}
	return result, nil
}

func lockActiveGroup(ctx context.Context, q *sqlcgen.Queries, cid string) (*sqlcgen.Channel, error) {
	ch, err := q.GetChannelForUpdate(ctx, cid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errs.ErrConvNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("group: 锁定群 %s: %w", cid, err)
	}
	if ch.Type != 2 {
		return nil, errs.ErrConvNotFound
	}
	if ch.Status != 1 {
		return nil, errs.ErrGroupDismissed
	}
	return &ch, nil
}

func checkGroupAction(role auth.Role, ch *sqlcgen.Channel, member *sqlcgen.ChannelMember, uid string, action perm.Action) error {
	if role == "" {
		role = auth.RoleUser
	}
	ctx := perm.Context{IsGroup: true, InviteMode: ch.InviteMode, IsOwner: ch.OwnerUid == uid}
	if member != nil {
		ctx.IsMember = true
		ctx.GroupRole = member.Role
	}
	if ctx.IsOwner {
		ctx.IsMember = true
		if ctx.GroupRole < 3 {
			ctx.GroupRole = 3
		}
	}
	if action != perm.ActionMemberAdd {
		ctx.IsMember = true
	}
	return (perm.Policy{}).Authorize(perm.Principal{Role: role}, action, ctx)
}

func hasAdminRole(ch *sqlcgen.Channel, member *sqlcgen.ChannelMember, uid string) bool {
	if ch.OwnerUid == uid {
		return true
	}
	return member != nil && (member.Role == 2 || member.Role == 3)
}

func allocEvent(ctx context.Context, alloc *seqgen.Allocator, tx *sql.Tx, cid, operator string, now int64,
	typ eventv1.EventType, payload any) (*EventResult, error) {
	seq, err := alloc.AllocChannelSeq(ctx, tx, cid)
	if err != nil {
		return nil, err
	}
	event := &eventv1.Event{Type: typ, Cid: cid, ChannelSeq: seq, OperatorUid: operator, CreatedAt: now}
	switch p := payload.(type) {
	case *eventv1.Event_ChannelUpdated:
		event.Payload = p
	case *eventv1.Event_ChannelDismissed:
		event.Payload = p
	case *eventv1.Event_ChannelOwnerTransferred:
		event.Payload = p
	case *eventv1.Event_MemberUpdated:
		event.Payload = p
	default:
		return nil, fmt.Errorf("group: 未知事件载荷 %T", payload)
	}
	if err := insertEvent(ctx, sqlcgen.New(tx), event); err != nil {
		return nil, err
	}
	return &EventResult{Event: event}, nil
}
