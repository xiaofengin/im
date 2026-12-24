// Package retention 实现数据保留 janitor 清理任务（P10）。
package retention

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

const (
	taskName        = "retention.janitor"
	maxBatchSize    = 5000
	pageSize        = 200
	maxBatchesPerCh = 10000
)

// JanitorStore 是 janitor 依赖的最小存储接口，*sqlcgen.Queries 直接实现。
type JanitorStore interface {
	GetJanitorProgress(ctx context.Context, task string) (sqlcgen.JanitorProgress, error)
	UpsertJanitorProgress(ctx context.Context, arg sqlcgen.UpsertJanitorProgressParams) error
	ListChannelsRetentionPage(ctx context.Context, arg sqlcgen.ListChannelsRetentionPageParams) ([]sqlcgen.ListChannelsRetentionPageRow, error)
	FirstMessageSeqForKeepCount(ctx context.Context, arg sqlcgen.FirstMessageSeqForKeepCountParams) (uint64, error)
	FirstMessageSeqForKeepTime(ctx context.Context, arg sqlcgen.FirstMessageSeqForKeepTimeParams) (uint64, error)
	DeleteMessagesBefore(ctx context.Context, arg sqlcgen.DeleteMessagesBeforeParams) (int64, error)
	DeleteChannelEventsBefore(ctx context.Context, arg sqlcgen.DeleteChannelEventsBeforeParams) (int64, error)
	DeleteHiddenMessagesBefore(ctx context.Context, arg sqlcgen.DeleteHiddenMessagesBeforeParams) (int64, error)
	AdvanceChannelMinSeq(ctx context.Context, arg sqlcgen.AdvanceChannelMinSeqParams) (int64, error)
	ListUserSeqsRetentionPage(ctx context.Context, arg sqlcgen.ListUserSeqsRetentionPageParams) ([]sqlcgen.ListUserSeqsRetentionPageRow, error)
	FirstUserEventSeqForKeepTime(ctx context.Context, arg sqlcgen.FirstUserEventSeqForKeepTimeParams) (uint64, error)
	DeleteUserEventsBefore(ctx context.Context, arg sqlcgen.DeleteUserEventsBeforeParams) (int64, error)
	AdvanceUserMinSeq(ctx context.Context, arg sqlcgen.AdvanceUserMinSeqParams) (int64, error)
}

// ConfigProvider 提供热更新配置快照。
type ConfigProvider interface {
	Get() *config.Config
}

type staticProvider struct{ c *config.Config }

func (p staticProvider) Get() *config.Config { return p.c }

// RunStats 记录一轮清理统计。
type RunStats struct {
	Skipped               bool
	ChannelsVisited       int
	RowsDeleted           int64
	UserRowsDeleted       int64
	ResumedFromCheckpoint bool
}

type checkpoint struct {
	Phase     string `json:"phase,omitempty"` // "" / channels / users
	UpdatedAt int64  `json:"updated_at,omitempty"`
	CID       string `json:"cid,omitempty"`
	UserUID   string `json:"user_uid,omitempty"`
}

// Janitor 数据过期清理器：分布式锁 → 小批量删除 → 批间限速 → 更新 min_seq → 写断点 → 指标。
type Janitor struct {
	provider ConfigProvider
	store    JanitorStore
	locker   Locker
	metrics  *Metrics
	log      *slog.Logger
	now      func() time.Time
	sleep    func(context.Context, time.Duration) error

	mu sync.Mutex // 进程内防同一实例并发 RunOnce
}

// Options 构造参数。
type Options struct {
	Provider ConfigProvider
	Store    JanitorStore
	Locker   Locker
	Registry prometheus.Registerer
	Metrics  *Metrics
	Logger   *slog.Logger
	Now      func() time.Time
	Sleep    func(context.Context, time.Duration) error
}

func NewJanitor(opts Options) (*Janitor, error) {
	if opts.Store == nil {
		return nil, errors.New("retention: Store 不能为空")
	}
	if opts.Locker == nil {
		return nil, errors.New("retention: Locker 不能为空")
	}
	provider := opts.Provider
	if provider == nil {
		provider = staticProvider{config.Default()}
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	sleep := opts.Sleep
	if sleep == nil {
		sleep = func(ctx context.Context, d time.Duration) error {
			if d <= 0 {
				return ctx.Err()
			}
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-t.C:
				return nil
			}
		}
	}
	m := opts.Metrics
	if m == nil {
		m = NewMetrics(opts.Registry)
	}
	return &Janitor{provider: provider, store: opts.Store, locker: opts.Locker, metrics: m, log: log, now: now, sleep: sleep}, nil
}

// RunOnce 执行一轮清理。若持有上次中断留下的断点则断点续跑，完整跑完后重置断点供下轮全量扫描。
// 锁被其他实例占用时返回 Skipped=true、err=nil。
func (j *Janitor) RunOnce(ctx context.Context) (RunStats, error) {
	start := j.now()
	if !j.mu.TryLock() {
		j.metrics.RunsTotal.WithLabelValues("skipped_lock").Inc()
		return RunStats{Skipped: true}, nil
	}
	defer j.mu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}

	release, ok, err := j.locker.TryLock(ctx)
	if err != nil {
		j.metrics.RunsTotal.WithLabelValues("error").Inc()
		return RunStats{}, fmt.Errorf("retention: 获取分布式锁: %w", err)
	}
	if !ok {
		j.metrics.RunsTotal.WithLabelValues("skipped_lock").Inc()
		return RunStats{Skipped: true}, nil
	}
	defer func() {
		if err := release(); err != nil {
			j.log.Warn("释放 janitor etcd 锁失败（将随租约到期自动释放）", "err", err)
		}
	}()

	runID := fmt.Sprintf("%d", start.UnixNano())
	stats := RunStats{}
	cp := j.loadCheckpoint(ctx)
	if cp.UpdatedAt != 0 || cp.CID != "" || cp.UserUID != "" {
		stats.ResumedFromCheckpoint = true
	}

	if err := j.cleanChannels(ctx, &cp, runID, &stats); err != nil {
		j.metrics.RunsTotal.WithLabelValues("error").Inc()
		j.metrics.RunDurationSec.WithLabelValues().Observe(j.now().Sub(start).Seconds())
		return stats, err
	}
	if err := j.cleanUserEvents(ctx, &cp, runID, &stats); err != nil {
		j.metrics.RunsTotal.WithLabelValues("error").Inc()
		j.metrics.RunDurationSec.WithLabelValues().Observe(j.now().Sub(start).Seconds())
		return stats, err
	}

	// 整轮完成后清空游标（保留 run_id 记录），下一轮从全量开始。
	if err := j.saveCheckpoint(ctx, checkpoint{}, runID); err != nil {
		j.metrics.RunsTotal.WithLabelValues("error").Inc()
		return stats, err
	}
	j.metrics.RunsTotal.WithLabelValues("ok").Inc()
	j.metrics.RunDurationSec.WithLabelValues().Observe(j.now().Sub(start).Seconds())
	return stats, nil
}

func (j *Janitor) loadCheckpoint(ctx context.Context) checkpoint {
	row, err := j.store.GetJanitorProgress(ctx, taskName)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			j.log.WarnContext(ctx, "读取 janitor 断点失败，从头开始", "err", err)
		}
		return checkpoint{}
	}
	var cp checkpoint
	if row.CursorVal == "" || json.Unmarshal([]byte(row.CursorVal), &cp) != nil {
		return checkpoint{}
	}
	return cp
}

func (j *Janitor) saveCheckpoint(ctx context.Context, cp checkpoint, runID string) error {
	b, err := json.Marshal(cp)
	if err != nil {
		return err
	}
	return j.store.UpsertJanitorProgress(ctx, sqlcgen.UpsertJanitorProgressParams{
		Task: taskName, CursorVal: string(b), RunID: runID, UpdatedAt: j.now().UnixMilli(),
	})
}

func (j *Janitor) cleanChannels(ctx context.Context, cp *checkpoint, runID string, stats *RunStats) error {
	if cp.Phase == "users" {
		return nil
	}
	cursorTS, cursorCID := cp.UpdatedAt, cp.CID
	for {
		rows, err := j.store.ListChannelsRetentionPage(ctx, sqlcgen.ListChannelsRetentionPageParams{
			CursorUpdatedAt: cursorTS, CursorCid: cursorCID, Limit: int32(pageSize),
		})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		for _, ch := range rows {
			if err := ctx.Err(); err != nil {
				return err
			}
			// 热更新：每处理一个会话读取最新保留配置
			retConf := j.provider.Get().Retention
			rule := retConf.RuleForType(ch.Type)
			if rule.Days > 0 || rule.MaxMessages > 0 {
				keepSeq, err := j.computeChannelKeepSeq(ctx, ch.Cid, ch.MaxSeq, ch.MsgCount, rule, j.now().UnixMilli())
				if err != nil {
					return err
				}
				if keepSeq < ch.MinSeq {
					keepSeq = ch.MinSeq
				}
				if keepSeq > ch.MinSeq {
					if err := j.purgeChannelBeforeSeq(ctx, ch.Cid, keepSeq, retConf, stats); err != nil {
						return err
					}
					if _, err := j.store.AdvanceChannelMinSeq(ctx, sqlcgen.AdvanceChannelMinSeqParams{
						MinSeq: int64(keepSeq), Cid: ch.Cid,
					}); err != nil {
						return fmt.Errorf("推进 channels.min_seq (%s): %w", ch.Cid, err)
					}
				}
			}
			stats.ChannelsVisited++
			cursorTS, cursorCID = ch.UpdatedAt, ch.Cid
			*cp = checkpoint{Phase: "channels", UpdatedAt: cursorTS, CID: cursorCID}
			if err := j.saveCheckpoint(ctx, *cp, runID); err != nil {
				return err
			}
		}
		if len(rows) < pageSize {
			return nil
		}
	}
}

func (j *Janitor) computeChannelKeepSeq(ctx context.Context, cid string, maxSeq, msgCount uint64, rule config.RetentionRule, nowMs int64) (uint64, error) {
	var keep uint64 = 1
	if rule.MaxMessages > 0 && maxSeq > 0 {
		maxMsg := uint64(rule.MaxMessages)
		if msgCount > maxMsg {
			threshold := msgCount - maxMsg
			seq, err := j.store.FirstMessageSeqForKeepCount(ctx, sqlcgen.FirstMessageSeqForKeepCountParams{
				Cid: cid, MsgIndex: threshold,
			})
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return 0, err
			}
			if err == nil && seq > keep {
				keep = seq
			}
		}
	}
	if rule.Days > 0 {
		cutoffMs := nowMs - int64(rule.Days)*24*3600*1000
		seq, err := j.store.FirstMessageSeqForKeepTime(ctx, sqlcgen.FirstMessageSeqForKeepTimeParams{
			Cid: cid, CreatedAt: cutoffMs,
		})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}
		cand := maxSeq + 1 // 全部消息早于 cutoff：全部清理，min_seq 推进到 maxSeq+1
		if err == nil {
			cand = seq
		}
		if cand > keep {
			keep = cand
		}
	}
	return keep, nil
}

func effectiveBatchSize(cfgBatch int) int {
	if cfgBatch <= 0 {
		return 2000
	}
	if cfgBatch > maxBatchSize {
		return maxBatchSize
	}
	return cfgBatch
}

func (j *Janitor) pause(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	return j.sleep(ctx, d)
}

// purgeChannelBeforeSeq 按小批量分批删除 seq < keepSeq 的三类数据，批间暂停，幂等可重入。
func (j *Janitor) purgeChannelBeforeSeq(ctx context.Context, cid string, keepSeq uint64, retConf config.RetentionConfig, stats *RunStats) error {
	batch := effectiveBatchSize(retConf.BatchSize)
	pauseDur := time.Duration(retConf.BatchPause)

	loops := []struct {
		name string
		fn   func(context.Context) (int64, error)
	}{
		{"messages", func(c context.Context) (int64, error) {
			return j.store.DeleteMessagesBefore(c, sqlcgen.DeleteMessagesBeforeParams{Cid: cid, Seq: keepSeq, Limit: int32(batch)})
		}},
		{"channel_events", func(c context.Context) (int64, error) {
			return j.store.DeleteChannelEventsBefore(c, sqlcgen.DeleteChannelEventsBeforeParams{Cid: cid, Seq: keepSeq, Limit: int32(batch)})
		}},
		{"user_hidden_messages", func(c context.Context) (int64, error) {
			return j.store.DeleteHiddenMessagesBefore(c, sqlcgen.DeleteHiddenMessagesBeforeParams{Cid: cid, Seq: keepSeq, Limit: int32(batch)})
		}},
	}
	for _, lp := range loops {
		for b := 0; b < maxBatchesPerCh; b++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			n, err := lp.fn(ctx)
			if err != nil {
				return fmt.Errorf("删除 %s cid=%s: %w", lp.name, cid, err)
			}
			stats.RowsDeleted += n
			j.metrics.DeletedRows.WithLabelValues(lp.name).Add(float64(n))
			if n < int64(batch) {
				break
			}
			if err := j.pause(ctx, pauseDur); err != nil {
				return err
			}
		}
	}
	return nil
}

func (j *Janitor) cleanUserEvents(ctx context.Context, cp *checkpoint, runID string, stats *RunStats) error {
	cursorUID := ""
	if cp.Phase == "users" {
		cursorUID = cp.UserUID
	}
	for {
		days := j.provider.Get().Retention.UserEventsDays
		if days <= 0 {
			return nil
		}
		rows, err := j.store.ListUserSeqsRetentionPage(ctx, sqlcgen.ListUserSeqsRetentionPageParams{
			CursorUid: cursorUID, Limit: int32(pageSize),
		})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		for _, u := range rows {
			if err := ctx.Err(); err != nil {
				return err
			}
			retConf := j.provider.Get().Retention
			if retConf.UserEventsDays > 0 {
				cutoffMs := j.now().UnixMilli() - int64(retConf.UserEventsDays)*24*3600*1000
				keepSeq, ferr := j.store.FirstUserEventSeqForKeepTime(ctx, sqlcgen.FirstUserEventSeqForKeepTimeParams{
					Uid: u.Uid, CreatedAt: cutoffMs,
				})
				if ferr != nil && !errors.Is(ferr, sql.ErrNoRows) {
					return ferr
				}
				if ferr != nil {
					keepSeq = u.MaxSeq + 1
				}
				if keepSeq < u.MinSeq {
					keepSeq = u.MinSeq
				}
				batch := effectiveBatchSize(retConf.BatchSize)
				pauseDur := time.Duration(retConf.BatchPause)
				for b := 0; b < maxBatchesPerCh; b++ {
					n, derr := j.store.DeleteUserEventsBefore(ctx, sqlcgen.DeleteUserEventsBeforeParams{
						Uid: u.Uid, Seq: keepSeq, Limit: int32(batch),
					})
					if derr != nil {
						return fmt.Errorf("删除 user_events uid=%s: %w", u.Uid, derr)
					}
					stats.UserRowsDeleted += n
					j.metrics.DeletedRows.WithLabelValues("user_events").Add(float64(n))
					if n < int64(batch) {
						break
					}
					if err := j.pause(ctx, pauseDur); err != nil {
						return err
					}
				}
				if _, err := j.store.AdvanceUserMinSeq(ctx, sqlcgen.AdvanceUserMinSeqParams{
					MinSeq: int64(keepSeq), Uid: u.Uid,
				}); err != nil {
					return err
				}
			}
			cursorUID = u.Uid
			*cp = checkpoint{Phase: "users", UserUID: cursorUID}
			if err := j.saveCheckpoint(ctx, *cp, runID); err != nil {
				return err
			}
		}
		if len(rows) < pageSize {
			return nil
		}
	}
}
