package channel

import (
	"context"
	"database/sql"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/logic/channeltype"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

// cfgProvider 返回固定的配置指针。
type cfgProvider struct{ cfg *config.Config }

func (p cfgProvider) Get() *config.Config { return p.cfg }

// swapCfgProvider 用于验证 Service 能感知频道类型配置热更新。
type swapCfgProvider struct{ ptr atomic.Pointer[config.Config] }

func (p *swapCfgProvider) Get() *config.Config { return p.ptr.Load() }
func (p *swapCfgProvider) Set(cfg *config.Config) {
	p.ptr.Store(cfg)
}

type missingTypes struct{}

func (missingTypes) Get(string) (channeltype.Type, bool) { return channeltype.Type{}, false }

func newTypes(t *testing.T, mutate func(*config.Config)) *channeltype.Registry {
	t.Helper()
	cfg := config.Default()
	if mutate != nil {
		mutate(cfg)
	}
	reg, err := channeltype.New(cfgProvider{cfg: cfg}, nil)
	if err != nil {
		t.Fatalf("channeltype.New: %v", err)
	}
	return reg
}

type convKey struct {
	uid string
	cid string
}

// fakeQueries 是 txQueries 的内存实现，模拟 created_at/updated_at 与 upsert 语义。
type fakeQueries struct {
	channels map[string]sqlcgen.Channel
	convs    map[convKey]sqlcgen.UserConversation

	createCalls  int
	getChanCalls int
	getConvCalls int
	upsertCalls  int
	upserted     []sqlcgen.UpsertUserConversationParams

	failCreate     error
	failGetChannel error
	failGetConv    error // 任意用户查询都失败
	failGetConvUID string
	failUpsert     func(uid string) error
}

func newFakeQueries() *fakeQueries {
	return &fakeQueries{
		channels: make(map[string]sqlcgen.Channel),
		convs:    make(map[convKey]sqlcgen.UserConversation),
	}
}

func (f *fakeQueries) CreateChannel(_ context.Context, arg sqlcgen.CreateChannelParams) (int64, error) {
	f.createCalls++
	if f.failCreate != nil {
		return 0, f.failCreate
	}
	if _, ok := f.channels[arg.Cid]; ok {
		return 0, nil // ON DUPLICATE KEY UPDATE cid = cid：无变化
	}
	f.channels[arg.Cid] = sqlcgen.Channel{
		Cid:         arg.Cid,
		Type:        arg.Type,
		Name:        arg.Name,
		Avatar:      arg.Avatar,
		Notice:      arg.Notice,
		Extra:       arg.Extra,
		OwnerUid:    arg.OwnerUid,
		MemberCount: arg.MemberCount,
		MaxMembers:  arg.MaxMembers,
		MuteAll:     arg.MuteAll,
		InviteMode:  arg.InviteMode,
		Status:      1,
		MinSeq:      1,
		CreatedAt:   arg.CreatedAt,
		UpdatedAt:   arg.UpdatedAt,
	}
	return 1, nil
}

func (f *fakeQueries) GetChannel(_ context.Context, cid string) (sqlcgen.Channel, error) {
	f.getChanCalls++
	if f.failGetChannel != nil {
		return sqlcgen.Channel{}, f.failGetChannel
	}
	ch, ok := f.channels[cid]
	if !ok {
		return sqlcgen.Channel{}, sql.ErrNoRows
	}
	return ch, nil
}

func (f *fakeQueries) GetUserConversation(_ context.Context, arg sqlcgen.GetUserConversationParams) (sqlcgen.UserConversation, error) {
	f.getConvCalls++
	if f.failGetConv != nil {
		return sqlcgen.UserConversation{}, f.failGetConv
	}
	if f.failGetConvUID == arg.Uid {
		return sqlcgen.UserConversation{}, errors.New("注入查询用户会话错误")
	}
	uc, ok := f.convs[convKey{uid: arg.Uid, cid: arg.Cid}]
	if !ok {
		return sqlcgen.UserConversation{}, sql.ErrNoRows
	}
	return uc, nil
}

func (f *fakeQueries) UpsertUserConversation(_ context.Context, arg sqlcgen.UpsertUserConversationParams) error {
	f.upsertCalls++
	f.upserted = append(f.upserted, arg)
	if f.failUpsert != nil {
		if err := f.failUpsert(arg.Uid); err != nil {
			return err
		}
	}
	key := convKey{uid: arg.Uid, cid: arg.Cid}
	if old, ok := f.convs[key]; ok {
		old.ConvType = arg.ConvType
		old.PeerUid = arg.PeerUid
		old.JoinedSeq = arg.JoinedSeq
		old.LeftSeq = 0
		old.ClearSeq = 0
		old.ReadSeq = arg.ReadSeq
		old.ReadMsgIndex = arg.ReadMsgIndex
		old.UpdatedAt = arg.UpdatedAt
		f.convs[key] = old
		return nil
	}
	f.convs[key] = sqlcgen.UserConversation{
		Uid:          arg.Uid,
		Cid:          arg.Cid,
		ConvType:     arg.ConvType,
		PeerUid:      arg.PeerUid,
		JoinedSeq:    arg.JoinedSeq,
		ReadSeq:      arg.ReadSeq,
		ReadMsgIndex: arg.ReadMsgIndex,
		CreatedAt:    arg.CreatedAt,
		UpdatedAt:    arg.UpdatedAt,
	}
	return nil
}

var _ txQueries = (*fakeQueries)(nil)

var fixedNow = time.UnixMilli(1_700_000_000_000)

func newTestService(t *testing.T, mutate func(*config.Config)) *Service {
	t.Helper()
	svc, err := New(newTypes(t, mutate), WithClock(func() time.Time { return fixedNow }))
	if err != nil {
		t.Fatalf("channel.New: %v", err)
	}
	return svc
}

func TestCreateSingleNew(t *testing.T) {
	svc := newTestService(t, nil)
	fq := newFakeQueries()
	ctx := context.Background()

	res, err := svc.createSingle(ctx, fq, "bob", "alice")
	if err != nil {
		t.Fatalf("createSingle: %v", err)
	}
	if res.CID != "s:alice:bob" {
		t.Errorf("CID = %q, want s:alice:bob", res.CID)
	}
	if res.Members != [2]string{"alice", "bob"} {
		t.Errorf("Members = %v, want [alice bob]", res.Members)
	}
	if !res.Created {
		t.Error("首次创建 Created 应为 true")
	}

	now := fixedNow.UnixMilli()
	ch := res.Channel
	if ch.Cid != "s:alice:bob" || ch.Type != int8(channelv1.ConvType_CONV_TYPE_SINGLE) {
		t.Errorf("Channel cid/type = %q/%d", ch.Cid, ch.Type)
	}
	if ch.MemberCount != 2 || ch.MaxMembers != 0 || ch.Status != 1 || ch.InviteMode != 1 {
		t.Errorf("Channel 字段 = %+v", ch)
	}
	if ch.MaxSeq != 0 || ch.MinSeq != 1 || ch.MsgCount != 0 || ch.LastMsgSeq != 0 {
		t.Errorf("新会话 seq 字段 = %+v", ch)
	}
	if ch.CreateReqID.Valid {
		t.Errorf("单聊 create_req_id 必须为 NULL，got %+v", ch.CreateReqID)
	}
	if ch.CreatedAt != now || ch.UpdatedAt != now {
		t.Errorf("时间 = %d/%d, want %d", ch.CreatedAt, ch.UpdatedAt, now)
	}

	if fq.createCalls != 1 || fq.getChanCalls != 1 || fq.getConvCalls != 2 || fq.upsertCalls != 2 {
		t.Errorf("调用次数 = create:%d getChan:%d getConv:%d upsert:%d",
			fq.createCalls, fq.getChanCalls, fq.getConvCalls, fq.upsertCalls)
	}
	if len(fq.channels) != 1 || len(fq.convs) != 2 {
		t.Fatalf("channels=%d convs=%d, want 1/2", len(fq.channels), len(fq.convs))
	}

	wantConv := func(uid, peer string) {
		t.Helper()
		uc, ok := fq.convs[convKey{uid: uid, cid: "s:alice:bob"}]
		if !ok {
			t.Fatalf("缺少用户会话行 %s", uid)
		}
		if uc.ConvType != 1 || uc.PeerUid != peer {
			t.Errorf("%s conv_type/peer = %d/%q, want 1/%q", uid, uc.ConvType, uc.PeerUid, peer)
		}
		if uc.JoinedSeq != 1 || uc.ReadSeq != 1 || uc.ReadMsgIndex != 0 {
			t.Errorf("%s seq 初始化 = joined:%d read:%d msgIndex:%d, want 1/1/0",
				uid, uc.JoinedSeq, uc.ReadSeq, uc.ReadMsgIndex)
		}
		if uc.LeftSeq != 0 || uc.ClearSeq != 0 || uc.Pinned != 0 || uc.Muted != 0 {
			t.Errorf("%s 初始状态 = %+v", uid, uc)
		}
		if uc.CreatedAt != now || uc.UpdatedAt != now {
			t.Errorf("%s 时间 = %d/%d, want %d", uid, uc.CreatedAt, uc.UpdatedAt, now)
		}
	}
	wantConv("alice", "bob")
	wantConv("bob", "alice")
}

func TestCreateSingleIdempotentPreservesUserState(t *testing.T) {
	svc := newTestService(t, nil)
	fq := newFakeQueries()
	ctx := context.Background()

	// 第一次创建。
	first, err := svc.createSingle(ctx, fq, "alice", "bob")
	if err != nil || !first.Created {
		t.Fatalf("首次创建: %+v, %v", first, err)
	}
	// 模拟会话中已有消息、用户已读并设置了置顶/免打扰。
	ch := fq.channels["s:alice:bob"]
	ch.MaxSeq, ch.MsgCount, ch.LastMsgSeq = 10, 5, 10
	fq.channels["s:alice:bob"] = ch
	ucA := fq.convs[convKey{"alice", "s:alice:bob"}]
	ucA.ReadSeq, ucA.ReadMsgIndex, ucA.Pinned, ucA.PinnedAt, ucA.Muted, ucA.ClearSeq = 7, 3, 1, 99, 1, 4
	fq.convs[convKey{"alice", "s:alice:bob"}] = ucA

	// 参数顺序颠倒的重复创建：同一个 cid、Created=false，不覆盖用户状态。
	res, err := svc.createSingle(ctx, fq, "bob", "alice")
	if err != nil {
		t.Fatalf("重复创建: %v", err)
	}
	if res.Created {
		t.Error("重复创建 Created 应为 false")
	}
	if res.CID != "s:alice:bob" {
		t.Errorf("重复创建 CID = %q", res.CID)
	}
	if res.Channel.MsgCount != 5 || res.Channel.MaxSeq != 10 {
		t.Errorf("应返回已有会话当前值: %+v", res.Channel)
	}
	// 只发生第一次创建的 2 次 upsert；重复创建不再写 user_conversations。
	if fq.upsertCalls != 2 {
		t.Errorf("upsertCalls = %d, want 2（重复创建不应改写成员行）", fq.upsertCalls)
	}
	gotA := fq.convs[convKey{"alice", "s:alice:bob"}]
	if gotA != ucA {
		t.Errorf("重复创建覆盖了用户状态:\n got  %+v\n want %+v", gotA, ucA)
	}
	gotB := fq.convs[convKey{"bob", "s:alice:bob"}]
	if gotB.PeerUid != "alice" || gotB.ReadSeq != 1 || gotB.ReadMsgIndex != 0 {
		t.Errorf("成员 bob 状态被意外修改: %+v", gotB)
	}
}

func TestCreateSingleInsertsMissingMembershipRow(t *testing.T) {
	svc := newTestService(t, nil)
	fq := newFakeQueries()
	ctx := context.Background()

	// 已有会话与 bob 的成员行，但缺少 alice 的行。
	fq.channels["s:alice:bob"] = sqlcgen.Channel{
		Cid: "s:alice:bob", Type: 1, MemberCount: 2, Status: 1, MinSeq: 1,
		MaxSeq: 8, MsgCount: 5, LastMsgSeq: 8,
	}
	bob := sqlcgen.UserConversation{
		Uid: "bob", Cid: "s:alice:bob", ConvType: 1, PeerUid: "alice",
		JoinedSeq: 1, ReadSeq: 4, ReadMsgIndex: 2, Pinned: 1, PinnedAt: 50,
		CreatedAt: 100, UpdatedAt: 200,
	}
	fq.convs[convKey{"bob", "s:alice:bob"}] = bob

	res, err := svc.createSingle(ctx, fq, "bob", "alice")
	if err != nil {
		t.Fatalf("createSingle: %v", err)
	}
	if res.Created {
		t.Error("已有会话时 Created 应为 false")
	}
	if fq.upsertCalls != 1 {
		t.Fatalf("upsertCalls = %d, want 1（只补缺失的 alice 行）", fq.upsertCalls)
	}
	p := fq.upserted[0]
	if p.Uid != "alice" || p.PeerUid != "bob" || p.ConvType != 1 {
		t.Errorf("补写参数 = %+v", p)
	}
	if p.JoinedSeq != 1 || p.ReadSeq != 1 || p.ReadMsgIndex != 5 {
		t.Errorf("补写 seq = joined:%d read:%d msgIndex:%d; want 1/1/5（当前 msg_count）",
			p.JoinedSeq, p.ReadSeq, p.ReadMsgIndex)
	}
	if p.CreatedAt != fixedNow.UnixMilli() || p.UpdatedAt != fixedNow.UnixMilli() {
		t.Errorf("补写时间 = %d/%d", p.CreatedAt, p.UpdatedAt)
	}
	if fq.convs[convKey{"bob", "s:alice:bob"}] != bob {
		t.Errorf("已有 bob 行被修改: %+v", fq.convs[convKey{"bob", "s:alice:bob"}])
	}
	if len(fq.convs) != 2 {
		t.Errorf("convs 数量 = %d, want 2", len(fq.convs))
	}
}

func TestCreateSingleValidationAndTypeConfig(t *testing.T) {
	ctx := context.Background()

	// New 参数校验。
	if _, err := New(nil); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("New(nil) err = %v, want ErrInvalidArgument", err)
	}

	var nilSvc *Service
	if _, err := nilSvc.CreateSingle(ctx, nil, "alice", "bob"); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("nil Service CreateSingle err = %v", err)
	}

	svc := newTestService(t, nil)
	fq := newFakeQueries()
	if _, err := svc.CreateSingle(ctx, nil, "alice", "bob"); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("nil tx err = %v, want ErrInvalidArgument", err)
	}
	if _, err := svc.createSingle(ctx, nil, "alice", "bob"); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("nil queries err = %v, want ErrInvalidArgument", err)
	}
	if _, err := nilSvc.createSingle(ctx, fq, "alice", "bob"); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("nil Service createSingle err = %v", err)
	}

	// uid 非法 / 双方相同：不应触碰数据库。
	if _, err := svc.createSingle(ctx, fq, "Alice", "bob"); !errors.Is(err, ErrInvalidUID) {
		t.Errorf("非法 uid err = %v, want ErrInvalidUID", err)
	}
	if _, err := svc.createSingle(ctx, fq, "alice", "alice"); !errors.Is(err, ErrSameUID) {
		t.Errorf("相同 uid err = %v, want ErrSameUID", err)
	}
	if fq.createCalls != 0 || fq.getConvCalls != 0 {
		t.Errorf("参数非法时不应访问数据库: create:%d getConv:%d", fq.createCalls, fq.getConvCalls)
	}

	// 类型被配置禁用。
	disabled := newTestService(t, func(c *config.Config) { c.ChannelTypes.Messaging.Enabled = false })
	if _, err := disabled.createSingle(ctx, fq, "alice", "bob"); !errors.Is(err, ErrTypeDisabled) {
		t.Errorf("禁用 messaging err = %v, want ErrTypeDisabled", err)
	}
	if fq.createCalls != 0 {
		t.Errorf("类型禁用时不应访问数据库")
	}

	// 类型提供方缺少 messaging 配置。
	missingSvc, err := New(missingTypes{}, WithClock(func() time.Time { return fixedNow }))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := missingSvc.createSingle(ctx, fq, "alice", "bob"); !errors.Is(err, ErrTypeDisabled) {
		t.Errorf("缺少 messaging 类型 err = %v, want ErrTypeDisabled", err)
	}
}

func TestCreateSingleHonorsTypeHotReload(t *testing.T) {
	cfgEnabled := config.Default()
	cfgDisabled := config.Default()
	cfgDisabled.ChannelTypes.Messaging.Enabled = false

	provider := &swapCfgProvider{}
	provider.Set(cfgEnabled)
	types, err := channeltype.New(provider, nil)
	if err != nil {
		t.Fatal(err)
	}
	// 一致性：channeltype 内置的 messaging 元数据与 channel 包的 cid 规则一致。
	mt, ok := types.Get(channeltype.Messaging)
	if !ok {
		t.Fatal("缺少 messaging 类型")
	}
	if mt.CIDPrefix != SinglePrefix || mt.ConvType != channelv1.ConvType_CONV_TYPE_SINGLE {
		t.Errorf("messaging 元数据 = %+v", mt)
	}

	svc, err := New(types, WithClock(func() time.Time { return fixedNow }))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	fq := newFakeQueries()

	if _, err := svc.createSingle(ctx, fq, "alice", "bob"); err != nil {
		t.Fatalf("启用时创建失败: %v", err)
	}
	// 热更新禁用 messaging 后，下一次创建立即被拒绝。
	provider.Set(cfgDisabled)
	if _, err := svc.createSingle(ctx, fq, "carol", "dave"); !errors.Is(err, ErrTypeDisabled) {
		t.Errorf("热更新禁用后 err = %v, want ErrTypeDisabled", err)
	}
	if len(fq.channels) != 1 {
		t.Errorf("禁用后仍创建了会话: %v", fq.channels)
	}
}

func TestCreateSingleErrorPaths(t *testing.T) {
	ctx := context.Background()
	svc := newTestService(t, nil)
	createdErr := errors.New("创建失败")
	getErr := errors.New("读取失败")

	t.Run("CreateChannel 失败", func(t *testing.T) {
		fq := newFakeQueries()
		fq.failCreate = createdErr
		if _, err := svc.createSingle(ctx, fq, "alice", "bob"); !errors.Is(err, createdErr) {
			t.Errorf("err = %v, want 包装创建失败", err)
		}
		if fq.getChanCalls != 0 {
			t.Errorf("创建失败后不应继续查询")
		}
	})

	t.Run("GetChannel 失败", func(t *testing.T) {
		fq := newFakeQueries()
		fq.failGetChannel = getErr
		if _, err := svc.createSingle(ctx, fq, "alice", "bob"); !errors.Is(err, getErr) {
			t.Errorf("err = %v, want 包装读取失败", err)
		}
	})

	t.Run("GetChannel 无行", func(t *testing.T) {
		fq := newFakeQueries()
		// CreateChannel 声称创建成功但不落库，GetChannel 返回 ErrNoRows。
		fq.failGetChannel = sql.ErrNoRows
		if _, err := svc.createSingle(ctx, fq, "alice", "bob"); !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("err = %v, want sql.ErrNoRows", err)
		}
	})

	t.Run("已有 cid 类型不一致", func(t *testing.T) {
		fq := newFakeQueries()
		fq.channels["s:alice:bob"] = sqlcgen.Channel{Cid: "s:alice:bob", Type: 2, Status: 1}
		if _, err := svc.createSingle(ctx, fq, "alice", "bob"); !errors.Is(err, ErrChannelTypeMismatch) {
			t.Errorf("err = %v, want ErrChannelTypeMismatch", err)
		}
		if fq.getConvCalls != 0 || fq.upsertCalls != 0 {
			t.Errorf("类型不一致时不应写成员行")
		}
	})

	t.Run("已有会话不可用", func(t *testing.T) {
		fq := newFakeQueries()
		fq.channels["s:alice:bob"] = sqlcgen.Channel{Cid: "s:alice:bob", Type: 1, Status: 2}
		if _, err := svc.createSingle(ctx, fq, "alice", "bob"); !errors.Is(err, ErrChannelUnavailable) {
			t.Errorf("err = %v, want ErrChannelUnavailable", err)
		}
		if fq.getConvCalls != 0 || fq.upsertCalls != 0 {
			t.Errorf("会话不可用时不应写成员行")
		}
	})

	t.Run("查询用户会话失败", func(t *testing.T) {
		fq := newFakeQueries()
		fq.failGetConv = errors.New("查询成员失败")
		if _, err := svc.createSingle(ctx, fq, "alice", "bob"); err == nil {
			t.Error("应返回查询成员错误")
		}
		if fq.upsertCalls != 0 {
			t.Errorf("查询失败后不应继续 upsert")
		}
	})

	t.Run("仅某个用户查询失败", func(t *testing.T) {
		fq := newFakeQueries()
		fq.failGetConvUID = "bob"
		if _, err := svc.createSingle(ctx, fq, "alice", "bob"); err == nil {
			t.Error("应返回 bob 查询错误")
		}
	})

	t.Run("写入第二个成员失败", func(t *testing.T) {
		fq := newFakeQueries()
		upsertErr := errors.New("写入成员失败")
		fq.failUpsert = func(uid string) error {
			if uid == "bob" {
				return upsertErr
			}
			return nil
		}
		if _, err := svc.createSingle(ctx, fq, "alice", "bob"); !errors.Is(err, upsertErr) {
			t.Errorf("err = %v, want 包装写入成员失败", err)
		}
		if fq.upsertCalls != 2 {
			t.Errorf("upsertCalls = %d, want 2（alice 成功后 bob 失败）", fq.upsertCalls)
		}
	})
}
