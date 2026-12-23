package conn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"time"

	"github.com/xiaofeng/im/sdk/core/transport"
)

// CloseAction 是关闭错误对应的处理动作。
type CloseAction int

const (
	CloseRetryBackoff CloseAction = iota
	CloseRetryDelay
	CloseRefreshToken
	CloseFatal
)

// CloseDecision 是纯分类结果。Event 可直接用于连接状态机。
type CloseDecision struct {
	Action CloseAction
	Event  Event
	Delay  time.Duration
	Reason string
}

// ClassifyClose 将关闭错误映射为重连、刷新或终态策略。
// random 仅用于 4011；传 nil 使用默认随机源。
func ClassifyClose(err error, random func() float64) CloseDecision {
	decision := CloseDecision{Action: CloseRetryBackoff, Event: EventFailure, Reason: closeReason(err)}
	var closeErr *transport.CloseError
	if !errors.As(err, &closeErr) {
		return decision
	}
	switch closeErr.Code {
	case transport.CloseTokenExpired:
		decision.Action = CloseRefreshToken
	case transport.CloseKicked:
		decision.Action, decision.Event = CloseFatal, EventKicked
	case transport.CloseBanned:
		decision.Action, decision.Event = CloseFatal, EventBanned
	case transport.CloseSDKTooOld, transport.CloseReplaced:
		decision.Action, decision.Event = CloseFatal, EventFatal
	case transport.CloseOverloaded:
		if delay, ok := closeReasonSeconds(closeErr.Reason, "retry_after", false); ok {
			decision.Action, decision.Delay = CloseRetryDelay, delay
		}
	case transport.CloseMigrating:
		if spread, ok := closeReasonSeconds(closeErr.Reason, "spread", true); ok {
			if random == nil {
				random = rand.Float64
			}
			ratio := random()
			if ratio < 0 {
				ratio = 0
			}
			if ratio >= 1 {
				ratio = math.Nextafter(1, 0)
			}
			decision.Action = CloseRetryDelay
			decision.Delay = time.Duration(float64(spread) * ratio)
		}
	}
	return decision
}

func closeReason(err error) string {
	if err == nil {
		return ""
	}
	var closeErr *transport.CloseError
	if errors.As(err, &closeErr) {
		return closeErr.Reason
	}
	return err.Error()
}

func closeReasonSeconds(reason, field string, allowZero bool) (time.Duration, bool) {
	var payload map[string]json.RawMessage
	if err := json.Unmarshal([]byte(reason), &payload); err != nil {
		return 0, false
	}
	raw, ok := payload[field]
	if !ok {
		return 0, false
	}
	var seconds int64
	if err := json.Unmarshal(raw, &seconds); err != nil || seconds < 0 || (!allowZero && seconds == 0) {
		return 0, false
	}
	if seconds > math.MaxInt64/int64(time.Second) {
		return 0, false
	}
	return time.Duration(seconds) * time.Second, true
}

// TokenProvider 从业务服务器获取新 token。
type TokenProvider interface {
	FetchToken(uid string) (string, error)
}

// CloseHandlerOptions 配置关闭错误处理器。
type CloseHandlerOptions struct {
	Backoff *Backoff
	Waiter  *Waiter
	Tokens  TokenProvider
	UID     string
	Random  func() float64
}

// CloseResult 是关闭错误的执行结果。
type CloseResult struct {
	Action CloseAction
	Event  Event
	Delay  time.Duration
	Token  string
	Reason string
}

// CloseHandler 执行退避等待、精确延迟与 Token 刷新。
type CloseHandler struct {
	backoff *Backoff
	tokens  TokenProvider
	uid     string
	random  func() float64
	wait    func(context.Context, time.Duration) error
}

// NewCloseHandler 创建关闭错误处理器。
func NewCloseHandler(opts CloseHandlerOptions) *CloseHandler {
	backoff := opts.Backoff
	if backoff == nil {
		backoff, _ = NewBackoff(BackoffOptions{})
	}
	waiter := opts.Waiter
	if waiter == nil {
		waiter = NewWaiter()
	}
	if opts.Random == nil {
		opts.Random = rand.Float64
	}
	return &CloseHandler{
		backoff: backoff, tokens: opts.Tokens, uid: opts.UID,
		random: opts.Random, wait: waiter.Wait,
	}
}

// Handle 执行关闭错误策略，不启动实际拨号循环。
func (h *CloseHandler) Handle(ctx context.Context, err error) (CloseResult, error) {
	if h == nil {
		return CloseResult{}, errors.New("conn: CloseHandler 未初始化")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	decision := ClassifyClose(err, h.random)
	result := CloseResult{
		Action: decision.Action, Event: decision.Event,
		Delay: decision.Delay, Reason: decision.Reason,
	}
	switch decision.Action {
	case CloseFatal:
		return result, nil
	case CloseRetryBackoff:
		result.Delay = h.backoff.Next()
		result.Event = EventFailure
		if err := h.wait(ctx, result.Delay); err != nil {
			return result, err
		}
		return result, nil
	case CloseRetryDelay:
		if err := h.wait(ctx, result.Delay); err != nil {
			return result, err
		}
		return result, nil
	case CloseRefreshToken:
		if h.tokens == nil {
			result.Action, result.Event = CloseFatal, EventTokenExpired
			return result, errors.New("conn: TokenProvider 未配置")
		}
		token, err := h.tokens.FetchToken(h.uid)
		if err != nil {
			result.Action, result.Event = CloseFatal, EventTokenExpired
			return result, fmt.Errorf("conn: 刷新 token: %w", err)
		}
		if token == "" {
			result.Action, result.Event = CloseFatal, EventTokenExpired
			return result, errors.New("conn: TokenProvider 返回空 token")
		}
		result.Token = token
		result.Event = EventFailure
		return result, nil
	default:
		return result, fmt.Errorf("conn: 未知关闭处理动作 %d", decision.Action)
	}
}
