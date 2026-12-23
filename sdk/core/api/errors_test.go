package api

import (
	"errors"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
)

type errorTokenProvider struct{}

func (errorTokenProvider) FetchToken() (string, error) { return "", errors.New("denied") }

func TestLoginErrors(t *testing.T) {
	c, err := NewClient(mustPB(t, &framev1.SDKConfig{WsUrls: []string{"ws://127.0.0.1:1/ws"}}), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cb := newTestCallback()
	c.Login("", cb)
	select {
	case err := <-cb.failure:
		if err == nil {
			t.Fatal("空 UID 错误为空")
		}
	case <-time.After(time.Second):
		t.Fatal("空 UID 未返回错误")
	}
	c.SetTokenProvider(errorTokenProvider{})
	cb = newTestCallback()
	c.Login("alice", cb)
	select {
	case err := <-cb.failure:
		if err == nil {
			t.Fatal("Token 获取失败错误为空")
		}
	case <-time.After(time.Second):
		t.Fatal("Token 获取失败未返回错误")
	}
	c.cleanup(false)
}

func TestLoginDialFailure(t *testing.T) {
	c, err := NewClient(mustPB(t, &framev1.SDKConfig{WsUrls: []string{"ws://127.0.0.1:1/ws"}}), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c.SetTokenProvider(tokenProvider("token"))
	cb := newTestCallback()
	c.Login("alice", cb)
	select {
	case err := <-cb.failure:
		if err == nil {
			t.Fatal("建连失败错误为空")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("建连失败未返回错误")
	}
}

func TestInvalidConfigAndHelpers(t *testing.T) {
	if _, err := NewClient([]byte{0xff, 0xfe}, t.TempDir()); err == nil {
		t.Fatal("非法 configPB 应报错")
	}
	if directionString(2) != "AFTER" || directionString(1) != "BEFORE" {
		t.Fatal("directionString 错误")
	}
	c := &Client{}
	c.onEvent("ignored", nil)
	cb := newTestCallback()
	c.Logout(cb)
	_ = cb.wait(t)
	cb = newTestCallback()
	success(cb, &framev1.Frame{Msg: "\xff"})
	select {
	case <-cb.failure:
	case <-time.After(time.Second):
		t.Fatal("nil proto 应返回序列化错误")
	}
	success(nil, nil)
	fail(nil, 1001, nil)
	if _, err := proto.Marshal(&framev1.Frame{}); err != nil {
		t.Fatal(err)
	}
}
