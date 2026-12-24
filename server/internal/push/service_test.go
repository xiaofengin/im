package push

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

type memPushStore struct {
	channels map[string]*sqlcgen.Channel
	groups   map[string][]string
	convs    map[string]sqlcgen.UserConversation // key uid+"\x00"+cid
	users    map[string]sqlcgen.User
	tokens   []sqlcgen.ListPushTokensByUIDsRow
	badges   map[string][]sqlcgen.ListUserBadgeUnreadsRow
}

func (m *memPushStore) GetChannel(_ context.Context, cid string) (sqlcgen.Channel, error) {
	if c := m.channels[cid]; c != nil {
		return *c, nil
	}
	return sqlcgen.Channel{}, sql.ErrNoRows
}

func (m *memPushStore) ListChannelMemberUIDs(_ context.Context, cid string) ([]string, error) {
	return m.groups[cid], nil
}

func (m *memPushStore) GetUserConversation(_ context.Context, arg sqlcgen.GetUserConversationParams) (sqlcgen.UserConversation, error) {
	if c, ok := m.convs[arg.Uid+"\x00"+arg.Cid]; ok {
		return c, nil
	}
	return sqlcgen.UserConversation{}, sql.ErrNoRows
}

func (m *memPushStore) GetUser(_ context.Context, uid string) (sqlcgen.User, error) {
	if u, ok := m.users[uid]; ok {
		return u, nil
	}
	return sqlcgen.User{}, sql.ErrNoRows
}

func (m *memPushStore) ListPushTokensByUIDs(_ context.Context, uids []string) ([]sqlcgen.ListPushTokensByUIDsRow, error) {
	set := map[string]bool{}
	for _, u := range uids {
		set[u] = true
	}
	var out []sqlcgen.ListPushTokensByUIDsRow
	for _, r := range m.tokens {
		if set[r.Uid] {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memPushStore) ListUserBadgeUnreads(_ context.Context, uid string) ([]sqlcgen.ListUserBadgeUnreadsRow, error) {
	return m.badges[uid], nil
}

type fakeInvalidator struct {
	calls []string
}

func (f *fakeInvalidator) InvalidateToken(_ context.Context, provider, token string) (int64, error) {
	f.calls = append(f.calls, provider+":"+token)
	return 1, nil
}

func TestPushServiceDecisionToChannelAndInvalidCleanup(t *testing.T) {
	conf := config.Default()
	conf.Push.MergeWindow = 0 // 测试同步直通不等待合并窗口

	store := &memPushStore{
		channels: map[string]*sqlcgen.Channel{"s:alice:bob": {Cid: "s:alice:bob", Type: 1, Status: 1}},
		convs: map[string]sqlcgen.UserConversation{
			"alice\x00s:alice:bob": {Uid: "alice", Cid: "s:alice:bob", Muted: 0, LeftSeq: 0},
			"carol\x00s:alice:bob": {Uid: "carol", Cid: "s:alice:bob", Muted: 1, LeftSeq: 0}, // 免打扰
		},
		users: map[string]sqlcgen.User{"bob": {Uid: "bob", Nickname: "鲍勃"}, "alice": {Uid: "alice"}},
		tokens: []sqlcgen.ListPushTokensByUIDsRow{
			{Uid: "alice", DeviceID: "d-off", PushProvider: "apns", PushToken: "tok-off"},
			{Uid: "alice", DeviceID: "d-fg", PushProvider: "apns", PushToken: "tok-fg"}, // 前台在线不应推
			{Uid: "alice", DeviceID: "d-bad", PushProvider: "apns", PushToken: "tok-invalid"},
			{Uid: "carol", DeviceID: "d-muted", PushProvider: "apns", PushToken: "tok-muted"},
		},
		badges: map[string][]sqlcgen.ListUserBadgeUnreadsRow{
			"alice": {{MsgCount: 6, ReadMsgIndex: 2}},
			"carol": {{MsgCount: 9, ReadMsgIndex: 0}},
		},
	}
	online := func(_ context.Context, _ string) (map[string]OnlineRoute, error) {
		return map[string]OnlineRoute{
			"d-fg": {Class: "mobile", AppState: "foreground"},
		}, nil
	}

	apnsScript := &scriptedSender{provider: "apns", errs: []error{nil, nil}}
	// 对 token=tok-invalid 单独返回失效错误，其余返回成功
	custom := senderFunc(func(t DevicePushTarget) error {
		apnsScript.targets = append(apnsScript.targets, t)
		if t.Device.Token == "tok-invalid" {
			return &ChannelError{Provider: "apns", Kind: ErrKindInvalidToken, Status: 410, Code: "Unregistered"}
		}
		return nil
	})
	s := custom
	senderMap := map[string]Sender{"apns": s}
	inv := &fakeInvalidator{}
	cfg := config.Default()
	cfg.Push.MergeWindow = 0
	cfg.Push.MaxRetries = 3
	svc, err := NewService(ServiceOptions{
		Provider: staticPushProvider{cfg}, Store: store, Online: online, Tokens: inv,
		Senders: senderMap, Registry: prometheus.NewRegistry(), DisableConsumers: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	ev := textEvent(t, "bob", "hello world")
	ev.Cid = "s:alice:bob"
	if err := svc.HandleChannelEvent(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	// d-off 推送成功 + d-bad 尝试并清理；d-fg 前台在线与 carol 免打扰均不推
	if len(apnsScript.targets) != 2 {
		t.Fatalf("期望投递 2 次（离线 + 待清失效），实际 %d: %+v", len(apnsScript.targets), apnsScript.targets)
	}
	if apnsScript.targets[0].Body != "hello world" || apnsScript.targets[0].Title != "鲍勃" || apnsScript.targets[0].Badge != 4 {
		t.Fatalf("首条目标正文/昵称/角标不符: %+v", apnsScript.targets[0])
	}
	if len(inv.calls) != 1 || inv.calls[0] != "apns:tok-invalid" {
		t.Fatalf("失效 token 清理回调异常: %v", inv.calls)
	}
}

type senderFunc func(DevicePushTarget) error

func (f senderFunc) Provider() string                                 { return "apns" }
func (f senderFunc) Send(_ context.Context, t DevicePushTarget) error { return f(t) }

func TestPushServiceSilentBadgeOnUserReadEvent(t *testing.T) {
	cfg := config.Default()
	cfg.Push.MergeWindow = 0
	store := &memPushStore{
		badges: map[string][]sqlcgen.ListUserBadgeUnreadsRow{"alice": {{MsgCount: 3, ReadMsgIndex: 3}}},
		tokens: []sqlcgen.ListPushTokensByUIDsRow{
			{Uid: "alice", DeviceID: "d1", PushProvider: "apns", PushToken: "tok-apns"},
			{Uid: "alice", DeviceID: "d2", PushProvider: "fcm", PushToken: "tok-fcm"},
			{Uid: "alice", DeviceID: "d3", PushProvider: "xiaomi", PushToken: "tok-mi"},
		},
	}
	var got []DevicePushTarget
	svc, err := NewService(ServiceOptions{
		Provider: staticPushProvider{cfg}, Store: store, DisableConsumers: true,
		Senders: map[string]Sender{
			"apns":   captureSender{provider: "apns", into: &got},
			"fcm":    captureSender{provider: "fcm", into: &got},
			"xiaomi": captureSender{provider: "xiaomi", into: &got},
		},
		Registry: prometheus.NewRegistry(),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	ev := &eventv1.Event{Type: eventv1.EventType_EVENT_CONVERSATION_READ, Cid: "s:alice:bob"}
	if err := svc.HandleUserEvent(context.Background(), "alice", ev); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("静默角标只下发给 APNs/FCM，实际 %d 条", len(got))
	}
	for _, tg := range got {
		if !tg.Silent || tg.Badge != 0 {
			t.Fatalf("已读后静默角标应为 0 且 Silent=true: %+v", tg)
		}
	}
}

type captureSender struct {
	provider string
	into     *[]DevicePushTarget
}

func (c captureSender) Provider() string { return c.provider }
func (c captureSender) Send(_ context.Context, t DevicePushTarget) error {
	*c.into = append(*c.into, t)
	return nil
}

func TestSilentPayloadFormatForAPNsAndFCM(t *testing.T) {
	// FCM Silent：JSON 中不含 notification 键，data.silent=1
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		msg := body["message"].(map[string]any)
		if _, hasNotif := msg["notification"]; hasNotif {
			t.Errorf("FCM silent 不应包含 notification 字段")
		}
		if msg["data"].(map[string]any)["silent"] != "1" {
			t.Errorf("FCM silent 缺少 data.silent=1")
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	fcmSender, _ := NewFCMSender(config.FCMConfig{ProjectID: "p", AccessToken: "t", BaseURL: srv.URL}, srv.Client(), nil)
	if err := fcmSender.Send(context.Background(), DevicePushTarget{Device: DeviceToken{Token: "ft"}, Silent: true, Badge: 2, CID: "c"}); err != nil {
		t.Fatal(err)
	}

	// APNs Silent：aps 含 content-available=1、badge=2 且无 alert 与 sound，push-type=background
	priv, pemStr := testAPNsKey(t)
	_ = priv
	srvA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("apns-push-type") != "background" || r.Header.Get("apns-priority") != "5" {
			t.Errorf("APNs silent 头错误: push-type=%s priority=%s", r.Header.Get("apns-push-type"), r.Header.Get("apns-priority"))
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		aps := body["aps"].(map[string]any)
		if _, ok := aps["alert"]; ok {
			t.Errorf("APNs silent 不应含 alert")
		}
		if aps["content-available"].(float64) != 1 || aps["badge"].(float64) != 2 {
			t.Errorf("APNs silent aps 字段错误: %v", aps)
		}
		w.WriteHeader(200)
	}))
	defer srvA.Close()
	apnsSender, err := NewAPNsSender(config.APNsConfig{KeyID: "k", TeamID: "t", Topic: "b", PrivateKeyPEM: pemStr, BaseURL: srvA.URL}, srvA.Client(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := apnsSender.Send(context.Background(), DevicePushTarget{Device: DeviceToken{Token: "at"}, Silent: true, Badge: 2, CID: "c"}); err != nil {
		t.Fatal(err)
	}
}
