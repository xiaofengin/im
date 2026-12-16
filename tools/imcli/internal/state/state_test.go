package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
)

func TestLoadSaveRoundTrip(t *testing.T) {
	st, err := Load("")
	if err != nil || st == nil || st.Convs == nil {
		t.Fatalf("Load empty = %+v, %v", st, err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "state.json")
	// 不存在的文件返回空状态。
	missing, err := Load(path)
	if err != nil || missing.UserSeq != 0 || len(missing.Convs) != 0 {
		t.Fatalf("Load missing = %+v, %v", missing, err)
	}
	st.AdvanceUserSeq(7)
	st.SetConvSyncTs(1234)
	st.ApplyConversation(&channelv1.Conversation{
		Cid: "s:alice:bob", StartSeq: 5, ReadSeq: 2, ReadMsgIndex: 1, UnreadCount: 3,
		Pinned: true, Muted: true,
		LastMsg: &messagev1.Message{Seq: 9}, Type: channelv1.ConvType_CONV_TYPE_SINGLE,
	})
	if err := st.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.UserSeq != 7 || got.ConvSyncTs != 1234 {
		t.Errorf("游标 = %d/%d", got.UserSeq, got.ConvSyncTs)
	}
	conv, ok := got.Conversation("s:alice:bob")
	if !ok || conv.StartSeq != 5 || conv.SyncedSeq != 4 || conv.ReadSeq != 2 ||
		conv.ReadMsgIndex != 1 || conv.UnreadCount != 3 || conv.LastMsgSeq != 9 ||
		!conv.Pinned || !conv.Muted {
		t.Errorf("会话状态 = %+v", conv)
	}
	// path 为空时 Save 是 no-op。
	if err := st.Save(""); err != nil {
		t.Errorf("Save empty: %v", err)
	}
	var nilSt *State
	if err := nilSt.Save(path); err != nil {
		t.Errorf("nil Save: %v", err)
	}
}

func TestLoadErrors(t *testing.T) {
	dir := t.TempDir()
	// 空文件视为空状态。
	empty := filepath.Join(dir, "empty.json")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if st, err := Load(empty); err != nil || st.UserSeq != 0 {
		t.Errorf("空文件 Load = %+v, %v", st, err)
	}
	// 非法 JSON。
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(bad); err == nil {
		t.Error("非法 JSON 应报错")
	}
	// 目录不可读/路径是目录。
	if _, err := Load(dir); err == nil {
		t.Error("路径为目录应报错")
	}
	// Save 目标为目录时失败。
	st := &State{Convs: map[string]*ConvState{}}
	if err := st.Save(dir); err == nil {
		t.Error("Save 到目录应报错")
	}
}

func TestConversationApplyAndMethods(t *testing.T) {
	st := &State{Convs: map[string]*ConvState{}}
	// 首次见到的会话对齐到 start_seq-1。
	st.ApplyConversation(&channelv1.Conversation{
		Cid: "g:1", StartSeq: 5, ReadSeq: 1, ReadMsgIndex: 1, UnreadCount: 4,
	})
	if got := st.ChannelAfterSeq("g:1"); got != 4 {
		t.Errorf("baseline synced_seq = %d, want 4", got)
	}
	// 再次下发：只前进 synced，不回退；更新 unread/last/pinned。
	st.AdvanceChannelSynced("g:1", 8)
	st.ApplyConversation(&channelv1.Conversation{
		Cid: "g:1", StartSeq: 5, ReadSeq: 3, ReadMsgIndex: 2, UnreadCount: 1,
		Pinned: true, Muted: true,
		LastMsg: &messagev1.Message{Seq: 8},
	})
	conv, _ := st.Conversation("g:1")
	if conv.SyncedSeq != 8 || conv.ReadSeq != 3 || conv.ReadMsgIndex != 2 ||
		conv.UnreadCount != 1 || conv.LastMsgSeq != 8 || !conv.Pinned || !conv.Muted {
		t.Errorf("更新后 = %+v", conv)
	}
	// start_seq 增大时更新 StartSeq 且不回退已同步游标。
	st.ApplyConversation(&channelv1.Conversation{Cid: "g:1", StartSeq: 7, ReadSeq: 1, ReadMsgIndex: 0})
	conv, _ = st.Conversation("g:1")
	if conv.StartSeq != 7 || conv.SyncedSeq != 8 || conv.ReadSeq != 3 {
		t.Errorf("start_seq 更新 = %+v", conv)
	}
	// 不覆盖更小的 read_seq/last_msg_seq；nil/空 cid 安全。
	st.ApplyConversation(&channelv1.Conversation{Cid: "g:1", StartSeq: 7, ReadSeq: 1, LastMsg: &messagev1.Message{Seq: 2}})
	conv, _ = st.Conversation("g:1")
	if conv.ReadSeq != 3 || conv.LastMsgSeq != 8 {
		t.Errorf("不应回退 = %+v", conv)
	}
	st.ApplyConversation(nil)
	st.ApplyConversation(&channelv1.Conversation{})

	// EnsureConv 不存在时创建；存在时返回副本。
	ec := st.EnsureConv("g:2", 3)
	if ec.SyncedSeq != 2 || ec.StartSeq != 3 {
		t.Errorf("EnsureConv = %+v", ec)
	}
	ec.SyncedSeq = 99
	if got, _ := st.Conversation("g:2"); got.SyncedSeq != 2 {
		t.Errorf("EnsureConv 应返回副本: %+v", got)
	}
	if got := st.EnsureConv("", 0); got != (ConvState{}) {
		t.Errorf("空 cid EnsureConv = %+v", got)
	}
	// SetChannelBaseline 创建/对齐。
	st.SetChannelBaseline("g:3", 10)
	if got := st.ChannelAfterSeq("g:3"); got != 9 {
		t.Errorf("SetChannelBaseline = %d", got)
	}
	st.SetChannelBaseline("g:3", 3) // 不降低
	if got, _ := st.Conversation("g:3"); got.StartSeq != 10 || got.SyncedSeq != 9 {
		t.Errorf("SetChannelBaseline 不应降低: %+v", got)
	}
	st.SetChannelBaseline("", 5)
	if st.ChannelAfterSeq("") != 0 {
		t.Error("空 cid ChannelAfterSeq 应为 0")
	}
	var nilSt *State
	_, ok := nilSt.Conversation("x")
	if nilSt.ChannelAfterSeq("x") != 0 || nilSt.EnsureConv("x", 1) != (ConvState{}) || ok {
		t.Error("nil State 方法应安全")
	}
}

func TestAcceptDedupeAndGap(t *testing.T) {
	st := &State{Convs: map[string]*ConvState{}}
	accepted, gap := st.AcceptChannelEvent("g:1", 1)
	if !accepted || gap {
		t.Errorf("首个 seq=1 = %v,%v", accepted, gap)
	}
	if accepted, _ := st.AcceptChannelEvent("g:1", 1); accepted {
		t.Error("重复 seq 应去重")
	}
	accepted, gap = st.AcceptChannelEvent("g:1", 4)
	if !accepted || !gap {
		t.Errorf("跳跃 seq=4 应判空洞: %v,%v", accepted, gap)
	}
	// 小于已同步的迟到事件去重。
	if accepted, _ := st.AcceptChannelEvent("g:1", 3); accepted {
		t.Error("迟到 seq=3 应去重")
	}
	// 基线对齐后不误判空洞。
	st.SetChannelBaseline("g:2", 5)
	if accepted, gap := st.AcceptChannelEvent("g:2", 5); !accepted || gap {
		t.Errorf("基线后首个事件 %v,%v", accepted, gap)
	}
	// 空参数。
	if accepted, _ := st.AcceptChannelEvent("", 1); accepted {
		t.Error("空 cid 应拒绝")
	}
	if accepted, _ := st.AcceptChannelEvent("g:1", 0); accepted {
		t.Error("seq=0 应拒绝")
	}

	// 用户事件。
	if accepted, gap := st.AcceptUserEvent(1); !accepted || gap {
		t.Errorf("用户事件 1 = %v,%v", accepted, gap)
	}
	if accepted, _ := st.AcceptUserEvent(1); accepted {
		t.Error("用户事件重复应去重")
	}
	if accepted, gap := st.AcceptUserEvent(3); !accepted || !gap {
		t.Errorf("用户事件 3 应空洞: %v,%v", accepted, gap)
	}
	if accepted, _ := st.AcceptUserEvent(0); accepted {
		t.Error("seq=0 用户事件应拒绝")
	}
	st.AdvanceUserSeq(2) // 不回退
	st.AdvanceUserSeq(5)
	if st.UserSeqValue() != 5 {
		t.Errorf("UserSeq = %d", st.UserSeqValue())
	}

	// 会话同步游标只前进。
	st.SetConvSyncTs(100)
	st.SetConvSyncTs(50)
	if st.ConvSyncTsValue() != 100 {
		t.Errorf("ConvSyncTs = %d", st.ConvSyncTsValue())
	}
}

func TestApplyUserEventPayloadAndRead(t *testing.T) {
	st := &State{Convs: map[string]*ConvState{}}
	st.ApplyUserEventPayload(&eventv1.Event{
		Type: eventv1.EventType_EVENT_CONVERSATION_READ,
		Payload: &eventv1.Event_ConversationRead{ConversationRead: &eventv1.ConversationRead{
			Cid: "s:alice:bob", ReadSeq: 6, ReadMsgIndex: 2,
		}},
	})
	conv, ok := st.Conversation("s:alice:bob")
	if !ok || conv.ReadSeq != 6 || conv.ReadMsgIndex != 2 {
		t.Errorf("conversation.read 应用 = %+v", conv)
	}
	st.ApplyUserEventPayload(&eventv1.Event{
		Type: eventv1.EventType_EVENT_CONVERSATION_SETTINGS,
		Payload: &eventv1.Event_ConversationSettings{ConversationSettings: &eventv1.ConversationSettings{
			Cid: "s:alice:bob", Pinned: true, Muted: true,
		}},
	})
	conv, _ = st.Conversation("s:alice:bob")
	if !conv.Pinned || !conv.Muted {
		t.Errorf("settings 应用 = %+v", conv)
	}
	// 不回退已读位置。
	st.ApplyUserEventPayload(&eventv1.Event{
		Payload: &eventv1.Event_ConversationRead{ConversationRead: &eventv1.ConversationRead{
			Cid: "s:alice:bob", ReadSeq: 2, ReadMsgIndex: 1,
		}},
	})
	conv, _ = st.Conversation("s:alice:bob")
	if conv.ReadSeq != 6 || conv.ReadMsgIndex != 2 {
		t.Errorf("读位置不应回退: %+v", conv)
	}
	// nil/空载荷安全。
	st.ApplyUserEventPayload(nil)
	st.ApplyUserEventPayload(&eventv1.Event{})
	st.ApplyUserEventPayload(&eventv1.Event{Payload: &eventv1.Event_ConversationRead{ConversationRead: &eventv1.ConversationRead{}}})
	st.ApplyUserEventPayload(&eventv1.Event{Payload: &eventv1.Event_ConversationSettings{ConversationSettings: &eventv1.ConversationSettings{}}})

	st.RecordRead("g:1", 4, 2)
	st.RecordRead("g:1", 3, 1)
	conv, _ = st.Conversation("g:1")
	if conv.ReadSeq != 4 || conv.ReadMsgIndex != 2 {
		t.Errorf("RecordRead = %+v", conv)
	}
	st.SetLastMsgSeq("g:1", 7)
	st.SetLastMsgSeq("g:1", 5)
	if conv, _ := st.Conversation("g:1"); conv.LastMsgSeq != 7 {
		t.Errorf("SetLastMsgSeq = %+v", conv)
	}
	if conv, ok := st.Conversation("missing"); ok || conv != (ConvState{}) {
		t.Errorf("不存在的会话 = %+v, %v", conv, ok)
	}
}

func TestResetAndConcurrency(t *testing.T) {
	st := &State{Convs: map[string]*ConvState{}}
	st.AdvanceUserSeq(10)
	st.SetConvSyncTs(20)
	st.ApplyConversation(&channelv1.Conversation{Cid: "g:1", StartSeq: 1})
	st.Reset()
	if st.UserSeqValue() != 0 || st.ConvSyncTsValue() != 0 || len(st.Convs) != 0 {
		t.Errorf("Reset 后 = %+v", st)
	}
	var nilSt *State
	nilSt.Reset()
	nilSt.AdvanceUserSeq(1)
	nilSt.SetConvSyncTs(1)
	nilSt.RecordRead("x", 1, 1)
	nilSt.SetLastMsgSeq("x", 1)
	nilSt.AdvanceChannelSynced("x", 1)
	nilSt.ApplyUserEventPayload(nil)

	// 并发访问不触发 race。
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				st.AcceptChannelEvent("g:1", uint64(i*20+j+1))
				st.AcceptUserEvent(uint64(i*20 + j + 1))
				st.RecordRead("g:1", uint64(j+1), uint64(j+1))
				st.ApplyConversation(&channelv1.Conversation{Cid: "g:1", StartSeq: 1, ReadSeq: uint64(j)})
				_, _ = st.Conversation("g:1")
				st.UserSeqValue()
			}
		}(i)
	}
	wg.Wait()
	data, err := json.Marshal(st)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if len(data) == 0 {
		t.Error("序列化结果为空")
	}
}
