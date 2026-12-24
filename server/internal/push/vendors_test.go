package push

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xiaofeng/im/server/internal/config"
)

type vendorMockSpec struct {
	provider      string
	cfg           config.VendorPushConfig
	sendPath      string
	sendSuccess   string
	sendInvalid   string
	sendRateLimit string
	validateReq   func(t *testing.T, r *http.Request, body []byte)
}

func TestAllSixVendorsProtocolAndClassification(t *testing.T) {
	target := DevicePushTarget{
		Device: DeviceToken{Token: "dev-token-xyz"},
		Title:  "Bob", Body: "你好", CID: "s:a:b", Seq: 15, Badge: 6, CollapseID: "s:a:b",
	}

	specs := []vendorMockSpec{
		{
			provider:      "huawei",
			cfg:           config.VendorPushConfig{AppID: "hw-app", AppSecret: "hw-secret", ClientID: "hw-cid", ClientSecret: "hw-csec", Category: "IM"},
			sendPath:      "/v1/hw-app/messages:send",
			sendSuccess:   `{"code":"80000000","msg":"Success"}`,
			sendInvalid:   `{"code":"80100016","msg":"token invalid"}`,
			sendRateLimit: `{"code":"80100003","msg":"rate limited"}`,
			validateReq: func(t *testing.T, r *http.Request, body []byte) {
				if r.Header.Get("Authorization") != "Bearer mock-hw-oauth" {
					t.Errorf("华为鉴权头错误: %s", r.Header.Get("Authorization"))
				}
				var m map[string]any
				_ = json.Unmarshal(body, &m)
				msg := m["message"].(map[string]any)
				if msg["android"].(map[string]any)["category"] != "IM" || msg["token"].([]any)[0] != "dev-token-xyz" {
					t.Errorf("华为分类/token 字段错误: %v", msg)
				}
			},
		},
		{
			provider:      "honor",
			cfg:           config.VendorPushConfig{AppID: "hon-app", ClientSecret: "hon-csec", Category: "IM"},
			sendPath:      "/v1/hon-app/messages:send",
			sendSuccess:   `{"code":"80000000"}`,
			sendInvalid:   `{"code":"80300007","msg":"all tokens invalid"}`,
			sendRateLimit: `{"code":"80100003"}`,
			validateReq: func(t *testing.T, r *http.Request, body []byte) {
				if r.Header.Get("Authorization") != "Bearer mock-honor-oauth" {
					t.Errorf("荣耀鉴权头错误: %s", r.Header.Get("Authorization"))
				}
				var m map[string]any
				_ = json.Unmarshal(body, &m)
				msg := m["message"].(map[string]any)
				if msg["android"].(map[string]any)["category"] != "IM" {
					t.Errorf("荣耀分类字段错误: %v", msg)
				}
			},
		},
		{
			provider:      "xiaomi",
			cfg:           config.VendorPushConfig{AppID: "pkg.com.im", PackageName: "pkg.com.im", AppSecret: "mi-secret", ChannelID: "ch-im", Category: "IM"},
			sendPath:      "/v2/message/regid",
			sendSuccess:   `{"result":"ok","code":0}`,
			sendInvalid:   `{"code":10012,"description":"invalid regid"}`,
			sendRateLimit: `{"code":10007,"description":"too many"}`,
			validateReq: func(t *testing.T, r *http.Request, body []byte) {
				if r.Header.Get("Authorization") != "key=mi-secret" {
					t.Errorf("小米鉴权头错误: %s", r.Header.Get("Authorization"))
				}
				form, err := url.ParseQuery(string(body))
				if err != nil || form.Get("registration_id") != "dev-token-xyz" || form.Get("pass_through") != "0" ||
					form.Get("extra.channel_id") != "ch-im" || form.Get("extra.category") != "IM" || form.Get("extra.badge") != "6" ||
					form.Get("restricted_package_name") != "pkg.com.im" {
					t.Errorf("小米表单参数错误: %v err=%v", form, err)
				}
			},
		},
		{
			provider:      "oppo",
			cfg:           config.VendorPushConfig{AppID: "o-app", AppKey: "o-key", MasterSecret: "o-master", Category: "IM"},
			sendPath:      "/server/uc/buc/dev/sendPush",
			sendSuccess:   `{"code":0,"data":"ok"}`,
			sendInvalid:   `{"code":2002,"msg":"target invalid"}`,
			sendRateLimit: `{"code":8005,"msg":"rate limit"}`,
			validateReq: func(t *testing.T, r *http.Request, body []byte) {
				if r.Header.Get("auth_token") != "mock-oppo-auth" {
					t.Errorf("OPPO auth_token 错误: %s", r.Header.Get("auth_token"))
				}
				var m map[string]any
				_ = json.Unmarshal(body, &m)
				if m["targetType"].(float64) != 2 || m["targetValue"] != "dev-token-xyz" {
					t.Errorf("OPPO target 字段错误: %v", m)
				}
				var pv map[string]any
				_ = json.Unmarshal([]byte(m["pushValue"].(string)), &pv)
				if pv["messageCategory"] != "IM" || pv["badge"].(float64) != 6 {
					t.Errorf("OPPO pushValue 分类/角标错误: %v", pv)
				}
			},
		},
		{
			provider:      "vivo",
			cfg:           config.VendorPushConfig{AppID: "v-app", AppKey: "v-key", AppSecret: "v-secret", Category: "IM"},
			sendPath:      "/message/send",
			sendSuccess:   `{"result":0,"desc":"success"}`,
			sendInvalid:   `{"result":10301,"desc":"regid invalid"}`,
			sendRateLimit: `{"result":10050,"desc":"freq limit"}`,
			validateReq: func(t *testing.T, r *http.Request, body []byte) {
				if r.Header.Get("authToken") != "mock-vivo-auth" {
					t.Errorf("vivo authToken 错误: %s", r.Header.Get("authToken"))
				}
				var m map[string]any
				_ = json.Unmarshal(body, &m)
				if m["category"] != "IM" || m["recipientList"].([]any)[0] != "dev-token-xyz" {
					t.Errorf("vivo 分类/收件人字段错误: %v", m)
				}
			},
		},
		{
			provider:      "meizu",
			cfg:           config.VendorPushConfig{AppID: "m-app", AppKey: "m-key", Category: "IM"},
			sendPath:      "/garcia/api/server/push/varnished/pushByIds",
			sendSuccess:   `{"code":200,"message":"ok"}`,
			sendInvalid:   `{"code":10202,"message":"pushId invalid"}`,
			sendRateLimit: `{"code":50403,"message":"rate limit"}`,
			validateReq: func(t *testing.T, r *http.Request, body []byte) {
				form, err := url.ParseQuery(string(body))
				if err != nil || form.Get("pushIds") != "dev-token-xyz" || form.Get("category") != "IM" {
					t.Errorf("魅族参数错误: %v", form)
				}
				// 服务端重算 sign 验证签名算法
				unsigned := map[string]string{}
				for k := range form {
					if k != "sign" {
						unsigned[k] = form.Get(k)
					}
				}
				if form.Get("sign") != meizuSign(unsigned, "m-key") {
					t.Errorf("魅族签名校验失败")
				}
			},
		},
	}

	for _, spec := range specs {
		t.Run(spec.provider, func(t *testing.T) {
			var mode atomic.Value // "ok" / "invalid" / "ratelimit"
			mode.Store("ok")
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				// 鉴权接口分支
				if r.URL.Path != spec.sendPath {
					switch spec.provider {
					case "huawei":
						fm, _ := url.ParseQuery(string(body))
						if fm.Get("grant_type") != "client_credentials" || fm.Get("client_id") != "hw-cid" || fm.Get("client_secret") != "hw-csec" {
							w.WriteHeader(401)
							return
						}
						_, _ = w.Write([]byte(`{"access_token":"mock-hw-oauth","expires_in":3600}`))
					case "honor":
						fm, _ := url.ParseQuery(string(body))
						if fm.Get("client_secret") != "hon-csec" {
							w.WriteHeader(401)
							return
						}
						_, _ = w.Write([]byte(`{"access_token":"mock-honor-oauth","expires_in":3600}`))
					case "oppo":
						var a map[string]string
						_ = json.Unmarshal(body, &a)
						if a["sign"] != md5Hex("o-key"+a["timestamp"]+"o-master") {
							w.WriteHeader(401)
							return
						}
						_, _ = w.Write([]byte(`{"code":0,"data":{"auth_token":"mock-oppo-auth","expire_time":0}}`))
					case "vivo":
						var v map[string]string
						_ = json.Unmarshal(body, &v)
						if v["sign"] != vivoSign("v-key", "v-secret", v["timestamp"]) {
							w.WriteHeader(401)
							return
						}
						_, _ = w.Write([]byte(`{"result":0,"authToken":"mock-vivo-auth"}`))
					}
					return
				}
				spec.validateReq(t, r, body)
				switch mode.Load().(string) {
				case "invalid":
					w.WriteHeader(200)
					_, _ = w.Write([]byte(spec.sendInvalid))
				case "ratelimit":
					_, _ = w.Write([]byte(spec.sendRateLimit))
				default:
					w.WriteHeader(200)
					_, _ = w.Write([]byte(spec.sendSuccess))
				}
			}))
			defer srv.Close()

			cfg := spec.cfg
			cfg.BaseURL = srv.URL
			cfg.TokenURL = srv.URL + "/token"
			client := srv.Client()
			now := time.Now()

			var sender Sender
			switch spec.provider {
			case "huawei":
				s, err := NewHuaweiSender(cfg, client, func() time.Time { return now })
				if err != nil {
					t.Fatal(err)
				}
				sender = s
			case "honor":
				s, err := NewHonorSender(cfg, client, func() time.Time { return now })
				if err != nil {
					t.Fatal(err)
				}
				sender = s
			case "xiaomi":
				sender = NewXiaomiSender(cfg, client, func() time.Time { return now })
			case "oppo":
				sender = NewOPPOSender(cfg, client, func() time.Time { return now })
			case "vivo":
				sender = NewVivoSender(cfg, client, func() time.Time { return now })
			case "meizu":
				sender = NewMeizuSender(cfg, client, func() time.Time { return now })
			}

			if err := sender.Send(context.Background(), target); err != nil {
				t.Fatalf("正常发送失败: %v", err)
			}
			mode.Store("invalid")
			if err := sender.Send(context.Background(), target); !IsInvalidToken(err) {
				t.Fatalf("失效 token 错误分类失败: %v", err)
			}
			mode.Store("ratelimit")
			if err := sender.Send(context.Background(), target); !IsRetryable(err) {
				t.Fatalf("频控响应应为可重试错误: %v", err)
			}

			// 本地令牌桶频控验证：rate=1/s burst=1，第一次允许，紧接着第二次本地拒绝（不打到服务端）
			cfg.RatePerSec = 1
			cfg.RateBurst = 1
			curNow := time.Unix(1000, 0)
			clock := func() time.Time { return curNow }
			var lb Sender
			switch spec.provider {
			case "huawei":
				lb, _ = NewHuaweiSender(cfg, client, clock)
			case "honor":
				lb, _ = NewHonorSender(cfg, client, clock)
			case "xiaomi":
				lb = NewXiaomiSender(cfg, client, clock)
			case "oppo":
				lb = NewOPPOSender(cfg, client, clock)
			case "vivo":
				lb = NewVivoSender(cfg, client, clock)
			case "meizu":
				lb = NewMeizuSender(cfg, client, clock)
			}
			mode.Store("ok")
			// 确保认证 token 预热完成后再测桶
			_ = lb
			err1 := lb.Send(context.Background(), target)
			if err1 != nil {
				t.Fatalf("桶首次发送失败: %v", err1)
			}
			err2 := lb.Send(context.Background(), target)
			if err2 == nil || !strings.Contains(fmt.Sprint(err2), "LocalRateLimited") || !IsRetryable(err2) {
				t.Fatalf("第二次应立即触发本地令牌桶拒绝: %v", err2)
			}
			curNow = curNow.Add(time.Second)
			if err := lb.Send(context.Background(), target); err != nil {
				t.Fatalf("补充 1 秒后桶应放行: %v", err)
			}
		})
	}
}

func TestNewVendorSendersFilterUnconfigured(t *testing.T) {
	out := NewVendorSenders(config.PushConfig{
		Xiaomi: config.VendorPushConfig{AppID: "x", AppSecret: "s"},
	}, nil, nil)
	if len(out) != 1 || out["xiaomi"] == nil {
		t.Fatalf("应只构造已配置的 Xiaomi: %v", out)
	}
}
