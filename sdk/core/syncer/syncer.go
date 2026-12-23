// Package syncer 实现用户事件、会话摘要与频道事件的增量同步。
package syncer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"sync"

	"google.golang.org/protobuf/proto"

	"github.com/xiaofeng/im/sdk/core/store"
	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
)

const (
	DefaultLargeGapThreshold = uint64(200)
	defaultMaxConcurrent     = 5
)

// Requester 是 protocol.Conn 的请求能力。
type Requester interface {
	Request(ctx context.Context, cmd framev1.Cmd, reqMsg, respMsg proto.Message) error
}

// Applier 在游标推进前应用事件；返回错误会停止同步并保留断点。
type Applier interface {
	ApplyUserEvent(ctx context.Context, ev *eventv1.Event) error
	ApplyChannelEvent(ctx context.Context, ev *eventv1.Event) error
}

type noopApplier struct{}

func (noopApplier) ApplyUserEvent(context.Context, *eventv1.Event) error    { return nil }
func (noopApplier) ApplyChannelEvent(context.Context, *eventv1.Event) error { return nil }

// Options 配置同步优先级和大空洞阈值。
type Options struct {
	OpenCIDs          []string
	MaxConcurrent     int
	LargeGapThreshold uint64
}

// Syncer 使用真实 Store 保存断点与摘要。
type Syncer struct {
	requester Requester
	store     *store.Store
	applier   Applier
	opts      Options

	locksMu sync.Mutex
	locks   map[string]*cidLock
}

type cidLock struct {
	mu   sync.Mutex
	refs int
}

// New 创建同步器。
func New(requester Requester, st *store.Store, applier Applier, opts Options) (*Syncer, error) {
	if requester == nil {
		return nil, errors.New("syncer: Requester 不能为 nil")
	}
	if st == nil {
		return nil, errors.New("syncer: Store 不能为 nil")
	}
	if applier == nil {
		applier = noopApplier{}
	}
	if opts.MaxConcurrent == 0 {
		opts.MaxConcurrent = defaultMaxConcurrent
	}
	if opts.MaxConcurrent < 0 {
		return nil, errors.New("syncer: MaxConcurrent 不能为负数")
	}
	if opts.LargeGapThreshold == 0 {
		opts.LargeGapThreshold = DefaultLargeGapThreshold
	}
	return &Syncer{requester: requester, store: st, applier: applier, opts: opts, locks: make(map[string]*cidLock)}, nil
}

// SyncAll 按 300 → 302 → 301 顺序恢复；用户事件截断时仅全量刷新会话摘要。
func (s *Syncer) SyncAll(ctx context.Context) error {
	truncated, err := s.SyncUserEvents(ctx)
	if err != nil {
		return err
	}
	if err := s.SyncConversations(ctx, truncated); err != nil {
		return err
	}
	return s.SyncChannels(ctx, s.opts.OpenCIDs)
}

// SyncUserEvents 按 user_seq 分页应用事件。truncated 时调用方应全量拉取会话摘要。
func (s *Syncer) SyncUserEvents(ctx context.Context) (bool, error) {
	seq, err := s.metaUint64("user_seq")
	if err != nil {
		return false, err
	}
	truncated := false
	for {
		resp := &syncv1.SyncUserEventsResp{}
		if err := s.requester.Request(ctx, framev1.Cmd_CMD_SYNC_USER_EVENTS,
			&syncv1.SyncUserEventsReq{SinceSeq: seq, Limit: 500}, resp); err != nil {
			return truncated, err
		}
		if resp.Truncated {
			truncated = true
			if resp.MinSeq > 0 && seq < resp.MinSeq-1 {
				seq = resp.MinSeq - 1
				if err := s.store.SetMeta(ctx, "user_seq", strconv.FormatUint(seq, 10)); err != nil {
					return truncated, err
				}
			}
		}
		progress := false
		for _, ev := range resp.Events {
			if ev == nil || ev.UserSeq <= seq {
				continue
			}
			if ev.UserSeq > seq+1 {
				return truncated, fmt.Errorf("syncer: 用户事件空洞 seq=%d current=%d", ev.UserSeq, seq)
			}
			if err := s.applier.ApplyUserEvent(ctx, ev); err != nil {
				return truncated, err
			}
			seq = ev.UserSeq
			progress = true
			if err := s.store.SetMeta(ctx, "user_seq", strconv.FormatUint(seq, 10)); err != nil {
				return truncated, err
			}
		}
		if resp.MaxSeq > seq && len(resp.Events) > 0 {
			seq = resp.MaxSeq
			progress = true
			if err := s.store.SetMeta(ctx, "user_seq", strconv.FormatUint(seq, 10)); err != nil {
				return truncated, err
			}
		}
		if !resp.HasMore {
			return truncated, nil
		}
		if !progress {
			return truncated, errors.New("syncer: 用户事件分页未推进")
		}
	}
}

// SyncConversations 分页覆盖会话摘要；full 仅表示 since_ts=0，不重置消息或频道游标。
func (s *Syncer) SyncConversations(ctx context.Context, full bool) error {
	since := int64(0)
	if !full {
		raw, err := s.store.Meta(ctx, "conv_sync_ts")
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if raw != "" {
			since, err = strconv.ParseInt(raw, 10, 64)
			if err != nil {
				return fmt.Errorf("syncer: 非法 conv_sync_ts: %w", err)
			}
		}
	}
	cursor := ""
	var syncTS int64
	for {
		resp := &syncv1.SyncConversationsResp{}
		if err := s.requester.Request(ctx, framev1.Cmd_CMD_SYNC_CONVERSATIONS,
			&syncv1.SyncConversationsReq{SinceTs: since, Cursor: cursor, Limit: 200}, resp); err != nil {
			return err
		}
		if syncTS == 0 {
			syncTS = resp.SyncTs
		}
		for _, pb := range resp.Conversations {
			if pb == nil {
				continue
			}
			if err := s.upsertConversation(ctx, pb); err != nil {
				return err
			}
		}
		if resp.NextCursor == "" {
			if syncTS > 0 {
				return s.store.SetMeta(ctx, "conv_sync_ts", strconv.FormatInt(syncTS, 10))
			}
			return nil
		}
		if resp.NextCursor == cursor {
			return errors.New("syncer: 会话分页游标未推进")
		}
		cursor = resp.NextCursor
	}
}

// SaveConversation 将服务端会话摘要保存到本地。
func (s *Syncer) SaveConversation(ctx context.Context, pb *channelv1.Conversation) error {
	return s.upsertConversation(ctx, pb)
}

// SaveMessages 将服务端消息当前状态批量保存到本地。
func (s *Syncer) SaveMessages(ctx context.Context, messages []*messagev1.Message) error {
	return s.insertProtoMessages(ctx, messages)
}

func (s *Syncer) upsertConversation(ctx context.Context, pb *channelv1.Conversation) error {
	local := &store.Conversation{
		CID: pb.Cid, Type: int(pb.Type), Name: pb.Name, Avatar: pb.Avatar, PeerUID: pb.PeerUid,
		Status: int(pb.Status), OwnerUID: pb.OwnerUid, MemberCount: int(pb.MemberCount),
		MuteAll: pb.MuteAll, InviteMode: int(pb.InviteMode), Notice: pb.Notice, Extra: pb.Extra,
		MyRole: int(pb.MyRole), MyMutedUntil: pb.MyMutedUntil, Left: pb.Left,
		MaxSeq: pb.MaxSeq, StartSeq: pb.StartSeq, MsgCount: pb.MsgCount,
		ReadSeq: pb.ReadSeq, ReadMsgIndex: pb.ReadMsgIndex, PeerReadSeq: pb.PeerReadSeq,
		ClearSeq: pb.ClearSeq, Pinned: pb.Pinned, PinnedAt: pb.PinnedAt, Muted: pb.Muted,
		LastMsgAt: pb.LastMsgAt, UpdatedAt: pb.LastMsgAt,
	}
	if pb.StartSeq > 0 {
		local.SyncedSeq = pb.StartSeq - 1
	}
	if pb.LastMsg != nil {
		local.LastMsgSeq = pb.LastMsg.Seq
	}
	if err := s.store.UpsertConversation(ctx, local); err != nil {
		return err
	}
	if pb.LastMsg != nil {
		return s.insertProtoMessages(ctx, []*messagev1.Message{pb.LastMsg})
	}
	return nil
}

func (s *Syncer) metaUint64(key string) (uint64, error) {
	raw, err := s.store.Meta(context.Background(), key)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		return 0, err
	}
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("syncer: 非法 %s: %w", key, err)
	}
	return value, nil
}

func (s *Syncer) lockCID(cid string) func() {
	s.locksMu.Lock()
	lock := s.locks[cid]
	if lock == nil {
		lock = &cidLock{}
		s.locks[cid] = lock
	}
	lock.refs++
	s.locksMu.Unlock()
	lock.mu.Lock()
	return func() {
		lock.mu.Unlock()
		s.locksMu.Lock()
		lock.refs--
		if lock.refs == 0 {
			delete(s.locks, cid)
		}
		s.locksMu.Unlock()
	}
}
