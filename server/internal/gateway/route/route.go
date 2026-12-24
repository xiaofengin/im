// Package route 维护网关在 Redis 中的在线路由表与多端登录策略。
//
// # 存储
//
// 每个用户一个 Hash：route:{uid}，field = device_id，value = JSON：
//
//	{"gw":"gw-1","conn_id":"1234567890","class":"mobile","platform":1,"login_at":1700000000000}
//
// conn_id 序列化成字符串而不是数字：Snowflake ID 超过 2^53，而 Redis Lua
// 的 number 是 double，用数字传递会丢精度，注销时的比对删除就会失效。
//
// 键的 TTL 由存活网关定期续期（gateway.route_ttl / route_renew_interval）。
// 网关异常退出后，它的字段最多残留一个 TTL；消费方（P2-9 下行投递）仍需
// 用本地 ConnManager 校验 conn_id 是否存在，不能把 Redis 当权威数据源。
//
// # 原子性
//
// 注册与注销都在 Lua 脚本里完成：
//   - 注册：读旧值 → 判定同设备替换与同类端超限 → 写新值/删被踢字段，
//     跨网关并发登录时不会出现「都以为没超限」的竞态；
//   - 注销：比对删除，字段里的 conn_id 等于本连接的 ID 才删。快速重连时，
//     旧连接的关闭回调不会误删新连接的路由。
//
// # 登录流程
//
// Manager 把上述能力装配成一次登录的完整动作（由 authflow 的
// OnAuthenticated 钩子调用 Register）：
//
//  1. 从实时配置读端类型映射与数量上限（热更新：每次登录都重新读）；
//  2. ConnManager.Add：本网关内同设备重连在这里完成替换；
//  3. Registry.Register（Lua）：跨网关的同设备替换判定 + 同类端超限处理；
//  4. 按结果踢连接：同设备旧连接 4005，超限的最早登录设备 4002；
//     reject 模式则返回 11006，由 authflow 回错误帧并关闭新连接。
//
// 连接关闭时由 WSConn 的 onClose 调用 Manager.OnClose：先摘本地索引，
// 再用 Lua 比对删除 Redis 路由。
package route

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	// KeyPrefix 是路由键前缀，完整键为 KeyPrefix + uid。
	KeyPrefix = "route:"
	// DefaultTTL 是路由键的默认过期时间。
	DefaultTTL = 180 * time.Second
	// renewBatch 是每次 pipeline 续期的键数量上限，避免一次塞入过多命令。
	renewBatch = 1000
)

// Mode 是同类端超限时的处理策略。
type Mode string

const (
	// ModeKick 踢掉该类端最早登录的设备（关闭码 4002），允许新连接登录。
	ModeKick Mode = "kick"
	// ModeReject 拒绝新登录，业务码 11006 + 关闭码 4002。
	ModeReject Mode = "reject"
)

// RouteInfo 是路由表中的一个字段值。
type RouteInfo struct {
	GW       string `json:"gw"`             // 网关 ID
	ConnID   int64  `json:"conn_id,string"` // 网关连接 ID；字符串编码防止 Lua 精度丢失
	Class    string `json:"class"`          // 端类型（mobile/pc/web/...，由配置映射）
	Platform int32  `json:"platform"`       // commonv1.Platform 数值
	LoginAt  int64  `json:"login_at"`       // 登录时间，毫秒时间戳；超限时按它踢最早登录者
	// AppState 是 App 前后台状态："" 或 "foreground" 前台，"background" 后台。
	// 由客户端携带 PingReq 的 PING 或 SetAppState 上报更新，供离线推送判断 iOS 后台。
	AppState string `json:"app_state,omitempty"`
}

// RegisterInput 是一次路由注册的输入。
type RegisterInput struct {
	UID      string
	DeviceID string
	Info     RouteInfo // ConnID/GW/LoginAt 由调用方填写，Class/Platform 会被覆盖为下方字段
	Class    string
	Limit    int // 0 表示不限制
	Mode     Mode
	// ReplacingExisting 表示本网关刚刚替换了一条同 device_id 的旧连接。
	// 即使 Redis 里没有旧字段（例如旧连接注册时 Redis 故障），也按
	// 「替换」而非「新增设备」处理：reject 模式不能拒绝同一设备重连，
	// 否则旧连接已被本地摘除、新连接又被拒，会留下一段时间的僵尸连接。
	ReplacingExisting bool
	TTL               time.Duration
}

// RegisterResult 是注册脚本的判定结果。
type RegisterResult struct {
	// Replaced 是被同设备新连接替换掉的旧路由（nil 表示没有）。
	Replaced *RouteInfo
	// Victims 是超出同类端数量上限、需要踢下线的路由（脚本已删除其字段）。
	Victims []RouteInfo
	// Rejected 表示配置为拒绝新登录且已超限：脚本没有写入本次路由。
	Rejected bool
}

// Registry 是 Redis 路由表。
type Registry struct {
	client redis.UniversalClient
}

// NewRegistry 创建路由表。client 不能为 nil。
func NewRegistry(client redis.UniversalClient) (*Registry, error) {
	if client == nil {
		return nil, errors.New("route: redis client 不能为 nil")
	}
	return &Registry{client: client}, nil
}

// key 返回 uid 对应的路由键。
func key(uid string) string { return KeyPrefix + uid }

// Register 原子地注册一条路由，并返回同设备替换与被踢设备的信息。
//
// 超限判定只统计「同类端且不是同一个 device_id」的字段：同一设备重连
// 是替换而不是新增，不应该被数量限制挡住。
func (r *Registry) Register(ctx context.Context, in RegisterInput) (RegisterResult, error) {
	if in.UID == "" || in.DeviceID == "" {
		return RegisterResult{}, errors.New("route: uid 与 device_id 不能为空")
	}
	if in.TTL <= 0 {
		in.TTL = DefaultTTL
	}
	if in.Mode != ModeReject {
		in.Mode = ModeKick
	}

	in.Info.Class = in.Class
	if in.Info.GW == "" {
		return RegisterResult{}, errors.New("route: gw 不能为空")
	}
	val, err := json.Marshal(in.Info)
	if err != nil {
		return RegisterResult{}, fmt.Errorf("route: 序列化路由: %w", err)
	}

	ttlMS := strconv.FormatInt(in.TTL.Milliseconds(), 10)
	replacing := "0"
	if in.ReplacingExisting {
		replacing = "1"
	}
	vals, err := registerScript.Run(ctx, r.client, []string{key(in.UID)},
		in.DeviceID, string(val), in.Class,
		strconv.Itoa(in.Limit), string(in.Mode), ttlMS, replacing,
	).Slice()
	if err != nil {
		return RegisterResult{}, fmt.Errorf("route: 注册脚本: %w", err)
	}
	return parseRegisterResult(vals)
}

// parseRegisterResult 解析 Lua 返回的扁平数组：
//
//	[oldValue, rejected, victimCount, victimField1, victimValue1, ...]
func parseRegisterResult(vals []any) (RegisterResult, error) {
	if len(vals) < 3 {
		return RegisterResult{}, fmt.Errorf("route: 注册脚本返回值长度异常: %d", len(vals))
	}
	var res RegisterResult
	if old, ok := vals[0].(string); ok && old != "" {
		var ri RouteInfo
		if err := json.Unmarshal([]byte(old), &ri); err == nil {
			res.Replaced = &ri
		}
	}
	if rejected, ok := vals[1].(string); ok && rejected == "1" {
		res.Rejected = true
	}
	n, _ := strconv.Atoi(asString(vals[2]))
	for i := 0; i < n; i++ {
		idx := 3 + i*2
		if idx+1 >= len(vals) {
			break
		}
		v, ok := vals[idx+1].(string)
		if !ok || v == "" {
			continue
		}
		var ri RouteInfo
		if err := json.Unmarshal([]byte(v), &ri); err == nil {
			res.Victims = append(res.Victims, ri)
		}
	}
	return res, nil
}

func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

// Unregister 比对删除一条路由：字段里的 conn_id 等于 connID 才删除。
// 返回是否真的删除了。键变空时一并删除，避免残留空 Hash。
func (r *Registry) Unregister(ctx context.Context, uid, deviceID string, connID int64) (bool, error) {
	if uid == "" || deviceID == "" {
		return false, nil
	}
	n, err := unregisterScript.Run(ctx, r.client, []string{key(uid)},
		deviceID, strconv.FormatInt(connID, 10),
	).Int64()
	if err != nil {
		return false, fmt.Errorf("route: 注销脚本: %w", err)
	}
	return n > 0, nil
}

// Renew 续期这些 uid 的路由键。键不存在的 PEXPIRE 是 no-op。
//
// 注意 TTL 是键级的：同一 uid 的其他网关字段会一起被续期。因此网关异常
// 退出留下的字段可能被同 uid 的其他网关延长——消费方不能仅凭 Redis
// 判定连接存活（见包注释）。
func (r *Registry) Renew(ctx context.Context, uids []string, ttl time.Duration) error {
	if len(uids) == 0 {
		return nil
	}
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	for start := 0; start < len(uids); start += renewBatch {
		end := min(start+renewBatch, len(uids))
		pipe := r.client.Pipeline()
		for _, uid := range uids[start:end] {
			pipe.PExpire(ctx, key(uid), ttl)
		}
		if _, err := pipe.Exec(ctx); err != nil {
			return fmt.Errorf("route: 续期 %d 个键: %w", end-start, err)
		}
	}
	return nil
}

// Lookup 返回某用户当前的在线路由，按登录时间升序（最早登录的在前）。
// 损坏的字段被跳过，不影响其他有效路由。
func (r *Registry) Lookup(ctx context.Context, uid string) ([]RouteInfo, error) {
	m, err := r.client.HGetAll(ctx, key(uid)).Result()
	if err != nil {
		return nil, fmt.Errorf("route: 查询 %s: %w", uid, err)
	}
	return parseRouteHash(m), nil
}

var setAppStateScript = redis.NewScript(`
local v = redis.call('HGET', KEYS[1], ARGV[1])
if not v then
  return 0
end
local ok, t = pcall(cjson.decode, v)
if not ok or type(t) ~= 'table' then
  return 0
end
t['app_state'] = ARGV[2]
redis.call('HSET', KEYS[1], ARGV[1], cjson.encode(t))
return 1
`)

// SetAppState 更新某设备在线路由的 App 前后台状态（不改动路由 TTL 与 conn_id）。设备不在线时返回 nil。
func (r *Registry) SetAppState(ctx context.Context, uid, deviceID, appState string) error {
	if uid == "" || deviceID == "" {
		return errors.New("route: uid 与 device_id 不能为空")
	}
	switch appState {
	case "foreground", "background":
	default:
		return fmt.Errorf("route: 非法 app_state %q", appState)
	}
	if err := setAppStateScript.Run(ctx, r.client, []string{key(uid)}, deviceID, appState).Err(); err != nil {
		return fmt.Errorf("route: 更新 app_state: %w", err)
	}
	return nil
}

// LookupDeviceMap 返回按 device_id 索引的在线路由表，供离线推送精确到设备判断在线/前后台状态。
func (r *Registry) LookupDeviceMap(ctx context.Context, uid string) (map[string]RouteInfo, error) {
	m, err := r.client.HGetAll(ctx, key(uid)).Result()
	if err != nil {
		return nil, fmt.Errorf("route: 查询 %s: %w", uid, err)
	}
	return parseDeviceMap(m), nil
}

func parseDeviceMap(m map[string]string) map[string]RouteInfo {
	out := make(map[string]RouteInfo, len(m))
	for deviceID, v := range m {
		var ri RouteInfo
		if err := json.Unmarshal([]byte(v), &ri); err != nil {
			continue
		}
		out[deviceID] = ri
	}
	return out
}

const lookupBatch = 1000

// LookupMany 批量查询多个用户的路由（pipeline HGETALL，每批 1000 个用户）。
//
// 返回值只包含有在线路由的用户；每个用户的 RouteInfo 顺序与 Lookup 一致
// （按 LoginAt、ConnID 升序）。损坏字段同样被跳过。任一命令出错返回错误。
func (r *Registry) LookupMany(ctx context.Context, uids []string) (map[string][]RouteInfo, error) {
	out := make(map[string][]RouteInfo, len(uids))
	if len(uids) == 0 {
		return out, nil
	}
	for start := 0; start < len(uids); start += lookupBatch {
		end := min(start+lookupBatch, len(uids))
		batch := uids[start:end]
		pipe := r.client.Pipeline()
		cmds := make([]*redis.MapStringStringCmd, len(batch))
		for i, uid := range batch {
			cmds[i] = pipe.HGetAll(ctx, key(uid))
		}
		if _, err := pipe.Exec(ctx); err != nil {
			return nil, fmt.Errorf("route: 批量查询 %d 个用户: %w", end-start, err)
		}
		for i, cmd := range cmds {
			m, err := cmd.Result()
			if err != nil {
				return nil, fmt.Errorf("route: 查询 %s: %w", batch[i], err)
			}
			if infos := parseRouteHash(m); len(infos) > 0 {
				out[batch[i]] = infos
			}
		}
	}
	return out, nil
}

// parseRouteHash 把 Hash 中的 JSON 值解析为按登录时间排序的路由列表，
// 跳过无法解析的损坏字段。
func parseRouteHash(m map[string]string) []RouteInfo {
	out := make([]RouteInfo, 0, len(m))
	for _, v := range m {
		var ri RouteInfo
		if err := json.Unmarshal([]byte(v), &ri); err != nil {
			continue
		}
		out = append(out, ri)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].LoginAt == out[j].LoginAt {
			return out[i].ConnID < out[j].ConnID
		}
		return out[i].LoginAt < out[j].LoginAt
	})
	return out
}

// registerScript 原子完成「读 → 判定 → 写」。
//
// ARGV: device_id, new_value, class, limit, mode, ttl_ms, replacing_local
// 返回: {old_value, "1"/"0"(rejected), victim_count, victim_field, victim_value, ...}
//
// 同设备旧字段不参与同类端计数：重连是替换，不新增在线设备。
// 超限且 mode=kick 时，按 login_at 升序删除 (count+1-limit) 个最早登录的
// 同类端字段，并把它们返回给网关去踢连接。
// mode=reject 只拒绝真正的「新设备」：本网关已替换了同设备旧连接
// （replacing_local=1）时视为重连，永远放行。
var registerScript = redis.NewScript(`
local key      = KEYS[1]
local dev      = ARGV[1]
local newval   = ARGV[2]
local class    = ARGV[3]
local limit    = tonumber(ARGV[4])
local mode     = ARGV[5]
local ttl      = tonumber(ARGV[6])
local replacing = (ARGV[7] == '1')

local h = redis.call('HGETALL', key)
local old = ''
local entries = {}
for i = 1, #h, 2 do
  local f = h[i]
  local v = h[i+1]
  if f == dev then
    old = v
  else
    local ok, obj = pcall(cjson.decode, v)
    if ok and type(obj) == 'table' and obj['class'] == class then
      entries[#entries+1] = { f, v, tonumber(obj['login_at']) or 0 }
    end
  end
end

local rejected = '0'
local victims = {}
if limit > 0 and #entries >= limit then
  if mode == 'reject' and not replacing and old == '' then
    rejected = '1'
  elseif mode == 'kick' then
    table.sort(entries, function(a, b) return a[3] < b[3] end)
    -- 加上本次新连接后总数超限，需要踢掉 #entries + 1 - limit 个。
    for i = 1, #entries + 1 - limit do
      victims[#victims+1] = entries[i]
    end
  end
end

if rejected == '0' then
  redis.call('HSET', key, dev, newval)
  redis.call('PEXPIRE', key, ttl)
  for i = 1, #victims do
    redis.call('HDEL', key, victims[i][1])
  end
end

local ret = { old, rejected, tostring(#victims) }
for i = 1, #victims do
  ret[#ret+1] = victims[i][1]
  ret[#ret+1] = victims[i][2]
end
return ret
`)

// unregisterScript 是比对删除。
//
// ARGV: device_id, conn_id
// 返回 1 表示删除（含损坏字段的防御性清理），0 表示字段不存在或属于新连接。
var unregisterScript = redis.NewScript(`
local key    = KEYS[1]
local dev    = ARGV[1]
local connID = ARGV[2]

local v = redis.call('HGET', key, dev)
if not v then return 0 end

local ok, obj = pcall(cjson.decode, v)
if not ok or type(obj) ~= 'table' then
  -- 损坏值：删掉它，避免永远占着名额。
  redis.call('HDEL', key, dev)
elseif obj['conn_id'] == connID then
  redis.call('HDEL', key, dev)
else
  return 0
end

if redis.call('HLEN', key) == 0 then
  redis.call('DEL', key)
end
return 1
`)
