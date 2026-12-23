package conn

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/xiaofeng/im/sdk/core/transport"
)

func TestClassifyCloseActions(t *testing.T) {
	for _, code := range []transport.CloseCode{
		transport.CloseNormal, transport.CloseGoingAway, transport.CloseAbnormal,
		transport.CloseAuthTimeout, transport.CloseProtocolError, transport.CloseCode(4999),
	} {
		decision := ClassifyClose(&transport.CloseError{Code: code, Reason: "retry"}, nil)
		if decision.Action != CloseRetryBackoff || decision.Event != EventFailure || decision.Reason != "retry" {
			t.Errorf("code %d = %+v", code, decision)
		}
	}
	decision := ClassifyClose(errors.New("network down"), nil)
	if decision.Action != CloseRetryBackoff || decision.Event != EventFailure || decision.Reason != "network down" {
		t.Fatalf("普通网络错误 = %+v", decision)
	}
	if got := ClassifyClose(nil, nil); got.Action != CloseRetryBackoff || got.Reason != "" {
		t.Fatalf("nil error = %+v", got)
	}

	for _, tc := range []struct {
		code  transport.CloseCode
		event Event
	}{
		{transport.CloseKicked, EventKicked},
		{transport.CloseBanned, EventBanned},
		{transport.CloseSDKTooOld, EventFatal},
		{transport.CloseReplaced, EventFatal},
	} {
		decision := ClassifyClose(&transport.CloseError{Code: tc.code}, nil)
		if decision.Action != CloseFatal || decision.Event != tc.event {
			t.Errorf("code %d = %+v", tc.code, decision)
		}
	}
	if got := ClassifyClose(&transport.CloseError{Code: transport.CloseTokenExpired}, nil); got.Action != CloseRefreshToken {
		t.Fatalf("4001 = %+v", got)
	}
	if got := ClassifyClose(&transport.CloseError{Code: transport.CloseOverloaded, Reason: `{"retry_after":2}`}, nil); got.Action != CloseRetryDelay || got.Delay != 2*time.Second {
		t.Fatalf("4010 = %+v", got)
	}
	if got := ClassifyClose(&transport.CloseError{Code: transport.CloseMigrating, Reason: `{"spread":60}`}, func() float64 { return 0.5 }); got.Action != CloseRetryDelay || got.Delay != 30*time.Second {
		t.Fatalf("4011 = %+v", got)
	}
}

func TestClassifyCloseInvalidReasonFallsBack(t *testing.T) {
	reasons := []string{"", "not-json", `{}`, `{"retry_after":0}`, `{"retry_after":-1}`,
		`{"retry_after":"1"}`, `{"retry_after":1.5}`, `{"retry_after":1}trailing`,
		`{"retry_after":9223372036854775807}`}
	for _, reason := range reasons {
		got := ClassifyClose(&transport.CloseError{Code: transport.CloseOverloaded, Reason: reason}, nil)
		if got.Action != CloseRetryBackoff {
			t.Errorf("reason %q = %+v", reason, got)
		}
	}
	for _, reason := range []string{"", "not-json", `{}`, `{"spread":-1}`, `{"spread":"1"}`, `{"spread":1}trailing`} {
		got := ClassifyClose(&transport.CloseError{Code: transport.CloseMigrating, Reason: reason}, nil)
		if got.Action != CloseRetryBackoff {
			t.Errorf("spread %q = %+v", reason, got)
		}
	}
	if got := ClassifyClose(&transport.CloseError{Code: transport.CloseMigrating, Reason: `{"spread":0}`}, nil); got.Action != CloseRetryDelay || got.Delay != 0 {
		t.Fatalf("spread=0 = %+v", got)
	}
}

func TestCloseHandlerBackoffAndDirectedWait(t *testing.T) {
	backoff, _ := NewBackoff(BackoffOptions{Initial: time.Millisecond, Random: func() float64 { return 0.5 }})
	h := NewCloseHandler(CloseHandlerOptions{Backoff: backoff})
	var delays []time.Duration
	h.wait = func(context.Context, time.Duration) error { return nil }
	h.wait = func(_ context.Context, delay time.Duration) error {
		delays = append(delays, delay)
		return nil
	}
	if _, err := h.Handle(context.Background(), &transport.CloseError{Code: transport.CloseAbnormal}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Handle(context.Background(), &transport.CloseError{Code: transport.CloseAbnormal}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Handle(context.Background(), &transport.CloseError{Code: transport.CloseOverloaded, Reason: `{"retry_after":2}`}); err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{0, time.Millisecond, 2 * time.Second}
	for i, delay := range want {
		if delays[i] != delay {
			t.Fatalf("第 %d 次等待 = %v, want %v", i, delays[i], delay)
		}
	}
}

func TestCloseHandlerWaitError(t *testing.T) {
	h := NewCloseHandler(CloseHandlerOptions{})
	h.wait = func(context.Context, time.Duration) error { return ErrInterrupted }
	result, err := h.Handle(context.Background(), &transport.CloseError{Code: transport.CloseAbnormal})
	if !errors.Is(err, ErrInterrupted) || result.Event != EventFailure {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	var nilHandler *CloseHandler
	if _, err := nilHandler.Handle(nil, errors.New("x")); err == nil {
		t.Fatal("nil Handler 应报错")
	}
}

type fakeTokenProvider struct {
	token string
	err   error
	calls int
	mu    sync.Mutex
}

func (p *fakeTokenProvider) FetchToken(string) (string, error) {
	p.mu.Lock()
	p.calls++
	p.mu.Unlock()
	return p.token, p.err
}

func TestCloseHandlerRefreshToken(t *testing.T) {
	provider := &fakeTokenProvider{token: "new-token"}
	h := NewCloseHandler(CloseHandlerOptions{Tokens: provider, UID: "u1"})
	h.wait = func(context.Context, time.Duration) error {
		t.Fatal("刷新 token 不应等待")
		return nil
	}
	result, err := h.Handle(context.Background(), &transport.CloseError{Code: transport.CloseTokenExpired})
	if err != nil || result.Action != CloseRefreshToken || result.Event != EventFailure || result.Token != "new-token" {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	if provider.calls != 1 {
		t.Fatalf("刷新次数 = %d", provider.calls)
	}

	for name, provider := range map[string]*fakeTokenProvider{
		"空 token": {token: ""},
		"刷新失败":    {err: errors.New("denied")},
	} {
		t.Run(name, func(t *testing.T) {
			h := NewCloseHandler(CloseHandlerOptions{Tokens: provider})
			result, err := h.Handle(context.Background(), &transport.CloseError{Code: transport.CloseTokenExpired})
			if err == nil || result.Action != CloseFatal || result.Event != EventTokenExpired {
				t.Fatalf("result=%+v err=%v", result, err)
			}
		})
	}
	h = NewCloseHandler(CloseHandlerOptions{})
	result, err = h.Handle(context.Background(), &transport.CloseError{Code: transport.CloseTokenExpired})
	if err == nil || result.Action != CloseFatal || result.Event != EventTokenExpired {
		t.Fatalf("无 Provider: result=%+v err=%v", result, err)
	}
}

func TestCloseHandlerFatalDoesNotWait(t *testing.T) {
	h := NewCloseHandler(CloseHandlerOptions{})
	h.wait = func(context.Context, time.Duration) error {
		t.Fatal("终态不应等待")
		return nil
	}
	result, err := h.Handle(nil, &transport.CloseError{Code: transport.CloseKicked, Reason: "kick"})
	if err != nil || result.Action != CloseFatal || result.Event != EventKicked || result.Reason != "kick" {
		t.Fatalf("result=%+v err=%v", result, err)
	}
}

func TestCloseHandlerConcurrentRefresh(t *testing.T) {
	provider := &fakeTokenProvider{token: "shared"}
	h := NewCloseHandler(CloseHandlerOptions{Tokens: provider})
	var wg sync.WaitGroup
	errCh := make(chan error, 16)
	for range 16 {
		wg.Go(func() {
			result, err := h.Handle(context.Background(), &transport.CloseError{Code: transport.CloseTokenExpired})
			if err != nil {
				errCh <- err
				return
			}
			if result.Token != "shared" || result.Event != EventFailure {
				errCh <- fmt.Errorf("错误结果: %+v", result)
			}
		})
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Error(err)
	}
	if provider.calls != 16 {
		t.Fatalf("并发刷新次数 = %d", provider.calls)
	}
}
