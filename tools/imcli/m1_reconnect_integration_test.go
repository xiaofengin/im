//go:build integration

package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	coreapi "github.com/xiaofeng/im/sdk/core/api"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
	"github.com/xiaofeng/im/server/internal/auth"
)

type tcpRelay struct {
	ln     net.Listener
	target string

	mu    sync.Mutex
	down  bool
	conns map[net.Conn]struct{}
}

func startTCPRelay(t *testing.T, target string) *tcpRelay {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r := &tcpRelay{ln: ln, target: target, conns: make(map[net.Conn]struct{})}
	go func() {
		for {
			src, err := ln.Accept()
			if err != nil {
				return
			}
			r.mu.Lock()
			isDown := r.down
			r.mu.Unlock()
			if isDown {
				_ = src.Close()
				continue
			}
			dst, err := net.DialTimeout("tcp", target, 3*time.Second)
			if err != nil {
				_ = src.Close()
				continue
			}
			r.track(src, dst)
			go r.pipe(src, dst)
			go r.pipe(dst, src)
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		r.dropAll()
	})
	return r
}

func (r *tcpRelay) track(conns ...net.Conn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range conns {
		r.conns[c] = struct{}{}
	}
}

func (r *tcpRelay) pipe(dst, src net.Conn) {
	_, _ = io.Copy(dst, src)
	_ = dst.Close()
	_ = src.Close()
	r.mu.Lock()
	delete(r.conns, dst)
	delete(r.conns, src)
	r.mu.Unlock()
}

func (r *tcpRelay) dropAll() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for c := range r.conns {
		_ = c.Close()
	}
	r.conns = make(map[net.Conn]struct{})
}

func (r *tcpRelay) setDown(down bool) {
	r.mu.Lock()
	r.down = down
	r.mu.Unlock()
	if down {
		r.dropAll()
	}
}

func (r *tcpRelay) url() string { return "ws://" + r.ln.Addr().String() + "/ws" }

type envTokenProvider struct {
	keys *auth.Keys
	uid  string
}

func (p envTokenProvider) FetchToken() (string, error) {
	token, _, err := p.keys.Issue(p.uid, auth.IssueOptions{})
	return token, err
}

type recordingListener struct {
	mu     sync.Mutex
	states []int
	events []string
}

func (l *recordingListener) OnConnectionState(state, _ int) {
	l.mu.Lock()
	l.states = append(l.states, state)
	l.mu.Unlock()
}

func (l *recordingListener) OnEvent(eventType string, _ []byte) {
	l.mu.Lock()
	l.events = append(l.events, eventType)
	l.mu.Unlock()
}

func TestM1APIClientAutoReconnectAndOfflineSync(t *testing.T) {
	env := newM1Env(t)
	alice, bob := env.uidBase+"ra", env.uidBase+"rb"
	cid := env.seedSingle(t, alice, bob)

	readyDeadline := time.Now().Add(15 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", env.cfg.Gateway.Listen.WS, 200*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(readyDeadline) {
			t.Fatalf("网关 WS 端口未就绪: %v", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	relay := startTCPRelay(t, env.cfg.Gateway.Listen.WS)
	cfgPB, err := proto.Marshal(&framev1.SDKConfig{WsUrls: []string{relay.url()}, HeartbeatSec: 2})
	if err != nil {
		t.Fatal(err)
	}
	aliceCore, err := coreapi.NewClient(cfgPB, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	lst := &recordingListener{}
	aliceCore.SetListener(lst)
	aliceCore.SetTokenProvider(envTokenProvider{keys: env.keys, uid: alice})
	aliceCore.SetDeviceInfo(int(commonv1.Platform_PLATFORM_ANDROID), "alice-android", "1.0", "1.0")
	defer aliceCore.Logout(&syncCallback{})

	loginCB := &syncCallback{done: make(chan error, 1)}
	aliceCore.Login(alice, loginCB)
	if err := loginCB.wait(15 * time.Second); err != nil {
		t.Fatalf("初始登录失败: %v", err)
	}
	if aliceCore.GetConnectionState() != 4 {
		t.Fatalf("登录后状态 = %d", aliceCore.GetConnectionState())
	}

	sendText := func(c *coreapi.Client, text, cmid string) uint64 {
		t.Helper()
		content, _ := proto.Marshal(&messagev1.TextContent{Text: text})
		req, _ := proto.Marshal(&messagev1.SendMsgReq{Cid: cid, Type: 1, Content: content, ClientMsgId: cmid})
		cb := &syncCallback{done: make(chan error, 1)}
		c.SendMessage(req, cb)
		if err := cb.wait(10 * time.Second); err != nil {
			t.Fatalf("发送 %s 失败: %v", text, err)
		}
		resp := &messagev1.SendMsgResp{}
		if err := proto.Unmarshal(cb.data, resp); err != nil {
			t.Fatal(err)
		}
		return resp.Seq
	}

	bobClient := env.dial(t, bob, "bob-relay", commonv1.Platform_PLATFORM_IOS)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	seq1 := sendText(aliceCore, "initial-1", "init-1")
	if seq1 == 0 {
		t.Fatal("初始发送 seq 为 0")
	}

	// 阶段 1：模拟链路层异常断链（不通知 SetNetworkState），断网窗口内 Bob 发 2 条离线消息。
	relay.setDown(true)
	relay.dropAll()
	for _, text := range []string{"offline-bob-1", "offline-bob-2"} {
		if _, err := bobClient.SendText(ctx, cid, text, env.uidBase+"-"+text); err != nil {
			t.Fatalf("Bob 发送离线消息失败: %v", err)
		}
	}
	time.Sleep(300 * time.Millisecond)
	if st := aliceCore.GetConnectionState(); st == 4 {
		t.Fatalf("断网期间仍处于 Connected: %d", st)
	}
	relay.setDown(false)

	localTexts := func() map[string]bool {
		out := make(map[string]bool)
		req, _ := proto.Marshal(&syncv1.GetMessagesReq{Cid: cid, Limit: 50})
		cb := &syncCallback{done: make(chan error, 1)}
		aliceCore.GetMessagesLocal(req, cb)
		if err := cb.wait(3 * time.Second); err != nil {
			return out
		}
		resp := &syncv1.GetMessagesResp{}
		if proto.Unmarshal(cb.data, resp) != nil {
			return out
		}
		for _, m := range resp.Messages {
			var tc messagev1.TextContent
			if proto.Unmarshal(m.Content, &tc) == nil {
				out[tc.Text] = true
			}
		}
		return out
	}

	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		texts := localTexts()
		if aliceCore.GetConnectionState() == 4 && texts["offline-bob-1"] && texts["offline-bob-2"] {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	texts := localTexts()
	if aliceCore.GetConnectionState() != 4 || !texts["offline-bob-1"] || !texts["offline-bob-2"] {
		t.Fatalf("自动重连后离线消息未补齐: state=%d texts=%v", aliceCore.GetConnectionState(), texts)
	}
	lst.mu.Lock()
	recoveredCount := 0
	for _, ev := range lst.events {
		if ev == "connection.recovered" {
			recoveredCount++
		}
	}
	lst.mu.Unlock()
	if recoveredCount < 2 {
		t.Fatalf("connection.recovered 触发次数 = %d, 期望 >= 2", recoveredCount)
	}

	// 阶段 2：平台层回调 SetNetworkState(false/true)，断网期间保持 WaitingNetwork，网络恢复后自动重连。
	aliceCore.SetNetworkState(false, 1)
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && aliceCore.GetConnectionState() != 6 {
		time.Sleep(20 * time.Millisecond)
	}
	if aliceCore.GetConnectionState() != 6 {
		t.Fatalf("SetNetworkState(false) 后状态 = %d, 期望 WaitingNetwork(6)", aliceCore.GetConnectionState())
	}
	relay.setDown(true)
	relay.dropAll()
	if _, err := bobClient.SendText(ctx, cid, "offline-bob-3", env.uidBase+"-offline-3"); err != nil {
		t.Fatalf("Bob 发送第三条离线消息: %v", err)
	}
	time.Sleep(800 * time.Millisecond)
	if st := aliceCore.GetConnectionState(); st != 6 {
		t.Fatalf("无网络期间状态应保持 WaitingNetwork(6)，实际 %d", st)
	}
	relay.setDown(false)
	aliceCore.SetNetworkState(true, 1)

	deadline = time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		texts := localTexts()
		if aliceCore.GetConnectionState() == 4 && texts["offline-bob-3"] {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	texts = localTexts()
	if aliceCore.GetConnectionState() != 4 || !texts["offline-bob-3"] {
		t.Fatalf("网络恢复后离线消息未补齐: state=%d texts=%v", aliceCore.GetConnectionState(), texts)
	}

	postSeq := sendText(aliceCore, "post-recover", "post-recover")
	if postSeq <= seq1 {
		t.Fatalf("重连后发送 seq = %d, 期望大于 %d", postSeq, seq1)
	}
	env.assertMessageCount(t, cid, 5)
}

type syncCallback struct {
	done chan error
	data []byte
}

func (c *syncCallback) wait(timeout time.Duration) error {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-c.done:
		return err
	case <-timer.C:
		return fmt.Errorf("回调超时 (%s)", timeout)
	}
}

func (c *syncCallback) OnSuccess(data []byte) {
	if c.done != nil {
		c.data = data
		c.done <- nil
	}
}

func (c *syncCallback) OnError(code int, msg string) {
	if c.done != nil {
		c.done <- fmt.Errorf("code=%d msg=%s", code, msg)
	}
}
