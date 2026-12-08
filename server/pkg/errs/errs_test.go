package errs_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	"github.com/xiaofeng/im/server/pkg/errs"
)

func TestNewAndMessage(t *testing.T) {
	// 不传文案时用协议文档里的默认文案。
	e := errs.New(commonv1.Code_CODE_CONV_NOT_FOUND, "")
	if got, want := e.Message(), "会话不存在"; got != want {
		t.Errorf("默认文案 = %q, want %q", got, want)
	}
	// 传了文案就用文案。
	e = errs.Newf(commonv1.Code_CODE_CONV_NOT_FOUND, "会话 %s 不存在", "g:1")
	if got, want := e.Message(), "会话 g:1 不存在"; got != want {
		t.Errorf("自定义文案 = %q, want %q", got, want)
	}
}

// 保证「同一类错误」可以跨文案、跨包装层用 errors.Is 判断。
func TestIsMatchesByCode(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"哨兵本身", errs.ErrConvNotFound, true},
		{"不同文案同码", errs.Newf(commonv1.Code_CODE_CONV_NOT_FOUND, "会话 %s 不存在", "g:9"), true},
		{"被 Wrap 包装", errs.Wrap(errors.New("sql: no rows"), commonv1.Code_CODE_CONV_NOT_FOUND, ""), true},
		{"被 fmt.Errorf 包装", fmt.Errorf("handler: %w", errs.ErrConvNotFound), true},
		{"不同码", errs.ErrNotMember, false},
		{"普通错误", errors.New("boom"), false},
		{"nil", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := errors.Is(tc.err, errs.ErrConvNotFound); got != tc.want {
				t.Errorf("errors.Is(%v, ErrConvNotFound) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestIsCode(t *testing.T) {
	err := fmt.Errorf("outer: %w", errs.ErrYouAreMuted)
	if !errs.IsCode(err, commonv1.Code_CODE_YOU_ARE_MUTED) {
		t.Error("IsCode 未穿透包装层")
	}
	if errs.IsCode(err, commonv1.Code_CODE_GROUP_MUTED) {
		t.Error("IsCode 误判了不同的错误码")
	}
	if !errs.IsCode(nil, commonv1.Code_CODE_UNSPECIFIED) {
		t.Error("IsCode(nil, UNSPECIFIED) 应为 true")
	}
	if errs.IsCode(nil, commonv1.Code_CODE_BUSY) {
		t.Error("IsCode(nil, BUSY) 应为 false")
	}
}

func TestFrom(t *testing.T) {
	if got := errs.From(nil); got != nil {
		t.Fatalf("From(nil) = %v, want nil", got)
	}

	cause := errors.New("db down")
	plain := errs.From(cause)
	if plain.Code() != commonv1.Code_CODE_INTERNAL_ERROR {
		t.Errorf("普通错误应归一化为 10001，实际 %v", plain.Code())
	}
	// Unwrap 必须能取回原始错误，否则日志里看不到根因。
	if !errors.Is(plain, cause) {
		t.Error("From 丢失了原始错误")
	}
	if !errors.Is(errs.From(plain), plain) {
		t.Error("From 对 *Error 应原样返回")
	}

	if c := errs.From(fmt.Errorf("call: %w", context.DeadlineExceeded)).Code(); c != commonv1.Code_CODE_TIMEOUT {
		t.Errorf("context.DeadlineExceeded 应映射为 10004，实际 %v", c)
	}
	if c := errs.From(context.Canceled).Code(); c != commonv1.Code_CODE_TIMEOUT {
		t.Errorf("context.Canceled 应映射为 10004，实际 %v", c)
	}
}

// gRPC 调用返回的 error 自带 status，From 要能还原出业务码。
func TestFromGRPCStatusError(t *testing.T) {
	st := errs.ToStatus(errs.ErrMsgGone)
	// 模拟 grpc 客户端返回：status.Error 会实现 GRPCStatus()。
	clientErr := st.Err()

	got := errs.From(clientErr)
	if got.Code() != commonv1.Code_CODE_MSG_GONE {
		t.Fatalf("From(gRPC error) = %v, want CODE_MSG_GONE", got.Code())
	}
	if got.Message() != "消息已撤回或已删除" {
		t.Errorf("文案丢失: %q", got.Message())
	}
}

func TestToStatusRoundTrip(t *testing.T) {
	src := errs.Wrap(errors.New("rows affected = 0"), commonv1.Code_CODE_MSG_NOT_FOUND, "").
		WithRetryAfter(1500 * time.Millisecond)

	st := errs.ToStatus(src)
	if st.Code() != codes.NotFound {
		t.Errorf("gRPC code = %v, want NotFound", st.Code())
	}
	if st.Message() != "消息不存在" {
		t.Errorf("status message = %q", st.Message())
	}

	// details 必须带数值码，文案变化不影响还原。
	var sawInfo bool
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			sawInfo = true
			if info.Metadata["code"] != "20001" {
				t.Errorf("details 中的码 = %q, want 20001", info.Metadata["code"])
			}
		}
	}
	if !sawInfo {
		t.Fatal("status 缺少 ErrorInfo details")
	}

	back := errs.FromStatus(st)
	if back.Code() != src.Code() {
		t.Errorf("往返后错误码变化: %v → %v", src.Code(), back.Code())
	}
	if back.RetryAfter() != 1500*time.Millisecond {
		t.Errorf("往返后 retry_after 丢失: %v", back.RetryAfter())
	}
}

func TestToStatusNil(t *testing.T) {
	if st := errs.ToStatus(nil); st.Code() != codes.OK {
		t.Errorf("ToStatus(nil).Code() = %v, want OK", st.Code())
	}
	if e := errs.FromStatus(nil); e != nil {
		t.Errorf("FromStatus(nil) = %v, want nil", e)
	}
	if e := errs.FromStatus(status.New(codes.OK, "")); e != nil {
		t.Errorf("FromStatus(OK) = %v, want nil", e)
	}
}

// handler 里直接 return 哨兵错误时，grpc 框架通过 GRPCStatus() 取状态。
func TestGRPCStatusInterface(t *testing.T) {
	st, ok := status.FromError(errs.ErrNotMember)
	if !ok {
		t.Fatal("status.FromError 未识别 *Error")
	}
	if st.Code() != codes.PermissionDenied {
		t.Errorf("code = %v, want PermissionDenied", st.Code())
	}
}

// 对方未携带 details 时按 gRPC 码粗略还原。
func TestFromStatusWithoutDetails(t *testing.T) {
	got := errs.FromStatus(status.New(codes.Unavailable, "downstream down"))
	if got.Code() != commonv1.Code_CODE_BUSY {
		t.Errorf("Unavailable 应还原为 10006，实际 %v", got.Code())
	}
	if got.Message() != "downstream down" {
		t.Errorf("对方文案应保留，实际 %q", got.Message())
	}
}

func TestRetryable(t *testing.T) {
	retryable := []error{errs.ErrRateLimited, errs.ErrTimeout, errs.ErrBusy}
	for _, e := range retryable {
		if !errs.From(e).Retryable() {
			t.Errorf("%v 应可重试", e)
		}
	}
	noRetry := []error{errs.ErrInvalidParam, errs.ErrConvNotFound, errs.ErrTokenExpired}
	for _, e := range noRetry {
		if errs.From(e).Retryable() {
			t.Errorf("%v 不应可重试", e)
		}
	}
}

func TestHTTPStatus(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{errs.ErrInvalidParam, http.StatusBadRequest},
		{errs.ErrTokenExpired, http.StatusUnauthorized},
		{errs.ErrNotMember, http.StatusForbidden},
		{errs.ErrConvNotFound, http.StatusNotFound},
		{errs.ErrRateLimited, http.StatusTooManyRequests},
		{errs.ErrBusy, http.StatusServiceUnavailable},
		{errs.ErrTimeout, http.StatusGatewayTimeout},
		{errs.ErrMsgGone, http.StatusGone},
		{errs.ErrInternal, http.StatusInternalServerError},
	}
	for _, tc := range cases {
		if got := errs.From(tc.err).HTTPStatus(); got != tc.want {
			t.Errorf("%v HTTP 状态 = %d, want %d", tc.err, got, tc.want)
		}
	}
}

// 记录日志时输出结构字段，且原因只出现在日志里。
func TestLogValue(t *testing.T) {
	e := errs.Wrap(errors.New("connection reset"), commonv1.Code_CODE_INTERNAL_ERROR, "")
	v := e.LogValue()
	if v.Kind() != slog.KindGroup {
		t.Fatalf("LogValue kind = %v, want group", v.Kind())
	}
	attrs := v.Group()
	fields := make(map[string]string, len(attrs))
	for _, a := range attrs {
		fields[a.Key] = a.Value.String()
	}
	if fields["code"] != "10001" {
		t.Errorf("code = %q", fields["code"])
	}
	if fields["code_name"] != "CODE_INTERNAL_ERROR" {
		t.Errorf("code_name = %q", fields["code_name"])
	}
	if fields["cause"] != "connection reset" {
		t.Errorf("cause = %q", fields["cause"])
	}
}

// 消息文案里不能出现内部原因——这是防信息泄漏的核心约束。
func TestMessageNeverLeaksCause(t *testing.T) {
	src := errs.Wrap(errors.New("sql: table users doesn't exist"), commonv1.Code_CODE_INTERNAL_ERROR, "")

	if got := src.Message(); got != "服务内部错误" {
		t.Errorf("Message() 泄漏了内部细节: %q", got)
	}
	if st := errs.ToStatus(src); st.Message() != "服务内部错误" {
		t.Errorf("下发到客户端的 status message 泄漏了内部细节: %q", st.Message())
	}
	if errs.From(src).Error() == "" {
		t.Error("Error() 应包含内部原因供日志排查")
	}
}

func TestNilReceiver(t *testing.T) {
	var e *errs.Error
	if e.Code() != commonv1.Code_CODE_UNSPECIFIED || e.Message() != "" || e.RetryAfter() != 0 {
		t.Error("nil *Error 的取值方法应返回零值")
	}
	if e.Retryable() {
		t.Error("nil *Error 不应可重试")
	}
	if e.Error() != "<nil>" {
		t.Errorf("nil *Error Error() = %q", e.Error())
	}
	if e.Unwrap() != nil || e.WithRetryAfter(time.Second) != nil {
		t.Error("nil *Error 的 Unwrap/WithRetryAfter 应返回 nil")
	}
}

// 每个错误码都要能完整走通 gRPC 往返，避免漏掉某个 switch 分支。
func TestAllCodesGRPCRoundTrip(t *testing.T) {
	for num := range commonv1.Code_name {
		code := commonv1.Code(num)
		if code == commonv1.Code_CODE_UNSPECIFIED {
			continue
		}
		st := errs.ToStatus(errs.New(code, "自定义文案"))
		if st.Code() == codes.OK {
			t.Errorf("%v 映射到了 gRPC OK", code)
			continue
		}
		back := errs.FromStatus(st)
		if back.Code() != code {
			t.Errorf("%v 往返后变成 %v", code, back.Code())
		}
		if back.Message() != "自定义文案" {
			t.Errorf("%v 往返后文案丢失: %q", code, back.Message())
		}
	}
}

// 对方没有携带 details 时，任何 gRPC 码都要能还原成一个具体的业务码。
func TestCodeFromGRPCCoversAllKinds(t *testing.T) {
	all := []codes.Code{
		codes.OK, codes.InvalidArgument, codes.Unauthenticated, codes.PermissionDenied,
		codes.NotFound, codes.ResourceExhausted, codes.DeadlineExceeded,
		codes.Unimplemented, codes.FailedPrecondition, codes.Unavailable,
		codes.Internal, codes.Canceled, codes.Aborted,
	}
	for _, c := range all {
		got := errs.FromStatus(status.New(c, "x"))
		if c == codes.OK {
			if got != nil {
				t.Errorf("OK 应返回 nil，实际 %v", got)
			}
			continue
		}
		if got == nil || got.Code() == commonv1.Code_CODE_UNSPECIFIED {
			t.Errorf("%v 还原失败: %v", c, got)
		}
		if got.Message() != "x" {
			t.Errorf("%v 丢失了对方文案", c)
		}
	}
}

// HTTP 映射必须给每个错误码一个明确状态，不能落到意料之外的 200。
func TestHTTPStatusCoversAllCodes(t *testing.T) {
	for num := range commonv1.Code_name {
		code := commonv1.Code(num)
		got := errs.New(code, "").HTTPStatus()
		if code == commonv1.Code_CODE_UNSPECIFIED {
			if got != http.StatusOK {
				t.Errorf("UNSPECIFIED = %d, want 200", got)
			}
			continue
		}
		if got < 400 || got > 599 {
			t.Errorf("%v HTTP 状态 = %d，应为 4xx/5xx", code, got)
		}
	}
}

func TestWrapfAndWrapNil(t *testing.T) {
	if errs.Wrap(nil, commonv1.Code_CODE_INTERNAL_ERROR, "") != nil {
		t.Error("Wrap(nil) 应返回 nil")
	}
	if errs.Wrapf(nil, commonv1.Code_CODE_INTERNAL_ERROR, "x") != nil {
		t.Error("Wrapf(nil) 应返回 nil")
	}
	cause := errors.New("disk full")
	e := errs.Wrapf(cause, commonv1.Code_CODE_INTERNAL_ERROR, "写入 %s 失败", "binlog")
	if !errors.Is(e, cause) {
		t.Error("Wrapf 丢失了 cause")
	}
	if e.Message() != "写入 binlog 失败" {
		t.Errorf("Wrapf 文案 = %q", e.Message())
	}
	if !errors.Is(e, errs.ErrInternal) {
		t.Error("Wrapf 后无法用 errors.Is 匹配哨兵")
	}
}

func TestLogValueWithRetryAfter(t *testing.T) {
	e := errs.ErrRateLimited.WithRetryAfter(2 * time.Second)
	v := e.LogValue()
	var sawRetry bool
	for _, a := range v.Group() {
		if a.Key == "retry_after" {
			sawRetry = true
		}
	}
	if !sawRetry {
		t.Error("LogValue 应包含 retry_after")
	}

	var nilErr *errs.Error
	if v := nilErr.LogValue(); v.Kind() != slog.KindGroup || len(v.Group()) != 0 {
		t.Error("nil *Error 的 LogValue 应为空 group")
	}
}

// WithRetryAfter 必须返回副本，不能改写共享的哨兵值。
func TestWithRetryAfterDoesNotMutate(t *testing.T) {
	derived := errs.ErrBusy.WithRetryAfter(time.Second)
	if errs.ErrBusy.RetryAfter() != 0 {
		t.Error("哨兵错误被改写了")
	}
	if derived.RetryAfter() != time.Second {
		t.Error("副本未带上 retry_after")
	}
	if !errors.Is(derived, errs.ErrBusy) {
		t.Error("副本与原值应按错误码相等")
	}
}
