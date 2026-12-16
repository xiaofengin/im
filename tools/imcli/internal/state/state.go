// Package state 是 imcli 的本地同步状态（临时版的「本地 SQLite」替身）。
//
// 持久化内容与协议恢复流程对应：
//   - user_seq：已连续应用到的用户事件 seq；再次同步从 (user_seq, +∞) 拉取
//   - conv_sync_ts：会话增量同步游标（SYNC_CONVERSATIONS 的 sync_ts）
//   - convs[cid].synced_seq：该会话已连续应用到的 channel_seq
//   - 每个会话的已读 / 未读 / 最后消息摘要，用于离线恢复后核对
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
)

// ConvState 是单个会话的本地状态。
type ConvState struct {
	SyncedSeq    uint64 `json:"synced_seq"`
	StartSeq     uint64 `json:"start_seq,omitempty"`
	ReadSeq      uint64 `json:"read_seq,omitempty"`
	ReadMsgIndex uint64 `json:"read_msg_index,omitempty"`
	UnreadCount  uint32 `json:"unread_count,omitempty"`
	LastMsgSeq   uint64 `json:"last_msg_seq,omitempty"`
	Pinned       bool   `json:"pinned,omitempty"`
	Muted        bool   `json:"muted,omitempty"`
}

// State 是本地同步状态，并发安全。
type State struct {
	mu         sync.Mutex
	UserSeq    uint64                `json:"user_seq"`
	ConvSyncTs int64                 `json:"conv_sync_ts"`
	Convs      map[string]*ConvState `json:"convs"`
}

// Load 从 path 加载状态；path 为空或文件不存在时返回空状态。
func Load(path string) (*State, error) {
	st := &State{Convs: make(map[string]*ConvState)}
	if path == "" {
		return st, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, fmt.Errorf("state: 读取 %s: %w", path, err)
	}
	if len(data) == 0 {
		return st, nil
	}
	if err := json.Unmarshal(data, st); err != nil {
		return nil, fmt.Errorf("state: 解析 %s: %w", path, err)
	}
	if st.Convs == nil {
		st.Convs = make(map[string]*ConvState)
	}
	return st, nil
}

// Save 原子地把状态写入 path（临时文件 + rename）。path 为空时不做任何事。
func (s *State) Save(path string) error {
	if path == "" || s == nil {
		return nil
	}
	s.mu.Lock()
	data, err := json.MarshalIndent(s, "", "  ")
	s.mu.Unlock()
	if err != nil {
		return fmt.Errorf("state: 序列化: %w", err)
	}
	dir := filepath.Dir(path)
	if dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("state: 创建目录 %s: %w", dir, err)
		}
	}
	tmp, err := os.CreateTemp(dir, ".imcli-state-*.tmp")
	if err != nil {
		return fmt.Errorf("state: 创建临时文件: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("state: 写入临时文件: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("state: 关闭临时文件: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("state: 替换 %s: %w", path, err)
	}
	return nil
}

// ApplyConversation 根据服务端下发的会话摘要更新本地状态。
// 首次见到该会话时把 synced_seq 对齐到 start_seq-1，避免首条事件被误判为空洞。
func (s *State) ApplyConversation(c *channelv1.Conversation) {
	if s == nil || c == nil || c.GetCid() == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Convs == nil {
		s.Convs = make(map[string]*ConvState)
	}
	conv := s.Convs[c.GetCid()]
	if conv == nil {
		conv = &ConvState{
			SyncedSeq: baselineSyncedSeq(c.GetStartSeq()),
			StartSeq:  c.GetStartSeq(),
		}
		s.Convs[c.GetCid()] = conv
	}
	if c.GetStartSeq() > 0 && (conv.StartSeq == 0 || c.GetStartSeq() > conv.StartSeq) {
		conv.StartSeq = c.GetStartSeq()
	}
	// 若此前已通过实时事件推进过 synced_seq，不回退。
	if base := baselineSyncedSeq(conv.StartSeq); conv.SyncedSeq < base {
		conv.SyncedSeq = base
	}
	if c.GetReadSeq() > conv.ReadSeq {
		conv.ReadSeq = c.GetReadSeq()
	}
	if c.GetReadMsgIndex() > conv.ReadMsgIndex {
		conv.ReadMsgIndex = c.GetReadMsgIndex()
	}
	conv.UnreadCount = c.GetUnreadCount()
	if lm := c.GetLastMsg(); lm != nil && lm.GetSeq() > conv.LastMsgSeq {
		conv.LastMsgSeq = lm.GetSeq()
	}
	conv.Pinned = c.GetPinned()
	conv.Muted = c.GetMuted()
}

func baselineSyncedSeq(startSeq uint64) uint64 {
	if startSeq > 0 {
		return startSeq - 1
	}
	return 0
}

// ChannelAfterSeq 返回该会话下一次同步应使用的 after_seq。
func (s *State) ChannelAfterSeq(cid string) uint64 {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if conv := s.Convs[cid]; conv != nil {
		return conv.SyncedSeq
	}
	return 0
}

// EnsureConv 返回会话状态指针（用于只读副本请复制）；不存在时创建。
func (s *State) EnsureConv(cid string, startSeq uint64) ConvState {
	if s == nil || cid == "" {
		return ConvState{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Convs == nil {
		s.Convs = make(map[string]*ConvState)
	}
	conv := s.Convs[cid]
	if conv == nil {
		conv = &ConvState{
			SyncedSeq: baselineSyncedSeq(startSeq),
			StartSeq:  startSeq,
		}
		s.Convs[cid] = conv
	}
	return *conv
}

// SetChannelBaseline 在服务端返回 SYNC_CHANNEL_EVENTS 截断信息时对齐起点。
func (s *State) SetChannelBaseline(cid string, startSeq uint64) {
	if s == nil || cid == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Convs == nil {
		s.Convs = make(map[string]*ConvState)
	}
	conv := s.Convs[cid]
	if conv == nil {
		conv = &ConvState{}
		s.Convs[cid] = conv
	}
	if startSeq > conv.StartSeq {
		conv.StartSeq = startSeq
	}
	if base := baselineSyncedSeq(startSeq); conv.SyncedSeq < base {
		conv.SyncedSeq = base
	}
}

// AcceptChannelEvent 尝试按 channel_seq 应用一条会话事件，返回是否接受与是否空洞。
// 已应用过（seq <= synced_seq）的事件返回 false（幂等去重）。
func (s *State) AcceptChannelEvent(cid string, seq uint64) (accepted, gap bool) {
	if s == nil || cid == "" || seq == 0 {
		return false, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Convs == nil {
		s.Convs = make(map[string]*ConvState)
	}
	conv := s.Convs[cid]
	if conv == nil {
		conv = &ConvState{}
		s.Convs[cid] = conv
	}
	if seq <= conv.SyncedSeq {
		return false, false
	}
	gap = seq > conv.SyncedSeq+1
	conv.SyncedSeq = seq
	return true, gap
}

// Conversation 返回会话状态的副本。
func (s *State) Conversation(cid string) (ConvState, bool) {
	if s == nil {
		return ConvState{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	conv := s.Convs[cid]
	if conv == nil {
		return ConvState{}, false
	}
	return *conv, true
}

// RecordRead 记录本端已读位置（只前进）。
func (s *State) RecordRead(cid string, readSeq, readMsgIndex uint64) {
	if s == nil || cid == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Convs == nil {
		s.Convs = make(map[string]*ConvState)
	}
	conv := s.Convs[cid]
	if conv == nil {
		conv = &ConvState{}
		s.Convs[cid] = conv
	}
	if readSeq > conv.ReadSeq {
		conv.ReadSeq = readSeq
	}
	if readMsgIndex > conv.ReadMsgIndex {
		conv.ReadMsgIndex = readMsgIndex
	}
}

// SetLastMsgSeq 记录会话最后一条消息的 seq（仅前进）。
func (s *State) SetLastMsgSeq(cid string, seq uint64) {
	if s == nil || cid == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	conv := s.Convs[cid]
	if conv == nil {
		conv = &ConvState{}
		s.Convs[cid] = conv
	}
	if seq > conv.LastMsgSeq {
		conv.LastMsgSeq = seq
	}
}

// AdvanceChannelSynced 把 synced_seq 推进到 seq（只前进），用于同步页结果。
func (s *State) AdvanceChannelSynced(cid string, seq uint64) {
	if s == nil || cid == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Convs == nil {
		s.Convs = make(map[string]*ConvState)
	}
	conv := s.Convs[cid]
	if conv == nil {
		conv = &ConvState{}
		s.Convs[cid] = conv
	}
	if seq > conv.SyncedSeq {
		conv.SyncedSeq = seq
	}
}

// AcceptUserEvent 按 user_seq 去重并推进游标，返回是否接受与是否空洞。
func (s *State) AcceptUserEvent(seq uint64) (accepted, gap bool) {
	if s == nil || seq == 0 {
		return false, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if seq <= s.UserSeq {
		return false, false
	}
	gap = seq > s.UserSeq+1
	s.UserSeq = seq
	return true, gap
}

// AdvanceUserSeq 把用户事件游标推进到 seq（只前进），用于同步页结果。
func (s *State) AdvanceUserSeq(seq uint64) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if seq > s.UserSeq {
		s.UserSeq = seq
	}
}

// SetConvSyncTs 更新会话同步时间游标。
func (s *State) SetConvSyncTs(ts int64) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ts > s.ConvSyncTs {
		s.ConvSyncTs = ts
	}
}

// Reset 清空同步游标与本地会话缓存（--full 全量重同步使用）。
func (s *State) Reset() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.UserSeq = 0
	s.ConvSyncTs = 0
	s.Convs = make(map[string]*ConvState)
}

// ConvSyncTsValue 返回当前会话同步时间游标。
func (s *State) ConvSyncTsValue() int64 {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ConvSyncTs
}

// UserSeqValue 返回当前用户事件游标。
func (s *State) UserSeqValue() uint64 {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.UserSeq
}

// ApplyUserEventPayload 根据用户事件载荷更新本地会话状态（不推进游标）；
// 调用方通常先 AcceptUserEvent/AcceptChannelEvent 去重后再调用。
func (s *State) ApplyUserEventPayload(ev *eventv1.Event) {
	if s == nil || ev == nil {
		return
	}
	payload := ev.GetPayload()
	switch p := payload.(type) {
	case *eventv1.Event_ConversationRead:
		cr := p.ConversationRead
		if cr == nil || cr.GetCid() == "" {
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.Convs == nil {
			s.Convs = make(map[string]*ConvState)
		}
		conv := s.Convs[cr.GetCid()]
		if conv == nil {
			conv = &ConvState{}
			s.Convs[cr.GetCid()] = conv
		}
		if cr.GetReadSeq() > conv.ReadSeq {
			conv.ReadSeq = cr.GetReadSeq()
		}
		if cr.GetReadMsgIndex() > conv.ReadMsgIndex {
			conv.ReadMsgIndex = cr.GetReadMsgIndex()
		}
	case *eventv1.Event_ConversationSettings:
		cs := p.ConversationSettings
		if cs == nil || cs.GetCid() == "" {
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.Convs == nil {
			s.Convs = make(map[string]*ConvState)
		}
		conv := s.Convs[cs.GetCid()]
		if conv == nil {
			conv = &ConvState{}
			s.Convs[cs.GetCid()] = conv
		}
		conv.Pinned = cs.GetPinned()
		conv.Muted = cs.GetMuted()
	}
}
