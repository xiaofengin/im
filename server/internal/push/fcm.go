package push

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/xiaofeng/im/server/internal/config"
)

const defaultFCMScope = "https://www.googleapis.com/auth/firebase.messaging"

type fcmServiceAccount struct {
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
	TokenURI    string `json:"token_uri"`
}

type fcmMessageBody struct {
	Message fcmMessage `json:"message"`
}

type fcmMessage struct {
	Token        string            `json:"token"`
	Notification map[string]string `json:"notification,omitempty"`
	Data         map[string]string `json:"data"`
	Android      map[string]any    `json:"android"`
	APNS         map[string]any    `json:"apns"`
}

// FCMSender 通过 FCM HTTP v1 发送消息，支持静态 access_token 或 Service Account RS256 JWT 换取 OAuth2 token。
type FCMSender struct {
	cfg      config.FCMConfig
	baseURL  string
	tokenURL string
	sa       *fcmServiceAccount
	rsaKey   *rsa.PrivateKey
	client   *http.Client
	now      func() time.Time

	mu       sync.Mutex
	oauthTok string
	oauthExp time.Time
}

func NewFCMSender(cfg config.FCMConfig, client *http.Client, now func() time.Time) (*FCMSender, error) {
	if cfg.ProjectID == "" {
		return nil, errors.New("push: FCM project_id 不能为空")
	}
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = "https://fcm.googleapis.com"
	}
	tokURL := cfg.TokenURL
	if now == nil {
		now = time.Now
	}
	s := &FCMSender{cfg: cfg, baseURL: base, tokenURL: tokURL, client: client, now: now}
	if s.client == nil {
		s.client = &http.Client{Timeout: 10 * time.Second}
	}
	if cfg.AccessToken == "" {
		data := []byte(strings.TrimSpace(cfg.ServiceAccountJSON))
		if len(data) == 0 && cfg.ServiceAccountPath != "" {
			b, err := os.ReadFile(cfg.ServiceAccountPath)
			if err != nil {
				return nil, fmt.Errorf("push: 读取 FCM service account 失败: %w", err)
			}
			data = b
		}
		var sa fcmServiceAccount
		if err := json.Unmarshal(data, &sa); err != nil || sa.ClientEmail == "" || sa.PrivateKey == "" {
			return nil, errors.New("push: FCM service_account 非法，缺少 client_email/private_key")
		}
		block, _ := pem.Decode([]byte(sa.PrivateKey))
		if block == nil {
			return nil, errors.New("push: FCM private_key PEM 解析失败")
		}
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("push: 解析 FCM RSA 私钥: %w", err)
		}
		rk, ok := parsed.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("push: FCM private_key 不是 RSA 私钥")
		}
		s.sa = &sa
		s.rsaKey = rk
		if s.tokenURL == "" {
			s.tokenURL = sa.TokenURI
		}
		if s.tokenURL == "" {
			s.tokenURL = "https://oauth2.googleapis.com/token"
		}
	}
	return s, nil
}

func (s *FCMSender) Provider() string { return "fcm" }

func (s *FCMSender) invalidateOAuth() {
	s.mu.Lock()
	s.oauthTok = ""
	s.mu.Unlock()
}

func (s *FCMSender) accessToken(ctx context.Context) (string, error) {
	if s.cfg.AccessToken != "" {
		return s.cfg.AccessToken, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if s.oauthTok != "" && now.Before(s.oauthExp) {
		return s.oauthTok, nil
	}
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	claims, _ := json.Marshal(struct {
		Iss   string `json:"iss"`
		Scope string `json:"scope"`
		Aud   string `json:"aud"`
		Iat   int64  `json:"iat"`
		Exp   int64  `json:"exp"`
	}{
		Iss: s.sa.ClientEmail, Scope: defaultFCMScope, Aud: s.tokenURL,
		Iat: now.Unix(), Exp: now.Unix() + 3600,
	})
	unsigned := header + "." + base64.RawURLEncoding.EncodeToString(claims)
	digest := sha256.Sum256([]byte(unsigned))
	sig, err := rsa.SignPKCS1v15(rand.Reader, s.rsaKey, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	assertion := unsigned + "." + base64.RawURLEncoding.EncodeToString(sig)
	form := url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
		"assertion":  {assertion},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("OAuth2 token 接口返回 %d: %s", resp.StatusCode, string(body))
	}
	var tokResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tokResp); err != nil || tokResp.AccessToken == "" {
		return "", errors.New("OAuth2 token 响应缺少 access_token")
	}
	ttl := time.Duration(tokResp.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = time.Hour
	}
	s.oauthTok = tokResp.AccessToken
	s.oauthExp = now.Add(ttl - 60*time.Second)
	return s.oauthTok, nil
}

func (s *FCMSender) Send(ctx context.Context, target DevicePushTarget) error {
	if target.Device.Token == "" {
		return &ChannelError{Provider: "fcm", Kind: ErrKindInvalidToken, Code: "EmptyToken"}
	}
	tok, err := s.accessToken(ctx)
	if err != nil {
		return &ChannelError{Provider: "fcm", Kind: ErrKindRetryable, Err: err}
	}
	androidNotif := map[string]any{
		"clickAction":       "OPEN_CONVERSATION",
		"notificationCount": target.Badge,
	}
	if target.CollapseID != "" {
		androidNotif["tag"] = target.CollapseID
	}
	dataMap := map[string]string{
		"cid":   target.CID,
		"seq":   fmt.Sprintf("%d", target.Seq),
		"badge": fmt.Sprintf("%d", target.Badge),
	}
	androidBlock := map[string]any{"priority": "HIGH"}
	var notif map[string]string
	if target.Silent {
		dataMap["silent"] = "1"
	} else {
		notif = map[string]string{"title": target.Title, "body": target.Body}
		androidBlock["notification"] = androidNotif
	}
	msg := fcmMessage{
		Token:        target.Device.Token,
		Notification: notif,
		Data:         dataMap,
		Android:      androidBlock,
		APNS: map[string]any{
			"payload": map[string]any{
				"aps": map[string]any{"badge": target.Badge, "sound": "default"},
			},
		},
	}
	if target.CollapseID != "" {
		msg.Android["collapseKey"] = target.CollapseID
		msg.APNS["headers"] = map[string]string{"apns-collapse-id": target.CollapseID}
	}
	body, err := json.Marshal(fcmMessageBody{Message: msg})
	if err != nil {
		return &ChannelError{Provider: "fcm", Kind: ErrKindFatal, Err: err}
	}
	endpoint := fmt.Sprintf("%s/v1/projects/%s/messages:send", s.baseURL, url.PathEscape(s.cfg.ProjectID))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return &ChannelError{Provider: "fcm", Kind: ErrKindFatal, Err: err}
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return &ChannelError{Provider: "fcm", Kind: ErrKindRetryable, Err: err}
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	return classifyFCMError(resp.StatusCode, respBody, s.invalidateOAuth)
}

func classifyFCMError(status int, body []byte, invalidateOAuth func()) error {
	var fcmErr struct {
		Error struct {
			Status  string `json:"status"`
			Message string `json:"message"`
			Details []struct {
				ErrorCode string `json:"errorCode"`
			} `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &fcmErr)
	st := fcmErr.Error.Status
	msg := fcmErr.Error.Message
	code := st
	for _, d := range fcmErr.Error.Details {
		if d.ErrorCode == "messaging/registration-token-not-registered" || d.ErrorCode == "messaging/invalid-registration-token" {
			return &ChannelError{Provider: "fcm", Kind: ErrKindInvalidToken, Status: status, Code: d.ErrorCode, Message: msg}
		}
	}
	if st == "UNREGISTERED" || strings.Contains(msg, "registration token") && strings.Contains(strings.ToLower(msg), "not a valid") {
		return &ChannelError{Provider: "fcm", Kind: ErrKindInvalidToken, Status: status, Code: code, Message: msg}
	}
	switch {
	case status == http.StatusUnauthorized:
		if invalidateOAuth != nil {
			invalidateOAuth()
		}
		return &ChannelError{Provider: "fcm", Kind: ErrKindRetryable, Status: status, Code: code, Message: msg}
	case status == http.StatusTooManyRequests || status >= 500 || st == "RESOURCE_EXHAUSTED" || st == "UNAVAILABLE":
		return &ChannelError{Provider: "fcm", Kind: ErrKindRetryable, Status: status, Code: code, Message: msg}
	default:
		return &ChannelError{Provider: "fcm", Kind: ErrKindFatal, Status: status, Code: code, Message: msg}
	}
}
