// Package errs 统一表达服务端错误。
//
// 设计目标：
//
//  1. 错误码唯一来源是 proto 的 im.common.v1.Code（见 api/proto/im/common/v1/errors.proto），
//     本包不另立数字，只做承载与转换。
//  2. 面向客户端的只有「码 + 一句安全文案」；内部原因（SQL 错误、调用栈）放在
//     Cause 里，只进日志，绝不进网络。这是防止信息泄漏的第一道约束。
//  3. 跨进程（gateway ↔ logic）走 gRPC 时，错误码随 status details 透传，
//     不依赖错误文案匹配。
//  4. 判断错误一律用 errors.Is / errs.IsCode，不要比较字符串（见 PLAN §15）。
//
// 典型用法：
//
//	if conv == nil {
//	    return errs.ErrConvNotFound          // 需要补充细节时用 errs.Wrapf
//	}
//	if err := repo.Get(ctx, id); err != nil {
//	    return errs.Wrap(err, commonv1.Code_CODE_INTERNAL_ERROR, "读取会话失败")
//	}
//	if errs.IsCode(err, commonv1.Code_CODE_CONV_NOT_FOUND) { ... }
package errs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/protoadapt"
	"google.golang.org/protobuf/types/known/durationpb"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
)

// domain 写进 gRPC status 的 ErrorInfo，便于跨语言调用方按域过滤。
const domain = "im"

// Error 是带错误码的错误。
//
// 零值不可用（Code 为 0 会被当成成功），请用 New / Newf / Wrap / Wrapf 构造。
// Error 构造后不可修改，可以安全地在多个 goroutine 间共享。
type Error struct {
	code       commonv1.Code
	msg        string        // 面向客户端的文案，不含内部细节
	cause      error         // 内部原因，只用于日志与 errors.Is/As 链
	retryAfter time.Duration // 建议客户端等待多久后重试；0 表示不提供建议
}

// New 构造一个错误。msg 为空时使用该错误码的默认文案。
func New(code commonv1.Code, msg string) *Error {
	return &Error{code: code, msg: defaultMessage(code, msg)}
}

// Newf 构造一个错误，msg 按 fmt.Sprintf 格式化。
func Newf(code commonv1.Code, format string, args ...any) *Error {
	return New(code, fmt.Sprintf(format, args...))
}

// Wrap 包装一个底层错误。msg 为空时使用该错误码的默认文案。
// err 为 nil 时返回 nil，这样「有错才包」的写法不用额外判断。
func Wrap(err error, code commonv1.Code, msg string) *Error {
	if err == nil {
		return nil
	}
	return &Error{code: code, msg: defaultMessage(code, msg), cause: err}
}

// Wrapf 是 Wrap 的格式化版本。
func Wrapf(err error, code commonv1.Code, format string, args ...any) *Error {
	return Wrap(err, code, fmt.Sprintf(format, args...))
}

// WithRetryAfter 返回一个副本，附带建议的重试间隔（用于 10003/10006）。
// 原对象不变，可以复用同一个哨兵错误。
func (e *Error) WithRetryAfter(d time.Duration) *Error {
	if e == nil {
		return nil
	}
	cp := *e
	cp.retryAfter = d
	return &cp
}

// Code 返回错误码。对 nil 返回 CODE_UNSPECIFIED（即「无错误」）。
func (e *Error) Code() commonv1.Code {
	if e == nil {
		return commonv1.Code_CODE_UNSPECIFIED
	}
	return e.code
}

// Message 返回可以下发给客户端的文案。
func (e *Error) Message() string {
	if e == nil {
		return ""
	}
	return e.msg
}

// RetryAfter 返回建议的重试间隔，0 表示无建议。
func (e *Error) RetryAfter() time.Duration {
	if e == nil {
		return 0
	}
	return e.retryAfter
}

// Retryable 表示同一个请求原样重试是否可能成功。
// 只对「服务端瞬时状态」类错误返回 true；参数错误、权限错误重试多少次都一样。
func (e *Error) Retryable() bool {
	switch e.Code() {
	case commonv1.Code_CODE_RATE_LIMITED,
		commonv1.Code_CODE_TIMEOUT,
		commonv1.Code_CODE_BUSY:
		return true
	default:
		return false
	}
}

// Unwrap 支持 errors.Is / errors.As 继续向下查找。
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

// Is 让 errors.Is 按「错误码相同」判定，而不是按指针相同。
//
//	if errors.Is(err, errs.ErrConvNotFound) { ... }
//
// 语义是「这是同一类错误」，细节文案可以不同。
func (e *Error) Is(target error) bool {
	var t *Error
	if !errors.As(target, &t) || t == nil {
		return false
	}
	if e == nil {
		return false
	}
	return e.code == t.code
}

// Error 实现 error 接口。输出包含码值与内部原因，只适合日志，不要发给客户端。
func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.cause != nil {
		return fmt.Sprintf("%s(%d): %s: %v", e.code.String(), int32(e.code), e.msg, e.cause)
	}
	return fmt.Sprintf("%s(%d): %s", e.code.String(), int32(e.code), e.msg)
}

// LogValue 让 slog 输出结构化字段而不是一整行字符串。
//
//	log.Warn("发送失败", "err", err)
//	// {"err":{"code":30001,"code_name":"CODE_CONV_NOT_FOUND","msg":"会话不存在"}}
func (e *Error) LogValue() slog.Value {
	if e == nil {
		return slog.GroupValue()
	}
	attrs := []slog.Attr{
		slog.Int("code", int(e.code)),
		slog.String("code_name", e.code.String()),
		slog.String("msg", e.msg),
	}
	if e.retryAfter > 0 {
		attrs = append(attrs, slog.Duration("retry_after", e.retryAfter))
	}
	if e.cause != nil {
		attrs = append(attrs, slog.String("cause", e.cause.Error()))
	}
	return slog.GroupValue(attrs...)
}

// From 把任意错误归一化为 *Error。
//
//   - nil → nil
//   - 已经是 *Error → 原样返回
//   - 带 GRPCStatus() 的错误（gRPC 调用返回值）→ 从 status 还原错误码
//   - context 超时/取消 → 10004
//   - 其他 → 10001，原错误放进 Cause
//
// 这是边界层的统一入口：gRPC handler 里 `err := svc.Do(); if err != nil { return errs.ToStatus(err) }`
// 就能保证任何漏网的底层错误都不会把内部信息发给客户端。
func From(err error) *Error {
	if err == nil {
		return nil
	}

	var e *Error
	if errors.As(err, &e) {
		return e
	}

	var gs interface{ GRPCStatus() *status.Status }
	if errors.As(err, &gs) {
		if st := gs.GRPCStatus(); st != nil && st.Code() != codes.OK {
			return FromStatus(st)
		}
	}

	if errors.Is(err, context.DeadlineExceeded) {
		return Wrap(err, commonv1.Code_CODE_TIMEOUT, "")
	}
	if errors.Is(err, context.Canceled) {
		return Wrap(err, commonv1.Code_CODE_TIMEOUT, "请求已取消")
	}

	return Wrap(err, commonv1.Code_CODE_INTERNAL_ERROR, "")
}

// IsCode 判断错误链上的错误码是否为 code。
func IsCode(err error, code commonv1.Code) bool {
	if err == nil {
		return code == commonv1.Code_CODE_UNSPECIFIED
	}
	return From(err).code == code
}

// GRPCStatus 让 *Error 直接满足 gRPC 的 status 接口，
// 因此在 handler 里 `return errs.ErrConvNotFound` 会被框架自动转成正确的 status。
func (e *Error) GRPCStatus() *status.Status {
	return ToStatus(e)
}

// ToStatus 把错误转成带 details 的 gRPC status。
//
// details 里放 im.common.v1.Code 的数值（ErrorInfo.Metadata["code"]），
// 调用方据此还原成同一个错误码，不受文案变化影响。
// 对 nil、CODE_UNSPECIFIED 返回 codes.OK。
func ToStatus(err error) *status.Status {
	if err == nil {
		return status.New(codes.OK, "")
	}
	e := From(err)
	if e == nil || e.code == commonv1.Code_CODE_UNSPECIFIED {
		return status.New(codes.OK, "")
	}

	st := status.New(grpcCode(e.code), e.msg)

	details := make([]protoadapt.MessageV1, 0, 2)
	details = append(details, &errdetails.ErrorInfo{
		Reason:   e.code.String(),
		Domain:   domain,
		Metadata: map[string]string{"code": strconv.Itoa(int(e.code))},
	})
	if e.retryAfter > 0 {
		details = append(details, &errdetails.RetryInfo{RetryDelay: durationpb.New(e.retryAfter)})
	}
	if withDetails, derr := st.WithDetails(details...); derr == nil {
		st = withDetails
	}
	return st
}

// FromStatus 从 gRPC status 还原错误。对 OK 返回 nil。
func FromStatus(st *status.Status) *Error {
	if st == nil || st.Code() == codes.OK {
		return nil
	}

	e := &Error{msg: st.Message()}
	for _, d := range st.Details() {
		switch info := d.(type) {
		case *errdetails.ErrorInfo:
			if v, ok := info.Metadata["code"]; ok {
				if n, err := strconv.ParseInt(v, 10, 32); err == nil {
					e.code = commonv1.Code(n)
				}
			}
		case *errdetails.RetryInfo:
			if info.GetRetryDelay() != nil {
				e.retryAfter = info.GetRetryDelay().AsDuration()
			}
		}
	}

	if e.code == commonv1.Code_CODE_UNSPECIFIED {
		e.code = codeFromGRPC(st.Code())
	}
	e.msg = defaultMessage(e.code, e.msg)
	return e
}

// HTTPStatus 返回 REST 接口应使用的 HTTP 状态码（见 docs/design/protocol.md §11）。
func (e *Error) HTTPStatus() int {
	switch e.Code() {
	case commonv1.Code_CODE_UNSPECIFIED:
		return http.StatusOK
	case commonv1.Code_CODE_INVALID_PARAM,
		commonv1.Code_CODE_UNSUPPORTED_CMD,
		commonv1.Code_CODE_MSG_INVALID,
		commonv1.Code_CODE_CANNOT_SELF,
		commonv1.Code_CODE_ALREADY_MEMBER,
		commonv1.Code_CODE_GROUP_FULL:
		return http.StatusBadRequest
	case commonv1.Code_CODE_UNAUTHENTICATED,
		commonv1.Code_CODE_TOKEN_INVALID,
		commonv1.Code_CODE_TOKEN_EXPIRED:
		return http.StatusUnauthorized
	case commonv1.Code_CODE_ACCOUNT_DISABLED,
		commonv1.Code_CODE_NOT_MEMBER,
		commonv1.Code_CODE_NO_ADMIN_ROLE,
		commonv1.Code_CODE_MSG_FORBIDDEN,
		commonv1.Code_CODE_ADMIN_REQUIRED,
		commonv1.Code_CODE_YOU_ARE_MUTED,
		commonv1.Code_CODE_GROUP_MUTED,
		commonv1.Code_CODE_OWNER_CANNOT_QUIT:
		return http.StatusForbidden
	case commonv1.Code_CODE_MSG_NOT_FOUND,
		commonv1.Code_CODE_CONV_NOT_FOUND,
		commonv1.Code_CODE_USER_NOT_FOUND:
		return http.StatusNotFound
	case commonv1.Code_CODE_MSG_GONE:
		return http.StatusGone
	case commonv1.Code_CODE_CONTENT_VIOLATION:
		return http.StatusUnprocessableEntity
	case commonv1.Code_CODE_RATE_LIMITED,
		commonv1.Code_CODE_DEVICE_LIMIT:
		return http.StatusTooManyRequests
	case commonv1.Code_CODE_BUSY:
		return http.StatusServiceUnavailable
	case commonv1.Code_CODE_TIMEOUT:
		return http.StatusGatewayTimeout
	case commonv1.Code_CODE_SDK_TOO_OLD,
		commonv1.Code_CODE_GROUP_DISMISSED,
		commonv1.Code_CODE_RECALL_WINDOW_EXPIRED,
		commonv1.Code_CODE_EDIT_WINDOW_EXPIRED,
		commonv1.Code_CODE_MSG_TYPE_NOT_EDITABLE:
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

// grpcCode 把业务错误码映射到 gRPC 状态码。
//
// 这个映射只影响调用方的通用重试/告警逻辑，业务码本身由 details 携带。
func grpcCode(c commonv1.Code) codes.Code {
	switch c {
	case commonv1.Code_CODE_UNSPECIFIED:
		return codes.OK
	case commonv1.Code_CODE_INVALID_PARAM,
		commonv1.Code_CODE_MSG_INVALID,
		commonv1.Code_CODE_CANNOT_SELF:
		return codes.InvalidArgument
	case commonv1.Code_CODE_UNAUTHENTICATED,
		commonv1.Code_CODE_TOKEN_INVALID,
		commonv1.Code_CODE_TOKEN_EXPIRED:
		return codes.Unauthenticated
	case commonv1.Code_CODE_ACCOUNT_DISABLED,
		commonv1.Code_CODE_NOT_MEMBER,
		commonv1.Code_CODE_NO_ADMIN_ROLE,
		commonv1.Code_CODE_MSG_FORBIDDEN,
		commonv1.Code_CODE_ADMIN_REQUIRED:
		return codes.PermissionDenied
	case commonv1.Code_CODE_MSG_NOT_FOUND,
		commonv1.Code_CODE_CONV_NOT_FOUND,
		commonv1.Code_CODE_USER_NOT_FOUND:
		return codes.NotFound
	case commonv1.Code_CODE_RATE_LIMITED,
		commonv1.Code_CODE_BUSY,
		commonv1.Code_CODE_DEVICE_LIMIT,
		commonv1.Code_CODE_GROUP_FULL:
		return codes.ResourceExhausted
	case commonv1.Code_CODE_TIMEOUT:
		return codes.DeadlineExceeded
	case commonv1.Code_CODE_UNSUPPORTED_CMD:
		return codes.Unimplemented
	case commonv1.Code_CODE_ALREADY_MEMBER,
		commonv1.Code_CODE_GROUP_DISMISSED,
		commonv1.Code_CODE_YOU_ARE_MUTED,
		commonv1.Code_CODE_GROUP_MUTED,
		commonv1.Code_CODE_OWNER_CANNOT_QUIT,
		commonv1.Code_CODE_MSG_GONE,
		commonv1.Code_CODE_RECALL_WINDOW_EXPIRED,
		commonv1.Code_CODE_EDIT_WINDOW_EXPIRED,
		commonv1.Code_CODE_MSG_TYPE_NOT_EDITABLE,
		commonv1.Code_CODE_CONTENT_VIOLATION,
		commonv1.Code_CODE_SDK_TOO_OLD:
		return codes.FailedPrecondition
	default:
		return codes.Internal
	}
}

// codeFromGRPC 是 grpcCode 的粗略逆映射，仅用于对方没有携带 details 的情况。
// 这种情况下无法区分同一 gRPC 码下的多个业务码，取该区间最通用的一条。
func codeFromGRPC(c codes.Code) commonv1.Code {
	switch c {
	case codes.OK:
		return commonv1.Code_CODE_UNSPECIFIED
	case codes.InvalidArgument:
		return commonv1.Code_CODE_INVALID_PARAM
	case codes.Unauthenticated:
		return commonv1.Code_CODE_UNAUTHENTICATED
	case codes.PermissionDenied:
		return commonv1.Code_CODE_MSG_FORBIDDEN
	case codes.NotFound:
		return commonv1.Code_CODE_MSG_NOT_FOUND
	case codes.ResourceExhausted:
		return commonv1.Code_CODE_RATE_LIMITED
	case codes.DeadlineExceeded:
		return commonv1.Code_CODE_TIMEOUT
	case codes.Unimplemented:
		return commonv1.Code_CODE_UNSUPPORTED_CMD
	case codes.FailedPrecondition:
		return commonv1.Code_CODE_MSG_GONE
	case codes.Unavailable:
		return commonv1.Code_CODE_BUSY
	default:
		return commonv1.Code_CODE_INTERNAL_ERROR
	}
}

// defaultMessage 返回错误码的默认文案；msg 非空时原样返回。
// 文案与 docs/design/protocol.md §7 保持一致，客户端可以直接展示。
func defaultMessage(code commonv1.Code, msg string) string {
	if msg != "" {
		return msg
	}
	if m, ok := messages[code]; ok {
		return m
	}
	return "未知错误"
}

var messages = map[commonv1.Code]string{
	commonv1.Code_CODE_INTERNAL_ERROR:        "服务内部错误",
	commonv1.Code_CODE_INVALID_PARAM:         "参数错误",
	commonv1.Code_CODE_RATE_LIMITED:          "请求过于频繁",
	commonv1.Code_CODE_TIMEOUT:               "服务端处理超时",
	commonv1.Code_CODE_UNSUPPORTED_CMD:       "不支持的命令",
	commonv1.Code_CODE_BUSY:                  "服务繁忙，请稍后重试",
	commonv1.Code_CODE_TOKEN_INVALID:         "token 无效",
	commonv1.Code_CODE_TOKEN_EXPIRED:         "token 已过期",
	commonv1.Code_CODE_ACCOUNT_DISABLED:      "账号已被禁用",
	commonv1.Code_CODE_SDK_TOO_OLD:           "SDK 版本过低，请升级",
	commonv1.Code_CODE_UNAUTHENTICATED:       "未鉴权",
	commonv1.Code_CODE_DEVICE_LIMIT:          "同类端在线设备数已达上限",
	commonv1.Code_CODE_MSG_NOT_FOUND:         "消息不存在",
	commonv1.Code_CODE_MSG_INVALID:           "消息内容非法或超长",
	commonv1.Code_CODE_RECALL_WINDOW_EXPIRED: "超过撤回时限",
	commonv1.Code_CODE_EDIT_WINDOW_EXPIRED:   "超过编辑时限",
	commonv1.Code_CODE_MSG_FORBIDDEN:         "无权操作这条消息",
	commonv1.Code_CODE_MSG_TYPE_NOT_EDITABLE: "该类型的消息不允许编辑",
	commonv1.Code_CODE_MSG_GONE:              "消息已撤回或已删除",
	commonv1.Code_CODE_CONV_NOT_FOUND:        "会话不存在",
	commonv1.Code_CODE_NOT_MEMBER:            "你不是该会话的成员",
	commonv1.Code_CODE_GROUP_DISMISSED:       "群已解散",
	commonv1.Code_CODE_GROUP_FULL:            "群人数已达上限",
	commonv1.Code_CODE_YOU_ARE_MUTED:         "你已被禁言",
	commonv1.Code_CODE_GROUP_MUTED:           "全员禁言中",
	commonv1.Code_CODE_NO_ADMIN_ROLE:         "没有群管理权限",
	commonv1.Code_CODE_ALREADY_MEMBER:        "用户已经在群中",
	commonv1.Code_CODE_OWNER_CANNOT_QUIT:     "群主不能退群，请先转让群主",
	commonv1.Code_CODE_CANNOT_SELF:           "不能对自己执行该操作",
	commonv1.Code_CODE_USER_NOT_FOUND:        "用户不存在",
	commonv1.Code_CODE_CONTENT_VIOLATION:     "内容违规，发送失败",
	commonv1.Code_CODE_ADMIN_REQUIRED:        "需要管理员权限",
}

// 常用错误的哨兵值，配合 errors.Is 使用：
//
//	if errors.Is(err, errs.ErrConvNotFound) { ... }
//
// 需要附加细节时用 Wrapf，仍然可以用 errors.Is 匹配到同一个码。
var (
	// 10xxx 通用
	ErrInternal       = New(commonv1.Code_CODE_INTERNAL_ERROR, "")
	ErrInvalidParam   = New(commonv1.Code_CODE_INVALID_PARAM, "")
	ErrRateLimited    = New(commonv1.Code_CODE_RATE_LIMITED, "")
	ErrTimeout        = New(commonv1.Code_CODE_TIMEOUT, "")
	ErrUnsupportedCmd = New(commonv1.Code_CODE_UNSUPPORTED_CMD, "")
	ErrBusy           = New(commonv1.Code_CODE_BUSY, "")

	// 11xxx 鉴权
	ErrTokenInvalid    = New(commonv1.Code_CODE_TOKEN_INVALID, "")
	ErrTokenExpired    = New(commonv1.Code_CODE_TOKEN_EXPIRED, "")
	ErrAccountDisabled = New(commonv1.Code_CODE_ACCOUNT_DISABLED, "")
	ErrSDKTooOld       = New(commonv1.Code_CODE_SDK_TOO_OLD, "")
	ErrUnauthenticated = New(commonv1.Code_CODE_UNAUTHENTICATED, "")
	ErrDeviceLimit     = New(commonv1.Code_CODE_DEVICE_LIMIT, "")

	// 20xxx 消息
	ErrMsgNotFound         = New(commonv1.Code_CODE_MSG_NOT_FOUND, "")
	ErrMsgInvalid          = New(commonv1.Code_CODE_MSG_INVALID, "")
	ErrRecallWindowExpired = New(commonv1.Code_CODE_RECALL_WINDOW_EXPIRED, "")
	ErrEditWindowExpired   = New(commonv1.Code_CODE_EDIT_WINDOW_EXPIRED, "")
	ErrMsgForbidden        = New(commonv1.Code_CODE_MSG_FORBIDDEN, "")
	ErrMsgTypeNotEditable  = New(commonv1.Code_CODE_MSG_TYPE_NOT_EDITABLE, "")
	ErrMsgGone             = New(commonv1.Code_CODE_MSG_GONE, "")

	// 30xxx 会话与群组
	ErrConvNotFound    = New(commonv1.Code_CODE_CONV_NOT_FOUND, "")
	ErrNotMember       = New(commonv1.Code_CODE_NOT_MEMBER, "")
	ErrGroupDismissed  = New(commonv1.Code_CODE_GROUP_DISMISSED, "")
	ErrGroupFull       = New(commonv1.Code_CODE_GROUP_FULL, "")
	ErrYouAreMuted     = New(commonv1.Code_CODE_YOU_ARE_MUTED, "")
	ErrGroupMuted      = New(commonv1.Code_CODE_GROUP_MUTED, "")
	ErrNoAdminRole     = New(commonv1.Code_CODE_NO_ADMIN_ROLE, "")
	ErrAlreadyMember   = New(commonv1.Code_CODE_ALREADY_MEMBER, "")
	ErrOwnerCannotQuit = New(commonv1.Code_CODE_OWNER_CANNOT_QUIT, "")
	ErrCannotSelf      = New(commonv1.Code_CODE_CANNOT_SELF, "")
	ErrUserNotFound    = New(commonv1.Code_CODE_USER_NOT_FOUND, "")

	// 50xxx 内容审核（预留）
	ErrContentViolation = New(commonv1.Code_CODE_CONTENT_VIOLATION, "")

	// 60xxx 权限
	ErrAdminRequired = New(commonv1.Code_CODE_ADMIN_REQUIRED, "")
)
