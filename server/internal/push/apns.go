package push

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/xiaofeng/im/server/internal/config"
)

const (
	apnsProdURL    = "https://api.push.apple.com"
	apnsSandboxURL = "https://api.sandbox.push.apple.com"
)

type apnsPayload struct {
	APS apnsFields `json:"aps"`
	CID string     `json:"cid"`
	Seq uint64     `json:"seq"`
}

type apnsFields struct {
	Alert            *apnsAlert `json:"alert,omitempty"`
	Badge            int64      `json:"badge"`
	Sound            string     `json:"sound,omitempty"`
	ContentAvailable int        `json:"content-available,omitempty"`
}

type apnsAlert struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

// APNsSender 通过 APNs HTTP/2 接口以 ES256 provider JWT 发送通知。
type APNsSender struct {
	cfg     config.APNsConfig
	baseURL string
	key     *ecdsa.PrivateKey
	client  *http.Client
	now     func() time.Time

	mu        sync.Mutex
	cachedJWT string
	jwtIssued time.Time
}

// NewAPNsSender 构造 APNs 适配器。optsClient 可注入自定义 *http.Client（例如本地 HTTP/2 测试服务）。
func NewAPNsSender(cfg config.APNsConfig, client *http.Client, now func() time.Time) (*APNsSender, error) {
	if cfg.KeyID == "" || cfg.TeamID == "" || cfg.Topic == "" {
		return nil, errors.New("push: APNs key_id/team_id/topic 均不能为空")
	}
	key, err := loadECPrivateKey(cfg.PrivateKeyPEM, cfg.PrivateKeyPath)
	if err != nil {
		return nil, fmt.Errorf("push: 加载 APNs 私钥: %w", err)
	}
	base := cfg.BaseURL
	if base == "" {
		if cfg.Production {
			base = apnsProdURL
		} else {
			base = apnsSandboxURL
		}
	}
	if client == nil {
		transport := &http.Transport{ForceAttemptHTTP2: true}
		client = &http.Client{Transport: transport, Timeout: 10 * time.Second}
	}
	if now == nil {
		now = time.Now
	}
	return &APNsSender{cfg: cfg, baseURL: strings.TrimRight(base, "/"), key: key, client: client, now: now}, nil
}

func (s *APNsSender) Provider() string { return "apns" }

func loadECPrivateKey(pemInline, path string) (*ecdsa.PrivateKey, error) {
	data := []byte(strings.TrimSpace(pemInline))
	if len(data) == 0 && path != "" {
		var err error
		data, err = os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("读取私钥文件失败: %w", err)
		}
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("PEM 解析失败")
	}
	if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if ec, ok := k.(*ecdsa.PrivateKey); ok {
			return ec, nil
		}
	}
	return x509.ParseECPrivateKey(block.Bytes)
}

func (s *APNsSender) providerJWT() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if s.cachedJWT != "" && now.Sub(s.jwtIssued) < 50*time.Minute {
		return s.cachedJWT, nil
	}
	header, _ := json.Marshal(map[string]string{"alg": "ES256", "kid": s.cfg.KeyID})
	claims, _ := json.Marshal(struct {
		Iss string `json:"iss"`
		Iat int64  `json:"iat"`
	}{Iss: s.cfg.TeamID, Iat: now.Unix()})
	unsigned := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(claims)
	digest := sha256.Sum256([]byte(unsigned))
	r, sk, err := ecdsa.Sign(rand.Reader, s.key, digest[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	sk.FillBytes(sig[32:])
	jwt := unsigned + "." + base64.RawURLEncoding.EncodeToString(sig)
	s.cachedJWT = jwt
	s.jwtIssued = now
	return jwt, nil
}

func (s *APNsSender) invalidateJWT() {
	s.mu.Lock()
	s.cachedJWT = ""
	s.mu.Unlock()
}

// Send 发送一条 APNs alert 推送，携带 collapse-id=cid、角标与自定义 cid/seq 字段供点击跳转。
func (s *APNsSender) Send(ctx context.Context, target DevicePushTarget) error {
	if target.Device.Token == "" {
		return &ChannelError{Provider: "apns", Kind: ErrKindInvalidToken, Code: "EmptyToken"}
	}
	jwt, err := s.providerJWT()
	if err != nil {
		return &ChannelError{Provider: "apns", Kind: ErrKindRetryable, Err: err}
	}
	fields := apnsFields{Badge: target.Badge}
	pushType, priority := "alert", "10"
	if target.Silent {
		fields.ContentAvailable = 1
		pushType, priority = "background", "5"
	} else {
		fields.Alert = &apnsAlert{Title: target.Title, Body: target.Body}
		fields.Sound = "default"
	}
	payload := apnsPayload{
		APS: fields,
		CID: target.CID,
		Seq: target.Seq,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return &ChannelError{Provider: "apns", Kind: ErrKindFatal, Err: err}
	}
	url := s.baseURL + "/3/device/" + target.Device.Token
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return &ChannelError{Provider: "apns", Kind: ErrKindFatal, Err: err}
	}
	req.Header.Set("Authorization", "bearer "+jwt)
	req.Header.Set("apns-topic", s.cfg.Topic)
	req.Header.Set("apns-push-type", pushType)
	req.Header.Set("apns-priority", priority)
	if target.CollapseID != "" {
		req.Header.Set("apns-collapse-id", target.CollapseID)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return &ChannelError{Provider: "apns", Kind: ErrKindRetryable, Err: err}
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode == http.StatusOK {
		return nil
	}

	var apnsErr struct {
		Reason string `json:"reason"`
	}
	_ = json.Unmarshal(respBody, &apnsErr)
	reason := apnsErr.Reason
	switch {
	case resp.StatusCode == http.StatusGone || reason == "Unregistered" || reason == "BadDeviceToken" || reason == "DeviceTokenNotForTopic":
		return &ChannelError{Provider: "apns", Kind: ErrKindInvalidToken, Status: resp.StatusCode, Code: reason, Message: string(respBody)}
	case reason == "ExpiredProviderToken":
		s.invalidateJWT()
		return &ChannelError{Provider: "apns", Kind: ErrKindRetryable, Status: resp.StatusCode, Code: reason}
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 || reason == "ServiceUnavailable":
		return &ChannelError{Provider: "apns", Kind: ErrKindRetryable, Status: resp.StatusCode, Code: reason, Message: string(respBody)}
	default:
		return &ChannelError{Provider: "apns", Kind: ErrKindFatal, Status: resp.StatusCode, Code: reason, Message: string(respBody)}
	}
}
