// Package transport 提供 IM WebSocket 的拨号、二进制读写与关闭错误解析。
package transport

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"
)

const (
	// Subprotocol 是 IM v1 使用的 WebSocket 子协议。
	Subprotocol = "im.v1"

	defaultTCPTimeout       = 5 * time.Second
	defaultTLSTimeout       = 5 * time.Second
	defaultHandshakeTimeout = 5 * time.Second
	defaultAuthTimeout      = 5 * time.Second
	defaultReadLimit        = 2 << 20
)

// Config 是传输层配置。各时长字段为零时使用 5 秒默认值。
type Config struct {
	TCPTimeout       time.Duration
	TLSTimeout       time.Duration
	HandshakeTimeout time.Duration
	// AuthTimeout 供 protocol 层限制 AUTH 请求响应时间，传输层不解析 IM 帧。
	AuthTimeout time.Duration
	ReadLimit   int64
	TLSConfig   *tls.Config
	HTTPHeader  http.Header
}

// DefaultConfig 返回默认传输配置。
func DefaultConfig() Config {
	return Config{
		TCPTimeout:       defaultTCPTimeout,
		TLSTimeout:       defaultTLSTimeout,
		HandshakeTimeout: defaultHandshakeTimeout,
		AuthTimeout:      defaultAuthTimeout,
		ReadLimit:        defaultReadLimit,
	}
}

// Dialer 使用独立的 TCP、TLS 和 HTTP 握手超时建立 WebSocket 连接。
type Dialer struct {
	cfg        Config
	httpClient *http.Client
}

// NewDialer 构造拨号器。HTTPHeader 与 TLSConfig 会复制，之后修改原值不影响拨号器。
func NewDialer(cfg Config) (*Dialer, error) {
	defaults := DefaultConfig()
	if cfg.TCPTimeout == 0 {
		cfg.TCPTimeout = defaults.TCPTimeout
	}
	if cfg.TLSTimeout == 0 {
		cfg.TLSTimeout = defaults.TLSTimeout
	}
	if cfg.HandshakeTimeout == 0 {
		cfg.HandshakeTimeout = defaults.HandshakeTimeout
	}
	if cfg.AuthTimeout == 0 {
		cfg.AuthTimeout = defaults.AuthTimeout
	}
	if cfg.ReadLimit == 0 {
		cfg.ReadLimit = defaults.ReadLimit
	}
	for name, value := range map[string]time.Duration{
		"TCP": cfg.TCPTimeout, "TLS": cfg.TLSTimeout,
		"HTTP 握手": cfg.HandshakeTimeout, "AUTH": cfg.AuthTimeout,
	} {
		if value < 0 {
			return nil, fmt.Errorf("transport: %s 超时不能为负数", name)
		}
	}
	if cfg.ReadLimit < 0 {
		return nil, errors.New("transport: ReadLimit 不能为负数")
	}
	if cfg.TLSConfig != nil {
		cfg.TLSConfig = cfg.TLSConfig.Clone()
	} else {
		cfg.TLSConfig = &tls.Config{}
	}
	if cfg.TLSConfig.MinVersion == 0 {
		cfg.TLSConfig.MinVersion = tls.VersionTLS12
	}
	cfg.HTTPHeader = cfg.HTTPHeader.Clone()

	netDialer := &net.Dialer{Timeout: cfg.TCPTimeout, KeepAlive: 30 * time.Second}
	httpTransport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           netDialer.DialContext,
		TLSClientConfig:       cfg.TLSConfig,
		TLSHandshakeTimeout:   cfg.TLSTimeout,
		ResponseHeaderTimeout: cfg.HandshakeTimeout,
	}
	return &Dialer{
		cfg:        cfg,
		httpClient: &http.Client{Transport: httpTransport},
	}, nil
}

// AuthTimeout 返回 protocol 层应使用的 AUTH 超时。
func (d *Dialer) AuthTimeout() time.Duration {
	if d == nil {
		return defaultAuthTimeout
	}
	return d.cfg.AuthTimeout
}
