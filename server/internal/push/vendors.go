package push

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/xiaofeng/im/server/internal/config"
)

// vendorTokenCache 缓存 OAuth client_credentials 或厂商自有 auth_token。
type vendorTokenCache struct {
	mu    sync.Mutex
	token string
	exp   time.Time
	now   func() time.Time
}

func (c *vendorTokenCache) get(ctx context.Context, fetch func(context.Context) (string, time.Duration, error)) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now
	if c.now != nil {
		now = c.now
	}
	cur := now()
	if c.token != "" && cur.Before(c.exp) {
		return c.token, nil
	}
	tok, ttl, err := fetch(ctx)
	if err != nil {
		return "", err
	}
	if ttl <= 60*time.Second {
		ttl = 60 * time.Second
	}
	c.token = tok
	c.exp = cur.Add(ttl - 60*time.Second)
	return c.token, nil
}

func (c *vendorTokenCache) invalidate() {
	c.mu.Lock()
	c.token = ""
	c.mu.Unlock()
}

// vendorBase 封装国内厂商推送公共逻辑：HTTP 客户端、频控令牌桶、分类与工具方法。
type vendorBase struct {
	provider string
	cfg      config.VendorPushConfig
	client   *http.Client
	limiter  *tokenBucket
	now      func() time.Time
	tokens   vendorTokenCache
}

func newVendorBase(provider string, cfg config.VendorPushConfig, client *http.Client, now func() time.Time) vendorBase {
	if now == nil {
		now = time.Now
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return vendorBase{
		provider: provider, cfg: cfg, client: client,
		limiter: newTokenBucket(cfg.RatePerSec, cfg.RateBurst, now), now: now,
		tokens: vendorTokenCache{now: now},
	}
}

func (b *vendorBase) category() string {
	if b.cfg.Category != "" {
		return b.cfg.Category
	}
	return "IM"
}

func (b *vendorBase) clientID() string {
	if b.cfg.ClientID != "" {
		return b.cfg.ClientID
	}
	return b.cfg.AppID
}

func (b *vendorBase) clientSecret() string {
	if b.cfg.ClientSecret != "" {
		return b.cfg.ClientSecret
	}
	return b.cfg.AppSecret
}

func (b *vendorBase) doPost(ctx context.Context, method, rawURL string, headers map[string]string, body []byte) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, bytes.NewReader(body))
	if err != nil {
		return 0, nil, &ChannelError{Provider: b.provider, Kind: ErrKindFatal, Err: err}
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return 0, nil, &ChannelError{Provider: b.provider, Kind: ErrKindRetryable, Err: err}
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return resp.StatusCode, data, nil
}

func (b *vendorBase) checkRate() error {
	if !b.limiter.allow() {
		return &ChannelError{Provider: b.provider, Kind: ErrKindRetryable, Code: "LocalRateLimited", Message: "触发本地令牌桶频控"}
	}
	return nil
}

func channelRetryableHTTP(status int) bool {
	return status == http.StatusTooManyRequests || status >= 500
}

func channelError(provider string, kind SendErrorKind, status int, code, msg string) error {
	return &ChannelError{Provider: provider, Kind: kind, Status: status, Code: code, Message: msg}
}

// NewVendorSenders 按配置构造已启用（AppID 与凭据非空）的国内六厂商推送适配器。
func NewVendorSenders(cfg config.PushConfig, client *http.Client, now func() time.Time) map[string]Sender {
	out := map[string]Sender{}
	if isVendorEnabled(cfg.Huawei) {
		if s, err := NewHuaweiSender(cfg.Huawei, client, now); err == nil {
			out["huawei"] = s
		}
	}
	if isVendorEnabled(cfg.Honor) {
		if s, err := NewHonorSender(cfg.Honor, client, now); err == nil {
			out["honor"] = s
		}
	}
	if cfg.Xiaomi.AppID != "" && cfg.Xiaomi.AppSecret != "" {
		out["xiaomi"] = NewXiaomiSender(cfg.Xiaomi, client, now)
	}
	if cfg.OPPO.AppID != "" && cfg.OPPO.AppKey != "" && (cfg.OPPO.MasterSecret != "" || cfg.OPPO.AppSecret != "") {
		out["oppo"] = NewOPPOSender(cfg.OPPO, client, now)
	}
	if cfg.Vivo.AppID != "" && cfg.Vivo.AppKey != "" && cfg.Vivo.AppSecret != "" {
		out["vivo"] = NewVivoSender(cfg.Vivo, client, now)
	}
	if cfg.Meizu.AppID != "" && cfg.Meizu.AppKey != "" {
		out["meizu"] = NewMeizuSender(cfg.Meizu, client, now)
	}
	return out
}

func isVendorEnabled(c config.VendorPushConfig) bool {
	return c.AppID != "" && (c.ClientSecret != "" || c.AppSecret != "")
}

// ---------------- 华为 Huawei ----------------

type HuaweiSender struct{ vendorBase }

func NewHuaweiSender(cfg config.VendorPushConfig, client *http.Client, now func() time.Time) (*HuaweiSender, error) {
	if cfg.AppID == "" || cfg.AppSecret == "" && cfg.ClientSecret == "" {
		return nil, errors.New("push: 华为 app_id/app_secret 不能为空")
	}
	return &HuaweiSender{newVendorBase("huawei", cfg, client, now)}, nil
}

func (s *HuaweiSender) Provider() string { return "huawei" }

func (s *HuaweiSender) oauthToken(ctx context.Context) (string, error) {
	return s.tokens.get(ctx, func(ctx context.Context) (string, time.Duration, error) {
		tokenURL := s.cfg.TokenURL
		if tokenURL == "" {
			tokenURL = "https://oauth-login.cloud.huawei.com/oauth2/v3/token"
		}
		form := url.Values{
			"grant_type":    {"client_credentials"},
			"client_id":     {s.clientID()},
			"client_secret": {s.clientSecret()},
		}
		status, body, err := s.doPost(ctx, http.MethodPost, tokenURL, map[string]string{
			"Content-Type": "application/x-www-form-urlencoded",
		}, []byte(form.Encode()))
		if err != nil {
			return "", 0, err
		}
		if status != http.StatusOK {
			return "", 0, channelError("huawei", ErrKindRetryable, status, "TokenHTTP", string(body))
		}
		var tr struct {
			AccessToken string `json:"access_token"`
			ExpiresIn   int64  `json:"expires_in"`
		}
		if json.Unmarshal(body, &tr) != nil || tr.AccessToken == "" {
			return "", 0, channelError("huawei", ErrKindRetryable, status, "BadTokenResp", string(body))
		}
		ttl := time.Duration(tr.ExpiresIn) * time.Second
		if ttl <= 0 {
			ttl = 3600 * time.Second
		}
		return tr.AccessToken, ttl, nil
	})
}

func (s *HuaweiSender) Send(ctx context.Context, t DevicePushTarget) error {
	if err := s.checkRate(); err != nil {
		return err
	}
	tok, err := s.oauthToken(ctx)
	if err != nil {
		return err
	}
	base := strings.TrimRight(s.cfg.BaseURL, "/")
	if base == "" {
		base = "https://push-api.cloud.huawei.com"
	}
	extra, _ := json.Marshal(map[string]any{"cid": t.CID, "seq": t.Seq, "badge": t.Badge})
	payload := map[string]any{
		"validate_only": false,
		"data":          string(extra),
		"message": map[string]any{
			"notification": map[string]string{"title": t.Title, "body": t.Body},
			"android": map[string]any{
				"category":   s.category(),
				"importance": "NORMAL",
				"notification": map[string]any{
					"tag":          t.CID,
					"defaultSound": true,
					"clickAction":  map[string]any{"type": 3, "data": string(extra)},
				},
			},
			"token": []string{t.Device.Token},
		},
	}
	b, _ := json.Marshal(payload)
	status, body, err := s.doPost(ctx, http.MethodPost, base+"/v1/"+url.PathEscape(s.cfg.AppID)+"/messages:send", map[string]string{
		"Authorization": "Bearer " + tok, "Content-Type": "application/json",
	}, b)
	if err != nil {
		return err
	}
	var r struct {
		Code string `json:"code"`
		Msg  string `json:"msg"`
	}
	_ = json.Unmarshal(body, &r)
	if status == http.StatusOK && r.Code == "80000000" {
		return nil
	}
	switch {
	case r.Code == "80100016" || r.Code == "80300007":
		return channelError("huawei", ErrKindInvalidToken, status, r.Code, r.Msg)
	case channelRetryableHTTP(status) || r.Code == "80100003":
		return channelError("huawei", ErrKindRetryable, status, r.Code, r.Msg)
	default:
		return channelError("huawei", ErrKindFatal, status, r.Code, r.Msg)
	}
}

// ---------------- 荣耀 Honor ----------------

type HonorSender struct{ vendorBase }

func NewHonorSender(cfg config.VendorPushConfig, client *http.Client, now func() time.Time) (*HonorSender, error) {
	if cfg.AppID == "" || (cfg.ClientSecret == "" && cfg.AppSecret == "") {
		return nil, errors.New("push: 荣耀 app_id/client_secret 不能为空")
	}
	return &HonorSender{newVendorBase("honor", cfg, client, now)}, nil
}

func (s *HonorSender) Provider() string { return "honor" }

func (s *HonorSender) oauthToken(ctx context.Context) (string, error) {
	return s.tokens.get(ctx, func(ctx context.Context) (string, time.Duration, error) {
		tokenURL := s.cfg.TokenURL
		if tokenURL == "" {
			tokenURL = "https://iam.developer.honor.cn/auth/token"
		}
		form := url.Values{
			"grant_type":    {"client_credentials"},
			"client_id":     {s.clientID()},
			"client_secret": {s.clientSecret()},
		}
		status, body, err := s.doPost(ctx, http.MethodPost, tokenURL, map[string]string{
			"Content-Type": "application/x-www-form-urlencoded",
		}, []byte(form.Encode()))
		if err != nil {
			return "", 0, err
		}
		if status != http.StatusOK {
			return "", 0, channelError("honor", ErrKindRetryable, status, "TokenHTTP", string(body))
		}
		var tr struct {
			AccessToken string `json:"access_token"`
			ExpiresIn   int64  `json:"expires_in"`
		}
		if json.Unmarshal(body, &tr) != nil || tr.AccessToken == "" {
			return "", 0, channelError("honor", ErrKindRetryable, status, "BadTokenResp", string(body))
		}
		ttl := time.Duration(tr.ExpiresIn) * time.Second
		if ttl <= 0 {
			ttl = 3600 * time.Second
		}
		return tr.AccessToken, ttl, nil
	})
}

func (s *HonorSender) Send(ctx context.Context, t DevicePushTarget) error {
	if err := s.checkRate(); err != nil {
		return err
	}
	tok, err := s.oauthToken(ctx)
	if err != nil {
		return err
	}
	base := strings.TrimRight(s.cfg.BaseURL, "/")
	if base == "" {
		base = "https://push-api.cloud.honor.cn"
	}
	extra, _ := json.Marshal(map[string]any{"cid": t.CID, "seq": t.Seq, "badge": t.Badge})
	payload := map[string]any{
		"message": map[string]any{
			"notification": map[string]string{"title": t.Title, "body": t.Body},
			"android": map[string]any{
				"category": s.category(),
				"notification": map[string]any{
					"tag": t.CID, "clickAction": map[string]any{"type": 3, "data": string(extra)},
				},
			},
			"token": []string{t.Device.Token},
		},
	}
	b, _ := json.Marshal(payload)
	status, body, err := s.doPost(ctx, http.MethodPost, base+"/v1/"+url.PathEscape(s.cfg.AppID)+"/messages:send", map[string]string{
		"Authorization": "Bearer " + tok, "Content-Type": "application/json",
	}, b)
	if err != nil {
		return err
	}
	var r struct {
		Code string `json:"code"`
		Msg  string `json:"msg"`
	}
	_ = json.Unmarshal(body, &r)
	if status == http.StatusOK && r.Code == "80000000" {
		return nil
	}
	switch {
	case r.Code == "80100016" || r.Code == "80300007":
		return channelError("honor", ErrKindInvalidToken, status, r.Code, r.Msg)
	case channelRetryableHTTP(status) || r.Code == "80100003":
		return channelError("honor", ErrKindRetryable, status, r.Code, r.Msg)
	default:
		return channelError("honor", ErrKindFatal, status, r.Code, r.Msg)
	}
}

// ---------------- 小米 Xiaomi ----------------

type XiaomiSender struct{ vendorBase }

func NewXiaomiSender(cfg config.VendorPushConfig, client *http.Client, now func() time.Time) *XiaomiSender {
	return &XiaomiSender{newVendorBase("xiaomi", cfg, client, now)}
}

func (s *XiaomiSender) Provider() string { return "xiaomi" }

func (s *XiaomiSender) Send(ctx context.Context, t DevicePushTarget) error {
	if err := s.checkRate(); err != nil {
		return err
	}
	base := strings.TrimRight(s.cfg.BaseURL, "/")
	if base == "" {
		base = "https://api.xmpush.xiaomi.com"
	}
	payload, _ := json.Marshal(map[string]any{"cid": t.CID, "seq": t.Seq, "badge": t.Badge})
	form := url.Values{
		"registration_id":  {t.Device.Token},
		"title":            {t.Title},
		"description":      {t.Body},
		"payload":          {string(payload)},
		"pass_through":     {"0"},
		"extra.channel_id": {s.cfg.ChannelID},
		"extra.category":   {s.category()},
		"extra.badge":      {fmt.Sprintf("%d", t.Badge)},
		"extra.cid":        {t.CID},
	}
	if s.cfg.PackageName != "" {
		form.Set("restricted_package_name", s.cfg.PackageName)
	}
	if form.Get("extra.channel_id") == "" {
		form.Set("extra.channel_id", "im_default")
	}
	status, body, err := s.doPost(ctx, http.MethodPost, base+"/v2/message/regid", map[string]string{
		"Authorization": "key=" + s.cfg.AppSecret, "Content-Type": "application/x-www-form-urlencoded",
	}, []byte(form.Encode()))
	if err != nil {
		return err
	}
	var r struct {
		Code int    `json:"code"`
		Desc string `json:"description"`
	}
	_ = json.Unmarshal(body, &r)
	if status == http.StatusOK && r.Code == 0 {
		return nil
	}
	switch {
	case r.Code == 10012 || r.Code == 10015 || r.Code == 10025:
		return channelError("xiaomi", ErrKindInvalidToken, status, fmt.Sprint(r.Code), r.Desc)
	case channelRetryableHTTP(status) || r.Code == 10003 || r.Code == 10007:
		return channelError("xiaomi", ErrKindRetryable, status, fmt.Sprint(r.Code), r.Desc)
	default:
		return channelError("xiaomi", ErrKindFatal, status, fmt.Sprint(r.Code), r.Desc)
	}
}

// ---------------- OPPO ----------------

type OPPOSender struct{ vendorBase }

func NewOPPOSender(cfg config.VendorPushConfig, client *http.Client, now func() time.Time) *OPPOSender {
	return &OPPOSender{newVendorBase("oppo", cfg, client, now)}
}

func (s *OPPOSender) Provider() string { return "oppo" }

func (s *OPPOSender) masterSecret() string {
	if s.cfg.MasterSecret != "" {
		return s.cfg.MasterSecret
	}
	return s.cfg.AppSecret
}

func (s *OPPOSender) authToken(ctx context.Context) (string, error) {
	return s.tokens.get(ctx, func(ctx context.Context) (string, time.Duration, error) {
		tokenURL := s.cfg.TokenURL
		if tokenURL == "" {
			tokenURL = "https://api.push.oppo.com/server/uc/buc/dev/auth"
		}
		ts := fmt.Sprintf("%d", s.now().UnixMilli())
		sign := md5Hex(s.cfg.AppKey + ts + s.masterSecret())
		reqBody, _ := json.Marshal(map[string]string{
			"app_key": s.cfg.AppKey, "sign": sign, "timestamp": ts,
		})
		status, body, err := s.doPost(ctx, http.MethodPost, tokenURL, map[string]string{
			"Content-Type": "application/json",
		}, reqBody)
		if err != nil {
			return "", 0, err
		}
		if channelRetryableHTTP(status) {
			return "", 0, channelError("oppo", ErrKindRetryable, status, "TokenHTTP", string(body))
		}
		var ar struct {
			Code int `json:"code"`
			Data struct {
				AuthToken  string `json:"auth_token"`
				ExpireTime int64  `json:"expire_time"`
			} `json:"data"`
		}
		if json.Unmarshal(body, &ar) != nil || ar.Code != 0 || ar.Data.AuthToken == "" {
			return "", 0, channelError("oppo", ErrKindFatal, status, fmt.Sprint(ar.Code), string(body))
		}
		ttl := 23 * time.Hour
		if ar.Data.ExpireTime > 0 {
			ttl = time.Until(time.UnixMilli(ar.Data.ExpireTime))
		}
		return ar.Data.AuthToken, ttl, nil
	})
}

func (s *OPPOSender) Send(ctx context.Context, t DevicePushTarget) error {
	if err := s.checkRate(); err != nil {
		return err
	}
	tok, err := s.authToken(ctx)
	if err != nil {
		return err
	}
	base := strings.TrimRight(s.cfg.BaseURL, "/")
	if base == "" {
		base = "https://api.push.oppo.com"
	}
	pushValue, _ := json.Marshal(map[string]any{
		"title": t.Title, "content": t.Body, "messageCategory": s.category(),
		"clickType": "1", "badge": t.Badge, "cid": t.CID, "collapseId": t.CollapseID,
	})
	reqBody, _ := json.Marshal(map[string]any{
		"targetType": 2, "targetValue": t.Device.Token,
		"messageSerial": t.CID, "pushValue": string(pushValue),
	})
	status, body, err := s.doPost(ctx, http.MethodPost, base+"/server/uc/buc/dev/sendPush", map[string]string{
		"auth_token": tok, "Content-Type": "application/json",
	}, reqBody)
	if err != nil {
		return err
	}
	var r struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	_ = json.Unmarshal(body, &r)
	if status == http.StatusOK && r.Code == 0 {
		return nil
	}
	switch {
	case r.Code == 2002 || r.Code == 2004 || strings.Contains(strings.ToLower(r.Msg), "regid"):
		return channelError("oppo", ErrKindInvalidToken, status, fmt.Sprint(r.Code), r.Msg)
	case r.Code == 3001 || r.Code == 3002:
		s.tokens.invalidate()
		return channelError("oppo", ErrKindRetryable, status, fmt.Sprint(r.Code), r.Msg)
	case channelRetryableHTTP(status) || r.Code == 8005 || r.Code == 2903:
		return channelError("oppo", ErrKindRetryable, status, fmt.Sprint(r.Code), r.Msg)
	default:
		return channelError("oppo", ErrKindFatal, status, fmt.Sprint(r.Code), r.Msg)
	}
}

// ---------------- vivo ----------------

type VivoSender struct{ vendorBase }

func NewVivoSender(cfg config.VendorPushConfig, client *http.Client, now func() time.Time) *VivoSender {
	return &VivoSender{newVendorBase("vivo", cfg, client, now)}
}

func (s *VivoSender) Provider() string { return "vivo" }

func vivoSign(appKey, appSecret, timestamp string) string {
	h := sha256.Sum256([]byte(appKey + appSecret + timestamp))
	return hex.EncodeToString(h[:])
}

func (s *VivoSender) authToken(ctx context.Context) (string, error) {
	return s.tokens.get(ctx, func(ctx context.Context) (string, time.Duration, error) {
		tokenURL := s.cfg.TokenURL
		if tokenURL == "" {
			tokenURL = "https://api-push.vivo.com.cn/message/auth"
		}
		ts := fmt.Sprintf("%d", s.now().UnixMilli())
		reqBody, _ := json.Marshal(map[string]string{
			"appId": s.cfg.AppID, "appKey": s.cfg.AppKey, "timestamp": ts,
			"sign": vivoSign(s.cfg.AppKey, s.cfg.AppSecret, ts), "signMethod": "sha256",
		})
		status, body, err := s.doPost(ctx, http.MethodPost, tokenURL, map[string]string{
			"Content-Type": "application/json",
		}, reqBody)
		if err != nil {
			return "", 0, err
		}
		var ar struct {
			Result    int    `json:"result"`
			AuthToken string `json:"authToken"`
			Desc      string `json:"desc"`
		}
		if json.Unmarshal(body, &ar) != nil || status != http.StatusOK {
			return "", 0, channelError("vivo", ErrKindRetryable, status, "AuthHTTP", string(body))
		}
		if ar.Result != 0 || ar.AuthToken == "" {
			return "", 0, channelError("vivo", ErrKindFatal, status, fmt.Sprint(ar.Result), ar.Desc)
		}
		return ar.AuthToken, 23 * time.Hour, nil
	})
}

func (s *VivoSender) Send(ctx context.Context, t DevicePushTarget) error {
	if err := s.checkRate(); err != nil {
		return err
	}
	tok, err := s.authToken(ctx)
	if err != nil {
		return err
	}
	base := strings.TrimRight(s.cfg.BaseURL, "/")
	if base == "" {
		base = "https://api-push.vivo.com.cn"
	}
	reqBody, _ := json.Marshal(map[string]any{
		"appId": s.cfg.AppID, "recipientType": 2, "recipientList": []string{t.Device.Token},
		"notifyType": 1, "title": t.Title, "content": t.Body,
		"category": s.category(), "badge": t.Badge,
		"extra": map[string]any{"cid": t.CID, "badge": t.Badge, "collapseId": t.CollapseID},
	})
	status, body, err := s.doPost(ctx, http.MethodPost, base+"/message/send", map[string]string{
		"authToken": tok, "Content-Type": "application/json",
	}, reqBody)
	if err != nil {
		return err
	}
	var r struct {
		Result int    `json:"result"`
		Desc   string `json:"desc"`
	}
	_ = json.Unmarshal(body, &r)
	if status == http.StatusOK && r.Result == 0 {
		return nil
	}
	switch {
	case r.Result == 10301 || r.Result == 20006:
		return channelError("vivo", ErrKindInvalidToken, status, fmt.Sprint(r.Result), r.Desc)
	case r.Result == 10003:
		s.tokens.invalidate()
		return channelError("vivo", ErrKindRetryable, status, fmt.Sprint(r.Result), r.Desc)
	case channelRetryableHTTP(status) || r.Result == 10050:
		return channelError("vivo", ErrKindRetryable, status, fmt.Sprint(r.Result), r.Desc)
	default:
		return channelError("vivo", ErrKindFatal, status, fmt.Sprint(r.Result), r.Desc)
	}
}

// ---------------- 魅族 Meizu ----------------

type MeizuSender struct{ vendorBase }

func NewMeizuSender(cfg config.VendorPushConfig, client *http.Client, now func() time.Time) *MeizuSender {
	return &MeizuSender{newVendorBase("meizu", cfg, client, now)}
}

func (s *MeizuSender) Provider() string { return "meizu" }

func meizuSign(params map[string]string, appKey string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+params[k])
	}
	s := strings.Join(parts, "&") + "&appKey=" + appKey
	return md5Hex(s)
}

func md5Hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func (s *MeizuSender) Send(ctx context.Context, t DevicePushTarget) error {
	if err := s.checkRate(); err != nil {
		return err
	}
	base := strings.TrimRight(s.cfg.BaseURL, "/")
	if base == "" {
		base = "https://server-api.push.meizu.com"
	}
	params := map[string]string{
		"appId": s.cfg.AppID, "pushIds": t.Device.Token, "title": t.Title, "content": t.Body,
		"type": "1", "msgType": "0", "category": s.category(),
	}
	extra, _ := json.Marshal(map[string]any{"cid": t.CID, "badge": t.Badge})
	params["extra"] = string(extra)
	params["sign"] = meizuSign(params, s.cfg.AppKey)
	form := url.Values{}
	for k, v := range params {
		form.Set(k, v)
	}
	status, body, err := s.doPost(ctx, http.MethodPost, base+"/garcia/api/server/push/varnished/pushByIds", map[string]string{
		"Content-Type": "application/x-www-form-urlencoded",
	}, []byte(form.Encode()))
	if err != nil {
		return err
	}
	var r struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &r)
	if status == http.StatusOK && r.Code == 200 {
		return nil
	}
	switch {
	case r.Code == 10202 || r.Code == 10206:
		return channelError("meizu", ErrKindInvalidToken, status, fmt.Sprint(r.Code), r.Message)
	case channelRetryableHTTP(status) || r.Code == 50002 || r.Code == 50403:
		return channelError("meizu", ErrKindRetryable, status, fmt.Sprint(r.Code), r.Message)
	default:
		return channelError("meizu", ErrKindFatal, status, fmt.Sprint(r.Code), r.Message)
	}
}
