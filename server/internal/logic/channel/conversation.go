package channel

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

const conversationPublishTimeout = 5 * time.Second

type EventPublisher interface {
	PublishEvent(ctx context.Context, recipients []string, event *eventv1.Event) error
}

type ChannelEventProducer interface {
	PublishChannelEvent(ctx context.Context, event *eventv1.Event) error
}

type ConversationOptions struct {
	DB        *sql.DB
	Single    *Service
	Publisher EventPublisher
	Kafka     ChannelEventProducer
	Logger    *slog.Logger
}

type ConversationService struct {
	db     *sql.DB
	single *Service
	pub    EventPublisher
	kafka  ChannelEventProducer
	log    *slog.Logger
}

func NewConversationService(opts ConversationOptions) (*ConversationService, error) {
	if opts.DB == nil || opts.Single == nil {
		return nil, errors.New("channel: 会话创建 DB/Single 不能为空")
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	return &ConversationService{db: opts.DB, single: opts.Single, pub: opts.Publisher, kafka: opts.Kafka, log: log}, nil
}

func (s *ConversationService) HandleCreateConversation(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb channelv1.CreateConversationReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return s.CreateConversation(ctx, req.UID, pb.PeerUid)
}

// CreateConversation 创建或恢复单聊，供 WS 501 与 REST 共用。
func (s *ConversationService) CreateConversation(ctx context.Context, uid, peerUID string) (*channelv1.Conversation, error) {
	if s == nil {
		return nil, errs.Wrap(errors.New("channel: 会话服务未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ValidateUID(uid); err != nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 非法")
	}
	if err := ValidateUID(peerUID); err != nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "peer_uid 非法")
	}
	if uid == peerUID {
		return nil, errs.New(commonv1.Code_CODE_CANNOT_SELF, "不能与自己创建单聊")
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, wrapConversationInternal(err)
	}
	defer func() { _ = tx.Rollback() }()
	result, err := s.single.CreateSingleWithEvent(ctx, tx, uid, peerUID, uid)
	if err != nil {
		return nil, wrapConversationInternal(err)
	}
	q := sqlcgen.New(tx)
	uc, err := q.GetUserConversation(ctx, sqlcgen.GetUserConversationParams{Uid: uid, Cid: result.CID})
	if err != nil {
		return nil, wrapConversationInternal(err)
	}
	ch := result.Channel
	resp := &channelv1.Conversation{
		Cid: ch.Cid, Type: channelv1.ConvType_CONV_TYPE_SINGLE, Name: ch.Name, Avatar: ch.Avatar,
		PeerUid: peerUID, Status: uint32(ch.Status), MemberCount: 2, MaxSeq: ch.MaxSeq,
		StartSeq: singleVisibleStart(ch.MinSeq, uc.JoinedSeq, uc.ClearSeq),
		MsgCount: ch.MsgCount, ReadSeq: uc.ReadSeq, ReadMsgIndex: uc.ReadMsgIndex,
		ClearSeq: uc.ClearSeq, Pinned: uc.Pinned != 0, PinnedAt: uc.PinnedAt, Muted: uc.Muted != 0,
	}
	if ch.MsgCount > uc.ReadMsgIndex {
		resp.UnreadCount = uint32(ch.MsgCount - uc.ReadMsgIndex)
	}
	if err := tx.Commit(); err != nil {
		return nil, wrapConversationInternal(err)
	}
	if result.Event != nil {
		s.publishEvent(ctx, result.Members[:], result.Event)
	}
	return resp, nil
}

func (s *ConversationService) publishEvent(ctx context.Context, recipients []string, event *eventv1.Event) {
	if (s.pub == nil && s.kafka == nil) || event == nil {
		return
	}
	base := context.WithoutCancel(ctx)
	go func() {
		fctx, cancel := context.WithTimeout(base, conversationPublishTimeout)
		defer cancel()
		if s.kafka != nil {
			if err := s.kafka.PublishChannelEvent(fctx, event); err != nil {
				s.log.WarnContext(fctx, "会话创建事件写 Kafka 失败", "cid", event.GetCid(), "err", err)
			}
		}
		if s.pub != nil {
			_ = s.pub.PublishEvent(fctx, recipients, event)
		}
	}()
}

func singleVisibleStart(minSeq, joinedSeq, clearSeq uint64) uint64 {
	start := minSeq
	if joinedSeq > start {
		start = joinedSeq
	}
	if clearSeq != ^uint64(0) && clearSeq+1 > start {
		start = clearSeq + 1
	}
	return start
}

func wrapConversationInternal(err error) error {
	var ee *errs.Error
	if errors.As(err, &ee) {
		return err
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return errs.Wrap(err, commonv1.Code_CODE_INTERNAL_ERROR, "")
}
