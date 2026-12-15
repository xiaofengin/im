// Package fanout 实现在线事件的扩散投递（P3-6）：查路由 → 按网关聚合 → 批量推送完整事件。
//
// # 流程
//
//  1. 接收者去重（空 uid 忽略），通过 route.Registry.LookupMany 批量查询
//     Redis 路由表（pipeline HGETALL），得到每个在线用户的网关信息；
//  2. 按网关聚合：同一个网关上的同一用户只生成一个 PushTarget（uid，空
//     device_id）。网关侧 downlink.Server.Push 会向本机该用户的所有在线连接
//     投递 EVENT_PUSH，因此一个用户多台设备在同一个网关、或分散在多个网关
//     时都能各收到一次，且不会因路由里的重复设备字段重复投递；
//  3. 每个网关一次 internal.Gateway.Push 批量 RPC，Payload 为完整的
//     EventPush{events}（例如 message.new 携带完整 Message），避免逐条事件
//     逐连接发送；
//  4. 各网关并行推送，单个网关失败（未注册、RPC 错误、超时）不影响其他
//     网关，错误汇总返回；在线投递是尽力而为，可靠性由 seq 同步兜底，
//     失败不会回滚已落库的消息。
//
// 路由表在 Redis 里可能短暂残留已断开连接（网关异常退出、TTL 未到期），
// 网关侧 Push 会用本地 ConnManager 校验，残留路由只表现为 delivered=0，
// 不会把事件送错人。
package fanout

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	internalv1 "github.com/xiaofeng/im/server/gen/proto/im/rpc/v1"
	"github.com/xiaofeng/im/server/internal/gateway/route"
)

const defaultPushTimeout = 3 * time.Second

// ErrNoEvents 表示 Publish 没有收到任何非 nil 事件。
var ErrNoEvents = errors.New("fanout: 事件不能为空")

// RouteStore 是路由查询能力，*route.Registry 满足。
type RouteStore interface {
	LookupMany(ctx context.Context, uids []string) (map[string][]route.RouteInfo, error)
}

// ClientProvider 按网关 ID 提供 internal.Gateway 客户端（*downlink.ClientPool 满足）。
type ClientProvider interface {
	GatewayClient(ctx context.Context, gatewayID string) (internalv1.GatewayClient, error)
}

// Options 是 New 的参数。Routes 与 Clients 必填。
type Options struct {
	Routes  RouteStore
	Clients ClientProvider
	Logger  *slog.Logger
	// PushTimeout 是单个网关 Push RPC 的超时，默认 3s。
	PushTimeout time.Duration
}

// Result 是一次投递的统计。
type Result struct {
	// Recipients 是去重后的接收者 uid 数（包含离线的）。
	Recipients int
	// Gateways 是需要推送的网关数（有路由命中的）。
	Gateways int
	// Delivered 是各网关返回的送达连接数之和。
	Delivered uint32
}

// Publisher 是在线扩散投递器。并发安全。
type Publisher struct {
	routes      RouteStore
	clients     ClientProvider
	log         *slog.Logger
	pushTimeout time.Duration
}

// New 创建 Publisher。Routes 或 Clients 为 nil 返回错误。
func New(opts Options) (*Publisher, error) {
	if opts.Routes == nil {
		return nil, errors.New("fanout: RouteStore 不能为 nil")
	}
	if opts.Clients == nil {
		return nil, errors.New("fanout: ClientProvider 不能为 nil")
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	timeout := opts.PushTimeout
	if timeout <= 0 {
		timeout = defaultPushTimeout
	}
	return &Publisher{
		routes:      opts.Routes,
		clients:     opts.Clients,
		log:         log,
		pushTimeout: timeout,
	}, nil
}

// Publish 把 events 投递给 recipients 中当前在线的用户。
//
// 返回统计与错误：路由查询失败直接返回错误不做推送；部分网关推送失败时
// 其余网关仍会继续推送，Result 中仍包含成功送达数，错误通过 errors.Join
// 汇总。没有在线路由时返回零值统计和 nil 错误。
func (p *Publisher) Publish(ctx context.Context, recipients []string, events ...*eventv1.Event) (Result, error) {
	if p == nil {
		return Result{}, errors.New("fanout: Publisher 未初始化")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	validEvents := make([]*eventv1.Event, 0, len(events))
	for _, e := range events {
		if e != nil {
			validEvents = append(validEvents, e)
		}
	}
	if len(validEvents) == 0 {
		return Result{}, ErrNoEvents
	}

	uids := dedupeRecipients(recipients)
	res := Result{Recipients: len(uids)}
	if len(uids) == 0 {
		return res, nil
	}

	routes, err := p.routes.LookupMany(ctx, uids)
	if err != nil {
		return res, fmt.Errorf("fanout: 查询路由: %w", err)
	}

	// 按网关聚合：gw -> uid 集合。
	byGW := make(map[string]map[string]struct{})
	for _, uid := range uids {
		for _, ri := range routes[uid] {
			if ri.GW == "" {
				continue
			}
			set := byGW[ri.GW]
			if set == nil {
				set = make(map[string]struct{})
				byGW[ri.GW] = set
			}
			set[uid] = struct{}{}
		}
	}
	if len(byGW) == 0 {
		return res, nil
	}

	gateways := make([]string, 0, len(byGW))
	for gw := range byGW {
		gateways = append(gateways, gw)
	}
	sort.Strings(gateways)
	res.Gateways = len(gateways)

	eventsPB := &eventv1.EventPush{Events: validEvents}
	type outcome struct {
		delivered uint32
		err       error
	}
	outcomes := make([]outcome, len(gateways))

	var wg sync.WaitGroup
	for i, gw := range gateways {
		targets := buildTargets(byGW[gw])
		wg.Go(func() {
			delivered, err := p.pushGateway(ctx, gw, targets, eventsPB)
			outcomes[i] = outcome{delivered: delivered, err: err}
		})
	}
	wg.Wait()

	var errs []error
	for i, o := range outcomes {
		res.Delivered += o.delivered
		if o.err != nil {
			errs = append(errs, fmt.Errorf("fanout: 推送网关 %s: %w", gateways[i], o.err))
		}
	}
	return res, errors.Join(errs...)
}

// PublishEvent 是单事件的便捷方法，失败时记录警告日志并返回 error。
// 供 SEND_MSG 等调用方在后台 goroutine 中使用。
func (p *Publisher) PublishEvent(ctx context.Context, recipients []string, event *eventv1.Event) error {
	res, err := p.Publish(ctx, recipients, event)
	if err != nil {
		if p != nil && p.log != nil {
			p.log.WarnContext(ctx, "在线事件投递失败",
				"recipients", res.Recipients, "gateways", res.Gateways,
				"delivered", res.Delivered, "err", err)
		}
		return err
	}
	if p != nil && p.log != nil {
		p.log.DebugContext(ctx, "在线事件投递完成",
			"recipients", res.Recipients, "gateways", res.Gateways, "delivered", res.Delivered)
	}
	return nil
}

func (p *Publisher) pushGateway(ctx context.Context, gw string, targets []*internalv1.PushTarget, events *eventv1.EventPush) (uint32, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	pctx, cancel := context.WithTimeout(ctx, p.pushTimeout)
	defer cancel()

	client, err := p.clients.GatewayClient(pctx, gw)
	if err != nil {
		return 0, fmt.Errorf("获取网关客户端: %w", err)
	}
	resp, err := client.Push(pctx, &internalv1.PushReq{
		Targets: targets,
		Events:  events,
	})
	if err != nil {
		return 0, fmt.Errorf("Push RPC: %w", err)
	}
	if resp == nil {
		return 0, nil
	}
	return resp.GetDelivered(), nil
}

func dedupeRecipients(recipients []string) []string {
	seen := make(map[string]struct{}, len(recipients))
	out := make([]string, 0, len(recipients))
	for _, uid := range recipients {
		if uid == "" {
			continue
		}
		if _, dup := seen[uid]; dup {
			continue
		}
		seen[uid] = struct{}{}
		out = append(out, uid)
	}
	return out
}

func buildTargets(uids map[string]struct{}) []*internalv1.PushTarget {
	names := make([]string, 0, len(uids))
	for uid := range uids {
		names = append(names, uid)
	}
	sort.Strings(names)
	targets := make([]*internalv1.PushTarget, 0, len(names))
	for _, uid := range names {
		// device_id 留空：网关向该用户在本机的所有在线连接投递。
		targets = append(targets, &internalv1.PushTarget{Uid: uid})
	}
	return targets
}
