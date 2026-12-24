package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/pkg/errs"
)

// TokenVerifier 校验用户 JWT（*auth.Keys 满足）。
type TokenVerifier interface {
	Verify(tokenString string) (*auth.Claims, error)
}

type principalContextKey struct{}

const (
	HeaderAPIKey    = "X-API-Key"
	HeaderTimestamp = "X-Timestamp"
	HeaderSignature = "X-Signature"
	HeaderNonce     = "X-Nonce"
)

// Sign computes hex(HMAC-SHA256(secret, canonical)) for API Key authentication.
// Canonical form: method + "\n" + requestURI + "\n" + timestamp + "\n" + nonce + "\n" + sha256Hex(body).
func Sign(secret, method, requestURI, timestamp, nonce string, body []byte) string {
	sum := sha256.Sum256(body)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprintf(mac, "%s\n%s\n%s\n%s\n%x", method, requestURI, timestamp, nonce, sum)
	return hex.EncodeToString(mac.Sum(nil))
}

type configProvider interface {
	Get() *config.Config
}

type staticConfig struct{ cfg *config.Config }

func (s staticConfig) Get() *config.Config { return s.cfg }

type hmacAuth struct {
	provider configProvider
	verifier TokenVerifier
	now      func() time.Time

	nonceMu sync.Mutex
	nonces  map[string]time.Time
}

func newHMACAuth(provider configProvider, verifier TokenVerifier) *hmacAuth {
	return &hmacAuth{
		provider: provider,
		verifier: verifier,
		now:      time.Now,
		nonces:   make(map[string]time.Time),
	}
}

func (a *hmacAuth) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 文件上传/下载端点允许终端用户使用自己的 JWT（Bearer），不能接触业务 HMAC 密钥。
		// 管理端 API 仍只接受业务方 API Key + HMAC。
		if (strings.HasPrefix(r.URL.Path, "/api/v1/files/") || r.URL.Path == "/api/v1/metrics/sdk") && strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			if a.verifier == nil {
				writeAPIError(w, errs.New(commonv1.Code_CODE_UNAUTHENTICATED, "JWT 鉴权未配置"))
				return
			}
			token := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
			claims, err := a.verifier.Verify(token)
			if err != nil {
				e := errs.From(err)
				if e.Code() == commonv1.Code_CODE_INTERNAL_ERROR {
					e = errs.New(commonv1.Code_CODE_TOKEN_INVALID, "token 无效")
				}
				writeAPIError(w, e)
				return
			}
			ctx := context.WithValue(r.Context(), principalContextKey{}, "jwt:"+claims.UID)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		conf := a.provider.Get().API
		maxBody := conf.MaxBodyBytes
		if maxBody <= 0 {
			maxBody = 4 << 20
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		body, err := io.ReadAll(r.Body)
		_ = r.Body.Close()
		if err != nil {
			writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求体过大或读取失败"))
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))

		keyID := r.Header.Get(HeaderAPIKey)
		tsStr := r.Header.Get(HeaderTimestamp)
		sig := r.Header.Get(HeaderSignature)
		nonce := r.Header.Get(HeaderNonce)
		secret, ok := conf.Keys[keyID]
		if !ok || secret == "" || keyID == "" || tsStr == "" || sig == "" {
			writeAPIError(w, errs.New(commonv1.Code_CODE_UNAUTHENTICATED, "缺少或未知的 API 鉴权信息"))
			return
		}
		ts, err := strconv.ParseInt(tsStr, 10, 64)
		if err != nil {
			writeAPIError(w, errs.New(commonv1.Code_CODE_UNAUTHENTICATED, "X-Timestamp 非法"))
			return
		}
		window := conf.SignatureWindow.Std()
		if window <= 0 {
			window = 5 * time.Minute
		}
		now := a.now()
		tsTime := time.Unix(ts, 0)
		diff := now.Sub(tsTime)
		if diff < 0 {
			diff = -diff
		}
		if diff > window {
			writeAPIError(w, errs.New(commonv1.Code_CODE_TOKEN_EXPIRED, "签名时间戳超出有效窗口"))
			return
		}
		want := Sign(secret, r.Method, r.URL.RequestURI(), tsStr, nonce, body)
		wantBytes, _ := hex.DecodeString(want)
		gotBytes, err := hex.DecodeString(sig)
		if err != nil || len(gotBytes) != len(wantBytes) || subtle.ConstantTimeCompare(gotBytes, wantBytes) != 1 {
			writeAPIError(w, errs.New(commonv1.Code_CODE_UNAUTHENTICATED, "签名校验失败"))
			return
		}
		if nonce != "" && !a.checkNonce(keyID+":"+nonce, now, window) {
			writeAPIError(w, errs.New(commonv1.Code_CODE_UNAUTHENTICATED, "重复的 nonce（疑似重放）"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *hmacAuth) checkNonce(key string, now time.Time, window time.Duration) bool {
	a.nonceMu.Lock()
	defer a.nonceMu.Unlock()
	for k, exp := range a.nonces {
		if now.After(exp) {
			delete(a.nonces, k)
		}
	}
	if _, exists := a.nonces[key]; exists {
		return false
	}
	a.nonces[key] = now.Add(window)
	return true
}

func writeAPIError(w http.ResponseWriter, err error) {
	e := errs.From(err)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(e.HTTPStatus())
	_ = json.NewEncoder(w).Encode(map[string]any{
		"code": int(e.Code()),
		"msg":  e.Message(),
	})
}
