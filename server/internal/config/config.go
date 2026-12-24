// Package config 负责服务端配置的加载与校验。
//
// P0 阶段使用 JSON 配置文件 + 环境变量覆盖，零第三方依赖。
// P1-5 会替换为 koanf（支持 YAML/TOML、热加载），届时对外接口保持不变。
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Duration 是可从 JSON 字符串解析的时长，例如 "30s"、"120s"、"1h"。
// 也接受数字（按纳秒解释，兼容 time.Duration 的默认编码）。
type Duration time.Duration

// UnmarshalJSON 实现 json.Unmarshaler。
func (d *Duration) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		v, err := time.ParseDuration(s)
		if err != nil {
			return fmt.Errorf("解析时长 %q: %w", s, err)
		}
		*d = Duration(v)
		return nil
	}
	var n int64
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*d = Duration(n)
	return nil
}

// MarshalJSON 实现 json.Marshaler，输出可读字符串。
func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Duration(d).String())
}

// Std 返回标准库的 time.Duration。
func (d Duration) Std() time.Duration { return time.Duration(d) }

// Config 是服务端全部配置。字段按用途分组，未给出的字段使用 Default() 的默认值。
type Config struct {
	Server ServerConfig `json:"server"`
	Log    LogConfig    `json:"log"`
	MySQL  MySQLConfig  `json:"mysql"`
	Redis  RedisConfig  `json:"redis"`
	Kafka  KafkaConfig  `json:"kafka"`
	Etcd   EtcdConfig   `json:"etcd"`
	JWT    JWTConfig    `json:"jwt"`
	// Snowflake 是 ID 生成器配置。
	Snowflake SnowflakeConfig `json:"snowflake"`

	// Retention 是数据保留策略（见 docs/design/database.md §5）。
	Retention RetentionConfig `json:"retention"`
	// MultiDevice 是多端同时在线的数量限制（见 PLAN D8）。
	MultiDevice MultiDeviceConfig `json:"multi_device"`
	// Gateway 是网关（长连接）配置。
	Gateway GatewayConfig `json:"gateway"`
	// Logic 是 Logic 业务服务配置。
	Logic LogicConfig `json:"logic"`
	// ChannelTypes 是内置频道类型（messaging / group / system）的配置（P3-2）。
	ChannelTypes ChannelTypesConfig `json:"channel_types"`
	// Observability 是指标与链路追踪配置（见 pkg/metrics、pkg/tracing）。
	Observability ObservabilityConfig `json:"observability"`
	// API 是 REST API 角色配置（P12-1）。
	API APIConfig `json:"api"`
	// Webhook 是 Webhook 分发角色配置（P12-3）。
	Webhook WebhookConfig `json:"webhook"`
	// Upload 是文件上传预签名与缩略图配置（P12-4）。
	Upload UploadConfig `json:"upload"`
	// Push 是离线推送角色配置（P9）。
	Push PushConfig `json:"push"`
}

// PushConfig 是离线推送角色配置（P9）。
type PushConfig struct {
	Enabled         bool             `json:"enabled"`
	GroupID         string           `json:"group_id"`     // Kafka 消费组，默认 "im-push"，用户事件组为 group_id + "-user"
	PrivacyMode     string           `json:"privacy_mode"` // full（显示正文摘要）/ hide_content（不显示正文）
	ForegroundPush  bool             `json:"foreground_push"`
	MergeWindow     Duration         `json:"merge_window"`     // 同会话推送合并窗口，0 表示不合并
	MaxRetries      int              `json:"max_retries"`      // 通道可重试错误最大重试次数
	StaleTokenDays  int              `json:"stale_token_days"` // 设备超过该天数未活跃则清理残留推送 token
	CleanupInterval Duration         `json:"cleanup_interval"` // 残留 token 定时清理周期
	APNs            APNsConfig       `json:"apns"`
	FCM             FCMConfig        `json:"fcm"`
	Huawei          VendorPushConfig `json:"huawei"`
	Honor           VendorPushConfig `json:"honor"`
	Xiaomi          VendorPushConfig `json:"xiaomi"`
	OPPO            VendorPushConfig `json:"oppo"`
	Vivo            VendorPushConfig `json:"vivo"`
	Meizu           VendorPushConfig `json:"meizu"`
}

// VendorPushConfig 是国内厂商推送通道通用配置（字段按厂商协议取用）。
type VendorPushConfig struct {
	AppID        string  `json:"app_id"`
	PackageName  string  `json:"package_name"` // 应用包名（小米 restricted_package_name 等）
	AppKey       string  `json:"app_key"`
	AppSecret    string  `json:"app_secret"`
	ClientID     string  `json:"client_id"`     // 华为/荣耀 OAuth client_id（默认同 app_id）
	ClientSecret string  `json:"client_secret"` // 华为/荣耀 OAuth client_secret（默认同 app_secret）
	MasterSecret string  `json:"master_secret"` // OPPO master_secret
	ChannelID    string  `json:"channel_id"`    // 通知渠道 ID（小米 channel_id 等）
	Category     string  `json:"category"`      // IM 消息分类（默认 "IM"，需与厂商后台审批的分类一致）
	BaseURL      string  `json:"base_url"`      // 发送网关覆盖（联调/测试）
	TokenURL     string  `json:"token_url"`     // 鉴权接口覆盖（联调/测试）
	RatePerSec   float64 `json:"rate_per_sec"`  // 令牌桶每秒补充速率（0 默认 50/s）
	RateBurst    float64 `json:"rate_burst"`    // 令牌桶容量（0 默认取 rate_per_sec 或上限 2 倍）
}

// FCMConfig 是 Firebase Cloud Messaging HTTP v1 配置。
type FCMConfig struct {
	ProjectID          string `json:"project_id"`
	ServiceAccountJSON string `json:"service_account_json"` // 完整 service account JSON 内容
	ServiceAccountPath string `json:"service_account_path"` // 或 JSON 文件路径
	AccessToken        string `json:"access_token"`         // 可选静态 OAuth2 token（测试/自建网关）
	BaseURL            string `json:"base_url"`             // 默认 https://fcm.googleapis.com
	TokenURL           string `json:"token_url"`            // 默认 https://oauth2.googleapis.com/token
}

// APNsConfig 是 Apple Push Notification service HTTP/2 token 认证配置。
type APNsConfig struct {
	KeyID          string `json:"key_id"`
	TeamID         string `json:"team_id"`
	PrivateKeyPath string `json:"private_key_path"`
	PrivateKeyPEM  string `json:"private_key_pem"`
	Topic          string `json:"topic"`      // App Bundle ID
	Production     bool   `json:"production"` // 默认 sandbox，true 走生产域名
	BaseURL        string `json:"base_url"`   // 可选覆盖（测试用）
}

// UploadConfig 是对象存储与文件上传配置（兼容 S3 / MinIO / OSS S3 接口）。
type UploadConfig struct {
	// Endpoint 是服务端访问 S3 的内部地址，默认 http://127.0.0.1:9000。
	Endpoint string `json:"endpoint"`
	// PublicEndpoint 是客户端预签名 URL 可访问的外部地址；为空时与 Endpoint 相同。
	PublicEndpoint string   `json:"public_endpoint"`
	AccessKey      string   `json:"access_key"`
	SecretKey      string   `json:"secret_key"`
	Bucket         string   `json:"bucket"`      // 默认 im-attachments
	Region         string   `json:"region"`      // 默认 us-east-1（MinIO 默认区域）
	PresignTTL     Duration `json:"presign_ttl"` // 预签名 URL 有效期，默认 1h
	// MaxFileBytes 是单文件大小上限，默认 100MiB。
	MaxFileBytes int64 `json:"max_file_bytes"`
	// PartSize 是分片大小（默认 8MiB，S3 非末片最小要求 5MiB）。
	PartSize int64 `json:"part_size"`
	// MultipartThreshold 达到该字节数改用分片上传（默认 16MiB）。
	MultipartThreshold int64 `json:"multipart_threshold"`
	// AllowedMIMEs 是允许的 MIME 白名单，支持精确匹配与 `type/*` 前缀通配。
	AllowedMIMEs []string `json:"allowed_mimes"`
	// ThumbMaxSide 是图片缩略图最长边像素，默认 256。
	ThumbMaxSide int `json:"thumb_max_side"`
}

// WebhookSubscription 是一个业务方回调订阅配置（热更新生效）。
type WebhookSubscription struct {
	// ID 是订阅唯一标识（写入请求头 X-IM-Webhook-Id 与死信表）。
	ID string `json:"id"`
	// URL 是业务方接收 POST JSON 的 HTTPS/HTTP 地址。
	URL string `json:"url"`
	// Secret 是 HMAC-SHA256 签名密钥（请求头 X-IM-Signature）。
	Secret string `json:"secret"`
	// Events 是订阅的事件名（如 message.new、member.added），空或 "*" 表示全部。
	Events []string `json:"events"`
	// CIDs 可选：只推送这些会话的事件；为空表示全部会话。
	CIDs []string `json:"cids"`
}

// WebhookConfig 是 Webhook 角色配置。
type WebhookConfig struct {
	Subscriptions []WebhookSubscription `json:"subscriptions"`
	GroupID       string                `json:"group_id"`     // Kafka 消费组，默认 "im-webhook"（user 事件加 "-user" 后缀）
	MaxAttempts   int                   `json:"max_attempts"` // 最大投递次数（含首次），默认 6
	BaseBackoff   Duration              `json:"base_backoff"` // 指数退避基数，默认 2s
	MaxBackoff    Duration              `json:"max_backoff"`  // 单次退避上限，默认 60s
	Timeout       Duration              `json:"timeout"`      // 单次 HTTP 请求超时，默认 10s
	Workers       int                   `json:"workers"`      // 并发投递 worker 数，默认 16
	QueueSize     int                   `json:"queue_size"`   // 内存队列容量（满时阻塞拉取形成背压），默认 1024
}

// APIConfig 是 REST API 服务配置。
type APIConfig struct {
	// Listen 是 HTTP 监听地址，默认 ":8081"。
	Listen string `json:"listen"`
	// Keys 是业务方 API Key ID → HMAC 密钥；为空时拒绝全部业务请求（fail-closed）。
	Keys map[string]string `json:"keys"`
	// SignatureWindow 是 X-Timestamp 允许的最大时间偏差（同时是 nonce 防重放窗口），默认 5m。
	SignatureWindow Duration `json:"signature_window"`
	// RatePerSecond 是每个 API Key 的令牌桶速率，默认 50；0 表示不限制。
	RatePerSecond float64 `json:"rate_per_second"`
	// RateBurst 是每个 API Key 的令牌桶容量，默认 100。
	RateBurst int `json:"rate_burst"`
	// MaxBodyBytes 是请求体大小上限，默认 4MiB。
	MaxBodyBytes int64 `json:"max_body_bytes"`
	// RequestTimeout 是单次 REST 调用 Logic 的超时，默认 15s。
	RequestTimeout Duration `json:"request_timeout"`
	// LogicAddrs 是可选的直连 Logic gRPC 地址列表；非空时不依赖 etcd 发现 Logic。
	LogicAddrs []string `json:"logic_addrs"`
}

// ServerConfig 是进程级配置。
type ServerConfig struct {
	Name            string   `json:"name"`              // 实例名，默认 imserver
	Region          string   `json:"region"`            // 地域标识，用于日志与监控
	ShutdownTimeout Duration `json:"shutdown_timeout"`  // 优雅退出总超时，默认 120s
	RoleStopTimeout Duration `json:"role_stop_timeout"` // 单个角色停止超时，默认 30s
}

// LogConfig 是日志配置。
type LogConfig struct {
	Level  string `json:"level"`  // debug / info / warn / error
	Format string `json:"format"` // json / text
	Output string `json:"output"` // stdout / stderr
	Source bool   `json:"source"` // 是否输出调用位置
}

// MySQLConfig 是数据库配置。
type MySQLConfig struct {
	DSN               string   `json:"dsn"`
	MaxOpenConns      int      `json:"max_open_conns"`
	MaxIdleConns      int      `json:"max_idle_conns"`
	InterpolateParams bool     `json:"interpolate_params"` // DSN 开启 interpolateParams=true 减少 COM_STMT_PREPARE 往返（utf8mb4 下安全）
	ConnMaxLifetime   Duration `json:"conn_max_lifetime"`
	ConnMaxIdleTime   Duration `json:"conn_max_idle_time"`
}

// RedisConfig 是 Redis 配置。单机部署用单实例，集群部署填 ClusterAddrs。
type RedisConfig struct {
	Addr         string   `json:"addr"`
	ClusterAddrs []string `json:"cluster_addrs"`
	Username     string   `json:"username"`
	Password     string   `json:"password"`
	DB           int      `json:"db"`
	DialTimeout  Duration `json:"dial_timeout"`
}

// KafkaConfig 是 Kafka 配置。
type KafkaConfig struct {
	Brokers  []string `json:"brokers"`
	ClientID string   `json:"client_id"`
}

// EtcdConfig 是 etcd 配置，用于服务注册与分布式锁。
type EtcdConfig struct {
	Endpoints   []string `json:"endpoints"`
	DialTimeout Duration `json:"dial_timeout"`
	Prefix      string   `json:"prefix"`
	// RegisterTTL 是服务实例注册键的租约时长（P2-10）。实例与 etcd
	// 失联超过该时长后注册键被自动清理，发现方收到删除事件。默认 30s。
	RegisterTTL Duration `json:"register_ttl"`
}

// JWTConfig 是 token 签发与校验配置。
type JWTConfig struct {
	Issuer     string `json:"issuer"`
	PrivateKey string `json:"private_key"` // PEM 文件路径（ES256）
	PublicKey  string `json:"public_key"`  // PEM 文件路径
	// PublicKeys 是轮换期额外保留的旧公钥，用于继续验证旧 token。
	// 旧 token 全部过期（≥ access_ttl）后即可删除。
	PublicKeys []string `json:"public_keys"`
	AccessTTL  Duration `json:"access_ttl"`
}

// ObservabilityConfig 是可观测性配置。
type ObservabilityConfig struct {
	Metrics MetricsConfig `json:"metrics"`
	Tracing TracingConfig `json:"tracing"`
}

// MetricsConfig 是 Prometheus 指标配置。
type MetricsConfig struct {
	Enabled bool   `json:"enabled"`
	Addr    string `json:"addr"` // 监听地址，例如 :9090
}

// TracingConfig 是 OpenTelemetry 链路追踪配置。
type TracingConfig struct {
	Enabled  bool    `json:"enabled"`
	Endpoint string  `json:"endpoint"` // OTLP 收集器地址，例如 jaeger:4317
	Insecure bool    `json:"insecure"` // 明文传输；生产由 sidecar 提供 TLS
	Ratio    float64 `json:"ratio"`    // 入口采样率 0–1
}

// SnowflakeConfig 是 ID 生成器配置。
type SnowflakeConfig struct {
	// NodeID 是节点号，取值 0–1023。
	// -1 表示启动时从 etcd 租约自动分配（多实例部署必须用这个）。
	NodeID int64 `json:"node_id"`
	// EtcdLeaseTTL 是节点号租约时长；实例与 etcd 失联超过这个时长就会失去节点号。
	EtcdLeaseTTL Duration `json:"etcd_lease_ttl"`
}

// RetentionConfig 是数据保留策略。
type RetentionConfig struct {
	// DefaultRule 是未单独配置类型的全局默认保留规则（默认 365 天）。
	DefaultRule    RetentionRule `json:"default_rule"`
	Single         RetentionRule `json:"single"`
	Group          RetentionRule `json:"group"`
	System         RetentionRule `json:"system"`
	UserEventsDays int           `json:"user_events_days"`
	AttachmentDays int           `json:"attachment_days"` // 对象存储附件生命周期天数（0 = 跟随 DefaultRule.Days）
	RunAt          string        `json:"run_at"`          // HH:MM
	BatchSize      int           `json:"batch_size"`
	BatchPause     Duration      `json:"batch_pause"`
}

// RuleForType 返回指定会话类型（channel.proto ConvType：1 单聊、2 群聊、4 系统，其余取全局默认）的保留规则。
func (r RetentionConfig) RuleForType(convType int8) RetentionRule {
	switch convType {
	case 1:
		return r.Single
	case 2:
		return r.Group
	case 4:
		return r.System
	default:
		return r.DefaultRule
	}
}

// EffectiveAttachmentDays 返回对象存储附件生命周期天数（与保留策略一致）。
func (r RetentionConfig) EffectiveAttachmentDays() int {
	if r.AttachmentDays > 0 {
		return r.AttachmentDays
	}
	if r.DefaultRule.Days > 0 {
		return r.DefaultRule.Days
	}
	return 365
}

// RetentionRule 是某一类会话的保留规则。0 表示不限制。
type RetentionRule struct {
	Days        int   `json:"days"`
	MaxMessages int64 `json:"max_messages"`
}

// MultiDeviceConfig 是多端登录策略（见 PLAN D8）。
//
// 端类型不写死在代码里：Limits 的 key 就是端类型名，PlatformClass 把
// platform 数值映射过去。新增端类型（例如让 Pad 独立于手机）只需改配置。
type MultiDeviceConfig struct {
	// Limits 是各端类型的同时在线数量上限，0 表示不限制。
	// 默认 mobile=1、pc=1、web=3。
	Limits map[string]int `json:"limits"`
	// Mode 是超限策略："kick"（默认，踢掉该类最早登录的设备，关闭码 4002）
	// 或 "reject"（拒绝新登录，回错误码 11006 并关闭 4002）。
	Mode string `json:"mode"`
	// PlatformClass 把 platform 数值（字符串形式）映射到端类型，默认见 Default()。
	PlatformClass map[string]string `json:"platform_class"`
}

// ClassOf 返回 platform 数值对应的端类型（由 PlatformClass 映射）。
// 未配置的 platform 返回空串：多端计数时视作不限制，端类型过滤时视为不匹配。
func (m MultiDeviceConfig) ClassOf(platform int32) string {
	return m.PlatformClass[strconv.Itoa(int(platform))]
}

// GatewayConfig 是网关（长连接）配置。
type GatewayConfig struct {
	// ID 是本网关实例 ID（写入路由 gateway_id 与 etcd 注册键）。为空时启动时
	// 使用 "hostname-pid"；K8s 建议显式配置为 Pod 名。
	ID string `json:"id"`
	// Listen 是网关监听地址配置。
	Listen GatewayListenConfig `json:"listen"`
	// AuthTimeout 是接受连接后等待首帧 AUTH 的时间，超时关闭 4006。默认 5s。
	AuthTimeout Duration `json:"auth_timeout"`
	// HeartbeatSec 是下发给客户端的心跳间隔（秒），PING 由客户端主动发。默认 30。
	HeartbeatSec uint32 `json:"heartbeat_sec"`
	// ProtoVersion 是服务端支持的协议版本，AUTH 帧的 proto_version
	// 不一致时回 11004 并关闭 4004。默认 1。
	ProtoVersion uint32 `json:"proto_version"`
	// IdleTimeout 是已鉴权连接的最大静默时间，超时由心跳扫描关闭（1001）。
	// 任意帧都会刷新计时（WSConn.touch）。默认 90s。
	IdleTimeout Duration `json:"idle_timeout"`
	// SweepInterval 是心跳扫描周期。默认 15s：空闲检测的实际精度为
	// IdleTimeout + SweepInterval。
	SweepInterval Duration `json:"sweep_interval"`
	// RouteTTL 是 Redis 路由键的过期时间。网关异常退出后，它的路由最长
	// 残留 RouteTTL；存活网关按 RouteRenewInterval 续期。默认 180s。
	RouteTTL Duration `json:"route_ttl"`
	// RouteRenewInterval 是路由 TTL 续期周期，必须显著小于 RouteTTL，
	// 留出至少两次续期机会。默认 60s。
	RouteRenewInterval Duration `json:"route_renew_interval"`
	// Admit 是握手准入控制配置（见 protocol.md §10）。
	Admit AdmitConfig `json:"admit"`
	// Limits 是单连接防护配置（限流、帧大小、写队列）。
	Limits GatewayLimitsConfig `json:"limits"`
	// Uplink 是网关 → Logic 上行转发的配置。
	Uplink UplinkConfig `json:"uplink"`
	// Drain 是网关优雅下线配置（P2-11）。
	Drain DrainConfig `json:"drain"`
	// Client 是 AUTH 响应里下发给客户端的配置。
	Client GatewayClientConfig `json:"client"`
}

// DrainConfig 是网关优雅下线（摘除 → 分批 4011 → 等待连接关闭）配置。
type DrainConfig struct {
	// BatchSize 是每批发送 4011 关闭的连接数。默认 1000。
	BatchSize int `json:"batch_size"`
	// BatchInterval 是相邻两批之间的间隔，平滑客户端重连。默认 100ms。
	BatchInterval Duration `json:"batch_interval"`
	// Spread 是下发给客户端的重连随机窗口（4011 关闭原因 {"spread":N}），
	// 客户端在 [0,spread] 秒内随机延迟后重连。默认 60s。
	Spread Duration `json:"spread"`
	// WaitTimeout 是全部 4011 发出后等待连接完全关闭（关闭帧送出）的最长时间。
	// 默认 15s。
	WaitTimeout Duration `json:"wait_timeout"`
}

// LogicConfig 是 Logic 业务服务配置（P3-1）。
type LogicConfig struct {
	// ID 是本 Logic 实例 ID（写入 etcd 注册键）。为空时启动时使用
	// "hostname-pid"；K8s 建议显式配置为 Pod 名。
	ID string `json:"id"`
	// Listen 是内部 gRPC 监听地址（接收网关上行 Uplink 流），默认 ":9100"。
	Listen string `json:"listen"`
	// Advertise 是注册到 etcd 的 gRPC 地址（网关据此建立上行流）。
	// 为空时使用实际监听地址；K8s 建议填 Pod IP 或 Service 地址。
	Advertise string `json:"advertise"`
	// RequestTimeout 是单条上行请求的处理超时（传给 handler ctx）。默认 10s。
	RequestTimeout Duration `json:"request_timeout"`
	// QueueSize 是同一 uid 的待处理请求队列长度上限；满时立即返回 10006。
	// 默认 256。
	QueueSize int `json:"queue_size"`
	// FanoutGroup 是在线投递 Kafka 消费组，默认 "im-fanout-worker"（独立环境/压测可隔离）。
	FanoutGroup string `json:"fanout_group"`
	// RateLimit 是发送消息频率限制配置（P7-6）。
	RateLimit SendRateLimitConfig `json:"rate_limit"`
}

// SendRateLimitConfig 是单用户发送消息限流配置（支持热更新）。
type SendRateLimitConfig struct {
	// SendPerSecond 是每秒发送消息数上限，默认 20；0 表示关闭限流。
	SendPerSecond float64 `json:"send_per_second"`
	// SendBurst 是令牌桶容量（瞬时突发上限），默认 20。
	SendBurst int `json:"send_burst"`
}

// ChannelTypesConfig 是内置三种频道类型的配置（P3-2）。
//
// 类型名与 ConvType / cid 前缀的对应关系是内置固定的：
//
//	messaging -> 单聊（CONV_TYPE_SINGLE=1，cid 前缀 "s:"）
//	group     -> 群聊（CONV_TYPE_GROUP=2，cid 前缀 "g:"）
//	system    -> 系统通知（CONV_TYPE_SYSTEM=4，cid 前缀 "n:"）
//
// 这里只放各类型可调的运行参数。文件里只写需要修改的字段即可，其余保留默认值。
type ChannelTypesConfig struct {
	Messaging ChannelTypeConfig `json:"messaging"`
	Group     ChannelTypeConfig `json:"group"`
	System    ChannelTypeConfig `json:"system"`
}

// ChannelTypeConfig 是单个频道类型的参数（见 internal/logic/channeltype）。
type ChannelTypeConfig struct {
	// Enabled 是否允许创建/使用该类型频道。默认 true。
	Enabled bool `json:"enabled"`
	// MaxMembers 是频道成员数上限；0 表示不限制。
	// group 默认 500；messaging（固定 2 人）与 system（固定 1 人）不使用该字段。
	MaxMembers int `json:"max_members"`
	// FullPushThreshold 是成员数超过该值后改用 channel.notify 合并通知的阈值；
	// 0 表示不启用合并通知（始终推送完整事件）。默认 1000。
	FullPushThreshold uint32 `json:"full_push_threshold"`
	// AllowUserSend 是普通用户能否向该类型频道发送消息。
	// messaging / group 默认 true；system 默认 false（只能由 admin 或 REST 发送）。
	AllowUserSend bool `json:"allow_user_send"`
	// ReadReceipts 是否启用已读回执。messaging / group 默认 true；system 默认 false。
	ReadReceipts bool `json:"read_receipts"`
}

// GatewayListenConfig 是网关监听地址配置（P2-13 网关装配）。
type GatewayListenConfig struct {
	// WS 是 WebSocket HTTP 监听地址，默认 ":8080"。
	WS string `json:"ws"`
	// GRPC 是内部 gRPC 监听地址（internal.Gateway 下行服务），默认 ":9091"。
	GRPC string `json:"grpc"`
	// Advertise 是注册到 etcd 的 gRPC 地址（其他网关/Logic 可达）。
	// 为空时使用 GRPC 实际监听地址；K8s 建议填 Pod IP 或 Service 地址。
	Advertise string `json:"advertise"`
}

// UplinkConfig 是网关到 Logic 的 gRPC 上行转发配置（P2-8）。
type UplinkConfig struct {
	// QueueSize 是每个 Logic 实例上行发送队列深度。队列满时拒绝新帧
	// 并给客户端回 10006（不阻塞读循环）。默认 1024。
	QueueSize int `json:"queue_size"`
	// DrainTimeout 是 Logic 实例从实例列表摘除时，等待该实例在途请求
	// 完成的最长时间；超时仍未返回的请求回 10006，然后关闭流。默认 5s。
	DrainTimeout Duration `json:"drain_timeout"`
}

// GatewayLimitsConfig 是单连接防护配置（见 protocol.md §10 与 P2-7）。
type GatewayLimitsConfig struct {
	// FrameRate 是单连接入站帧速率上限（帧/秒，所有帧）。默认 50。
	FrameRate float64 `json:"frame_rate"`
	// FrameBurst 是单连接令牌桶容量（瞬时突发帧数）。默认 50。
	FrameBurst int `json:"frame_burst"`
	// FrameRejectLimit 是连续被限流拒绝多少帧后断开连接（4007）。
	// 任一帧放行会清零连续计数。默认 20。
	FrameRejectLimit int `json:"frame_reject_limit"`
	// MaxFrameBytes 是上行单帧大小上限（字节，含 WebSocket 帧头，
	// 同时限制 gzip 解压后的 body）。默认 65536（64KB）。
	MaxFrameBytes int64 `json:"max_frame_bytes"`
	// SendQueueSize 是每连接写队列深度；队列满判定慢消费者并断开（4007）。
	// 默认 256。
	SendQueueSize int `json:"send_queue_size"`
	// WriteTimeout 是单次 WebSocket 写超时。默认 10s。
	WriteTimeout Duration `json:"write_timeout"`
}

// AdmitConfig 是握手准入（令牌桶）配置。超出时以 4010 关闭，关闭原因
// 是 {"retry_after":N}，N 在 [RetryAfterMinSec, RetryAfterMaxSec] 内随机，
// 避免被拒绝的客户端在同一秒集体重连。
type AdmitConfig struct {
	// HandshakeRate 是新握手令牌桶每秒补充的令牌数。默认 2000。
	// 支持热更新（下一次握手即生效）。
	HandshakeRate float64 `json:"handshake_rate"`
	// HandshakeBurst 是令牌桶容量（瞬时允许的突发握手数）。默认 2000。
	// 启动后固定，热更新只调整速率。
	HandshakeBurst int `json:"handshake_burst"`
	// RetryAfterMinSec / RetryAfterMaxSec 是 retry_after 的随机区间
	// （秒，闭区间）。默认 1–10。
	RetryAfterMinSec int `json:"retry_after_min_sec"`
	RetryAfterMaxSec int `json:"retry_after_max_sec"`
}

// GatewayClientConfig 是 AUTH 响应下发的客户端配置。
type GatewayClientConfig struct {
	RecallWindowSec        uint32 `json:"recall_window_sec"`         // 撤回时限，默认 120s
	EditWindowSec          uint32 `json:"edit_window_sec"`           // 编辑时限，默认 900s；0=禁止编辑
	CustomEditEnabled      bool   `json:"custom_edit_enabled"`       // 是否允许编辑自定义消息，默认 false
	TextMaxLen             uint32 `json:"text_max_len"`              // 文本消息最大长度（字符），默认 5000
	GroupFullPushThreshold uint32 `json:"group_full_push_threshold"` // 群成员超过则改发 channel.notify 或 Kafka worker，默认 500
}

// Default 返回默认配置。加载文件时在其基础上覆盖。
func Default() *Config {
	return &Config{
		Server: ServerConfig{
			Name:            "imserver",
			ShutdownTimeout: Duration(120 * time.Second),
			RoleStopTimeout: Duration(30 * time.Second),
		},
		Log: LogConfig{
			Level:  "info",
			Format: "json",
			Output: "stdout",
		},
		MySQL: MySQLConfig{
			MaxOpenConns:    200,
			MaxIdleConns:    50,
			ConnMaxLifetime: Duration(30 * time.Minute),
			ConnMaxIdleTime: Duration(5 * time.Minute),
		},
		Redis: RedisConfig{
			Addr:        "127.0.0.1:6379",
			DB:          0,
			DialTimeout: Duration(3 * time.Second),
		},
		Kafka: KafkaConfig{
			Brokers:  []string{"127.0.0.1:9092"},
			ClientID: "imserver",
		},
		Etcd: EtcdConfig{
			Endpoints:   []string{"127.0.0.1:2379"},
			DialTimeout: Duration(3 * time.Second),
			Prefix:      "/im",
			RegisterTTL: Duration(30 * time.Second),
		},
		JWT: JWTConfig{
			Issuer:    "im",
			AccessTTL: Duration(24 * time.Hour),
		},
		Snowflake: SnowflakeConfig{
			NodeID:       -1,
			EtcdLeaseTTL: Duration(30 * time.Second),
		},
		Retention: RetentionConfig{
			DefaultRule:    RetentionRule{Days: 365},
			Single:         RetentionRule{Days: 365, MaxMessages: 10000},
			Group:          RetentionRule{Days: 365, MaxMessages: 50000},
			System:         RetentionRule{Days: 90, MaxMessages: 1000},
			UserEventsDays: 30,
			AttachmentDays: 365,
			RunAt:          "04:00",
			BatchSize:      2000,
			BatchPause:     Duration(50 * time.Millisecond),
		},
		MultiDevice: MultiDeviceConfig{
			Limits: map[string]int{
				"mobile": 1,
				"pc":     1,
				"web":    3,
			},
			Mode: "kick",
			PlatformClass: map[string]string{
				"1": "mobile", // iOS
				"2": "mobile", // Android
				"3": "mobile", // iPadOS
				"4": "pc",     // Windows
				"5": "pc",     // macOS
				"6": "pc",     // Linux
				"7": "web",    // Web
			},
		},
		Gateway: GatewayConfig{
			Listen: GatewayListenConfig{
				WS:   ":8080",
				GRPC: ":9091",
			},
			AuthTimeout:        Duration(5 * time.Second),
			HeartbeatSec:       30,
			ProtoVersion:       1,
			IdleTimeout:        Duration(90 * time.Second),
			SweepInterval:      Duration(15 * time.Second),
			RouteTTL:           Duration(180 * time.Second),
			RouteRenewInterval: Duration(60 * time.Second),
			Admit: AdmitConfig{
				HandshakeRate:    2000,
				HandshakeBurst:   2000,
				RetryAfterMinSec: 1,
				RetryAfterMaxSec: 10,
			},
			Limits: GatewayLimitsConfig{
				FrameRate:        50,
				FrameBurst:       50,
				FrameRejectLimit: 20,
				MaxFrameBytes:    64 << 10,
				SendQueueSize:    256,
				WriteTimeout:     Duration(10 * time.Second),
			},
			Uplink: UplinkConfig{
				QueueSize:    1024,
				DrainTimeout: Duration(5 * time.Second),
			},
			Drain: DrainConfig{
				BatchSize:     1000,
				BatchInterval: Duration(100 * time.Millisecond),
				Spread:        Duration(60 * time.Second),
				WaitTimeout:   Duration(15 * time.Second),
			},
			Client: GatewayClientConfig{
				RecallWindowSec:        120,
				EditWindowSec:          900,
				CustomEditEnabled:      false,
				TextMaxLen:             5000,
				GroupFullPushThreshold: 500,
			},
		},
		Logic: LogicConfig{
			FanoutGroup:    "im-fanout-worker",
			Listen:         ":9100",
			RequestTimeout: Duration(10 * time.Second),
			QueueSize:      256,
			RateLimit:      SendRateLimitConfig{SendPerSecond: 20, SendBurst: 20},
		},
		ChannelTypes: ChannelTypesConfig{
			Messaging: ChannelTypeConfig{
				Enabled:           true,
				MaxMembers:        0,
				FullPushThreshold: 1000,
				AllowUserSend:     true,
				ReadReceipts:      true,
			},
			Group: ChannelTypeConfig{
				Enabled:           true,
				MaxMembers:        500,
				FullPushThreshold: 500,
				AllowUserSend:     true,
				ReadReceipts:      true,
			},
			System: ChannelTypeConfig{
				Enabled:           true,
				MaxMembers:        0,
				FullPushThreshold: 1000,
				AllowUserSend:     false,
				ReadReceipts:      false,
			},
		},
		Upload: UploadConfig{
			Endpoint:           "http://127.0.0.1:9000",
			AccessKey:          "minioadmin",
			SecretKey:          "minioadmin",
			Bucket:             "im-attachments",
			Region:             "us-east-1",
			PresignTTL:         Duration(time.Hour),
			MaxFileBytes:       100 << 20,
			PartSize:           8 << 20,
			MultipartThreshold: 16 << 20,
			AllowedMIMEs: []string{
				"image/jpeg", "image/png", "image/gif", "image/webp",
				"audio/*", "video/*", "application/pdf", "application/zip", "text/plain",
			},
			ThumbMaxSide: 256,
		},
		Push: PushConfig{
			Enabled:         true,
			GroupID:         "im-push",
			PrivacyMode:     "full",
			MergeWindow:     Duration(1500 * time.Millisecond),
			MaxRetries:      3,
			StaleTokenDays:  30,
			CleanupInterval: Duration(24 * time.Hour),
		},
		Webhook: WebhookConfig{
			GroupID:     "im-webhook",
			MaxAttempts: 6,
			BaseBackoff: Duration(2 * time.Second),
			MaxBackoff:  Duration(60 * time.Second),
			Timeout:     Duration(10 * time.Second),
			Workers:     16,
			QueueSize:   1024,
		},
		API: APIConfig{
			Listen:          ":8081",
			SignatureWindow: Duration(5 * time.Minute),
			RatePerSecond:   50,
			RateBurst:       100,
			MaxBodyBytes:    4 << 20,
			RequestTimeout:  Duration(15 * time.Second),
		},
		Observability: ObservabilityConfig{
			Metrics: MetricsConfig{
				Enabled: true,
				Addr:    ":9090",
			},
			Tracing: TracingConfig{
				Enabled:  false,
				Endpoint: "127.0.0.1:4317",
				Ratio:    1.0,
			},
		},
	}
}

// Load 加载配置文件；path 为空时只使用默认值与环境变量。
func Load(path string) (*Config, error) {
	cfg := Default()

	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("读取配置文件 %s: %w", path, err)
		}
		// 先解码到默认值上，实现“文件中未出现的字段保留默认值”。
		if err := json.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("解析配置文件 %s: %w", path, err)
		}
	}

	applyEnv(cfg)

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// envPrefix 是环境变量前缀，例如 IM_LOG_LEVEL。
const envPrefix = "IM_"

// applyEnv 用环境变量覆盖少量高频配置，便于容器化部署。
func applyEnv(cfg *Config) {
	if v := os.Getenv(envPrefix + "LOG_LEVEL"); v != "" {
		cfg.Log.Level = v
	}
	if v := os.Getenv(envPrefix + "LOG_FORMAT"); v != "" {
		cfg.Log.Format = v
	}
	if v := os.Getenv(envPrefix + "MYSQL_DSN"); v != "" {
		cfg.MySQL.DSN = v
	}
	if v := os.Getenv(envPrefix + "JWT_PRIVATE_KEY"); v != "" {
		cfg.JWT.PrivateKey = v
	}
	if v := os.Getenv(envPrefix + "JWT_PUBLIC_KEY"); v != "" {
		cfg.JWT.PublicKey = v
	}
	if v := os.Getenv(envPrefix + "REDIS_ADDR"); v != "" {
		cfg.Redis.Addr = v
	}
	if v := os.Getenv(envPrefix + "REDIS_PASSWORD"); v != "" {
		cfg.Redis.Password = v
	}
	if v := os.Getenv(envPrefix + "KAFKA_BROKERS"); v != "" {
		cfg.Kafka.Brokers = splitCSV(v)
	}
	if v := os.Getenv(envPrefix + "ETCD_ENDPOINTS"); v != "" {
		cfg.Etcd.Endpoints = splitCSV(v)
	}
	if v := os.Getenv(envPrefix + "API_LISTEN"); v != "" {
		cfg.API.Listen = v
	}
	if v := os.Getenv(envPrefix + "API_KEYS"); v != "" {
		keys := map[string]string{}
		for _, pair := range strings.Split(v, ",") {
			id, secret, ok := strings.Cut(strings.TrimSpace(pair), ":")
			if ok && id != "" && secret != "" {
				keys[id] = secret
			}
		}
		cfg.API.Keys = keys
	}
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Validate 校验配置的合法性。
func (c *Config) Validate() error {
	var errs []string

	switch strings.ToLower(c.Log.Level) {
	case "debug", "info", "warn", "error", "":
	default:
		errs = append(errs, fmt.Sprintf("log.level 非法: %q", c.Log.Level))
	}
	switch strings.ToLower(c.Log.Format) {
	case "json", "text", "":
	default:
		errs = append(errs, fmt.Sprintf("log.format 非法: %q", c.Log.Format))
	}

	if c.MySQL.DSN == "" {
		errs = append(errs, "mysql.dsn 不能为空")
	}
	if c.Redis.Addr == "" && len(c.Redis.ClusterAddrs) == 0 {
		errs = append(errs, "redis.addr 与 redis.cluster_addrs 至少填一个")
	}
	if len(c.Kafka.Brokers) == 0 {
		errs = append(errs, "kafka.brokers 不能为空")
	}
	if len(c.Etcd.Endpoints) == 0 {
		errs = append(errs, "etcd.endpoints 不能为空")
	}
	if c.Etcd.RegisterTTL <= 0 {
		errs = append(errs, "etcd.register_ttl 必须大于 0")
	}
	if c.JWT.PrivateKey == "" || c.JWT.PublicKey == "" {
		errs = append(errs, "jwt.private_key 与 jwt.public_key 不能为空")
	}
	for i, p := range c.JWT.PublicKeys {
		if p == "" {
			errs = append(errs, fmt.Sprintf("jwt.public_keys[%d] 不能为空", i))
		}
	}
	if c.JWT.AccessTTL <= 0 {
		errs = append(errs, "jwt.access_ttl 必须大于 0")
	}
	if c.Server.ShutdownTimeout <= 0 {
		errs = append(errs, "server.shutdown_timeout 必须大于 0")
	}
	if c.Server.RoleStopTimeout <= 0 {
		errs = append(errs, "server.role_stop_timeout 必须大于 0")
	}
	if c.Snowflake.NodeID < -1 || c.Snowflake.NodeID > 1023 {
		errs = append(errs, fmt.Sprintf("snowflake.node_id 必须在 -1（etcd 自动分配）或 0–1023 之间，实际 %d", c.Snowflake.NodeID))
	}
	if c.Snowflake.EtcdLeaseTTL <= 0 {
		errs = append(errs, "snowflake.etcd_lease_ttl 必须大于 0")
	}

	if c.Gateway.Listen.WS == "" {
		errs = append(errs, "gateway.listen.ws 不能为空")
	}
	if c.Gateway.Listen.GRPC == "" {
		errs = append(errs, "gateway.listen.grpc 不能为空")
	}
	if c.Gateway.AuthTimeout <= 0 {
		errs = append(errs, "gateway.auth_timeout 必须大于 0")
	}
	if c.Gateway.HeartbeatSec == 0 {
		errs = append(errs, "gateway.heartbeat_sec 不能为 0")
	}
	if c.Gateway.ProtoVersion == 0 {
		errs = append(errs, "gateway.proto_version 不能为 0")
	}
	if c.Gateway.IdleTimeout <= 0 {
		errs = append(errs, "gateway.idle_timeout 必须大于 0")
	}
	if c.Gateway.SweepInterval <= 0 {
		errs = append(errs, "gateway.sweep_interval 必须大于 0")
	}
	if c.Gateway.RouteTTL <= 0 {
		errs = append(errs, "gateway.route_ttl 必须大于 0")
	}
	if c.Gateway.RouteRenewInterval <= 0 {
		errs = append(errs, "gateway.route_renew_interval 必须大于 0")
	}
	if c.Gateway.RouteTTL > 0 && c.Gateway.RouteRenewInterval >= c.Gateway.RouteTTL {
		errs = append(errs, "gateway.route_renew_interval 必须小于 gateway.route_ttl")
	}
	if c.Gateway.Admit.HandshakeRate <= 0 {
		errs = append(errs, "gateway.admit.handshake_rate 必须大于 0")
	}
	if c.Gateway.Admit.HandshakeBurst <= 0 {
		errs = append(errs, "gateway.admit.handshake_burst 必须大于 0")
	}
	if c.Gateway.Admit.RetryAfterMinSec < 1 {
		errs = append(errs, "gateway.admit.retry_after_min_sec 必须大于等于 1")
	}
	if c.Gateway.Admit.RetryAfterMaxSec < c.Gateway.Admit.RetryAfterMinSec {
		errs = append(errs, "gateway.admit.retry_after_max_sec 必须大于等于 retry_after_min_sec")
	}
	if c.Gateway.Limits.FrameRate <= 0 {
		errs = append(errs, "gateway.limits.frame_rate 必须大于 0")
	}
	if c.Gateway.Limits.FrameBurst <= 0 {
		errs = append(errs, "gateway.limits.frame_burst 必须大于 0")
	}
	if c.Gateway.Limits.FrameRejectLimit <= 0 {
		errs = append(errs, "gateway.limits.frame_reject_limit 必须大于 0")
	}
	if c.Gateway.Limits.MaxFrameBytes <= 0 {
		errs = append(errs, "gateway.limits.max_frame_bytes 必须大于 0")
	}
	if c.Gateway.Limits.SendQueueSize <= 0 {
		errs = append(errs, "gateway.limits.send_queue_size 必须大于 0")
	}
	if c.Gateway.Limits.WriteTimeout <= 0 {
		errs = append(errs, "gateway.limits.write_timeout 必须大于 0")
	}
	if c.Gateway.Uplink.QueueSize <= 0 {
		errs = append(errs, "gateway.uplink.queue_size 必须大于 0")
	}
	if c.Gateway.Uplink.DrainTimeout <= 0 {
		errs = append(errs, "gateway.uplink.drain_timeout 必须大于 0")
	}
	if c.Gateway.Drain.BatchSize <= 0 {
		errs = append(errs, "gateway.drain.batch_size 必须大于 0")
	}
	if c.Gateway.Drain.BatchInterval <= 0 {
		errs = append(errs, "gateway.drain.batch_interval 必须大于 0")
	}
	if c.Gateway.Drain.Spread <= 0 {
		errs = append(errs, "gateway.drain.spread 必须大于 0")
	}
	if c.Gateway.Drain.WaitTimeout <= 0 {
		errs = append(errs, "gateway.drain.wait_timeout 必须大于 0")
	}
	if c.Gateway.Client.TextMaxLen == 0 {
		errs = append(errs, "gateway.client.text_max_len 不能为 0")
	}
	if c.Logic.Listen == "" {
		errs = append(errs, "logic.listen 不能为空")
	}
	if c.Logic.RequestTimeout <= 0 {
		errs = append(errs, "logic.request_timeout 必须大于 0")
	}
	if c.Logic.QueueSize <= 0 {
		errs = append(errs, "logic.queue_size 必须大于 0")
	}
	if c.Logic.RateLimit.SendPerSecond < 0 {
		errs = append(errs, "logic.rate_limit.send_per_second 不能为负数")
	}
	if c.Logic.RateLimit.SendPerSecond > 0 && c.Logic.RateLimit.SendBurst < 1 {
		errs = append(errs, "logic.rate_limit.send_burst 在启用限流时必须大于等于 1")
	}
	if c.API.Listen == "" {
		errs = append(errs, "api.listen 不能为空")
	}
	if c.API.SignatureWindow <= 0 {
		errs = append(errs, "api.signature_window 必须大于 0")
	}
	if c.API.RatePerSecond < 0 {
		errs = append(errs, "api.rate_per_second 不能为负数")
	}
	if c.API.RatePerSecond > 0 && c.API.RateBurst <= 0 {
		errs = append(errs, "api.rate_burst 在启用限流时必须大于 0")
	}
	if c.API.MaxBodyBytes <= 0 {
		errs = append(errs, "api.max_body_bytes 必须大于 0")
	}
	if c.API.RequestTimeout <= 0 {
		errs = append(errs, "api.request_timeout 必须大于 0")
	}
	for id, secret := range c.API.Keys {
		if strings.TrimSpace(id) == "" || secret == "" {
			errs = append(errs, "api.keys 的 key 与 secret 均不能为空")
		}
	}
	if c.Retention.RunAt == "" {
		c.Retention.RunAt = "04:00"
	}
	if _, err := time.Parse("15:04", c.Retention.RunAt); err != nil {
		errs = append(errs, "retention.run_at 必须是 HH:MM 格式")
	}
	if c.Retention.BatchSize == 0 {
		c.Retention.BatchSize = 2000
	}
	if c.Retention.BatchSize < 1 || c.Retention.BatchSize > 5000 {
		errs = append(errs, "retention.batch_size 必须在 1..5000 之间（小批量上限 5000）")
	}
	if c.Retention.BatchPause < 0 || c.Retention.UserEventsDays < 0 || c.Retention.AttachmentDays < 0 {
		errs = append(errs, "retention.batch_pause/user_events_days/attachment_days 不能为负数")
	}
	for _, r := range []RetentionRule{c.Retention.DefaultRule, c.Retention.Single, c.Retention.Group, c.Retention.System} {
		if r.Days < 0 || r.MaxMessages < 0 {
			errs = append(errs, "retention 规则的 days 与 max_messages 不能为负数（0 表示不限制）")
		}
	}
	if c.Push.GroupID == "" {
		c.Push.GroupID = "im-push"
	}
	if c.Push.PrivacyMode == "" {
		c.Push.PrivacyMode = "full"
	}
	if c.Push.PrivacyMode != "full" && c.Push.PrivacyMode != "hide_content" {
		errs = append(errs, "push.privacy_mode 只能是 full 或 hide_content")
	}
	if c.Push.MergeWindow < 0 || c.Push.MaxRetries < 0 || c.Push.StaleTokenDays <= 0 || c.Push.CleanupInterval <= 0 {
		errs = append(errs, "push.merge_window/max_retries/stale_token_days/cleanup_interval 配置非法")
	}
	if c.Webhook.GroupID == "" {
		errs = append(errs, "webhook.group_id 不能为空")
	}
	if c.Webhook.MaxAttempts < 1 {
		errs = append(errs, "webhook.max_attempts 必须大于等于 1")
	}
	if c.Webhook.BaseBackoff <= 0 || c.Webhook.MaxBackoff < c.Webhook.BaseBackoff {
		errs = append(errs, "webhook 退避配置非法：需 0 < base_backoff <= max_backoff")
	}
	if c.Webhook.Timeout <= 0 || c.Webhook.Workers < 1 || c.Webhook.QueueSize < 1 {
		errs = append(errs, "webhook.timeout/workers/queue_size 必须大于 0")
	}
	uEndpoint, epErr := url.Parse(c.Upload.Endpoint)
	if epErr != nil || uEndpoint.Host == "" || (uEndpoint.Scheme != "http" && uEndpoint.Scheme != "https") {
		errs = append(errs, "upload.endpoint 必须是有效的 HTTP(S) 地址")
	}
	if c.Upload.Bucket == "" || c.Upload.AccessKey == "" || c.Upload.SecretKey == "" || c.Upload.Region == "" {
		errs = append(errs, "upload.bucket/access_key/secret_key/region 不能为空")
	}
	if c.Upload.PresignTTL <= 0 || c.Upload.MaxFileBytes <= 0 || c.Upload.ThumbMaxSide <= 0 {
		errs = append(errs, "upload.presign_ttl/max_file_bytes/thumb_max_side 必须大于 0")
	}
	if c.Upload.PartSize < 5<<20 {
		errs = append(errs, "upload.part_size 必须不小于 5MiB（S3 分片最小限制）")
	}
	if len(c.Upload.AllowedMIMEs) == 0 {
		errs = append(errs, "upload.allowed_mimes 不能为空")
	}
	seenSubs := map[string]bool{}
	for i, sub := range c.Webhook.Subscriptions {
		if sub.ID == "" || seenSubs[sub.ID] {
			errs = append(errs, fmt.Sprintf("webhook.subscriptions[%d] id 为空或重复", i))
		}
		seenSubs[sub.ID] = true
		u, uErr := url.Parse(sub.URL)
		if uErr != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			errs = append(errs, fmt.Sprintf("webhook.subscriptions[%d] url 必须是有效的 HTTP(S) 地址", i))
		}
	}
	for _, ct := range []struct {
		name string
		cfg  ChannelTypeConfig
	}{
		{"messaging", c.ChannelTypes.Messaging},
		{"group", c.ChannelTypes.Group},
		{"system", c.ChannelTypes.System},
	} {
		if ct.cfg.MaxMembers < 0 {
			errs = append(errs, fmt.Sprintf("channel_types.%s.max_members 不能为负数，实际 %d", ct.name, ct.cfg.MaxMembers))
		}
	}

	switch c.MultiDevice.Mode {
	case "", "kick", "reject":
	default:
		errs = append(errs, fmt.Sprintf("multi_device.mode 必须是 kick 或 reject，实际 %q", c.MultiDevice.Mode))
	}
	for class, limit := range c.MultiDevice.Limits {
		if class == "" {
			errs = append(errs, "multi_device.limits 的端类型名不能为空")
		}
		if limit < 0 {
			errs = append(errs, fmt.Sprintf("multi_device.limits[%s] 不能为负数，实际 %d", class, limit))
		}
	}
	for platform, class := range c.MultiDevice.PlatformClass {
		if class == "" {
			errs = append(errs, fmt.Sprintf("multi_device.platform_class[%s] 不能为空", platform))
		}
	}

	if c.Observability.Metrics.Enabled && c.Observability.Metrics.Addr == "" {
		errs = append(errs, "observability.metrics.addr 在启用时不能为空")
	}
	if c.Observability.Tracing.Enabled {
		if c.Observability.Tracing.Endpoint == "" {
			errs = append(errs, "observability.tracing.endpoint 在启用时不能为空")
		}
	}
	if c.Observability.Tracing.Ratio < 0 || c.Observability.Tracing.Ratio > 1 {
		errs = append(errs, fmt.Sprintf("observability.tracing.ratio 必须在 0–1 之间，实际 %v", c.Observability.Tracing.Ratio))
	}

	if len(errs) > 0 {
		return errors.New("配置校验失败: " + strings.Join(errs, "; "))
	}
	return nil
}
