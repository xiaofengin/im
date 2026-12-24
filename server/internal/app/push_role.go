package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/redis/go-redis/v9"

	"github.com/xiaofeng/im/server/internal/gateway/route"
	pushpkg "github.com/xiaofeng/im/server/internal/push"
	kafkastore "github.com/xiaofeng/im/server/internal/store/kafka"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/metrics"
)

// pushRole 离线推送角色（P9）：消费 im.channel.events 与 im.user.events（独立消费组 im-push / im-push-user），
// 按离线/前后台/免打扰/隐私模式决策，计算角标、合并窗口推送，调用 APNs / FCM / 国内厂商通道并处理重试与 token 失效清理。
type pushRole struct {
	deps   Deps
	cancel context.CancelFunc
	svc    *pushpkg.Service
	db     *sql.DB
	redis  redis.UniversalClient
	done   chan struct{}
	fatal  chan error

	started bool
	stopped bool
}

// NewPushRole 构造离线推送角色（P9 实现）。
func NewPushRole(deps Deps) (Role, error) {
	return &pushRole{deps: deps, done: make(chan struct{}), fatal: make(chan error, 1)}, nil
}

func (r *pushRole) Name() string        { return "push" }
func (r *pushRole) Fatal() <-chan error { return r.fatal }

func (r *pushRole) Start(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if r.started {
		return errors.New("push: 角色已启动")
	}
	provider := configProvider{store: r.deps.ConfigStore, static: r.deps.Cfg}
	conf := provider.Get()
	if conf == nil {
		return errors.New("push: 配置为空")
	}
	if !conf.Push.Enabled {
		// 显式禁用推送：作为可正常启停的空角色运行
		lifeCtx, lifeCancel := context.WithCancel(context.Background())
		r.cancel = lifeCancel
		r.started = true
		go func() { defer close(r.done); <-lifeCtx.Done() }()
		return nil
	}
	log := r.deps.Log
	if log == nil {
		log = slog.Default()
	}
	log = log.With("role", "push")

	db, err := openMySQLDB(conf.MySQL)
	if err != nil {
		return fmt.Errorf("push: 打开 MySQL: %w", err)
	}
	redisClient := newRedisClient(conf.Redis)
	reg, err := route.NewRegistry(redisClient)
	if err != nil {
		_ = db.Close()
		_ = redisClient.Close()
		return fmt.Errorf("push: 创建路由注册表: %w", err)
	}
	tokenSvc, err := pushpkg.NewTokenService(db)
	if err != nil {
		_ = db.Close()
		_ = redisClient.Close()
		return err
	}

	group := conf.Push.GroupID
	if group == "" {
		group = "im-push"
	}
	chCons, err := kafkastore.NewConsumer(kafkastore.ConsumerOptions{
		Brokers: conf.Kafka.Brokers, GroupID: group, Topic: kafkastore.TopicChannelEvents, Logger: log, AtEndOnReset: true,
	})
	if err != nil {
		_ = db.Close()
		_ = redisClient.Close()
		return fmt.Errorf("push: 创建频道事件消费者: %w", err)
	}
	usrCons, err := kafkastore.NewConsumer(kafkastore.ConsumerOptions{
		Brokers: conf.Kafka.Brokers, GroupID: group + "-user", Topic: kafkastore.TopicUserEvents, Logger: log, AtEndOnReset: true,
	})
	if err != nil {
		chCons.Close()
		_ = db.Close()
		_ = redisClient.Close()
		return fmt.Errorf("push: 创建用户事件消费者: %w", err)
	}

	metrics.Init()
	metrics.RegisterDBPool("push", db)
	online := func(c context.Context, uid string) (map[string]pushpkg.OnlineRoute, error) {
		m, err := reg.LookupDeviceMap(c, uid)
		if err != nil {
			return nil, err
		}
		out := make(map[string]pushpkg.OnlineRoute, len(m))
		for did, ri := range m {
			out[did] = pushpkg.OnlineRoute{Class: ri.Class, Platform: ri.Platform, AppState: ri.AppState}
		}
		return out, nil
	}

	svc, err := pushpkg.NewService(pushpkg.ServiceOptions{
		Provider: provider, Store: sqlcgen.New(db), Online: online, Tokens: tokenSvc,
		Senders:    pushpkg.NewSendersFromConfig(conf.Push, nil),
		ChConsumer: chCons, UsrConsumer: usrCons, Registry: metrics.Registry(), Logger: log,
	})
	if err != nil {
		chCons.Close()
		usrCons.Close()
		_ = db.Close()
		_ = redisClient.Close()
		return fmt.Errorf("push: 初始化推送服务: %w", err)
	}

	lifeCtx, lifeCancel := context.WithCancel(context.Background())
	r.cancel = lifeCancel
	r.svc = svc
	r.db = db
	r.redis = redisClient
	r.started = true

	go func() {
		defer close(r.done)
		if err := svc.Run(lifeCtx); err != nil && lifeCtx.Err() == nil {
			select {
			case r.fatal <- fmt.Errorf("push: 服务异常退出: %w", err):
			default:
			}
		}
	}()
	log.Info("push 角色已启动", "group_id", group)
	return nil
}

func (r *pushRole) Stop(ctx context.Context) error {
	if r.stopped {
		return nil
	}
	r.stopped = true
	if !r.started {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if r.cancel != nil {
		r.cancel()
	}
	if r.svc != nil {
		r.svc.Close()
	}
	select {
	case <-r.done:
	case <-ctx.Done():
	}
	if r.db != nil {
		_ = r.db.Close()
	}
	if r.redis != nil {
		_ = r.redis.Close()
	}
	return nil
}
