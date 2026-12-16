// Package conversation 实现会话相关的用户侧设置（P3-12 起）。
//
// # SET_CONV_SETTINGS（cmd 500）
//
// 客户端上报期望的 pinned / muted 目标状态（非增量切换）：
//
//  1. 参数校验与成员校验：会话存在（30001），当前用户是会话语义上的成员且
//     未退出（30002），单聊校验 cid 双方、群聊校验 channel_members、系统会话
//     校验 n:{uid}；
//  2. 事务内 FOR UPDATE 锁定 user_conversations，计算 pinned_at：
//     - 未置顶→置顶：pinned_at = now；
//     - 已置顶且再次置顶：保留原 pinned_at（幂等）；
//     - 取消置顶：pinned_at = 0；
//     目标状态与当前完全一致时不写库、不产生事件；
//  3. 发生变化时更新设置、分配 user_seq 并写 conversation.settings（202）用户事件；
//  4. 事务提交后异步把 conversation.settings 推给本人所有在线设备（多端同步），
//     离线设备通过 SYNC_USER_EVENTS 或 SYNC_CONVERSATIONS 摘要补齐
//     （user_conversations.updated_at 同步刷新）。
package conversation

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/internal/logic/channel"
	"github.com/xiaofeng/im/server/pkg/errs"
)

const (
	maxCIDLen      = 140
	publishTimeout = 5 * time.Second
)

// EventPublisher 是在线事件扩散能力（*fanout.Publisher 满足）。
// 可为 nil：只写库不实时推送（单元测试或暂未装配 fanout 时）。
type EventPublisher interface {
	PublishEvent(ctx context.Context, recipients []string, event *eventv1.Event) error
}

// UserEventProducer 把用户事件写入 Kafka im.user.events（*kafka.Producer 满足）。
// 可为 nil：只写库不写 Kafka（单元测试或暂未装配时）。
type UserEventProducer interface {
	PublishUserEvent(ctx context.Context, uid string, event *eventv1.Event) error
}

// Options 是 New 的参数。Store 必填。
type Options struct {
	Store Store
	// Publisher 是异步在线投递（fanout），可为 nil。
	Publisher EventPublisher
	// Kafka 是异步 Kafka 生产（im.user.events），可为 nil。
	Kafka UserEventProducer
	// Logger 可为 nil。
	Logger *slog.Logger
	// Clock 注入时钟，仅供测试；默认 time.Now。
	Clock func() time.Time
}

// Service 是会话设置业务逻辑。除可注入时钟外无状态，并发安全。
type Service struct {
	store Store
	pub   EventPublisher
	kafka UserEventProducer
	log   *slog.Logger
	clock func() time.Time
}

// New 创建 Service。依赖缺失返回错误。
func New(opts Options) (*Service, error) {
	if opts.Store == nil {
		return nil, errors.New("conversation: Store 不能为 nil")
	}
	clock := opts.Clock
	if clock == nil {
		clock = time.Now
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	return &Service{store: opts.Store, pub: opts.Publisher, kafka: opts.Kafka, log: log, clock: clock}, nil
}

// Handle 是 logic.Server 的 SET_CONV_SETTINGS (500) 处理器：解码请求后调用 SetSettings。
// 成功时响应为空 body（返回 nil）。
func (s *Service) Handle(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb channelv1.SetConvSettingsReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	if err := s.SetSettings(ctx, req.UID, &pb); err != nil {
		return nil, err
	}
	return nil, nil
}

// SetSettings 更新置顶/免打扰设置。发生实际变化时写 conversation.settings
// 用户事件并异步推给本人所有在线设备；状态未变化时幂等成功且不产生事件。
func (s *Service) SetSettings(ctx context.Context, uid string, req *channelv1.SetConvSettingsReq) error {
	if s == nil {
		return errs.Wrap(errors.New("conversation: Service 未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if req == nil {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求不能为空")
	}
	if err := validateSettingsParams(uid, req); err != nil {
		return err
	}
	if err := s.checkMembership(ctx, uid, req.Cid); err != nil {
		return err
	}
	res, err := s.store.UpdateSettings(ctx, SettingsInput{
		UID:    uid,
		CID:    req.Cid,
		Pinned: req.Pinned,
		Muted:  req.Muted,
		Now:    s.now().UnixMilli(),
	})
	if err != nil {
		return wrapInternal(err)
	}
	if res != nil && res.Applied && res.Event != nil {
		s.publishAsync(ctx, uid, res.Event)
	}
	return nil
}

// checkMembership 校验会话存在且 uid 是当前可见成员。
func (s *Service) checkMembership(ctx context.Context, uid, cid string) error {
	ch, err := s.store.GetChannel(ctx, cid)
	if err != nil {
		return wrapInternal(err)
	}
	if ch == nil {
		return errs.ErrConvNotFound
	}
	conv, err := s.store.GetUserConversation(ctx, uid, cid)
	if err != nil {
		return wrapInternal(err)
	}
	if conv == nil || conv.LeftSeq > 0 {
		return errs.ErrNotMember
	}
	switch channelv1.ConvType(ch.Type) {
	case channelv1.ConvType_CONV_TYPE_SINGLE:
		if _, err := channel.SinglePeer(ch.Cid, uid); err != nil {
			return errs.ErrNotMember
		}
	case channelv1.ConvType_CONV_TYPE_GROUP:
		member, err := s.store.GetChannelMember(ctx, ch.Cid, uid)
		if err != nil {
			return wrapInternal(err)
		}
		if member == nil {
			return errs.ErrNotMember
		}
	case channelv1.ConvType_CONV_TYPE_SYSTEM:
		if ch.Cid != "n:"+uid {
			return errs.ErrNotMember
		}
	default:
		return errs.ErrNotMember
	}
	return nil
}

func (s *Service) now() time.Time {
	if s.clock != nil {
		return s.clock()
	}
	return time.Now()
}

// publishAsync 在后台把 conversation.settings 写入 Kafka（im.user.events）
// 并推给本人所有在线设备。不阻塞 ACK；投递失败由离线同步兜底。
func (s *Service) publishAsync(ctx context.Context, uid string, ev *eventv1.Event) {
	if s == nil || ev == nil || (s.pub == nil && s.kafka == nil) {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	base := context.WithoutCancel(ctx)
	go func() {
		pctx, cancel := context.WithTimeout(base, publishTimeout)
		defer cancel()
		if s.kafka != nil {
			if err := s.kafka.PublishUserEvent(pctx, uid, ev); err != nil {
				s.log.WarnContext(pctx, "Kafka 用户事件写入失败",
					"uid", uid, "cid", ev.GetCid(), "event_type", ev.GetType(), "err", err)
			}
		}
		if s.pub != nil {
			_ = s.pub.PublishEvent(pctx, []string{uid}, ev)
		}
	}()
}

func validateSettingsParams(uid string, req *channelv1.SetConvSettingsReq) error {
	if uid == "" {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 不能为空")
	}
	if req.Cid == "" {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "cid 不能为空")
	}
	if utf8.RuneCountInString(req.Cid) > maxCIDLen {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "cid 过长")
	}
	if hasControl(req.Cid) {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "cid 含非法字符")
	}
	return nil
}

func hasControl(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

// wrapInternal 把底层错误转为 10001，保留 context 错误以便上层映射 10004，
// 已有的 *errs.Error 原样保留。
func wrapInternal(err error) error {
	if err == nil {
		return nil
	}
	var ee *errs.Error
	if errors.As(err, &ee) {
		return err
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return errs.Wrap(err, commonv1.Code_CODE_INTERNAL_ERROR, "")
}
