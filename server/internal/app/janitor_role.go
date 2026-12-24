package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"

	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/retention"
	"github.com/xiaofeng/im/server/internal/storage"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/metrics"
)

// janitorRole 定时数据保留清理角色（P10-2）：按 retention.run_at（HH:MM）每日触发一次，
// 持有 etcd 分布式锁，小批量删除、批间限速、断点续跑并输出 Prometheus 指标。
// 同时负责把对象存储附件生命周期规则与保留期对齐（P10-5）。
type janitorRole struct {
	deps    Deps
	cancel  context.CancelFunc
	locker  *retention.EtcdLocker
	etcdCli *clientv3.Client
	db      *sql.DB
	janitor *retention.Janitor
	done    chan struct{}

	lifecycleMu sync.Mutex
	started     bool
	stopped     bool
}

// NewJanitorRole 构造定时任务角色（数据保留清理，P10-2 实现）。
func NewJanitorRole(deps Deps) (Role, error) {
	return &janitorRole{deps: deps, done: make(chan struct{})}, nil
}

func (r *janitorRole) Name() string { return "janitor" }

func (r *janitorRole) Start(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if r.started {
		return errors.New("janitor: 角色已启动")
	}
	provider := configProvider{store: r.deps.ConfigStore, static: r.deps.Cfg}
	conf := provider.Get()
	if conf == nil {
		return errors.New("janitor: 配置为空")
	}
	log := r.deps.Log
	if log == nil {
		log = slog.Default()
	}
	log = log.With("role", "janitor")

	db, err := openMySQLDB(conf.MySQL)
	if err != nil {
		return fmt.Errorf("janitor: 打开 MySQL: %w", err)
	}
	etcdCli, err := clientv3.New(clientv3.Config{
		Endpoints:   conf.Etcd.Endpoints,
		DialTimeout: time.Duration(conf.Etcd.DialTimeout),
	})
	if err != nil {
		_ = db.Close()
		return fmt.Errorf("janitor: 连接 etcd: %w", err)
	}
	prefix := conf.Etcd.Prefix
	if prefix == "" {
		prefix = "/im"
	}
	locker, err := retention.NewEtcdLocker(etcdCli, prefix+"/locks/retention-janitor", 30)
	if err != nil {
		_ = etcdCli.Close()
		_ = db.Close()
		return fmt.Errorf("janitor: 创建分布式锁 session: %w", err)
	}

	metrics.Init()
	janitor, err := retention.NewJanitor(retention.Options{
		Provider: provider, Store: sqlcgen.New(db), Locker: locker, Registry: metrics.Registry(), Logger: log,
	})
	if err != nil {
		_ = locker.Close()
		_ = etcdCli.Close()
		_ = db.Close()
		return err
	}

	lifeCtx, lifeCancel := context.WithCancel(context.Background())
	r.cancel = lifeCancel
	r.locker = locker
	r.etcdCli = etcdCli
	r.db = db
	r.janitor = janitor
	r.started = true

	r.applyBucketLifecycle(log)
	if r.deps.ConfigStore != nil {
		r.deps.ConfigStore.OnChange(func(oldC, newC *config.Config) {
			if oldC == nil || newC == nil || oldC.Retention.EffectiveAttachmentDays() != newC.Retention.EffectiveAttachmentDays() {
				go r.applyBucketLifecycle(log)
			}
		})
	}

	go func() {
		defer close(r.done)
		r.scheduleLoop(lifeCtx, provider)
	}()
	log.Info("janitor 角色已启动", "run_at", conf.Retention.RunAt)
	return nil
}

// applyBucketLifecycle 把对象存储 uploads/ 与 thumbs/ 生命周期规则设置为当前保留附件天数（先确保 bucket 存在）。
func (r *janitorRole) applyBucketLifecycle(log *slog.Logger) {
	r.lifecycleMu.Lock()
	defer r.lifecycleMu.Unlock()
	if r.stopped {
		return
	}
	conf := r.deps.Cfg
	if r.deps.ConfigStore != nil {
		conf = r.deps.ConfigStore.Get()
	}
	if conf == nil || conf.Upload.Endpoint == "" {
		return
	}
	s3, err := storage.NewS3(conf.Upload, nil)
	if err != nil {
		log.Warn("初始化 S3 客户端失败，跳过附件生命周期同步", "err", err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := s3.EnsureBucket(ctx); err != nil {
		log.Warn("确认对象存储 bucket 失败，跳过生命周期设置", "err", err)
		return
	}
	days := conf.Retention.EffectiveAttachmentDays()
	if err := s3.PutBucketLifecycle(ctx, days); err != nil {
		log.Warn("设置附件生命周期规则失败", "days", days, "err", err)
	}
}

func (r *janitorRole) scheduleLoop(ctx context.Context, provider configProvider) {
	for {
		conf := provider.Get()
		d := nextRunDelay(time.Now(), conf.Retention.RunAt)
		t := time.NewTimer(d)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
		rctx, cancel := context.WithTimeout(ctx, 6*time.Hour)
		stats, err := r.janitor.RunOnce(rctx)
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Warn("janitor 清理失败，5 分钟后重试断点", "err", err)
			t2 := time.NewTimer(5 * time.Minute)
			select {
			case <-ctx.Done():
				t2.Stop()
				return
			case <-t2.C:
			}
			continue
		}
		if stats.Skipped {
			slog.Info("janitor 本轮由其他实例持锁执行，跳过")
		}
		r.applyBucketLifecycle(slog.Default().With("role", "janitor"))
	}
}

func nextRunDelay(now time.Time, hhmm string) time.Duration {
	parsed, err := time.ParseInLocation("15:04", hhmm, now.Location())
	if err != nil {
		return 24 * time.Hour
	}
	next := time.Date(now.Year(), now.Month(), now.Day(), parsed.Hour(), parsed.Minute(), 0, 0, now.Location())
	if !next.After(now) {
		next = next.Add(24 * time.Hour)
	}
	return next.Sub(now)
}

func (r *janitorRole) Stop(ctx context.Context) error {
	if r.stopped {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	r.lifecycleMu.Lock()
	r.stopped = true
	r.lifecycleMu.Unlock()
	if !r.started {
		return nil
	}
	if r.cancel != nil {
		r.cancel()
	}
	if r.locker != nil {
		_ = r.locker.Close()
	}
	select {
	case <-r.done:
	case <-ctx.Done():
	}
	if r.etcdCli != nil {
		_ = r.etcdCli.Close()
	}
	if r.db != nil {
		_ = r.db.Close()
	}
	return nil
}
