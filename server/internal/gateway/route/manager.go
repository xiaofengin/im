package route

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/gateway/conn"
	"github.com/xiaofeng/im/server/internal/gateway/connmanager"
	"github.com/xiaofeng/im/server/pkg/errs"
)

// 关闭码（见 docs/design/protocol.md §6）。
const (
	// CloseReplaced：同一设备建立了新连接，旧连接被替换。
	CloseReplaced = 4005
	// CloseKicked：被同类端的新设备踢下线。
	CloseKicked = 4002
)

const (
	defaultUnregisterTimeout = 2 * time.Second
	defaultRenewTimeout      = 5 * time.Second
	minRenewInterval         = time.Second
	// devShardCount 是 Register 串行锁的分片数。
	devShardCount = 256
)

// ConfigProvider 返回当前生效的配置。生产实现是 *config.Store，
// 它的 Get 在热更新后返回新快照；Manager 每次登录都重新读取，
// 因此多端数量与策略的调整无需重启。
type ConfigProvider interface {
	Get() *config.Config
}

// KickRequest 是跨网关踢人指令。带上 uid/device_id/conn_id，
// 目标网关可以精确定位连接；P2-9 的 internal.Gateway.Kick 实现它。
type KickRequest struct {
	GatewayID string // 目标网关
	UID       string
	DeviceID  string
	Route     RouteInfo
	Code      int
	Reason    string
}

// RemoteKicker 把踢人指令送到连接所在的其他网关。
// 未装配时跨网关踢人只记日志。
type RemoteKicker interface {
	Kick(ctx context.Context, req KickRequest) error
}

// ManagerOptions 是 Manager 的可选参数。
type ManagerOptions struct {
	// GatewayID 是本网关的 ID，用于写入路由并判断目标是否在本机。
	GatewayID string
	// RemoteKicker 处理跨网关踢人，可为 nil。
	RemoteKicker RemoteKicker
	// UnregisterTimeout 是关闭连接时注销路由的超时。默认 2s。
	UnregisterTimeout time.Duration
	// Now 注入时钟，仅供测试。
	Now func() time.Time
	// Logger 可为 nil。
	Logger *slog.Logger
}

// Store 是 Manager 依赖的路由存储能力，*Registry 是生产实现。
// 抽出接口便于对续期循环等时序逻辑做确定性测试。
type Store interface {
	Register(ctx context.Context, in RegisterInput) (RegisterResult, error)
	Unregister(ctx context.Context, uid, deviceID string, connID int64) (bool, error)
	Renew(ctx context.Context, uids []string, ttl time.Duration) error
}

// Manager 是路由注册与多端策略的执行器。
type Manager struct {
	reg  Store
	mgr  *connmanager.Manager
	cfg  ConfigProvider
	opts ManagerOptions
	log  *slog.Logger
	now  func() time.Time

	// devMu 按 uid+device_id 串行化 Register。一次注册包含
	// 「ConnManager.Add → Redis 写入」两步，不同步的话，同一设备在
	// 同一网关并发重连时，两步的先后顺序可能交错，出现本地索引指向
	// 新连接、Redis 路由却指向旧连接的分裂（新连接收不到下行，
	// 旧连接已被踢）。不同 device key 落到同一把锁只会多串行化。
	devMu [devShardCount]sync.Mutex

	mu     sync.Mutex
	cancel context.CancelFunc // 续期循环的取消函数；nil 表示未启动
	done   chan struct{}
}

// devLock 返回 device key 对应的串行锁。
// SetAppState 更新在线路由的 App 前后台状态。Store 不支持时视为成功（兼容测试 fake）。
func (m *Manager) SetAppState(ctx context.Context, uid, deviceID, appState string) error {
	if s, ok := m.reg.(interface {
		SetAppState(context.Context, string, string, string) error
	}); ok {
		return s.SetAppState(ctx, uid, deviceID, appState)
	}
	return nil
}

func (m *Manager) devLock(uid, deviceID string) *sync.Mutex {
	return &m.devMu[fnv32a(uid+"\x00"+deviceID)%devShardCount]
}

// fnv32a 是 FNV-1a 32 位哈希，只用于把 device key 均分到 devMu。
func fnv32a(s string) uint32 {
	const offset32, prime32 = 2166136261, 16777619
	h := uint32(offset32)
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= prime32
	}
	return h
}

// NewManager 创建管理器。reg、mgr、cfg 不能为 nil。
func NewManager(reg Store, mgr *connmanager.Manager, cfg ConfigProvider, opts ManagerOptions) (*Manager, error) {
	if reg == nil {
		return nil, errors.New("route: registry 不能为 nil")
	}
	if mgr == nil {
		return nil, errors.New("route: connmanager 不能为 nil")
	}
	if cfg == nil {
		return nil, errors.New("route: config provider 不能为 nil")
	}
	if opts.GatewayID == "" {
		return nil, errors.New("route: gateway id 不能为空")
	}
	if opts.UnregisterTimeout <= 0 {
		opts.UnregisterTimeout = defaultUnregisterTimeout
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	return &Manager{reg: reg, mgr: mgr, cfg: cfg, opts: opts, log: log, now: opts.Now}, nil
}

// Register 在鉴权成功后登记连接与路由，并执行同设备替换 / 多端策略。
//
// 返回 *errs.Error（11006）表示配置为拒绝新登录且同类端已达上限；
// 调用方应回错误帧并关闭连接。Redis 故障不会阻断登录：路由是尽力而为，
// 失败只记日志，客户端重连后会重新注册。
func (m *Manager) Register(ctx context.Context, c conn.Conn) error {
	meta := c.Meta()
	if meta.UID == "" || meta.DeviceID == "" {
		return errors.New("route: 连接未鉴权，不能注册路由")
	}

	// 同一 device key 的注册串行执行，保证本地索引与 Redis 路由的
	// 最终指向一致（见 devMu 注释）。
	lock := m.devLock(meta.UID, meta.DeviceID)
	lock.Lock()
	defer lock.Unlock()

	// 本网关内的同设备替换：Add 会原子摘除旧连接并返回它。
	old, replaced, err := m.mgr.Add(c)
	if err != nil {
		return fmt.Errorf("route: 加入连接管理: %w", err)
	}

	conf := m.cfg.Get()
	policy := conf.MultiDevice
	class := policy.ClassOf(meta.Platform)
	limit := policy.Limits[class]
	mode := Mode(policy.Mode)
	if mode != ModeReject {
		mode = ModeKick
	}
	ttl := time.Duration(conf.Gateway.RouteTTL)
	if ttl <= 0 {
		ttl = DefaultTTL
	}

	res, err := m.reg.Register(ctx, RegisterInput{
		UID:      meta.UID,
		DeviceID: meta.DeviceID,
		Info: RouteInfo{
			GW:       m.opts.GatewayID,
			ConnID:   c.ID(),
			Platform: meta.Platform,
			LoginAt:  m.now().UnixMilli(),
		},
		Class:             class,
		Limit:             limit,
		Mode:              mode,
		ReplacingExisting: replaced,
		TTL:               ttl,
	})
	if err != nil {
		// fail-open：Redis 不可用时不允许拖垮登录。路由缺失只影响下行推送，
		// 客户端重连或下一轮续期会补齐。
		m.log.WarnContext(ctx, "注册路由失败，登录继续（fail-open）",
			"conn", c.ID(), "uid", meta.UID, "device", meta.DeviceID, "err", err)
		return nil
	}

	if res.Rejected {
		// 脚本没有写入本次路由；把刚加入本地索引的连接摘除，
		// 由调用方回 11006 并关闭连接。
		m.mgr.Remove(c)
		m.log.InfoContext(ctx, "同类端在线设备数已达上限，拒绝登录",
			"conn", c.ID(), "uid", meta.UID, "device", meta.DeviceID, "class", class, "limit", limit)
		return errs.Newf(commonv1.Code_CODE_DEVICE_LIMIT, "同类端在线设备数已达上限（%s）", class)
	}

	// 本网关内被替换的旧连接。它已从 ConnManager 摘除，Close 只是通知客户端。
	if replaced && old != nil {
		old.Close(CloseReplaced, "同一设备建立了新连接")
	}
	// 跨网关（或本网关）的同设备旧连接：用路由里的 conn_id 找到它。
	if res.Replaced != nil && res.Replaced.ConnID != c.ID() {
		m.kickRoute(ctx, meta.UID, meta.DeviceID, *res.Replaced, CloseReplaced, "同一设备建立了新连接")
	}
	// 超出数量上限、被脚本摘除路由的设备。
	for _, victim := range res.Victims {
		m.kickRoute(ctx, meta.UID, meta.DeviceID, victim, CloseKicked, "被同类端的新设备踢下线")
	}
	return nil
}

// OnClose 在连接完全关闭后清理本地索引与路由。
// WSConn 的 onClose 回调在读写循环都退出后调用它，因此必须尽快返回：
// Redis 操作有 UnregisterTimeout 上限，失败只记日志。
func (m *Manager) OnClose(c conn.Conn) {
	m.mgr.Remove(c)

	meta := c.Meta()
	if meta.UID == "" || meta.DeviceID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), m.opts.UnregisterTimeout)
	defer cancel()
	removed, err := m.reg.Unregister(ctx, meta.UID, meta.DeviceID, c.ID())
	if err != nil {
		m.log.WarnContext(ctx, "注销路由失败（等待 TTL 过期回收）",
			"conn", c.ID(), "uid", meta.UID, "device", meta.DeviceID, "err", err)
		return
	}
	if removed {
		m.log.Debug("路由已注销", "conn", c.ID(), "uid", meta.UID, "device", meta.DeviceID)
	}
}

// kickRoute 关闭一条路由对应的连接。目标在本网关注销本地连接；
// 在其他网关则交给 RemoteKicker（P2-9），未装配时只记日志。
func (m *Manager) kickRoute(ctx context.Context, uid, deviceID string, r RouteInfo, code int, reason string) {
	if r.GW == "" || r.GW == m.opts.GatewayID {
		if c, ok := m.mgr.Get(r.ConnID); ok {
			c.Close(code, reason)
		}
		// 找不到说明是残留路由（连接已断开，键还没过期），忽略。
		return
	}
	if m.opts.RemoteKicker == nil {
		m.log.WarnContext(ctx, "跨网关踢人未装配 RemoteKicker（P2-9），仅记录",
			"victim_gw", r.GW, "victim_conn", r.ConnID, "code", code)
		return
	}
	if err := m.opts.RemoteKicker.Kick(ctx, KickRequest{
		GatewayID: r.GW,
		UID:       uid,
		DeviceID:  deviceID,
		Route:     r,
		Code:      code,
		Reason:    reason,
	}); err != nil {
		m.log.WarnContext(ctx, "跨网关踢人失败",
			"victim_gw", r.GW, "victim_conn", r.ConnID, "code", code, "err", err)
	}
}

// Start 启动路由 TTL 续期循环（在独立 goroutine 中做 Redis I/O，
// 不占用时间轮等共享 goroutine）。可重复调用，第二次起 no-op。
func (m *Manager) Start(ctx context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	m.cancel = cancel
	m.done = make(chan struct{})
	go m.renewLoop(ctx, m.done)
}

// Stop 停止续期循环并等待退出。可重复调用。
func (m *Manager) Stop() {
	m.mu.Lock()
	cancel := m.cancel
	done := m.done
	m.cancel = nil
	m.done = nil
	m.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	<-done
}

func (m *Manager) renewLoop(ctx context.Context, done chan struct{}) {
	defer close(done)
	for {
		timer := time.NewTimer(m.renewInterval())
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		m.renewOnce(ctx)
	}
}

// renewInterval 读取当前配置的续期周期。热更新后下一拍生效；
// 下限 1s 防止误配置 0 造成忙循环。
func (m *Manager) renewInterval() time.Duration {
	d := time.Duration(m.cfg.Get().Gateway.RouteRenewInterval)
	if d < minRenewInterval {
		d = minRenewInterval
	}
	return d
}

// renewOnce 为本地每个有已鉴权连接的用户续期路由键。
func (m *Manager) renewOnce(parent context.Context) {
	uids := m.localUIDs()
	if len(uids) == 0 {
		return
	}
	ttl := time.Duration(m.cfg.Get().Gateway.RouteTTL)
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	ctx, cancel := context.WithTimeout(parent, defaultRenewTimeout)
	defer cancel()
	if err := m.reg.Renew(ctx, uids, ttl); err != nil {
		m.log.WarnContext(ctx, "路由 TTL 续期失败", "uids", len(uids), "err", err)
	}
}

// localUIDs 返回本网关上有已鉴权连接的用户（去重）。
func (m *Manager) localUIDs() []string {
	seen := make(map[string]struct{})
	m.mgr.Range(func(c conn.Conn) bool {
		if uid := c.Meta().UID; uid != "" {
			seen[uid] = struct{}{}
		}
		return true
	})
	out := make([]string, 0, len(seen))
	for uid := range seen {
		out = append(out, uid)
	}
	return out
}
