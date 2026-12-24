package retention

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

type fakeJanitorStore struct {
	mu         sync.Mutex
	channels   map[string]sqlcgen.ListChannelsRetentionPageRow
	chOrder    []string
	msgSeqs    map[string][]uint64 // cid -> seq 升序
	msgCreated map[string]map[uint64]int64
	msgIndex   map[string]map[uint64]uint64
	events     map[string][]uint64
	hidden     map[string][]uint64
	userSeqs   map[string][2]uint64 // max, min
	userEvents map[string][]uint64
	createdUE  map[string]map[uint64]int64
	progress   map[string]sqlcgen.JanitorProgress

	maxLimitSeen int
	pauseCalls   int
	visitedRuns  [][]string
	visitCur     []string
	failOnceCid  string
	failed       bool
}

func newFakeJanitorStore() *fakeJanitorStore {
	return &fakeJanitorStore{
		channels: map[string]sqlcgen.ListChannelsRetentionPageRow{}, msgSeqs: map[string][]uint64{},
		msgCreated: map[string]map[uint64]int64{}, msgIndex: map[string]map[uint64]uint64{},
		events: map[string][]uint64{}, hidden: map[string][]uint64{},
		userSeqs: map[string][2]uint64{}, userEvents: map[string][]uint64{}, createdUE: map[string]map[uint64]int64{},
		progress: map[string]sqlcgen.JanitorProgress{},
	}
}

func (f *fakeJanitorStore) seedChannel(cid string, typ int8, updatedAt int64, baseTime int64, count int) {
	f.channels[cid] = sqlcgen.ListChannelsRetentionPageRow{Cid: cid, Type: typ, MsgCount: uint64(count), MaxSeq: uint64(count), MinSeq: 1, UpdatedAt: updatedAt}
	f.chOrder = append(f.chOrder, cid)
	// 保证 chOrder 按 (updatedAt, cid) 升序
	for i := range f.chOrder {
		for j := i + 1; j < len(f.chOrder); j++ {
			a, b := f.channels[f.chOrder[i]], f.channels[f.chOrder[j]]
			if a.UpdatedAt > b.UpdatedAt || (a.UpdatedAt == b.UpdatedAt && a.Cid > b.Cid) {
				f.chOrder[i], f.chOrder[j] = f.chOrder[j], f.chOrder[i]
			}
		}
	}
	f.msgCreated[cid] = map[uint64]int64{}
	f.msgIndex[cid] = map[uint64]uint64{}
	for s := 1; s <= count; s++ {
		seq := uint64(s)
		f.msgSeqs[cid] = append(f.msgSeqs[cid], seq)
		f.events[cid] = append(f.events[cid], seq)
		f.msgCreated[cid][seq] = baseTime + int64(s)*1000
		f.msgIndex[cid][seq] = uint64(s)
	}
}

func (f *fakeJanitorStore) GetJanitorProgress(_ context.Context, task string) (sqlcgen.JanitorProgress, error) {
	p, ok := f.progress[task]
	if !ok {
		return sqlcgen.JanitorProgress{}, sql.ErrNoRows
	}
	return p, nil
}

func (f *fakeJanitorStore) UpsertJanitorProgress(_ context.Context, arg sqlcgen.UpsertJanitorProgressParams) error {
	f.progress[arg.Task] = sqlcgen.JanitorProgress{Task: arg.Task, CursorVal: arg.CursorVal, RunID: arg.RunID, UpdatedAt: arg.UpdatedAt}
	return nil
}

func (f *fakeJanitorStore) ListChannelsRetentionPage(_ context.Context, arg sqlcgen.ListChannelsRetentionPageParams) ([]sqlcgen.ListChannelsRetentionPageRow, error) {
	var out []sqlcgen.ListChannelsRetentionPageRow
	for _, cid := range f.chOrder {
		ch := f.channels[cid]
		if ch.UpdatedAt > arg.CursorUpdatedAt || (ch.UpdatedAt == arg.CursorUpdatedAt && ch.Cid > arg.CursorCid) {
			out = append(out, ch)
			if int32(len(out)) >= arg.Limit {
				break
			}
		}
	}
	return out, nil
}

func (f *fakeJanitorStore) FirstMessageSeqForKeepCount(_ context.Context, arg sqlcgen.FirstMessageSeqForKeepCountParams) (uint64, error) {
	for _, seq := range f.msgSeqs[arg.Cid] {
		if f.msgIndex[arg.Cid][seq] > arg.MsgIndex {
			return seq, nil
		}
	}
	return 0, sql.ErrNoRows
}

func (f *fakeJanitorStore) FirstMessageSeqForKeepTime(_ context.Context, arg sqlcgen.FirstMessageSeqForKeepTimeParams) (uint64, error) {
	for _, seq := range f.msgSeqs[arg.Cid] {
		if f.msgCreated[arg.Cid][seq] >= arg.CreatedAt {
			return seq, nil
		}
	}
	return 0, sql.ErrNoRows
}

func (f *fakeJanitorStore) DeleteMessagesBefore(_ context.Context, arg sqlcgen.DeleteMessagesBeforeParams) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if arg.Cid == f.failOnceCid && !f.failed {
		f.failed = true
		return 0, fmt.Errorf("injected delete failure for %s", arg.Cid)
	}
	if int(arg.Limit) > f.maxLimitSeen {
		f.maxLimitSeen = int(arg.Limit)
	}
	// 只删 seq < keep 的前 limit 个
	seqs := f.msgSeqs[arg.Cid]
	var remaining []uint64
	var deleted int64
	for _, s := range seqs {
		if s < arg.Seq && deleted < int64(arg.Limit) {
			deleted++
		} else {
			remaining = append(remaining, s)
		}
	}
	f.msgSeqs[arg.Cid] = remaining
	return deleted, nil
}

func (f *fakeJanitorStore) DeleteChannelEventsBefore(_ context.Context, arg sqlcgen.DeleteChannelEventsBeforeParams) (int64, error) {
	var remaining []uint64
	var deleted int64
	for _, s := range f.events[arg.Cid] {
		if s < arg.Seq && deleted < int64(arg.Limit) {
			deleted++
		} else {
			remaining = append(remaining, s)
		}
	}
	f.events[arg.Cid] = remaining
	return deleted, nil
}

func (f *fakeJanitorStore) DeleteHiddenMessagesBefore(_ context.Context, arg sqlcgen.DeleteHiddenMessagesBeforeParams) (int64, error) {
	seqs := f.hidden[arg.Cid]
	var remaining []uint64
	var deleted int64
	for _, s := range seqs {
		if s < arg.Seq && deleted < int64(arg.Limit) {
			deleted++
		} else {
			remaining = append(remaining, s)
		}
	}
	f.hidden[arg.Cid] = remaining
	return deleted, nil
}

func (f *fakeJanitorStore) AdvanceChannelMinSeq(_ context.Context, arg sqlcgen.AdvanceChannelMinSeqParams) (int64, error) {
	v := arg.MinSeq
	ch := f.channels[arg.Cid]
	if uint64(v) > ch.MinSeq {
		ch.MinSeq = uint64(v)
		f.channels[arg.Cid] = ch
	}
	return 1, nil
}

func (f *fakeJanitorStore) ListUserSeqsRetentionPage(_ context.Context, arg sqlcgen.ListUserSeqsRetentionPageParams) ([]sqlcgen.ListUserSeqsRetentionPageRow, error) {
	var out []sqlcgen.ListUserSeqsRetentionPageRow
	for uid, m := range f.userSeqs {
		if uid > arg.CursorUid {
			out = append(out, sqlcgen.ListUserSeqsRetentionPageRow{Uid: uid, MaxSeq: m[0], MinSeq: m[1]})
		}
	}
	// 按 uid 排序
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[i].Uid > out[j].Uid {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	if int32(len(out)) > arg.Limit {
		out = out[:arg.Limit]
	}
	return out, nil
}

func (f *fakeJanitorStore) FirstUserEventSeqForKeepTime(_ context.Context, arg sqlcgen.FirstUserEventSeqForKeepTimeParams) (uint64, error) {
	for _, s := range f.userEvents[arg.Uid] {
		if f.createdUE[arg.Uid][s] >= arg.CreatedAt {
			return s, nil
		}
	}
	return 0, sql.ErrNoRows
}

func (f *fakeJanitorStore) DeleteUserEventsBefore(_ context.Context, arg sqlcgen.DeleteUserEventsBeforeParams) (int64, error) {
	var remaining []uint64
	var deleted int64
	for _, s := range f.userEvents[arg.Uid] {
		if s < arg.Seq && deleted < int64(arg.Limit) {
			deleted++
		} else {
			remaining = append(remaining, s)
		}
	}
	f.userEvents[arg.Uid] = remaining
	return deleted, nil
}

func (f *fakeJanitorStore) AdvanceUserMinSeq(_ context.Context, arg sqlcgen.AdvanceUserMinSeqParams) (int64, error) {
	v := arg.MinSeq
	m := f.userSeqs[arg.Uid]
	if uint64(v) > m[1] {
		m[1] = uint64(v)
		f.userSeqs[arg.Uid] = m
	}
	return 1, nil
}

type fakeLocker struct {
	allow bool
	held  bool
	locks int
}

func (l *fakeLocker) TryLock(context.Context) (func() error, bool, error) {
	if !l.allow || l.held {
		return nil, false, nil
	}
	l.held = true
	l.locks++
	return func() error { l.held = false; return nil }, true, nil
}

type fakeCfgProvider struct{ c *config.Config }

func (p *fakeCfgProvider) Get() *config.Config { return p.c }

func TestJanitorLockContentionAndBatching(t *testing.T) {
	st := newFakeJanitorStore()
	nowMs := int64(100 * 24 * 3600 * 1000)
	st.seedChannel("c1", 1, 10, nowMs-100*24*3600*1000, 12)
	// 设 msg_index 保留最近 5 条 -> keepFrom 为第 8 个 seq (seq=8)
	cfg := config.Default()
	cfg.Retention.Single = config.RetentionRule{Days: 0, MaxMessages: 5}
	cfg.Retention.Group = config.RetentionRule{Days: 0, MaxMessages: 0}
	cfg.Retention.System = config.RetentionRule{Days: 0, MaxMessages: 0}
	cfg.Retention.DefaultRule = config.RetentionRule{Days: 0, MaxMessages: 0}
	cfg.Retention.UserEventsDays = 0
	cfg.Retention.BatchSize = 2
	cfg.Retention.BatchPause = config.Duration(10 * time.Millisecond)

	reg := prometheus.NewRegistry()
	locker := &fakeLocker{allow: false}
	j, err := NewJanitor(Options{Provider: &fakeCfgProvider{cfg}, Store: st, Locker: locker, Registry: reg, Sleep: func(context.Context, time.Duration) error { st.pauseCalls++; return nil }})
	if err != nil {
		t.Fatal(err)
	}
	res, err := j.RunOnce(context.Background())
	if err != nil || !res.Skipped || len(st.msgSeqs["c1"]) != 12 {
		t.Fatalf("未持有锁时应跳过且零删除: %+v err=%v", res, err)
	}

	locker.allow = true
	res, err = j.RunOnce(context.Background())
	if err != nil || res.Skipped {
		t.Fatalf("持锁执行失败: %+v err=%v", res, err)
	}
	if len(st.msgSeqs["c1"]) != 5 || st.msgSeqs["c1"][0] != 8 {
		t.Fatalf("应保留最近 5 条(seq 8..12)，实际 %v", st.msgSeqs["c1"])
	}
	if len(st.events["c1"]) != 5 || st.events["c1"][0] != 8 {
		t.Fatalf("channel_events 应同步按 seq<8 清理，实际 %v", st.events["c1"])
	}
	if got := st.channels["c1"].MinSeq; got != 8 {
		t.Fatalf("channels.min_seq 应推进到 8，实际 %d", got)
	}
	if st.maxLimitSeen > 2 || st.maxLimitSeen == 0 || st.pauseCalls == 0 {
		t.Fatalf("批大小应 <=2 且批间调用限速暂停: maxLimit=%d pause=%d", st.maxLimitSeen, st.pauseCalls)
	}
	if got := testutil.ToFloat64(j.metrics.RunsTotal.WithLabelValues("skipped_lock")); got != 1 {
		t.Fatalf("skipped_lock 指标 = %v, want 1", got)
	}
}

func TestJanitorTimeRuleAndUserEventsAndBatchCap(t *testing.T) {
	st := newFakeJanitorStore()
	nowMs := int64(100 * 24 * 3600 * 1000)
	st.seedChannel("c1", 1, 10, nowMs-10*24*3600*1000, 4) // 4 条都早于 cutoff，应全删 keep=maxSeq+1=5
	// user events: seq 1..5，前 3 条 60 天前，后 2 条 10 天前
	st.userSeqs["u1"] = [2]uint64{5, 1}
	st.userEvents["u1"] = []uint64{1, 2, 3, 4, 5}
	st.createdUE["u1"] = map[uint64]int64{
		1: nowMs - 60*86400000, 2: nowMs - 59*86400000, 3: nowMs - 58*86400000,
		4: nowMs - 10*86400000, 5: nowMs - 9*86400000,
	}
	cfg := config.Default()
	cfg.Retention.Single = config.RetentionRule{Days: 7, MaxMessages: 0}
	cfg.Retention.UserEventsDays = 30
	cfg.Retention.BatchSize = 99999 // 超上限 -> 应截断到 5000
	cfg.Retention.BatchPause = 0

	j, err := NewJanitor(Options{
		Provider: &fakeCfgProvider{cfg}, Store: st, Locker: &fakeLocker{allow: true}, Registry: prometheus.NewRegistry(),
		Now: func() time.Time { return time.UnixMilli(nowMs) },
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := j.RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(st.msgSeqs["c1"]) != 0 || st.channels["c1"].MinSeq != 5 {
		t.Fatalf("过期消息应清空且 min_seq=5，实际 msgs=%v min=%d", st.msgSeqs["c1"], st.channels["c1"].MinSeq)
	}
	if len(st.userEvents["u1"]) != 2 || st.userEvents["u1"][0] != 4 || st.userSeqs["u1"][1] != 4 {
		t.Fatalf("user_events 清理异常: %v min=%v", st.userEvents["u1"], st.userSeqs)
	}
	if res.UserRowsDeleted != 3 {
		t.Fatalf("应删 3 条 user_events，实际 %d", res.UserRowsDeleted)
	}
}

func TestJanitorCheckpointResumeAfterFailure(t *testing.T) {
	st := newFakeJanitorStore()
	st.seedChannel("c1", 1, 10, 0, 5)
	st.seedChannel("c2", 1, 20, 0, 5)
	// 设置全部已过期 -> 都会清理
	for c := range st.msgCreated {
		for s := range st.msgCreated[c] {
			st.msgCreated[c][s] = 1 // 全部远早于 30 天 cutoff
		}
	}
	cfg := config.Default()
	cfg.Retention.Single = config.RetentionRule{Days: 1, MaxMessages: 0}
	cfg.Retention.UserEventsDays = 0
	cfg.Retention.BatchSize = 2
	cfg.Retention.BatchPause = 0

	// 包装 store 记录每轮处理的频道并在 c2 第一次注入失败
	wrap := &recordingFailStore{JanitorStore: st, failCid: "c2"}
	j, err := NewJanitor(Options{Provider: &fakeCfgProvider{cfg}, Store: wrap, Locker: &fakeLocker{allow: true}, Registry: prometheus.NewRegistry()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = j.RunOnce(context.Background())
	if err == nil {
		t.Fatal("注入失败时应返回错误")
	}
	// c1 已完成处理并写入断点，c2 失败未完成
	p := st.progress["retention.janitor"]
	if p.CursorVal == "" || p.CursorVal == "{}" {
		t.Fatalf("失败中断后应保留断点: %q", p.CursorVal)
	}
	cpBefore := st.progress["retention.janitor"].RunID

	stats2, err := j.RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !stats2.ResumedFromCheckpoint {
		t.Fatal("第二次运行应从断点续跑")
	}
	// 断点已记录 c1 的游标 (updated_at=10, cid=c1) -> 第二次扫描 ListChannelsRetentionPage 只返回 c2
	if stats2.ChannelsVisited != 1 {
		t.Fatalf("断点续跑应只访问剩余 1 个频道，实际 %d", stats2.ChannelsVisited)
	}
	// 完整跑完后游标已重置（{}）
	pAfter := st.progress["retention.janitor"]
	if pAfter.RunID == cpBefore || pAfter.CursorVal != "{}" {
		t.Fatalf("整轮完成后断点应重置且更新 run_id: %+v", pAfter)
	}
}

type recordingFailStore struct {
	JanitorStore
	failCid string
	done    bool
}

func (r *recordingFailStore) DeleteMessagesBefore(ctx context.Context, arg sqlcgen.DeleteMessagesBeforeParams) (int64, error) {
	if arg.Cid == r.failCid && !r.done {
		r.done = true
		return 0, fmt.Errorf("boom")
	}
	return r.JanitorStore.DeleteMessagesBefore(ctx, arg)
}
