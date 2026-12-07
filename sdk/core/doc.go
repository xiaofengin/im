// Package core 是 IM 客户端 SDK 的 Go 核心。
//
// 设计目标：协议解析、连接管理、本地存储、同步逻辑只在 Go 里实现一次，
// 通过 gomobile 编译为 iOS 的 .xcframework 和 Android 的 .aar，
// 再由 Swift / Kotlin / Flutter 封装层调用（见 docs/design/client-api.md）。
//
// 包结构（P4 逐步实现）：
//
//	api/         gomobile 导出层，只暴露可导出类型
//	client/      ChatClient 组装与生命周期
//	conn/        连接状态机、退避重连、心跳
//	transport/   WebSocket 拨号与读写
//	protocol/    帧编解码、请求响应匹配
//	sender/      同会话串行发送、失败处理（无发件箱）
//	syncer/      user_seq / channel_seq 同步与空洞检测
//	store/       SQLite 本地存储与 FTS
//	event/       事件总线
//	logx/        本地日志
//
// 本文件在 P0 阶段只用于占位，保证模块可构建。
package core

// Version 是 SDK 版本，构建时可用 -ldflags 覆盖。
var Version = "dev"
