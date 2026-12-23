package transport

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/coder/websocket"
)

func TestClassifyClose(t *testing.T) {
	t.Run("保留已有错误", func(t *testing.T) {
		want := &CloseError{Code: CloseKicked, Reason: "kick"}
		if got := ClassifyClose(want); got != want {
			t.Fatalf("ClassifyClose = %v", got)
		}
	})

	t.Run("WebSocket 关闭帧", func(t *testing.T) {
		err := ClassifyClose(fmt.Errorf("read: %w", websocket.CloseError{Code: 4002, Reason: "kick"}))
		var closeErr *CloseError
		if !errors.As(err, &closeErr) || closeErr.Code != CloseKicked || closeErr.Reason != "kick" {
			t.Fatalf("err = %#v", err)
		}
	})

	t.Run("无关闭帧", func(t *testing.T) {
		err := ClassifyClose(errors.New("connection reset"))
		var closeErr *CloseError
		if !errors.As(err, &closeErr) || closeErr.Code != CloseAbnormal || closeErr.Reason != "connection reset" {
			t.Fatalf("err = %#v", err)
		}
	})

	t.Run("帧过大", func(t *testing.T) {
		err := ClassifyClose(websocket.ErrMessageTooBig)
		var closeErr *CloseError
		if !errors.As(err, &closeErr) || closeErr.Code != CloseProtocolError {
			t.Fatalf("err = %#v", err)
		}
	})

	t.Run("保留 context 错误", func(t *testing.T) {
		for _, want := range []error{context.Canceled, context.DeadlineExceeded} {
			if got := ClassifyClose(want); !errors.Is(got, want) {
				t.Fatalf("ClassifyClose(%v) = %v", want, got)
			}
		}
	})
	if ClassifyClose(nil) != nil {
		t.Fatal("nil 应返回 nil")
	}
}

func TestCloseCodeString(t *testing.T) {
	codes := []CloseCode{
		CloseNormal, CloseGoingAway, CloseAbnormal, CloseTokenExpired,
		CloseKicked, CloseBanned, CloseSDKTooOld, CloseReplaced,
		CloseAuthTimeout, CloseProtocolError, CloseOverloaded, CloseMigrating,
	}
	for _, code := range codes {
		if code.String() == "未知关闭码" {
			t.Errorf("%d 缺少名称", code)
		}
	}
	if CloseCode(4999).String() != "未知关闭码" {
		t.Fatal("未知关闭码名称错误")
	}
	err := &CloseError{Code: CloseOverloaded, Reason: "busy"}
	if err.Error() == "" || (*CloseError)(nil).Error() != "<nil>" {
		t.Fatal("CloseError.Error 不符合预期")
	}
}
