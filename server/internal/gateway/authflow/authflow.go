// Package authflow 实现网关的鉴权握手：首帧 AUTH、超时关闭、JWT 校验、
// 协议版本检查。
//
// # 时序（docs/design/protocol.md §3）
//
//	客户端 ── AUTH (cmd 100) ──────────────► 网关
//	       ◄── AUTH 响应 / 错误码 + 关闭 ────
//
// 规则：
//   - AUTH 必须是第一帧，5 秒内未收到 → 关闭 4006；
//   - AUTH 之前收到任何其他命令 → 回 11005 并关闭 4001；
//   - token 无效 / 过期 → 回 11001 / 11002 并关闭 4001；
//   - proto_version 与服务端不一致 → 回 11004 并关闭 4004；
//   - 成功 → 写入 conn.Meta、回 AuthResp，之后的帧转交 inner handler。
//
// 关闭码由本包精确控制，因此失败路径都是「自己 Close + 返回 nil」，
// 而不是把 error 抛给读循环（那样会变成 4007）。
package authflow

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/gateway/conn"
	"github.com/xiaofeng/im/server/pkg/errs"
	"github.com/xiaofeng/im/server/pkg/metrics"
)

// Verifier 校验 token 并返回 claims，生产实现是 *auth.Keys。
// 抽象出来让单测不必落盘密钥文件（虽然也可以直接用真实现）。
type Verifier interface {
	Verify(token string) (*auth.Claims, error)
}

// UserSeqQuerier 查询用户当前最大的用户事件 seq（AUTH 响应里下发，
// 客户端据此判断要从哪里开始同步）。可为 nil，此时 user_seq 填 0——
// 装配真实网关时由 store 层实现注入。
type UserSeqQuerier interface {
	UserSeq(ctx context.Context, uid string) (uint64, error)
}

// Config 是握手配置。
type Config struct {
	// Timeout 是等待首帧 AUTH 的时间，超时关闭 4006。默认 5s。
	Timeout time.Duration
	// ProtoVersion 是服务端支持的协议版本；AUTH 帧的 proto_version
	// 不一致时回 11004、关闭 4004。默认 1。
	ProtoVersion uint32
	// HeartbeatSec 下发给客户端的心跳间隔（秒）。
	HeartbeatSec uint32
	// Client 原样下发给客户端（撤回/编辑时限、文本长度、full_push_threshold）。
	Client *framev1.ClientConfig
	// OnAuthenticated 在 token 校验通过、Meta 写入后、回 AUTH 响应前调用，
	// 用于注册路由与执行多端策略（见 gateway/route）。返回 *errs.Error 时
	// 按错误码映射关闭码：11006 → 4002、11003 → 4003、11004 → 4004，
	// 其余鉴权错误 → 4001，非鉴权错误 → 1001（服务内部错误）。
	// 路由注册的 Redis 故障由 route.Manager 内部 fail-open 处理，不会到这里。
	// 为 nil 时跳过。
	OnAuthenticated func(ctx context.Context, c conn.Conn) error
	// Now 注入时钟，仅供测试。
	Now func() time.Time
}

// Flow 是鉴权握手器。每个连接调用一次 Handler。
type Flow struct {
	v   Verifier
	seq UserSeqQuerier
	cfg Config
	log *slog.Logger
}

// New 创建握手器。verifier 不能为 nil。
func New(v Verifier, seq UserSeqQuerier, cfg Config, log *slog.Logger) (*Flow, error) {
	if v == nil {
		return nil, errors.New("authflow: verifier 不能为 nil")
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 5 * time.Second
	}
	if cfg.ProtoVersion == 0 {
		cfg.ProtoVersion = 1
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if log == nil {
		log = slog.Default()
	}
	return &Flow{v: v, seq: seq, cfg: cfg, log: log}, nil
}

// Handler 返回带鉴权握手的帧处理器。在接受连接后立即调用，
// 返回值传给 conn.NewWSConn 作为 handler：
//
//	h := flow.Handler(c, inner) // inner 是鉴权后的业务处理器
//
// 超时计时从调用时开始：5 秒内没有完成鉴权（包括一条帧都没收到）
// 就关闭 4006。
func (f *Flow) Handler(c conn.Conn, inner conn.FrameHandler) conn.FrameHandler {
	h, bind := f.Bind(inner)
	bind(c)
	return h
}

// Bind 创建一个尚未绑定连接的帧处理器，返回 handler 与 bind 函数。
//
// conn.NewWSConn 需要先拿到 handler 才能创建 Conn，而鉴权超时需要回调
// Conn.Close()，两者形成循环依赖。装配顺序：
//
//	h, bind := flow.Bind(inner)
//	c, err := conn.NewWSConn(ws, id, addr, wsCfg, h, onClose)
//	if err == nil {
//	    bind(c)
//	}
//
// 超时计时从 Bind 调用时开始；若超时在 bind 之前触发，会在 bind 时补发
// 4006 关闭（除非期间已完成鉴权）。连接先死时 Close 是幂等 no-op。
func (f *Flow) Bind(inner conn.FrameHandler) (conn.FrameHandler, func(conn.Conn)) {
	var (
		mu       sync.Mutex
		bound    conn.Conn
		timedOut bool
		authed   atomic.Bool
	)
	fireTimeout := func(c conn.Conn) {
		metrics.AuthTotalInc("timeout")
		c.Close(4006, "鉴权超时")
	}
	timer := time.AfterFunc(f.cfg.Timeout, func() {
		if authed.Load() {
			return
		}
		mu.Lock()
		c := bound
		if c == nil {
			timedOut = true
			mu.Unlock()
			return
		}
		mu.Unlock()
		if authed.Load() {
			return
		}
		fireTimeout(c)
	})
	bind := func(c conn.Conn) {
		mu.Lock()
		bound = c
		fire := timedOut && !authed.Load()
		timedOut = false
		mu.Unlock()
		if c != nil && fire {
			fireTimeout(c)
		}
	}
	handler := func(ctx context.Context, c conn.Conn, frame *framev1.Frame) error {
		if authed.Load() {
			return inner(ctx, c, frame)
		}
		if f.authenticate(ctx, c, frame) {
			authed.Store(true)
			timer.Stop()
			return nil
		}
		// 失败路径已自行 Close 并回了错误帧；返回 nil 让读循环
		// 自然收尾（下一帧读不到），避免覆盖我们指定的关闭码。
		return nil
	}
	return handler, bind
}

// authenticate 处理 AUTH 帧。返回 true 表示鉴权成功。
func (f *Flow) authenticate(ctx context.Context, c conn.Conn, frame *framev1.Frame) bool {
	fail := func(code commonv1.Code, msg string, closeCode int) bool {
		metrics.AuthTotalInc(authResultLabel(code))
		f.log.InfoContext(ctx, "鉴权失败",
			"conn", c.ID(), "addr", c.RemoteAddr(), "code", int32(code), "msg", msg)
		reply(c, frame, code, msg, nil)
		c.Close(closeCode, msg)
		return false
	}

	if frame.Cmd != uint32(framev1.Cmd_CMD_AUTH) {
		return fail(commonv1.Code_CODE_UNAUTHENTICATED, "第一帧必须是 AUTH", 4001)
	}

	var req framev1.AuthReq
	if err := proto.Unmarshal(frame.Body, &req); err != nil {
		return fail(commonv1.Code_CODE_INVALID_PARAM, "AUTH 帧体无法解析", 4001)
	}
	if req.DeviceId == "" {
		return fail(commonv1.Code_CODE_INVALID_PARAM, "device_id 不能为空", 4001)
	}
	if req.ProtoVersion != f.cfg.ProtoVersion {
		return fail(commonv1.Code_CODE_SDK_TOO_OLD, "协议版本不兼容", 4004)
	}

	claims, err := f.v.Verify(req.Token)
	if err != nil {
		var e *errs.Error
		if errors.As(err, &e) && e.Code() == commonv1.Code_CODE_TOKEN_EXPIRED {
			return fail(commonv1.Code_CODE_TOKEN_EXPIRED, e.Message(), 4001)
		}
		return fail(commonv1.Code_CODE_TOKEN_INVALID, "token 无效", 4001)
	}

	// user_seq：查询失败不阻断登录（客户端会全量同步兜底），但记日志。
	var userSeq uint64
	if f.seq != nil {
		seq, err := f.seq.UserSeq(ctx, claims.UID)
		if err != nil {
			f.log.WarnContext(ctx, "查询 user_seq 失败，按 0 下发",
				"uid", claims.UID, "err", err)
		} else {
			userSeq = seq
		}
	}

	c.SetMeta(conn.Meta{
		UID:        claims.UID,
		DeviceID:   req.DeviceId,
		Platform:   int32(req.Platform),
		DeviceName: req.DeviceName,
		AppVersion: req.AppVersion,
		SDKVersion: req.SdkVersion,
		ProtoVer:   req.ProtoVersion,
		AuthedAt:   f.cfg.Now(),
		Extra:      map[string]string{"role": string(claims.Role), "tv": itoa(claims.TokenVersion)},
	})

	// 注册路由与多端策略。必须在回 AuthResp 之前：拒绝登录时要回错误码
	// （11006）而不是先告诉客户端登录成功。
	if f.cfg.OnAuthenticated != nil {
		if err := f.cfg.OnAuthenticated(ctx, c); err != nil {
			code, closeCode, msg := authErrorInfo(err)
			f.log.InfoContext(ctx, "鉴权后处理失败",
				"conn", c.ID(), "uid", claims.UID, "code", int32(code), "err", err)
			return fail(code, msg, closeCode)
		}
	}

	resp := &framev1.AuthResp{
		Uid:          claims.UID,
		ServerTime:   f.cfg.Now().UnixMilli(),
		HeartbeatSec: f.cfg.HeartbeatSec,
		UserSeq:      userSeq,
		Config:       f.cfg.Client,
	}
	if !reply(c, frame, 0, "", resp) {
		// 回包写不进去（连接已死），直接关。
		c.Close(1001, "")
		return false
	}
	metrics.AuthTotalInc("ok")
	f.log.InfoContext(ctx, "鉴权成功",
		"conn", c.ID(), "uid", claims.UID, "device", req.DeviceId)
	return true
}

// authErrorInfo 把鉴权后钩子的错误映射成（业务码，关闭码，文案）。
// 非 *errs.Error 一律按内部错误处理，不把底层细节回给客户端。
func authErrorInfo(err error) (commonv1.Code, int, string) {
	var e *errs.Error
	if !errors.As(err, &e) {
		return commonv1.Code_CODE_INTERNAL_ERROR, 1001, "服务内部错误"
	}
	switch e.Code() {
	case commonv1.Code_CODE_DEVICE_LIMIT:
		return e.Code(), 4002, e.Message()
	case commonv1.Code_CODE_ACCOUNT_DISABLED:
		return e.Code(), 4003, e.Message()
	case commonv1.Code_CODE_SDK_TOO_OLD:
		return e.Code(), 4004, e.Message()
	case commonv1.Code_CODE_TOKEN_INVALID,
		commonv1.Code_CODE_TOKEN_EXPIRED,
		commonv1.Code_CODE_UNAUTHENTICATED:
		return e.Code(), 4001, e.Message()
	default:
		return e.Code(), 1001, e.Message()
	}
}

// reply 回一帧响应。bodyMsg 为 nil 时只回错误码。返回 Send 是否成功。
func reply(c conn.Conn, req *framev1.Frame, code commonv1.Code, msg string, bodyMsg proto.Message) bool {
	resp := &framev1.Frame{
		Cmd:     req.Cmd,
		ReqId:   req.ReqId,
		Flags:   uint32(framev1.FrameFlag_FLAG_RESPONSE),
		Code:    int32(code),
		Msg:     msg,
		TraceId: req.TraceId,
	}
	if bodyMsg != nil {
		body, err := proto.Marshal(bodyMsg)
		if err != nil {
			return false
		}
		resp.Body = body
	}
	return c.Send(context.Background(), resp) == nil
}

// authResultLabel 把错误码映射成指标标签（低基数，只取鉴权相关几类）。
func authResultLabel(code commonv1.Code) string {
	switch code {
	case commonv1.Code_CODE_TOKEN_INVALID:
		return "token_invalid"
	case commonv1.Code_CODE_TOKEN_EXPIRED:
		return "token_expired"
	case commonv1.Code_CODE_SDK_TOO_OLD:
		return "proto_mismatch"
	case commonv1.Code_CODE_UNAUTHENTICATED:
		return "not_auth_first"
	default:
		return "param_error"
	}
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
