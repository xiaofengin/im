// Package conn 定义网关的连接抽象与 WebSocket 实现。
//
// # 设计
//
// Conn 接口把「一条连接」从传输层细节里抽象出来，让读循环、写循环、鉴权、
// 心跳等逻辑可以脱离真实 WebSocket 测试（用内存 pipe 实现）。
//
// 实现（WSConn）的职责边界：
//   - 读循环：每连接一个 goroutine，解码成 Frame 交给上层；
//     读超时、帧大小限制、Text 帧拒绝都在这里处理。
//   - 写循环：每连接一个 goroutine，把 Frame 编码后按序写出；
//     内部有缓冲 channel，满则判定为慢消费者并断开（保护内存）。
//   - Close 幂等，多次调用只执行一次；两个循环都退出后才算真正关闭。
package conn

import (
	"context"
	"errors"
	"time"

	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
)

// 预定义错误。
var (
	// ErrClosed 表示连接已关闭，Send 会返回它而不是 panic。
	ErrClosed = errors.New("conn: 连接已关闭")
	// ErrSlowConsumer 表示写队列满，连接将被断开。
	ErrSlowConsumer = errors.New("conn: 写队列已满，连接判定为慢消费者")
	// ErrQueueFull 与 ErrSlowConsumer 同义，语义化别名。
	ErrQueueFull = ErrSlowConsumer
)

// FrameHandler 处理读循环收到的帧。
// 返回 error 非 nil 时连接会被关闭（上层决定关闭码）。
type FrameHandler func(ctx context.Context, c Conn, f *framev1.Frame) error

// CloseCallback 在连接完全关闭后回调（两个循环都退出）。
// 用于 ConnManager 清理路由等，必须快速返回。
type CloseCallback func(c Conn)

// Conn 是一条 IM 连接。并发安全：Send 可被多个 goroutine 调用，
// 读循环内部串行调用 handler。
type Conn interface {
	// Send 异步写入一帧。成功返回 nil；连接已关闭返回 ErrClosed；
	// 队列满返回 ErrQueueFull（随后连接会被关闭）。
	Send(ctx context.Context, f *framev1.Frame) error
	// Close 关闭连接。可重复调用。
	Close(code int, reason string)
	// Closed 返回连接是否已关闭。
	Closed() bool
	// ID 返回连接 ID（Snowflake，进程内唯一）。
	ID() int64
	// RemoteAddr 返回对端地址，用于日志。
	RemoteAddr() string

	// SetMeta / Meta 保存鉴权后的身份信息（uid、device_id 等）。
	// 由上层在鉴权成功后写入，读循环和业务处理只读不写。
	SetMeta(Meta)
	Meta() Meta

	// LastActive 返回最近一次收发任何帧的时间（心跳判空闲用）。
	LastActive() time.Time
}

// Meta 是连接鉴权后的身份信息。
type Meta struct {
	UID         string // 业务方用户 ID
	DeviceID    string // SDK 生成的设备 ID
	Platform    int32  // commonv1.Platform 数值
	DeviceClass string // mobile / pc / web（由服务端按配置映射）
	DeviceName  string
	AppVersion  string
	SDKVersion  string
	ProtoVer    uint32
	AuthedAt    time.Time
	Extra       map[string]string // 预留
}
