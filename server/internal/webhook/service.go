package webhook

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"sync"
	"time"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/config"
	kafkastore "github.com/xiaofeng/im/server/internal/store/kafka"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

// ConfigProvider 与角色层共享热更新配置（*config.Store 满足）。
type ConfigProvider interface {
	Get() *config.Config
}

// ServiceOptions 装配 Webhook 消费与分发服务。
type ServiceOptions struct {
	Provider configProvider
	Brokers  []string
	DB       *sql.DB
	Client   HTTPDoer
	Sleep    func(context.Context, time.Duration) error
	Now      func() time.Time
	Logger   *slog.Logger
}

// Service 消费 im.channel.events 与 im.user.events 并投递到匹配的订阅。
type Service struct {
	provider  configProvider
	log       *slog.Logger
	disp      *Dispatcher
	chCons    *kafkastore.Consumer
	usrCons   *kafkastore.Consumer
	cancel    context.CancelFunc
	closeOnce sync.Once
}

type mysqlSink struct{ q *sqlcgen.Queries }

func (s mysqlSink) RecordDeadLetter(ctx context.Context, dl DeadLetter) error {
	return s.q.InsertWebhookDeadLetter(ctx, sqlcgen.InsertWebhookDeadLetterParams{
		WebhookID: dl.WebhookID, EventType: dl.EventType, Cid: dl.CID, Seq: dl.Seq,
		Payload: dl.Payload, LastError: dl.LastError, Attempts: int32(dl.Attempts), CreatedAt: dl.CreatedAt.UnixMilli(),
	})
}

// NewService 创建 Webhook 服务。Brokers 必填；DB 可为 nil（死信只记日志）。
func NewService(opts ServiceOptions) (*Service, error) {
	if len(opts.Brokers) == 0 {
		return nil, errors.New("webhook: brokers 不能为空")
	}
	provider := opts.Provider
	if provider == nil {
		provider = staticProvider{config.Default()}
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	var sink DeadLetterSink
	if opts.DB != nil {
		sink = mysqlSink{q: sqlcgen.New(opts.DB)}
	}
	disp := NewDispatcher(DispatcherOptions{
		Provider: provider, Sink: sink, Client: opts.Client, Sleep: opts.Sleep, Now: opts.Now, Logger: log,
	})
	group := provider.Get().Webhook.GroupID
	if group == "" {
		group = "im-webhook"
	}
	chCons, err := kafkastore.NewConsumer(kafkastore.ConsumerOptions{
		Brokers: opts.Brokers, GroupID: group, Topic: kafkastore.TopicChannelEvents, Logger: log,
	})
	if err != nil {
		return nil, err
	}
	usrCons, err := kafkastore.NewConsumer(kafkastore.ConsumerOptions{
		Brokers: opts.Brokers, GroupID: group + "-user", Topic: kafkastore.TopicUserEvents, Logger: log,
	})
	if err != nil {
		chCons.Close()
		return nil, err
	}
	return &Service{provider: provider, log: log, disp: disp, chCons: chCons, usrCons: usrCons}, nil
}

// HandleEvent 把事件匹配到当前生效的订阅并入队；始终返回 nil（队列满时阻塞形成背压），
// 避免普通投递失败中断 Kafka 消费循环。
func (s *Service) HandleEvent(ctx context.Context, ev *eventv1.Event) error {
	subs := s.provider.Get().Webhook.Subscriptions
	for _, sub := range subs {
		if sub.ID == "" || sub.URL == "" || !MatchSubscription(sub, ev) {
			continue
		}
		if err := s.disp.Enqueue(ctx, sub, ev); err != nil {
			// ctx 取消（进程退出）：返回 nil 让 Consumer 停止时按取消路径正常退出
			return nil
		}
	}
	return nil
}

// Run 启动 worker 池与两个消费循环；直到 ctx 取消或不可恢复错误。
func (s *Service) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.disp.Start(ctx)
	defer s.disp.Stop(ctx)

	errCh := make(chan error, 2)
	go func() { errCh <- s.supervise(ctx, s.chCons) }()
	go func() { errCh <- s.supervise(ctx, s.usrCons) }()

	select {
	case <-ctx.Done():
		return nil
	case err := <-errCh:
		cancel()
		return err
	}
}

func (s *Service) supervise(ctx context.Context, c *kafkastore.Consumer) error {
	for {
		if err := c.Run(ctx, s.HandleEvent); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			s.log.Warn("webhook Kafka 消费中断，2s 后重试", "err", err)
			t := time.NewTimer(2 * time.Second)
			select {
			case <-ctx.Done():
				t.Stop()
				return nil
			case <-t.C:
			}
			continue
		}
		return nil
	}
}

// Close 关闭消费者和后台连接。可重复调用。
func (s *Service) Close() {
	s.closeOnce.Do(func() {
		s.chCons.Close()
		s.usrCons.Close()
		if s.cancel != nil {
			s.cancel()
		}
	})
}

// Stats 返回投递统计。
func (s *Service) Stats() Stats { return s.disp.Stats() }
