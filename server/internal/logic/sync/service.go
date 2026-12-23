// Package sync 实现客户端离线恢复/多端同步的四个查询命令（P3-7 起）：
//
//	SYNC_USER_EVENTS (300)    按 user_seq 拉取用户事件
//	SYNC_CHANNEL_EVENTS (301) 按 channel_seq 拉取会话事件（成员可见区间）
//	SYNC_CONVERSATIONS (302)  增量拉取会话摘要（置顶 → 最后消息时间排序分页）
//	GET_MESSAGES (304)        按 seq 拉取当前消息，过滤本人隐藏与 clear_seq 前历史
//
// # 分页与游标
//
// 事件分页采用「请求游标 + 返回页最大 seq」：
//   - events 按 seq 升序返回，最多 limit 条（默认/上限 500）；
//   - has_more 表示还有更多事件，此时 max_seq 为本次返回的最后一个事件 seq，
//     客户端下一次把它作为 since_seq / after_seq 继续拉取；
//   - 没有返回事件时 max_seq 回显请求游标，保证客户端游标不回退；
//   - 截断判定严格按 docs/design/protocol.md §9.3：
//     truncated = min_seq > since_seq + 1（用户事件）
//     truncated = start_seq > after_seq + 1（会话事件）
//     新用户 since_seq=0、min_seq=1 不会误判为截断。
//
// 会话事件只返回本人可见区间：
//
//	start_seq = max(channels.min_seq, user_conversations.joined_seq, clear_seq + 1)
//	end_seq   = left_seq > 0 ? left_seq : channels.max_seq
//
// 已退出的会话（left_seq > 0）返回空列表 + has_more=false（退出由用户事件 204 告知）。
// 隐藏消息不在 301 中过滤，避免破坏 seq 连续性。
//
// 会话增量同步（302）：
//   - since_ts=0 为全量；since_ts>0 时回看 5 分钟（阈值 since_ts - 300000），
//     可能返回重复会话，客户端覆盖更新即可；
//   - 列表顺序（P3-11）：置顶在前（pinned DESC），置顶内部按 pinned_at DESC，
//     非置顶按最后活跃时间 DESC（GREATEST(last_msg_at, channel.created_at)，
//     空会话退化为按创建时间），最后按 cid DESC 保证稳定；
//   - 游标为对四元组 (pinned, pinned_at, 活跃时间, cid) 的 Base64URL(JSON)
//     编码，对客户端不透明；空游标表示第一页；取 limit+1 判断 has_more，
//     next_cursor 为本次最后一条的编码游标；
//   - sync_ts 在本轮请求开始时取服务端时间并作为响应返回，客户端下次增量同步
//     以它作为 since_ts（配合 5 分钟回看，跨页期间的新变更不会永久漏掉）；
//   - 每个 Conversation 实时计算 start_seq / unread_count / peer_read_seq，
//     并按 last_msg_seq 填充 last_msg 当前状态（seq < start_seq 时为空）。
package sync

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/internal/logic/channeltype"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

const (
	maxCIDLen      = 140
	maxEventLimit  = 500
	maxConvLimit   = 200
	lookbackMs     = 5 * 60 * 1000 // 会话增量同步回看 5 分钟
	defaultMinSeq  = 1
	convTypeSingle = int8(channelv1.ConvType_CONV_TYPE_SINGLE)
	convTypeGroup  = int8(channelv1.ConvType_CONV_TYPE_GROUP)
)

type TypeProvider interface {
	ByConvType(channelv1.ConvType) (channeltype.Type, bool)
}

// Options 是 New 的参数。Store 必填。
type Options struct {
	Store Store
	Types TypeProvider
	// Clock 注入时钟（sync_ts），仅供测试；默认 time.Now。
	Clock func() time.Time
}

// Service 是同步接口的业务实现。除可注入的时钟外无状态，并发安全。
type Service struct {
	store Store
	types TypeProvider
	now   func() time.Time
}

// New 创建 Service。Store 为 nil 返回错误。
func New(opts Options) (*Service, error) {
	if opts.Store == nil {
		return nil, errors.New("sync: Store 不能为 nil")
	}
	clock := opts.Clock
	if clock == nil {
		clock = time.Now
	}
	return &Service{store: opts.Store, types: opts.Types, now: clock}, nil
}

// HandleSyncUserEvents 是 logic.Server 的 SYNC_USER_EVENTS (300) 处理器。
func (s *Service) HandleSyncUserEvents(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb syncv1.SyncUserEventsReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return s.SyncUserEvents(ctx, req.UID, &pb)
}

// HandleSyncChannelEvents 是 logic.Server 的 SYNC_CHANNEL_EVENTS (301) 处理器。
func (s *Service) HandleSyncChannelEvents(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb syncv1.SyncChannelEventsReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return s.SyncChannelEvents(ctx, req.UID, &pb)
}

// HandleSyncConversations 是 logic.Server 的 SYNC_CONVERSATIONS (302) 处理器。
func (s *Service) HandleSyncConversations(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb syncv1.SyncConversationsReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return s.SyncConversations(ctx, req.UID, &pb)
}

// SyncUserEvents 拉取用户事件（cmd 300）。
func (s *Service) SyncUserEvents(ctx context.Context, uid string, req *syncv1.SyncUserEventsReq) (*syncv1.SyncUserEventsResp, error) {
	if s == nil {
		return nil, errs.Wrap(errors.New("sync: Service 未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求不能为空")
	}
	if uid == "" {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 不能为空")
	}
	limit := clampLimit(req.Limit, maxEventLimit)

	seqRow, err := s.store.UserSeq(ctx, uid)
	if err != nil {
		return nil, wrapInternal(err)
	}
	minSeq := uint64(defaultMinSeq)
	var maxSeq uint64
	if seqRow != nil {
		minSeq = seqRow.MinSeq
		maxSeq = seqRow.MaxSeq
	}
	truncated := isTruncated(minSeq, req.SinceSeq)
	resp := &syncv1.SyncUserEventsResp{
		MaxSeq:    req.SinceSeq,
		Truncated: truncated,
		MinSeq:    minSeq,
	}

	from, ok := nextSeq(req.SinceSeq)
	if !ok {
		return resp, nil
	}
	if from < minSeq {
		from = minSeq
	}
	if from > maxSeq {
		return resp, nil
	}
	rows, err := s.store.ListUserEvents(ctx, uid, from, maxSeq, limit+1)
	if err != nil {
		return nil, wrapInternal(err)
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	events := make([]*eventv1.Event, 0, len(rows))
	for _, row := range rows {
		var ev eventv1.Event
		if err := proto.Unmarshal(row.Payload, &ev); err != nil {
			return nil, wrapInternal(fmt.Errorf("sync: 解析用户事件 %s#%d: %w", uid, row.Seq, err))
		}
		events = append(events, &ev)
	}
	if len(rows) > 0 {
		resp.MaxSeq = rows[len(rows)-1].Seq
	}
	resp.Events = events
	resp.HasMore = hasMore
	return resp, nil
}

// SyncChannelEvents 拉取会话事件（cmd 301）。
func (s *Service) SyncChannelEvents(ctx context.Context, uid string, req *syncv1.SyncChannelEventsReq) (*syncv1.SyncChannelEventsResp, error) {
	if s == nil {
		return nil, errs.Wrap(errors.New("sync: Service 未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求不能为空")
	}
	if uid == "" {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 不能为空")
	}
	if err := validateCID(req.Cid); err != nil {
		return nil, err
	}
	limit := clampLimit(req.Limit, maxEventLimit)

	ch, err := s.store.Channel(ctx, req.Cid)
	if err != nil {
		return nil, wrapInternal(err)
	}
	if ch == nil {
		return nil, errs.ErrConvNotFound
	}
	uc, err := s.store.UserConversation(ctx, uid, req.Cid)
	if err != nil {
		return nil, wrapInternal(err)
	}
	if uc == nil {
		return nil, errs.ErrNotMember
	}

	startSeq := visibleStart(ch.MinSeq, uc.JoinedSeq, uc.ClearSeq)
	truncated := isTruncated(startSeq, req.AfterSeq)
	resp := &syncv1.SyncChannelEventsResp{
		MaxSeq:    req.AfterSeq,
		Truncated: truncated,
		StartSeq:  startSeq,
	}
	// 已退出：不再下发会话事件（退出事实由用户事件 204 告知）。
	if uc.LeftSeq > 0 {
		return resp, nil
	}

	from, ok := nextSeq(req.AfterSeq)
	if !ok {
		return resp, nil
	}
	if from < startSeq {
		from = startSeq
	}
	if from > ch.MaxSeq {
		return resp, nil
	}
	rows, err := s.store.ListChannelEvents(ctx, req.Cid, from, ch.MaxSeq, limit+1)
	if err != nil {
		return nil, wrapInternal(err)
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	events := make([]*eventv1.Event, 0, len(rows))
	for _, row := range rows {
		var ev eventv1.Event
		if err := proto.Unmarshal(row.Payload, &ev); err != nil {
			return nil, wrapInternal(fmt.Errorf("sync: 解析会话事件 %s#%d: %w", req.Cid, row.Seq, err))
		}
		events = append(events, &ev)
	}
	if len(rows) > 0 {
		resp.MaxSeq = rows[len(rows)-1].Seq
	}
	resp.Events = events
	resp.HasMore = hasMore
	return resp, nil
}

// SyncConversations 增量拉取会话摘要（cmd 302）。
func (s *Service) SyncConversations(ctx context.Context, uid string, req *syncv1.SyncConversationsReq) (*syncv1.SyncConversationsResp, error) {
	if s == nil {
		return nil, errs.Wrap(errors.New("sync: Service 未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求不能为空")
	}
	if uid == "" {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 不能为空")
	}
	limit := clampLimit(req.Limit, maxConvLimit)

	// sync_ts 在查询/分页前取一次，作为本轮响应的服务端时间基准。
	syncTs := s.now().UnixMilli()
	threshold := int64(-1) // since_ts<=0：全量，不做时间过滤
	if req.SinceTs > 0 {
		threshold = req.SinceTs - lookbackMs
	}

	var cursor *ConvCursor
	if req.Cursor != "" {
		c, err := decodeConvCursor(req.Cursor)
		if err != nil {
			return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "游标非法")
		}
		cursor = &c
	}

	rows, err := s.store.ListConversations(ctx, uid, threshold, cursor, limit+1)
	if err != nil {
		return nil, wrapInternal(err)
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	nextCursor := ""
	if hasMore && len(rows) > 0 {
		nextCursor = encodeConvCursor(convCursorFromRow(&rows[len(rows)-1]))
	}

	convs := make([]*channelv1.Conversation, 0, len(rows))
	for i := range rows {
		conv, err := s.buildConversation(ctx, uid, &rows[i])
		if err != nil {
			return nil, wrapInternal(err)
		}
		convs = append(convs, conv)
	}
	return &syncv1.SyncConversationsResp{
		Conversations: convs,
		NextCursor:    nextCursor,
		SyncTs:        syncTs,
	}, nil
}

func (s *Service) buildConversation(ctx context.Context, uid string, row *sqlcgen.ListUserConversationsSinceRow) (*channelv1.Conversation, error) {
	startSeq := visibleStart(row.MinSeq, row.JoinedSeq, row.ClearSeq)
	var unread uint32
	if row.MsgCount > row.ReadMsgIndex {
		diff := row.MsgCount - row.ReadMsgIndex
		if diff > math.MaxUint32 {
			unread = math.MaxUint32
		} else {
			unread = uint32(diff)
		}
	}
	if row.Type == convTypeGroup && s.types != nil {
		if typ, ok := s.types.ByConvType(channelv1.ConvType_CONV_TYPE_GROUP); ok && typ.FullPushThreshold > 0 && row.MemberCount > int32(typ.FullPushThreshold) {
			unread = 0
		}
	}
	conv := &channelv1.Conversation{
		Cid:          row.Cid,
		Type:         channelv1.ConvType(row.Type),
		Name:         row.Name,
		Avatar:       row.Avatar,
		PeerUid:      row.PeerUid,
		Status:       uint32(row.Status),
		OwnerUid:     row.OwnerUid,
		MemberCount:  uint32(row.MemberCount),
		MuteAll:      row.MuteAll != 0,
		InviteMode:   uint32(row.InviteMode),
		Notice:       row.Notice,
		Extra:        nullStringBytes(row.Extra),
		MaxSeq:       row.MaxSeq,
		StartSeq:     startSeq,
		MsgCount:     row.MsgCount,
		ReadSeq:      row.ReadSeq,
		ReadMsgIndex: row.ReadMsgIndex,
		UnreadCount:  unread,
		ClearSeq:     row.ClearSeq,
		Pinned:       row.Pinned != 0,
		PinnedAt:     row.PinnedAt,
		Muted:        row.Muted != 0,
		LastMsgAt:    row.LastMsgAt,
	}

	// 单聊：对方已读位置。
	if row.Type == convTypeSingle && row.PeerUid != "" {
		peer, err := s.store.PeerReadSeq(ctx, row.PeerUid, row.Cid)
		if err != nil {
			return nil, fmt.Errorf("sync: 查询对方已读: %w", err)
		}
		conv.PeerReadSeq = peer
	}
	// 群聊：本人在群里的角色与禁言到期时间。
	if row.Type == convTypeGroup {
		member, err := s.store.ChannelMember(ctx, row.Cid, uid)
		if err != nil {
			return nil, fmt.Errorf("sync: 查询群成员信息: %w", err)
		}
		if member != nil {
			conv.MyRole = uint32(member.Role)
			conv.MyMutedUntil = member.MutedUntil
		}
	}
	// 最后一条消息当前状态：seq < start_seq（已被清理/清空/入群前）时为空。
	if row.LastMsgSeq > 0 && row.LastMsgSeq >= startSeq {
		msg, err := s.store.MessageBySeq(ctx, row.Cid, row.LastMsgSeq)
		if err != nil {
			return nil, fmt.Errorf("sync: 查询最后一条消息: %w", err)
		}
		if msg != nil {
			conv.LastMsg = messageFromDB(msg)
		}
	}
	return conv, nil
}

func messageFromDB(m *sqlcgen.Message) *messagev1.Message {
	var content []byte
	if m.Content.Valid {
		content = []byte(m.Content.String)
	}
	return &messagev1.Message{
		Cid:         m.Cid,
		Seq:         m.Seq,
		MsgId:       m.MsgID,
		ClientMsgId: m.ClientMsgID,
		SenderUid:   m.SenderUid,
		Type:        messagev1.MsgType(m.Type),
		Content:     content,
		Status:      messagev1.MsgStatus(m.Status),
		Version:     uint32(m.Version),
		EditedAt:    m.EditedAt,
		MsgIndex:    m.MsgIndex,
		CreatedAt:   m.CreatedAt,
	}
}

// ConvCursor 是会话列表分页游标对应的排序键：
// (Pinned, PinnedAt, SortAt, Cid) 按降序排序，游标指向本次页内最后一条，
// 下一页返回排序键严格小于它的记录。对客户端不透明（Base64URL JSON）。
type ConvCursor struct {
	Pinned   int8
	PinnedAt int64
	SortAt   int64
	Cid      string
}

type convCursorWire struct {
	Pinned   int8   `json:"p"`
	PinnedAt int64  `json:"pa"`
	SortAt   int64  `json:"sa"`
	Cid      string `json:"c"`
}

// sortAtForRow 返回会话排序用的活跃时间：max(last_msg_at, channel.created_at)。
// 空会话（last_msg_at=0）退化为按频道创建时间排序。
func sortAtForRow(row *sqlcgen.ListUserConversationsSinceRow) int64 {
	if row.LastMsgAt > row.ChannelCreatedAt {
		return row.LastMsgAt
	}
	return row.ChannelCreatedAt
}

func convCursorFromRow(row *sqlcgen.ListUserConversationsSinceRow) ConvCursor {
	pinned := int8(0)
	if row.Pinned != 0 {
		pinned = 1
	}
	return ConvCursor{
		Pinned:   pinned,
		PinnedAt: row.PinnedAt,
		SortAt:   sortAtForRow(row),
		Cid:      row.Cid,
	}
}

func encodeConvCursor(c ConvCursor) string {
	raw, _ := json.Marshal(convCursorWire{
		Pinned: c.Pinned, PinnedAt: c.PinnedAt, SortAt: c.SortAt, Cid: c.Cid,
	})
	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeConvCursor(s string) (ConvCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return ConvCursor{}, fmt.Errorf("解码游标: %w", err)
	}
	var w convCursorWire
	if err := json.Unmarshal(raw, &w); err != nil {
		return ConvCursor{}, fmt.Errorf("解析游标: %w", err)
	}
	if w.Cid == "" {
		return ConvCursor{}, errors.New("游标缺少 cid")
	}
	if w.Pinned != 0 && w.Pinned != 1 {
		return ConvCursor{}, fmt.Errorf("游标 pinned 非法: %d", w.Pinned)
	}
	return ConvCursor{Pinned: w.Pinned, PinnedAt: w.PinnedAt, SortAt: w.SortAt, Cid: w.Cid}, nil
}

func clampLimit(v, max uint32) int {
	if v == 0 || v > max {
		return int(max)
	}
	return int(v)
}

// nextSeq 返回 seq+1；seq 已是 uint64 最大值时返回 false（避免回绕）。
func nextSeq(seq uint64) (uint64, bool) {
	if seq == math.MaxUint64 {
		return 0, false
	}
	return seq + 1, true
}

// visibleStart 计算本人可见起点：max(channels.min_seq, joined_seq, clear_seq + 1)。
func visibleStart(minSeq, joinedSeq, clearSeq uint64) uint64 {
	start := minSeq
	if joinedSeq > start {
		start = joinedSeq
	}
	clearNext := clearSeq
	if clearNext < math.MaxUint64 {
		clearNext++
	} else {
		clearNext = math.MaxUint64
	}
	if clearNext > start {
		start = clearNext
	}
	return start
}

// isTruncated 判断是否需要截断：start > cursor + 1（无溢出实现）。
func isTruncated(start, cursor uint64) bool {
	return start > cursor && start-cursor > 1
}

func validateCID(cid string) error {
	if cid == "" {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "cid 不能为空")
	}
	if utf8.RuneCountInString(cid) > maxCIDLen {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "cid 过长")
	}
	for i := 0; i < len(cid); i++ {
		if cid[i] < 0x20 || cid[i] == 0x7f {
			return errs.New(commonv1.Code_CODE_INVALID_PARAM, "cid 含非法字符")
		}
	}
	return nil
}

func nullStringBytes(s sql.NullString) []byte {
	if !s.Valid {
		return nil
	}
	return []byte(s.String)
}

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
