//go:build integration

package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/app"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/logic/channel"
	"github.com/xiaofeng/im/server/internal/logic/channeltype"
	"github.com/xiaofeng/im/server/internal/store/migrate"
	"github.com/xiaofeng/im/server/tools/imcli/internal/client"
	"github.com/xiaofeng/im/server/tools/imcli/internal/state"
)

const m1DefaultDSN = "im:im123456@tcp(127.0.0.1:3306)/im?charset=utf8mb4&parseTime=true&loc=Local"

type m1ConfigProvider struct{ cfg *config.Config }

func (p m1ConfigProvider) Get() *config.Config { return p.cfg }

type m1Env struct {
	cfg     *config.Config
	keys    *auth.Keys
	db      *sql.DB
	channel *channel.Service
	wsURL   string
	uidBase string
	log     *slog.Logger
	done    chan error
	cancel  context.CancelFunc
}

func newM1Env(t *testing.T) *m1Env {
	return newM1EnvConfig(t, nil)
}

func newM1EnvConfig(t *testing.T, mutate func(*config.Config)) *m1Env {
	t.Helper()
	if os.Getenv("IM_TEST_INTEGRATION") != "1" {
		t.Skip("设置 IM_TEST_INTEGRATION=1 并先执行 make dev-up")
	}

	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法定位仓库根目录")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(filename), "..", ".."))
	dsn := os.Getenv("IM_TEST_MYSQL_DSN")
	if dsn == "" {
		dsn = m1DefaultDSN
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	cfg := config.Default()
	if mutate != nil {
		mutate(cfg)
	}
	cfg.MySQL.DSN = dsn
	cfg.JWT.PrivateKey = filepath.Join(root, "deploy", "dev", "keys", "jwt_private.pem")
	cfg.JWT.PublicKey = filepath.Join(root, "deploy", "dev", "keys", "jwt_public.pem")
	cfg.Etcd.Prefix = fmt.Sprintf("/im-m1/%d", time.Now().UnixNano())
	cfg.Server.RoleStopTimeout = config.Duration(10 * time.Second)
	cfg.Gateway.Limits.FrameRate = 1000
	cfg.Gateway.Limits.FrameBurst = 1000
	cfg.Observability.Metrics.Enabled = false

	addresses := m1FreeAddresses(t, 3)
	if port := os.Getenv("IM_M1_WS_PORT"); port != "" {
		addresses[2] = "127.0.0.1:" + port
	}
	cfg.Logic.Listen = addresses[0]
	cfg.Logic.Advertise = addresses[0]
	cfg.Gateway.Listen.GRPC = addresses[1]
	cfg.Gateway.Listen.Advertise = addresses[1]
	cfg.Gateway.Listen.WS = addresses[2]
	if err := cfg.Validate(); err != nil {
		t.Fatalf("集成测试配置: %v", err)
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("连接 MySQL: %v", err)
	}
	db.SetMaxOpenConns(10)
	pingCtx, pingCancel := context.WithTimeout(context.Background(), 10*time.Second)
	if err := db.PingContext(pingCtx); err != nil {
		pingCancel()
		_ = db.Close()
		t.Fatalf("MySQL 不可达，请先执行 make dev-up: %v", err)
	}
	pingCancel()
	migrations, err := migrate.New(dsn)
	if err != nil {
		_ = db.Close()
		t.Fatalf("初始化迁移: %v", err)
	}
	if err := migrations.Up(); err != nil {
		_ = migrations.Close()
		_ = db.Close()
		t.Fatalf("执行迁移: %v", err)
	}
	_ = migrations.Close()

	keys, err := auth.New(auth.FromConfig(cfg.JWT))
	if err != nil {
		_ = db.Close()
		t.Fatalf("加载 JWT 密钥: %v", err)
	}
	types, err := channeltype.New(m1ConfigProvider{cfg: cfg}, log)
	if err != nil {
		_ = db.Close()
		t.Fatalf("加载频道类型: %v", err)
	}
	channelSvc, err := channel.New(types)
	if err != nil {
		_ = db.Close()
		t.Fatalf("初始化会话服务: %v", err)
	}
	roles, err := app.Resolve([]string{"logic", "gateway"}, app.Deps{
		Cfg: cfg, Log: log, Version: "m1-integration", Auth: keys,
	})
	if err != nil {
		_ = db.Close()
		t.Fatalf("构造服务角色: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	wsURL := os.Getenv("IM_M1_WS_URL")
	if wsURL == "" {
		wsURL = "ws://" + addresses[2] + "/ws"
	}
	env := &m1Env{
		cfg: cfg, keys: keys, db: db, channel: channelSvc,
		wsURL: wsURL, uidBase: fmt.Sprintf("m1%d", time.Now().UnixNano()),
		log: log, done: make(chan error, 1), cancel: cancel,
	}
	go func() {
		env.done <- app.Run(ctx, roles, log, app.Options{StopTimeout: 10 * time.Second})
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-env.done:
			if err != nil {
				t.Errorf("服务角色退出: %v", err)
			}
		case <-time.After(15 * time.Second):
			t.Error("等待服务角色退出超时")
		}
		_ = db.Close()
	})
	return env
}

func m1FreeAddresses(t *testing.T, n int) []string {
	t.Helper()
	listeners := make([]net.Listener, 0, n)
	addresses := make([]string, 0, n)
	defer func() {
		for _, ln := range listeners {
			_ = ln.Close()
		}
	}()
	for range n {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("分配监听端口: %v", err)
		}
		listeners = append(listeners, ln)
		addresses = append(addresses, ln.Addr().String())
	}
	return addresses
}

func (e *m1Env) seedSingle(t *testing.T, uidA, uidB string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("开启会话事务: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	result, err := e.channel.CreateSingle(ctx, tx, uidA, uidB)
	if err != nil {
		t.Fatalf("预建单聊: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("提交单聊: %v", err)
	}
	return result.CID
}

func (e *m1Env) dial(t *testing.T, uid, deviceID string, platform commonv1.Platform) *client.Client {
	t.Helper()
	token, _, err := e.keys.Issue(uid, auth.IssueOptions{})
	if err != nil {
		t.Fatalf("签发 token: %v", err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		c, err := client.Dial(ctx, client.Config{
			URL: e.wsURL, Token: token, DeviceID: deviceID,
			Platform: platform, RequestTimeout: 5 * time.Second, DialTimeout: 2 * time.Second,
			Logger: e.log,
		})
		cancel()
		if err == nil {
			e.waitReady(t, c)
			t.Cleanup(func() { _ = c.Close() })
			return c
		}
		select {
		case runErr := <-e.done:
			t.Fatalf("服务角色提前退出: %v（连接错误: %v）", runErr, err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("连接网关超时: %v", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (e *m1Env) waitReady(t *testing.T, c *client.Client) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_, err := c.SyncUserEvents(ctx, 0, 1)
		cancel()
		if err == nil {
			return
		}
		var rpcErr *client.RPCError
		if !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_BUSY {
			t.Fatalf("检查 Logic 就绪状态: %v", err)
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待 Logic 上行流就绪超时: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (e *m1Env) runner(t *testing.T, c *client.Client, uid, statePath string, limit uint32, out io.Writer) *runner {
	t.Helper()
	st, err := state.Load(statePath)
	if err != nil {
		t.Fatalf("加载 imcli 状态: %v", err)
	}
	return &runner{
		c: c, st: st, out: newPrinter(out, true), log: e.log,
		selfUID: uid, statePath: statePath, limit: limit,
	}
}

func (e *m1Env) conversation(t *testing.T, c *client.Client, cid string) *channelv1.Conversation {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cursor := ""
	for {
		resp, err := c.SyncConversations(ctx, 0, cursor, 50)
		if err != nil {
			t.Fatalf("同步会话摘要: %v", err)
		}
		for _, conv := range resp.GetConversations() {
			if conv.GetCid() == cid {
				return conv
			}
		}
		cursor = resp.GetNextCursor()
		if cursor == "" {
			t.Fatalf("会话摘要不存在: %s", cid)
		}
	}
}

func m1WaitEvent(t *testing.T, c *client.Client, match func(*eventv1.Event) bool) *eventv1.Event {
	t.Helper()
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	for {
		select {
		case ev, ok := <-c.Events():
			if !ok {
				t.Fatalf("连接在等待事件时关闭: %v", c.Err())
			}
			t.Logf("收到实时事件: type=%s cid=%s channel_seq=%d user_seq=%d", ev.GetType(), ev.GetCid(), ev.GetChannelSeq(), ev.GetUserSeq())
			if match(ev) {
				return ev
			}
		case <-timer.C:
			t.Fatal("等待实时事件超时")
		}
	}
}

func m1HandleEvent(t *testing.T, r *runner, ev *eventv1.Event, cid string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := r.handleEvent(ctx, ev, cid, false); err != nil {
		t.Fatalf("处理实时事件: %v", err)
	}
}

func m1MessageEvents(t *testing.T, data []byte, cid string) []*eventv1.Event {
	t.Helper()
	var events []*eventv1.Event
	for _, line := range bytes.Split(data, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var ev eventv1.Event
		if err := protojson.Unmarshal(line, &ev); err != nil {
			continue
		}
		if ev.GetType() == eventv1.EventType_EVENT_MESSAGE_NEW && ev.GetCid() == cid {
			events = append(events, &ev)
		}
	}
	return events
}

func m1MessageText(t *testing.T, ev *eventv1.Event) string {
	t.Helper()
	msg := ev.GetMessageNew()
	if msg == nil {
		t.Fatal("message.new 缺少消息载荷")
	}
	var content messagev1.TextContent
	if err := proto.Unmarshal(msg.GetContent(), &content); err != nil {
		t.Fatalf("解码文本消息: %v", err)
	}
	return content.GetText()
}

func (e *m1Env) waitRead(t *testing.T, cid, uid string, readSeq, readMsgIndex uint64) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var gotSeq, gotIndex uint64
		err := e.db.QueryRow(
			"SELECT read_seq, read_msg_index FROM user_conversations WHERE uid = ? AND cid = ?",
			uid, cid,
		).Scan(&gotSeq, &gotIndex)
		if err == nil && gotSeq == readSeq && gotIndex == readMsgIndex {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("已读落库超时: uid=%s got=(%d,%d) want=(%d,%d), err=%v",
				uid, gotSeq, gotIndex, readSeq, readMsgIndex, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (e *m1Env) assertMessageCount(t *testing.T, cid string, want int) {
	t.Helper()
	var got int
	if err := e.db.QueryRow("SELECT COUNT(*) FROM messages WHERE cid = ?", cid).Scan(&got); err != nil {
		t.Fatalf("统计消息: %v", err)
	}
	if got != want {
		t.Fatalf("消息数 = %d, want %d", got, want)
	}
}

func TestM1SingleChatReadAndIdempotency(t *testing.T) {
	env := newM1Env(t)
	alice, bob := env.uidBase+"a", env.uidBase+"b"
	cid := env.seedSingle(t, alice, bob)
	aliceClient := env.dial(t, alice, "alice-phone", commonv1.Platform_PLATFORM_IOS)
	bobClient := env.dial(t, bob, "bob-phone", commonv1.Platform_PLATFORM_IOS)
	dir := t.TempDir()
	aliceRunner := env.runner(t, aliceClient, alice, filepath.Join(dir, "alice.json"), 20, io.Discard)
	bobRunner := env.runner(t, bobClient, bob, filepath.Join(dir, "bob.json"), 20, io.Discard)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := aliceRunner.syncAll(ctx, cid, true, false); err != nil {
		t.Fatalf("Alice 初始同步: %v", err)
	}
	if err := bobRunner.syncAll(ctx, cid, true, false); err != nil {
		t.Fatalf("Bob 初始同步: %v", err)
	}

	ack, err := aliceClient.SendText(ctx, cid, "hello", "m1-hello")
	if err != nil {
		t.Fatalf("发送消息: %v", err)
	}
	if ack.GetSeq() != 1 || ack.GetMsgId() == 0 {
		t.Fatalf("发送 ACK = %+v, want seq=1 且 msg_id 非零", ack)
	}
	bobEvent := m1WaitEvent(t, bobClient, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_MESSAGE_NEW && ev.GetChannelSeq() == 1
	})
	m1HandleEvent(t, bobRunner, bobEvent, cid)
	if got := m1MessageText(t, bobEvent); got != "hello" {
		t.Fatalf("接收文本 = %q, want hello", got)
	}
	if conv := env.conversation(t, bobClient, cid); conv.GetUnreadCount() != 1 {
		t.Fatalf("Bob 未读数 = %d, want 1", conv.GetUnreadCount())
	}

	readAck, err := bobClient.MarkRead(ctx, cid, 1)
	if err != nil {
		t.Fatalf("上报已读: %v", err)
	}
	if readAck.GetReadSeq() != 1 {
		t.Fatalf("已读 ACK = %+v, want read_seq=1", readAck)
	}
	peerRead := m1WaitEvent(t, aliceClient, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_PEER_READ
	})
	if peerRead.GetPeerRead().GetUid() != bob || peerRead.GetPeerRead().GetReadSeq() != 1 {
		t.Fatalf("peer.read = %+v", peerRead.GetPeerRead())
	}
	env.waitRead(t, cid, bob, 1, 1)
	if conv := env.conversation(t, bobClient, cid); conv.GetUnreadCount() != 0 || conv.GetReadMsgIndex() != 1 {
		t.Fatalf("Bob 已读后摘要 = unread:%d read_msg_index:%d", conv.GetUnreadCount(), conv.GetReadMsgIndex())
	}
	if conv := env.conversation(t, aliceClient, cid); conv.GetPeerReadSeq() != 1 {
		t.Fatalf("Alice 看到对方已读 seq = %d, want 1", conv.GetPeerReadSeq())
	}

	retryACK, err := aliceClient.SendText(ctx, cid, "hello", "m1-hello")
	if err != nil {
		t.Fatalf("幂等重发: %v", err)
	}
	if retryACK.GetSeq() != ack.GetSeq() || retryACK.GetMsgId() != ack.GetMsgId() {
		t.Fatalf("幂等 ACK = %+v, 首次 = %+v", retryACK, ack)
	}
	env.assertMessageCount(t, cid, 1)
}

func TestM1OfflineRecovery100(t *testing.T) {
	// 本用例验证 100 条离线恢复；发送限流阈值调高，限流本身由 TestM1SendRateLimit 覆盖
	env := newM1EnvConfig(t, func(c *config.Config) {
		c.Logic.RateLimit.SendPerSecond = 10000
		c.Logic.RateLimit.SendBurst = 100
	})
	alice, bob := env.uidBase+"a", env.uidBase+"b"
	cid := env.seedSingle(t, alice, bob)
	statePath := filepath.Join(t.TempDir(), "alice.json")
	aliceClient := env.dial(t, alice, "alice-phone", commonv1.Platform_PLATFORM_IOS)
	aliceRunner := env.runner(t, aliceClient, alice, statePath, 13, io.Discard)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := aliceRunner.syncAll(ctx, cid, true, false); err != nil {
		t.Fatalf("Alice 初始同步: %v", err)
	}
	if err := aliceClient.Close(); err != nil {
		t.Fatalf("Alice 离线: %v", err)
	}

	bobClient := env.dial(t, bob, "bob-phone", commonv1.Platform_PLATFORM_IOS)
	for i := 1; i <= 100; i++ {
		ack, err := bobClient.SendText(ctx, cid, fmt.Sprintf("offline-%03d", i), fmt.Sprintf("offline-%03d", i))
		if err != nil {
			t.Fatalf("发送第 %d 条离线消息: %v", i, err)
		}
		if ack.GetSeq() != uint64(i) {
			t.Fatalf("第 %d 条 ACK seq = %d", i, ack.GetSeq())
		}
	}
	env.assertMessageCount(t, cid, 100)

	aliceClient = env.dial(t, alice, "alice-phone", commonv1.Platform_PLATFORM_IOS)
	var output bytes.Buffer
	aliceRunner = env.runner(t, aliceClient, alice, statePath, 13, &output)
	if err := aliceRunner.syncAll(ctx, cid, false, false); err != nil {
		t.Fatalf("离线恢复: %v", err)
	}
	events := m1MessageEvents(t, output.Bytes(), cid)
	if len(events) != 100 {
		t.Fatalf("恢复消息数 = %d, want 100", len(events))
	}
	for i, ev := range events {
		wantSeq := uint64(i + 1)
		if ev.GetChannelSeq() != wantSeq {
			t.Fatalf("第 %d 条恢复事件 seq = %d", i+1, ev.GetChannelSeq())
		}
		if got, want := m1MessageText(t, ev), fmt.Sprintf("offline-%03d", i+1); got != want {
			t.Fatalf("第 %d 条恢复文本 = %q, want %q", i+1, got, want)
		}
	}
	convState, ok := aliceRunner.st.Conversation(cid)
	if !ok || convState.SyncedSeq != 100 || convState.LastMsgSeq != 100 || convState.UnreadCount != 100 {
		t.Fatalf("恢复后的本地状态 = %+v, exists=%v", convState, ok)
	}
	persisted, err := state.Load(statePath)
	if err != nil {
		t.Fatalf("重载持久化状态: %v", err)
	}
	if persistedState, _ := persisted.Conversation(cid); persistedState.SyncedSeq != 100 {
		t.Fatalf("持久化 synced_seq = %d, want 100", persistedState.SyncedSeq)
	}

	output.Reset()
	if err := aliceRunner.syncAll(ctx, cid, false, false); err != nil {
		t.Fatalf("重复恢复: %v", err)
	}
	if duplicates := m1MessageEvents(t, output.Bytes(), cid); len(duplicates) != 0 {
		t.Fatalf("重复恢复输出了 %d 条重复消息", len(duplicates))
	}
}

func TestM1MultiDeviceSync(t *testing.T) {
	env := newM1Env(t)
	alice, bob := env.uidBase+"a", env.uidBase+"b"
	cid := env.seedSingle(t, alice, bob)
	alicePhone := env.dial(t, alice, "alice-phone", commonv1.Platform_PLATFORM_IOS)
	alicePC := env.dial(t, alice, "alice-pc", commonv1.Platform_PLATFORM_WINDOWS)
	bobClient := env.dial(t, bob, "bob-phone", commonv1.Platform_PLATFORM_IOS)
	dir := t.TempDir()
	phoneRunner := env.runner(t, alicePhone, alice, filepath.Join(dir, "phone.json"), 20, io.Discard)
	pcRunner := env.runner(t, alicePC, alice, filepath.Join(dir, "pc.json"), 20, io.Discard)
	bobRunner := env.runner(t, bobClient, bob, filepath.Join(dir, "bob.json"), 20, io.Discard)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for name, r := range map[string]*runner{"phone": phoneRunner, "pc": pcRunner, "bob": bobRunner} {
		if err := r.syncAll(ctx, cid, true, false); err != nil {
			t.Fatalf("%s 初始同步: %v", name, err)
		}
	}

	if _, err := bobClient.SendText(ctx, cid, "to-both-devices", "multi-1"); err != nil {
		t.Fatalf("Bob 发送消息: %v", err)
	}
	for name, c := range map[string]*client.Client{"phone": alicePhone, "pc": alicePC} {
		ev := m1WaitEvent(t, c, func(ev *eventv1.Event) bool {
			return ev.GetType() == eventv1.EventType_EVENT_MESSAGE_NEW && ev.GetChannelSeq() == 1
		})
		if name == "phone" {
			m1HandleEvent(t, phoneRunner, ev, cid)
		} else {
			m1HandleEvent(t, pcRunner, ev, cid)
		}
	}
	if _, err := alicePhone.MarkRead(ctx, cid, 1); err != nil {
		t.Fatalf("手机端上报已读: %v", err)
	}
	pcRead := m1WaitEvent(t, alicePC, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_CONVERSATION_READ && ev.GetUserSeq() > 0
	})
	m1HandleEvent(t, pcRunner, pcRead, cid)
	if conv, _ := pcRunner.st.Conversation(cid); conv.ReadSeq != 1 || conv.ReadMsgIndex != 1 {
		t.Fatalf("PC 同步后的已读状态 = %+v", conv)
	}
	bobRead := m1WaitEvent(t, bobClient, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_PEER_READ
	})
	if bobRead.GetPeerRead().GetUid() != alice || bobRead.GetPeerRead().GetReadSeq() != 1 {
		t.Fatalf("Bob 收到 peer.read = %+v", bobRead.GetPeerRead())
	}

	if _, err := alicePC.SendText(ctx, cid, "from-pc", "multi-2"); err != nil {
		t.Fatalf("PC 发送消息: %v", err)
	}
	for name, c := range map[string]*client.Client{"phone": alicePhone, "pc": alicePC, "bob": bobClient} {
		ev := m1WaitEvent(t, c, func(ev *eventv1.Event) bool {
			return ev.GetType() == eventv1.EventType_EVENT_MESSAGE_NEW && ev.GetChannelSeq() == 2
		})
		switch name {
		case "phone":
			m1HandleEvent(t, phoneRunner, ev, cid)
		case "pc":
			m1HandleEvent(t, pcRunner, ev, cid)
		case "bob":
			m1HandleEvent(t, bobRunner, ev, cid)
		}
	}
	for name, r := range map[string]*runner{"phone": phoneRunner, "pc": pcRunner, "bob": bobRunner} {
		if conv, _ := r.st.Conversation(cid); conv.LastMsgSeq != 2 {
			t.Fatalf("%s 最后消息 seq = %d, want 2", name, conv.LastMsgSeq)
		}
	}
	env.waitRead(t, cid, alice, 2, 2)
	if conv := env.conversation(t, alicePhone, cid); conv.GetUnreadCount() != 0 || conv.GetPeerReadSeq() != 1 {
		t.Fatalf("Alice 双端发送后的摘要 = unread:%d peer_read:%d", conv.GetUnreadCount(), conv.GetPeerReadSeq())
	}
	if conv := env.conversation(t, bobClient, cid); conv.GetUnreadCount() != 1 {
		t.Fatalf("Bob 收到第二条后的未读 = %d, want 1", conv.GetUnreadCount())
	}
	env.assertMessageCount(t, cid, 2)
}
