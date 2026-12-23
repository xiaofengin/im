// Package read 实现已读上报（MARK_READ，cmd 205）与未读计算所需的状态推进（P3-9）。
//
// # 流程
//
//  1. 参数与成员校验：会话存在（30001）、当前用户是会话成员且未退出（30002）；
//  2. 已读位置钳制到 channels.max_seq 后，通过 PendingStore（Redis Hash
//     read:pending:{uid}，field=cid）在 1 秒窗口内合并多次上报，取最大值；
//  3. 首次上报时启动一个 1 秒定时器，窗口到期后把待写位置落库：
//     - 事务内 FOR UPDATE 锁定 user_conversations，按 GREATEST 只前进不回退；
//     - seq 映射为 read_msg_index（读到末尾取 msg_count，否则取最近一条
//     消息的 msg_index），使未读数 = msg_count - read_msg_index 归零或减小；
//     - seqgen 分配 user_seq，写 conversation.read（201）用户事件；
//  4. 落库成功后在线推送：
//     - conversation.read（201）推给本人所有在线设备（多端同步已读状态）；
//     - 单聊且频道类型启用 read_receipts 时，peer.read（301）瞬时事件推给
//     对方在线设备；离线对方通过 SYNC_CONVERSATIONS 的 peer_read_seq 补齐。
//
// Redis 只承担合并写缓冲：读写失败时直接回退为同步落库；投递失败不影响
// 已读状态（客户端可靠 SYNC_USER_EVENTS / SYNC_CONVERSATIONS 补齐）。
// 服务关闭时停止定时器并把仍在等待窗口的已读同步刷盘。
package read

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/internal/logic/channel"
	"github.com/xiaofeng/im/server/internal/logic/channeltype"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

const (
	maxCIDLen = 140
	// DefaultWindow 是已读合并写的默认窗口：1 秒内同一 (uid, cid) 的多次
	// 上报只落库一次。
	DefaultWindow = time.Second
	// publishTimeout 是异步在线推送的总超时。
	publishTimeout = 5 * time.Second
	// flushTimeout 是后台落库单次尝试的超时。
	flushTimeout = 10 * time.Second
)

// TypeProvider 按 ConvType 查询频道类型配置（*channeltype.Registry 满足）。
type TypeProvider interface {
	ByConvType(ct channelv1.ConvType) (channeltype.Type, bool)
}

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

// Options 是 New 的参数。Store、Pending、Types 必填。
type Options struct {
	Store   Store
	Pending PendingStore
	Types   TypeProvider
	// Publisher 是异步在线投递（fanout），可为 nil。
	Publisher EventPublisher
	// Kafka 是异步 Kafka 生产（im.user.events），可为 nil。
	Kafka UserEventProducer
	// Logger 可为 nil。
	Logger *slog.Logger
	// Clock 注入时钟，仅供测试；默认 time.Now。
	Clock func() time.Time
	// Window 是合并写窗口，默认 DefaultWindow（1s）；仅供测试/调优覆盖。
	Window time.Duration
}

type pendingKey struct {
	uid string
	cid string
}

// Service 是已读业务逻辑。并发安全。
type Service struct {
	store   Store
	pending PendingStore
	types   TypeProvider
	pub     EventPublisher
	kafka   UserEventProducer
	log     *slog.Logger
	clock   func() time.Time
	window  time.Duration

	mu         sync.Mutex
	closed     bool
	timers     map[pendingKey]*time.Timer
	inflightWG sync.WaitGroup
}

// New 创建 Service。依赖缺失返回错误。
func New(opts Options) (*Service, error) {
	if opts.Store == nil {
		return nil, errors.New("read: Store 不能为 nil")
	}
	if opts.Pending == nil {
		return nil, errors.New("read: PendingStore 不能为 nil")
	}
	if opts.Types == nil {
		return nil, errors.New("read: TypeProvider 不能为 nil")
	}
	clock := opts.Clock
	if clock == nil {
		clock = time.Now
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	window := opts.Window
	if window <= 0 {
		window = DefaultWindow
	}
	return &Service{
		store:   opts.Store,
		pending: opts.Pending,
		types:   opts.Types,
		pub:     opts.Publisher,
		kafka:   opts.Kafka,
		log:     log,
		clock:   clock,
		window:  window,
		timers:  make(map[pendingKey]*time.Timer),
	}, nil
}

// Handle 是 logic.Server 的 MARK_READ 处理器：解码请求后调用 MarkRead。
func (s *Service) Handle(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb messagev1.MarkReadReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return s.MarkRead(ctx, req.UID, &pb)
}

// MarkRead 处理一次已读上报：校验、合并进待写缓冲并返回合并后的已读位置。
// 实际落库和事件推送在 1 秒窗口到期后异步完成。
func (s *Service) MarkRead(ctx context.Context, uid string, req *messagev1.MarkReadReq) (*messagev1.MarkReadResp, error) {
	if s == nil {
		return nil, errs.Wrap(errors.New("read: Service 未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求不能为空")
	}
	if err := validateMarkReadParams(uid, req); err != nil {
		return nil, err
	}

	ch, conv, err := s.checkConversation(ctx, uid, req.Cid)
	if err != nil {
		return nil, err
	}

	seq := req.Seq
	if seq > ch.MaxSeq {
		seq = ch.MaxSeq
	}
	if seq == 0 {
		// 会话里还没有任何事件（或 seq 被钳制到 0）：没有可推进的位置。
		return &messagev1.MarkReadResp{Cid: req.Cid, ReadSeq: conv.ReadSeq}, nil
	}

	merged, mergeErr := s.pending.Merge(ctx, uid, req.Cid, seq)
	if mergeErr != nil {
		// Redis 是整个系统里可丢失的缓存：退回同步落库，保证已读不丢。
		s.log.WarnContext(ctx, "合并待写已读失败，改为直接写入", "uid", uid, "cid", req.Cid, "err", mergeErr)
		res, err := s.store.MarkRead(ctx, MarkReadInput{
			UID: uid,
			CID: req.Cid,
			Seq: seq,
			Now: s.now().UnixMilli(),
		})
		if err != nil {
			return nil, wrapInternal(err)
		}
		if res != nil {
			if res.Applied {
				s.publishAsync(ctx, uid, req.Cid, res)
			}
			return &messagev1.MarkReadResp{Cid: req.Cid, ReadSeq: maxReadSeq(res.ReadSeq, conv.ReadSeq)}, nil
		}
		return &messagev1.MarkReadResp{Cid: req.Cid, ReadSeq: conv.ReadSeq}, nil
	}

	readSeq := merged
	if conv.ReadSeq > readSeq {
		readSeq = conv.ReadSeq
	}
	if merged > conv.ReadSeq || (merged == conv.ReadSeq && conv.ReadMsgIndex < ch.MsgCount) {
		s.schedule(uid, req.Cid)
	}
	return &messagev1.MarkReadResp{Cid: req.Cid, ReadSeq: readSeq}, nil
}

// checkConversation 校验会话存在且 uid 是当前可见成员，返回会话与用户关系行。
func (s *Service) checkConversation(ctx context.Context, uid, cid string) (*sqlcgen.Channel, *sqlcgen.UserConversation, error) {
	ch, err := s.store.GetChannel(ctx, cid)
	if err != nil {
		return nil, nil, wrapInternal(err)
	}
	if ch == nil {
		return nil, nil, errs.ErrConvNotFound
	}
	conv, err := s.store.GetUserConversation(ctx, uid, cid)
	if err != nil {
		return nil, nil, wrapInternal(err)
	}
	if conv == nil || conv.LeftSeq > 0 {
		return nil, nil, errs.ErrNotMember
	}
	switch channelv1.ConvType(ch.Type) {
	case channelv1.ConvType_CONV_TYPE_SINGLE:
		if _, err := channel.SinglePeer(ch.Cid, uid); err != nil {
			return nil, nil, errs.ErrNotMember
		}
	case channelv1.ConvType_CONV_TYPE_GROUP:
		member, err := s.store.GetChannelMember(ctx, ch.Cid, uid)
		if err != nil {
			return nil, nil, wrapInternal(err)
		}
		if member == nil {
			return nil, nil, errs.ErrNotMember
		}
	case channelv1.ConvType_CONV_TYPE_SYSTEM:
		if ch.Cid != "n:"+uid {
			return nil, nil, errs.ErrNotMember
		}
	default:
		return nil, nil, errs.ErrNotMember
	}
	return ch, conv, nil
}

func (s *Service) now() time.Time {
	if s.clock != nil {
		return s.clock()
	}
	return time.Now()
}

// schedule 在窗口到期后触发该 (uid, cid) 的落库。窗口内已有定时器时复用
// （固定窗口：从首次上报起最多 1 秒落库一次）。
func (s *Service) schedule(uid, cid string) {
	k := pendingKey{uid: uid, cid: cid}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	if _, ok := s.timers[k]; ok {
		return
	}
	s.timers[k] = time.AfterFunc(s.window, func() { s.fire(k) })
}

// fire 是窗口定时器回调：移除定时器、执行落库，失败时在窗口后重试。
func (s *Service) fire(k pendingKey) {
	s.mu.Lock()
	delete(s.timers, k)
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.inflightWG.Add(1)
	s.mu.Unlock()
	defer s.inflightWG.Done()

	ctx, cancel := context.WithTimeout(context.Background(), flushTimeout)
	defer cancel()
	if err := s.flushPending(ctx, k.uid, k.cid); err != nil {
		s.log.WarnContext(ctx, "已读落库失败，将在下个窗口重试", "uid", k.uid, "cid", k.cid, "err", err)
		s.mu.Lock()
		if !s.closed {
			if _, ok := s.timers[k]; !ok {
				s.timers[k] = time.AfterFunc(s.window, func() { s.fire(k) })
			}
		}
		s.mu.Unlock()
	}
}

// flushPending 把缓冲中的最大已读位置写入 MySQL 并推送事件。
func (s *Service) flushPending(ctx context.Context, uid, cid string) error {
	seq, ok, err := s.pending.Get(ctx, uid, cid)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	res, err := s.store.MarkRead(ctx, MarkReadInput{
		UID: uid,
		CID: cid,
		Seq: seq,
		Now: s.now().UnixMilli(),
	})
	if err != nil {
		return err
	}
	// 只清理仍然等于本次快照值的字段；清理期间新上报的更大值留给下个窗口。
	if err := s.pending.CompareAndDelete(ctx, uid, cid, seq); err != nil {
		s.log.WarnContext(ctx, "清理待写已读失败", "uid", uid, "cid", cid, "seq", seq, "err", err)
	}
	if res != nil && res.Applied {
		s.publishAsync(ctx, uid, cid, res)
	}
	return nil
}

// publishAsync 在后台把 conversation.read 写入 Kafka（im.user.events）、推给
// 本人所有在线设备，并（单聊且开启已读回执时）把 peer.read 推给对方在线设备。
// 不阻塞落库流程。
func (s *Service) publishAsync(ctx context.Context, uid, cid string, res *MarkReadResult) {
	if s == nil || res == nil || !res.Applied || res.Event == nil || (s.pub == nil && s.kafka == nil) {
		return
	}
	var peerUID string
	var peerEvent *eventv1.Event
	if s.pub != nil {
		peerUID, peerEvent = s.buildPeerRead(cid, uid, res)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	base := context.WithoutCancel(ctx)

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.inflightWG.Add(1)
	s.mu.Unlock()

	go func() {
		defer s.inflightWG.Done()
		pctx, cancel := context.WithTimeout(base, publishTimeout)
		defer cancel()
		if s.kafka != nil {
			if err := s.kafka.PublishUserEvent(pctx, uid, res.Event); err != nil {
				s.log.WarnContext(pctx, "Kafka 用户事件写入失败",
					"uid", uid, "cid", cid, "event_type", res.Event.GetType(), "err", err)
			}
		}
		if s.pub == nil {
			return
		}
		_ = s.pub.PublishEvent(pctx, []string{uid}, res.Event)
		if peerEvent != nil {
			_ = s.pub.PublishEvent(pctx, []string{peerUID}, peerEvent)
		}
	}()
}

func (s *Service) buildPeerRead(cid, readerUID string, res *MarkReadResult) (string, *eventv1.Event) {
	if res.ConvType != channelv1.ConvType_CONV_TYPE_SINGLE {
		return "", nil
	}
	if s.types != nil {
		typ, ok := s.types.ByConvType(channelv1.ConvType_CONV_TYPE_SINGLE)
		if !ok || !typ.ReadReceipts {
			return "", nil
		}
	}
	peer, err := channel.SinglePeer(cid, readerUID)
	if err != nil {
		return "", nil
	}
	ev := &eventv1.Event{
		Type:        eventv1.EventType_EVENT_PEER_READ,
		Cid:         cid,
		OperatorUid: readerUID,
		CreatedAt:   res.Event.CreatedAt,
		Payload: &eventv1.Event_PeerRead{PeerRead: &eventv1.PeerRead{
			Cid:     cid,
			Uid:     readerUID,
			ReadSeq: res.ReadSeq,
		}},
	}
	return peer, ev
}

// Close 停止定时器，等待进行中的落库/推送结束，并把仍在窗口内的待写已读
// 用 ctx 同步刷盘。可重复调用。关闭期间不再发起新的在线推送。
func (s *Service) Close(ctx context.Context) error {
	if s == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	keys := make([]pendingKey, 0, len(s.timers))
	for k, t := range s.timers {
		t.Stop()
		delete(s.timers, k)
		keys = append(keys, k)
	}
	s.mu.Unlock()

	s.inflightWG.Wait()
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].uid != keys[j].uid {
			return keys[i].uid < keys[j].uid
		}
		return keys[i].cid < keys[j].cid
	})
	var errsList []error
	for _, k := range keys {
		if err := s.flushPending(ctx, k.uid, k.cid); err != nil {
			errsList = append(errsList, fmt.Errorf("read: 关闭时刷写已读(%s, %s): %w", k.uid, k.cid, err))
		}
	}
	return errors.Join(errsList...)
}

func validateMarkReadParams(uid string, req *messagev1.MarkReadReq) error {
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
	if req.Seq == 0 {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "seq 必须大于 0")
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

func maxReadSeq(a, b uint64) uint64 {
	if a > b {
		return a
	}
	return b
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
