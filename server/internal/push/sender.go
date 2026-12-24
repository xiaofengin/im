package push

import (
	"context"
	"errors"
	"fmt"
)

// SendErrorKind 描述推送失败性质，决定后续重试与清理动作。
type SendErrorKind int

const (
	ErrKindInvalidToken SendErrorKind = iota + 1 // token 已失效：清理 token，不重试
	ErrKindRetryable                             // 网络/限流/服务端临时故障：可退避重试
	ErrKindFatal                                 // 参数/权限/载荷非法等永久错误：不重试
)

// ChannelError 是推送通道返回的分类错误。
type ChannelError struct {
	Provider string
	Kind     SendErrorKind
	Status   int
	Code     string
	Message  string
	Err      error
}

func (e *ChannelError) Error() string {
	if e == nil {
		return "<nil>"
	}
	base := e.Message
	if base == "" && e.Err != nil {
		base = e.Err.Error()
	}
	return fmt.Sprintf("push(%s): status=%d code=%s kind=%d msg=%s", e.Provider, e.Status, e.Code, e.Kind, base)
}

func (e *ChannelError) Unwrap() error { return e.Err }

// Sender 是推送通道统一发送接口。非 nil 返回值一定是分类错误（或普通 error 由上层视为可重试失败）。
type Sender interface {
	Provider() string
	Send(ctx context.Context, target DevicePushTarget) error
}

// IsInvalidToken 判断错误是否表示 token 失效。
func IsInvalidToken(err error) bool {
	var ce *ChannelError
	return errors.As(err, &ce) && ce.Kind == ErrKindInvalidToken
}

// IsRetryable 判断错误是否适合退避重试（未分类网络错误默认可重试）。
func IsRetryable(err error) bool {
	if err == nil || IsInvalidToken(err) {
		return false
	}
	var ce *ChannelError
	if errors.As(err, &ce) {
		return ce.Kind == ErrKindRetryable
	}
	return true
}
