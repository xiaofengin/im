package api

import (
	"context"
	"net/http"
	"runtime/debug"
	"sync"
	"time"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	"github.com/xiaofeng/im/server/pkg/errs"
	"github.com/xiaofeng/im/server/pkg/logx"
	"github.com/xiaofeng/im/server/pkg/ratelimit"
)

type keyBucket struct {
	bucket   *ratelimit.Bucket
	rate     float64
	lastSeen time.Time
}

type keyLimiter struct {
	provider configProvider

	mu      sync.Mutex
	buckets map[string]*keyBucket
	now     func() time.Time
}

func newKeyLimiter(provider configProvider) *keyLimiter {
	return &keyLimiter{
		provider: provider,
		buckets:  make(map[string]*keyBucket),
		now:      time.Now,
	}
}

func (l *keyLimiter) allow(keyID string) bool {
	conf := l.provider.Get().API
	if conf.RatePerSecond <= 0 {
		return true
	}
	burst := conf.RateBurst
	if burst <= 0 {
		burst = 1
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if len(l.buckets) > 4096 {
		for k, kb := range l.buckets {
			if now.Sub(kb.lastSeen) > 10*time.Minute {
				delete(l.buckets, k)
			}
		}
	}
	kb, ok := l.buckets[keyID]
	if !ok {
		kb = &keyBucket{bucket: ratelimit.New(conf.RatePerSecond, int64(burst)), rate: conf.RatePerSecond}
		l.buckets[keyID] = kb
	} else if kb.rate != conf.RatePerSecond {
		kb.bucket.SetRate(conf.RatePerSecond)
		kb.rate = conf.RatePerSecond
	}
	kb.lastSeen = now
	return kb.bucket.Allow()
}

func (l *keyLimiter) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		keyID := r.Header.Get(HeaderAPIKey)
		if p, ok := r.Context().Value(principalContextKey{}).(string); ok && p != "" {
			keyID = p
		}
		if !l.allow(keyID) {
			w.Header().Set("Retry-After", "1")
			writeAPIError(w, errs.New(commonv1.Code_CODE_RATE_LIMITED, "请求过于频繁"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func recoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				logx.Default().Error("REST handler panic", "path", r.URL.Path, "panic", rec, "stack", string(debug.Stack()))
				writeAPIError(w, errs.New(commonv1.Code_CODE_INTERNAL_ERROR, "服务内部错误"))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func timeoutMiddleware(provider configProvider, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d := provider.Get().API.RequestTimeout.Std()
		if d <= 0 {
			d = 15 * time.Second
		}
		ctx, cancel := context.WithTimeout(r.Context(), d)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
