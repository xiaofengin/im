// Package config 负责服务端配置的加载与校验。
//
// P0 阶段使用 JSON 配置文件 + 环境变量覆盖，零第三方依赖。
// P1-5 会替换为 koanf（支持 YAML/TOML、热加载），届时对外接口保持不变。
package config

import (
	"encoding/json"
	"errors"
	"fmt"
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

	// SingleChat 是单聊相关策略（见 docs/design/friend.md）。
	SingleChat SingleChatConfig `json:"single_chat"`
	// Retention 是数据保留策略（见 docs/design/database.md §5）。
	Retention RetentionConfig `json:"retention"`
	// MultiDevice 是多端同时在线的数量限制（见 PLAN D8）。
	MultiDevice MultiDeviceConfig `json:"multi_device"`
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
	DSN             string   `json:"dsn"`
	MaxOpenConns    int      `json:"max_open_conns"`
	MaxIdleConns    int      `json:"max_idle_conns"`
	ConnMaxLifetime Duration `json:"conn_max_lifetime"`
	ConnMaxIdleTime Duration `json:"conn_max_idle_time"`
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
}

// JWTConfig 是 token 签发与校验配置。
type JWTConfig struct {
	Issuer     string   `json:"issuer"`
	PrivateKey string   `json:"private_key"` // PEM 文件路径（ES256）
	PublicKey  string   `json:"public_key"`  // PEM 文件路径
	AccessTTL  Duration `json:"access_ttl"`
}

// SingleChatConfig 是单聊策略。
type SingleChatConfig struct {
	CallbackOnFirstMessage bool     `json:"callback_on_first_message"`
	CallbackURL            string   `json:"callback_url"`
	CallbackSecret         string   `json:"callback_secret"`
	CallbackTimeout        Duration `json:"callback_timeout"`
	CallbackFailOpen       bool     `json:"callback_fail_open"`
	CallbackCacheTTL       Duration `json:"callback_cache_ttl"`
}

// RetentionConfig 是数据保留策略。
type RetentionConfig struct {
	Single         RetentionRule `json:"single"`
	Group          RetentionRule `json:"group"`
	System         RetentionRule `json:"system"`
	UserEventsDays int           `json:"user_events_days"`
	RunAt          string        `json:"run_at"` // HH:MM
	BatchSize      int           `json:"batch_size"`
	BatchPause     Duration      `json:"batch_pause"`
}

// RetentionRule 是某一类会话的保留规则。0 表示不限制。
type RetentionRule struct {
	Days        int   `json:"days"`
	MaxMessages int64 `json:"max_messages"`
}

// MultiDeviceConfig 是各端类别的同时在线数量。0 表示不限制。
type MultiDeviceConfig struct {
	Mobile int `json:"mobile"`
	PC     int `json:"pc"`
	Web    int `json:"web"`
	// PlatformClass 把 platform 数值映射到 device_class，默认见 Default()。
	PlatformClass map[string]string `json:"platform_class"`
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
			MaxOpenConns:    50,
			MaxIdleConns:    10,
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
		},
		JWT: JWTConfig{
			Issuer:    "im",
			AccessTTL: Duration(24 * time.Hour),
		},
		SingleChat: SingleChatConfig{
			CallbackOnFirstMessage: false,
			CallbackTimeout:        Duration(5 * time.Second),
			CallbackFailOpen:       false,
			CallbackCacheTTL:       Duration(60 * time.Second),
		},
		Retention: RetentionConfig{
			Single:         RetentionRule{Days: 365, MaxMessages: 10000},
			Group:          RetentionRule{Days: 365, MaxMessages: 50000},
			System:         RetentionRule{Days: 90, MaxMessages: 1000},
			UserEventsDays: 30,
			RunAt:          "04:00",
			BatchSize:      2000,
			BatchPause:     Duration(50 * time.Millisecond),
		},
		MultiDevice: MultiDeviceConfig{
			Mobile: 1,
			PC:     1,
			Web:    3,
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
	if v := os.Getenv(envPrefix + "SINGLE_CHAT_CALLBACK_URL"); v != "" {
		cfg.SingleChat.CallbackURL = v
	}
	if v := os.Getenv(envPrefix + "SINGLE_CHAT_CALLBACK_SECRET"); v != "" {
		cfg.SingleChat.CallbackSecret = v
	}
	if v := os.Getenv(envPrefix + "SINGLE_CHAT_CALLBACK_ON_FIRST_MESSAGE"); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.SingleChat.CallbackOnFirstMessage = b
		}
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
	if c.JWT.PrivateKey == "" || c.JWT.PublicKey == "" {
		errs = append(errs, "jwt.private_key 与 jwt.public_key 不能为空")
	}
	if c.SingleChat.CallbackOnFirstMessage {
		if c.SingleChat.CallbackURL == "" {
			errs = append(errs, "single_chat.callback_on_first_message=true 时 callback_url 不能为空")
		}
		if c.SingleChat.CallbackSecret == "" {
			errs = append(errs, "single_chat.callback_on_first_message=true 时 callback_secret 不能为空")
		}
	}
	if c.Server.ShutdownTimeout <= 0 {
		errs = append(errs, "server.shutdown_timeout 必须大于 0")
	}
	if c.Server.RoleStopTimeout <= 0 {
		errs = append(errs, "server.role_stop_timeout 必须大于 0")
	}

	if len(errs) > 0 {
		return errors.New("配置校验失败: " + strings.Join(errs, "; "))
	}
	return nil
}
