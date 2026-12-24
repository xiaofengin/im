package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/xiaofeng/im/server/internal/webhook"
)

// webhookRole 是 Webhook 角色（P12-3）：消费 Kafka 事件，按订阅签名投递、
// 指数退避重试并把最终失败的死信写入 MySQL webhook_dead_letters 表。
type webhookRole struct {
	deps   Deps
	cancel context.CancelFunc
	svc    *webhook.Service
	db     *sql.DB
	fatal  chan error
	done   chan struct{}

	started bool
	stopped bool
}

// NewWebhookRole 构造 Webhook 分发角色（P12-3 实现）。
func NewWebhookRole(deps Deps) (Role, error) { return newWebhookRole(deps) }

func newWebhookRole(deps Deps) (Role, error) {
	return &webhookRole{deps: deps, fatal: make(chan error, 1), done: make(chan struct{})}, nil
}

func (r *webhookRole) Name() string        { return "webhook" }
func (r *webhookRole) Fatal() <-chan error { return r.fatal }

func (r *webhookRole) Start(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if r.started {
		return errors.New("webhook: 角色已启动")
	}
	provider := configProvider{store: r.deps.ConfigStore, static: r.deps.Cfg}
	conf := provider.Get()
	if conf == nil {
		return errors.New("webhook: 配置为空")
	}
	log := r.deps.Log
	if log == nil {
		log = slog.Default()
	}
	db, err := openMySQLDB(conf.MySQL)
	if err != nil {
		return fmt.Errorf("webhook: 打开 MySQL: %w", err)
	}
	lifeCtx, lifeCancel := context.WithCancel(context.Background())
	svc, err := webhook.NewService(webhook.ServiceOptions{
		Provider: provider, Brokers: conf.Kafka.Brokers, DB: db, Logger: log.With("role", "webhook"),
	})
	if err != nil {
		_ = db.Close()
		lifeCancel()
		return fmt.Errorf("webhook: 初始化服务: %w", err)
	}
	r.cancel = lifeCancel
	r.svc = svc
	r.db = db
	r.started = true

	go func() {
		defer close(r.done)
		if err := svc.Run(lifeCtx); err != nil && lifeCtx.Err() == nil {
			select {
			case r.fatal <- fmt.Errorf("webhook: 服务异常退出: %w", err):
			default:
			}
		}
	}()
	log.With("role", "webhook").Info("webhook 角色已启动", "subscriptions", len(conf.Webhook.Subscriptions), "group_id", conf.Webhook.GroupID)
	return nil
}

func (r *webhookRole) Stop(ctx context.Context) error {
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
	return nil
}
