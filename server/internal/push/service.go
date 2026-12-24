package push

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/logic/channel"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

// ConfigProvider 读取当前配置快照。
type ConfigProvider interface {
	Get() *config.Config
}

// RecipientStore 是推送角色查询收件人、会话设置、token 与角标依赖的最小存储接口。
// *sqlcgen.Queries 直接实现。
type RecipientStore interface {
	GetChannel(ctx context.Context, cid string) (sqlcgen.Channel, error)
	ListChannelMemberUIDs(ctx context.Context, cid string) ([]string, error)
	GetUserConversation(ctx context.Context, arg sqlcgen.GetUserConversationParams) (sqlcgen.UserConversation, error)
	GetUser(ctx context.Context, uid string) (sqlcgen.User, error)
	ListPushTokensByUIDs(ctx context.Context, uids []string) ([]sqlcgen.ListPushTokensByUIDsRow, error)
	ListUserBadgeUnreads(ctx context.Context, uid string) ([]sqlcgen.ListUserBadgeUnreadsRow, error)
}

// OnlineLookup 返回某用户当前在线路由（按 device_id 索引）。
type OnlineLookup func(ctx context.Context, uid string) (map[string]OnlineRoute, error)

// TokenInvalidator 清理已失效的推送 token（*TokenService 实现）。
type TokenInvalidator interface {
	InvalidateToken(ctx context.Context, provider, token string) (int64, error)
}

// EventConsumer 是带 Kafka key 的事件消费接口（*kafkastore.Consumer 实现）。
type EventConsumer interface {
	RunWithKey(ctx context.Context, handle func(context.Context, string, *eventv1.Event) error) error
	Close()
}

// ServiceOptions 装配推送服务。
type ServiceOptions struct {
	Provider    ConfigProvider
	Brokers     []string
	Store       RecipientStore
	Online      OnlineLookup
	Tokens      TokenInvalidator
	Senders     map[string]Sender
	ChConsumer  EventConsumer
	UsrConsumer EventConsumer
	Registry    prometheus.Registerer
	Sleep       func(context.Context, time.Duration) error
	Logger      *slog.Logger
	// DisableConsumers 为 true 时不消费 Kafka（单元测试直接调用 HandleChannelEvent/HandleUserEvent）。
	DisableConsumers bool
}

type staticPushProvider struct{ c *config.Config }

func (p staticPushProvider) Get() *config.Config { return p.c }

// NewSendersFromConfig 根据配置构造全部凭据齐全的推送适配器。
func NewSendersFromConfig(pc config.PushConfig, client *http.Client) map[string]Sender {
	out := map[string]Sender{}
	if pc.APNs.KeyID != "" && pc.APNs.TeamID != "" && pc.APNs.Topic != "" {
		if s, err := NewAPNsSender(pc.APNs, nil, nil); err == nil {
			out["apns"] = s
		}
	}
	if pc.FCM.ProjectID != "" {
		if s, err := NewFCMSender(pc.FCM, client, nil); err == nil {
			out["fcm"] = s
		}
	}
	for k, v := range NewVendorSenders(pc, client, nil) {
		out[k] = v
	}
	return out
}

// Service 离线推送核心服务：消费事件 → 收件人/免打扰/离线/隐私决策 → 角标 → 合并 → 重试发送与失效清理。
type Service struct {
	provider ConfigProvider
	store    RecipientStore
	online   OnlineLookup
	tokens   TokenInvalidator
	senders  map[string]Sender
	badge    *BadgeCalculator
	merger   *Merger
	metrics  *PushMetrics
	sleep    func(context.Context, time.Duration) error
	log      *slog.Logger

	chCons           EventConsumer
	usrCons          EventConsumer
	cancel           context.CancelFunc
	closeOnce        sync.Once
	disableConsumers bool
}

func NewService(opts ServiceOptions) (*Service, error) {
	if opts.Store == nil {
		return nil, errors.New("push: RecipientStore 不能为空")
	}
	provider := opts.Provider
	if provider == nil {
		provider = staticPushProvider{config.Default()}
	}
	if opts.Online == nil {
		opts.Online = func(context.Context, string) (map[string]OnlineRoute, error) {
			return map[string]OnlineRoute{}, nil
		}
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	badgeCalc, err := NewBadgeCalculator(opts.Store)
	if err != nil {
		return nil, err
	}
	metrics := NewPushMetrics(opts.Registry)

	s := &Service{
		provider: provider, store: opts.Store, online: opts.Online, tokens: opts.Tokens,
		senders: opts.Senders, badge: badgeCalc, metrics: metrics, sleep: opts.Sleep, log: log,
		disableConsumers: opts.DisableConsumers,
	}
	if s.senders == nil {
		s.senders = map[string]Sender{}
	}
	merger, err := NewMerger(time.Duration(provider.Get().Push.MergeWindow), s.deliverTarget, log)
	if err != nil {
		return nil, err
	}
	s.merger = merger

	if !opts.DisableConsumers {
		group := provider.Get().Push.GroupID
		if group == "" {
			group = "im-push"
		}
		if opts.ChConsumer == nil || opts.UsrConsumer == nil {
			return nil, errors.New("push: 消费模式下必须注入 ChConsumer 与 UsrConsumer 消费者")
		}
		s.chCons = opts.ChConsumer
		s.usrCons = opts.UsrConsumer
	}
	return s, nil
}

func (s *Service) deliverTarget(ctx context.Context, t DevicePushTarget) {
	sender, ok := s.senders[t.Device.Provider]
	if !ok || sender == nil {
		s.log.WarnContext(ctx, "推送目标通道未配置适配器，跳过", "provider", t.Device.Provider)
		return
	}
	conf := s.provider.Get()
	policy := RetryPolicy{MaxRetries: conf.Push.MaxRetries}
	hooks := RetryHooks{
		Metrics: s.metrics,
		Sleep:   s.sleep,
		OnInvalidToken: func(c context.Context, provider, token string) {
			if s.tokens == nil {
				return
			}
			nctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if n, err := s.tokens.InvalidateToken(nctx, provider, token); err != nil {
				s.log.WarnContext(ctx, "清理失效推送 token 失败", "provider", provider, "err", err)
			} else if n > 0 {
				s.log.InfoContext(ctx, "已清理失效推送 token", "provider", provider, "rows", n)
			}
		},
	}
	attempts, err := DeliverWithRetry(ctx, sender, t, policy, hooks)
	if err != nil {
		s.log.WarnContext(ctx, "推送最终失败", "provider", t.Device.Provider, "attempts", attempts, "err", err)
	}
}

// HandleChannelEvent 处理 im.channel.events 新消息事件：解析收件人 → 决策与角标 → 提交合并器。
// 业务/通道失败只记日志与指标，不向 Kafka 消费循环返回错误避免毒消息阻塞 offset。
func (s *Service) HandleChannelEvent(ctx context.Context, ev *eventv1.Event) error {
	if ev == nil || ev.GetType() != eventv1.EventType_EVENT_MESSAGE_NEW {
		return nil
	}
	ch, err := s.store.GetChannel(ctx, ev.Cid)
	if err != nil || ch.Status != 1 {
		if err != nil {
			s.log.WarnContext(ctx, "查询频道失败，跳过推送", "cid", ev.Cid, "err", err)
		}
		return nil
	}
	uids, err := s.recipientUIDs(ctx, &ch)
	if err != nil {
		s.log.WarnContext(ctx, "解析收件人失败", "cid", ev.Cid, "err", err)
		return nil
	}
	msg := ev.GetMessageNew()
	if msg == nil {
		return nil
	}
	senderName := msg.SenderUid
	if u, err := s.store.GetUser(ctx, msg.SenderUid); err == nil && u.Nickname != "" {
		senderName = u.Nickname
	}
	channelName := ""
	if ch.Type == int8(channelv1.ConvType_CONV_TYPE_GROUP) {
		channelName = ch.Name
	}

	conf := s.provider.Get()
	// 按 200 一批批量拉取 push token，只为持有推送设备的用户查会话设置与角标
	candidates := make([]string, 0, len(uids))
	for _, uid := range uids {
		if uid != "" && uid != msg.SenderUid {
			candidates = append(candidates, uid)
		}
	}
	tokensByUID := make(map[string][]DeviceToken)
	for start := 0; start < len(candidates); start += 200 {
		end := min(start+200, len(candidates))
		rows, err := s.store.ListPushTokensByUIDs(ctx, candidates[start:end])
		if err != nil {
			s.log.WarnContext(ctx, "批量查询推送 token 失败", "cid", ev.Cid, "err", err)
			continue
		}
		for _, r := range rows {
			if r.PushToken == "" || r.PushProvider == "" {
				continue
			}
			tokensByUID[r.Uid] = append(tokensByUID[r.Uid], DeviceToken{
				UID: r.Uid, DeviceID: r.DeviceID, Platform: r.Platform, DeviceClass: r.DeviceClass,
				Provider: strings.ToLower(r.PushProvider), Token: r.PushToken,
			})
		}
	}

	for _, uid := range candidates {
		devices := tokensByUID[uid]
		if len(devices) == 0 {
			continue
		}
		if ctx.Err() != nil {
			return nil
		}
		uc, err := s.store.GetUserConversation(ctx, sqlcgen.GetUserConversationParams{Uid: uid, Cid: ev.Cid})
		if err != nil {
			continue
		}
		extra := ""
		if u, err := s.store.GetUser(ctx, uid); err == nil && u.Extra.Valid {
			extra = u.Extra.String
		}
		onlineMap, oerr := s.online(ctx, uid)
		if oerr != nil {
			s.log.WarnContext(ctx, "查询在线路由失败，按离线兜底推送", "uid", uid, "err", oerr)
			onlineMap = map[string]OnlineRoute{}
		}
		badge, berr := s.badge.Compute(ctx, uid)
		if berr != nil {
			s.log.WarnContext(ctx, "计算角标失败按 0 下发", "uid", uid, "err", berr)
		}
		convSettings := RecipientSettings{
			UID: uid, Muted: uc.Muted != 0, LeftSeq: uc.LeftSeq, Extra: extra,
		}
		targets := BuildDeviceTargets(ev, senderName, channelName, conf.Push.PrivacyMode, convSettings, devices, onlineMap, conf.Push.ForegroundPush, badge)
		for _, t := range targets {
			s.merger.Submit(ctx, t)
		}
	}
	return nil
}

func (s *Service) recipientUIDs(ctx context.Context, ch *sqlcgen.Channel) ([]string, error) {
	switch channelv1.ConvType(ch.Type) {
	case channelv1.ConvType_CONV_TYPE_SINGLE:
		a, b, err := channel.ParseSingleCID(ch.Cid)
		if err != nil {
			return nil, err
		}
		return []string{a, b}, nil
	case channelv1.ConvType_CONV_TYPE_GROUP:
		return s.store.ListChannelMemberUIDs(ctx, ch.Cid)
	case channelv1.ConvType_CONV_TYPE_SYSTEM:
		if uid, ok := strings.CutPrefix(ch.Cid, "n:"); ok && uid != "" {
			return []string{uid}, nil
		}
		return nil, nil
	default:
		return nil, nil
	}
}

// HandleUserEvent 处理 im.user.events 中的已读/设置/清空事件：向 APNs / FCM 设备下发静默角标刷新。
// uid 取 Kafka record key（producer 以 uid 作为分区键）。
func (s *Service) HandleUserEvent(ctx context.Context, key string, ev *eventv1.Event) error {
	if ev == nil {
		return nil
	}
	switch ev.GetType() {
	case eventv1.EventType_EVENT_CONVERSATION_READ, eventv1.EventType_EVENT_CONVERSATION_SETTINGS, eventv1.EventType_EVENT_CONVERSATION_CLEARED:
	default:
		return nil
	}
	uid := key
	if uid == "" {
		return nil
	}
	badge, err := s.badge.Compute(ctx, uid)
	if err != nil {
		s.log.WarnContext(ctx, "计算静默角标失败", "uid", uid, "err", err)
		return nil
	}
	rows, err := s.store.ListPushTokensByUIDs(ctx, []string{uid})
	if err != nil {
		return nil
	}
	for _, r := range rows {
		provider := strings.ToLower(r.PushProvider)
		if provider != "apns" && provider != "fcm" || r.PushToken == "" {
			continue
		}
		s.merger.Submit(ctx, DevicePushTarget{
			Device: DeviceToken{UID: r.Uid, DeviceID: r.DeviceID, Platform: r.Platform, DeviceClass: r.DeviceClass, Provider: provider, Token: r.PushToken},
			CID:    ev.Cid, Badge: badge, Silent: true, CollapseID: ev.Cid,
		})
	}
	return nil
}

// Run 启动两个 Kafka 消费循环与过期 token 周期清理，直到 ctx 取消或消费异常退出。
func (s *Service) Run(ctx context.Context) error {
	if s.disableConsumers {
		<-ctx.Done()
		return nil
	}
	ctx, cancel := context.WithCancel(ctx)
	s.cancel = cancel

	errCh := make(chan error, 2)
	go func() {
		err := s.chCons.RunWithKey(ctx, func(ctx context.Context, _ string, ev *eventv1.Event) error {
			return s.HandleChannelEvent(ctx, ev)
		})
		errCh <- err
	}()
	go func() {
		err := s.usrCons.RunWithKey(ctx, func(ctx context.Context, key string, ev *eventv1.Event) error {
			return s.HandleUserEvent(ctx, key, ev)
		})
		errCh <- err
	}()

	// 过期 token 清理 goroutine
	go s.cleanupLoop(ctx)

	select {
	case <-ctx.Done():
		return nil
	case err := <-errCh:
		if err != nil && ctx.Err() == nil {
			return err
		}
		return nil
	}
}

func (s *Service) cleanupLoop(ctx context.Context) {
	conf := s.provider.Get()
	days := conf.Push.StaleTokenDays
	interval := time.Duration(conf.Push.CleanupInterval)
	if interval <= 0 {
		interval = 24 * time.Hour
	}
	// 启动后先延迟 1 分钟执行首轮，避开启动高峰
	t := time.NewTimer(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if ts, ok := s.tokens.(interface {
				CleanupStaleTokens(context.Context, time.Duration, int) (int64, error)
			}); ok {
				nctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
				n, err := ts.CleanupStaleTokens(nctx, time.Duration(days)*24*time.Hour, 500)
				cancel()
				if err == nil && n > 0 {
					s.log.Info("过期推送 token 清理完成", "cleaned", n)
				}
			}
			t.Reset(interval)
		}
	}
}

// Close 关闭消费者并冲刷合并器剩余推送。可重复调用。
func (s *Service) Close() {
	s.closeOnce.Do(func() {
		if s.cancel != nil {
			s.cancel()
		}
		if s.chCons != nil {
			s.chCons.Close()
		}
		if s.usrCons != nil {
			s.usrCons.Close()
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := s.merger.Close(ctx); err != nil {
			s.log.Warn("推送合并器关闭冲刷异常", "err", err)
		}
	})
}
