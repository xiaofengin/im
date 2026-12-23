package transport

import (
	"context"
	"errors"
	"fmt"

	"github.com/coder/websocket"
)

// CloseCode 是协议约定的 WebSocket 关闭码。
type CloseCode int

const (
	CloseNormal        CloseCode = 1000
	CloseGoingAway     CloseCode = 1001
	CloseAbnormal      CloseCode = 1006
	CloseTokenExpired  CloseCode = 4001
	CloseKicked        CloseCode = 4002
	CloseBanned        CloseCode = 4003
	CloseSDKTooOld     CloseCode = 4004
	CloseReplaced      CloseCode = 4005
	CloseAuthTimeout   CloseCode = 4006
	CloseProtocolError CloseCode = 4007
	CloseOverloaded    CloseCode = 4010
	CloseMigrating     CloseCode = 4011
)

// String 返回关闭码的协议名称。
func (c CloseCode) String() string {
	names := map[CloseCode]string{
		CloseNormal: "正常关闭", CloseGoingAway: "服务端关闭", CloseAbnormal: "异常断开",
		CloseTokenExpired: "token 无效或过期", CloseKicked: "被其他设备踢下线",
		CloseBanned: "账号禁用", CloseSDKTooOld: "SDK 版本过低", CloseReplaced: "同设备连接被替换",
		CloseAuthTimeout: "鉴权超时", CloseProtocolError: "协议错误",
		CloseOverloaded: "服务端过载", CloseMigrating: "服务端迁移",
	}
	if name, ok := names[c]; ok {
		return name
	}
	return "未知关闭码"
}

// CloseError 表示连接关闭。无关闭帧的网络错误统一映射为 1006。
type CloseError struct {
	Code   CloseCode
	Reason string
}

func (e *CloseError) Error() string {
	if e == nil {
		return "<nil>"
	}
	return fmt.Sprintf("transport: 连接关闭 code=%d(%s) reason=%q", e.Code, e.Code.String(), e.Reason)
}

// ClassifyClose 把 coder/websocket 的错误转换为协议关闭错误。
// context 取消与超时保持原错误，便于调用方区分主动取消和异常断线。
func ClassifyClose(err error) error {
	if err == nil {
		return nil
	}
	var existing *CloseError
	if errors.As(err, &existing) {
		return existing
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if errors.Is(err, websocket.ErrMessageTooBig) {
		return &CloseError{Code: CloseProtocolError, Reason: "帧过大"}
	}
	var ce websocket.CloseError
	if errors.As(err, &ce) {
		return &CloseError{Code: CloseCode(ce.Code), Reason: ce.Reason}
	}
	code := websocket.CloseStatus(err)
	if code != -1 {
		return &CloseError{Code: CloseCode(code), Reason: err.Error()}
	}
	return &CloseError{Code: CloseAbnormal, Reason: err.Error()}
}
