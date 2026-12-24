package push

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
)

func textEvent(t *testing.T, sender string, text string) *eventv1.Event {
	t.Helper()
	content, err := proto.Marshal(&messagev1.TextContent{Text: text})
	if err != nil {
		t.Fatal(err)
	}
	return &eventv1.Event{
		Type: eventv1.EventType_EVENT_MESSAGE_NEW, Cid: "s:alice:bob", ChannelSeq: 7, MsgIndex: 7,
		Payload: &eventv1.Event_MessageNew{MessageNew: &messagev1.Message{
			Cid: "s:alice:bob", Seq: 7, MsgIndex: 7, SenderUid: sender, Type: messagev1.MsgType_MSG_TEXT,
			Content: content, Status: messagev1.MsgStatus_MSG_STATUS_NORMAL,
		}},
	}
}

func TestRecipientShouldReceiveMuteAndSelf(t *testing.T) {
	ev := textEvent(t, "bob", "hello offline push")
	if _, ok := RecipientShouldReceive(ev, "bob", RecipientSettings{UID: "bob"}); ok {
		t.Fatal("发送者本人不应收到推送")
	}
	if _, ok := RecipientShouldReceive(ev, "alice", RecipientSettings{UID: "alice", Muted: true}); ok {
		t.Fatal("免打扰会话不应触发推送")
	}
	if _, ok := RecipientShouldReceive(ev, "alice", RecipientSettings{UID: "alice", LeftSeq: 5}); ok {
		t.Fatal("已退会成员不应收到推送")
	}
	edited := textEvent(t, "bob", "edit")
	edited.Type = eventv1.EventType_EVENT_MESSAGE_EDITED
	if _, ok := RecipientShouldReceive(edited, "alice", RecipientSettings{UID: "alice"}); ok {
		t.Fatal("非新消息事件不应走新消息离线推送")
	}
}

func TestShouldPushToDeviceOnlineOfflineAndIOSBackground(t *testing.T) {
	device := DeviceToken{DeviceID: "d1", Provider: "apns", Token: "t", DeviceClass: "mobile"}

	// 完全离线（无 Redis 路由）→ 推送
	if !ShouldPushToDevice(device, map[string]OnlineRoute{}, false) {
		t.Fatal("离线设备应推送")
	}
	// iOS 在线但 App 在后台（路由仍保活）→ 推送
	bgOnline := map[string]OnlineRoute{"d1": {Class: "mobile", AppState: AppStateBackground}}
	if !ShouldPushToDevice(device, bgOnline, false) {
		t.Fatal("App 后台在线的移动设备（含 iOS 后台）应推送")
	}
	// 前台在线 → 默认不推；foregroundPush=true 时推
	fgOnline := map[string]OnlineRoute{"d1": {Class: "mobile", AppState: AppStateForeground}}
	if ShouldPushToDevice(device, fgOnline, false) {
		t.Fatal("前台在线默认不应推送")
	}
	if !ShouldPushToDevice(device, fgOnline, true) {
		t.Fatal("foregroundPush=true 时前台在线也应推送")
	}
	// 兼容未上报 AppState 的旧路由（空字符串视为前台）
	emptyState := map[string]OnlineRoute{"d1": {Class: "mobile"}}
	if ShouldPushToDevice(device, emptyState, false) {
		t.Fatal("空 AppState 应按前台处理")
	}
}

func TestPrivacyModeAndSummary(t *testing.T) {
	ev := textEvent(t, "bob", "机密合同密码 123456")
	devices := []DeviceToken{{DeviceID: "d-apns", Provider: "apns", Token: "tok1", DeviceClass: "mobile"}}

	targets := BuildDeviceTargets(ev, "Bob", "", "full", RecipientSettings{UID: "alice"}, devices, map[string]OnlineRoute{}, false, 5)
	if len(targets) != 1 || targets[0].Title != "Bob" || !strings.Contains(targets[0].Body, "机密合同密码") || targets[0].CollapseID != "s:alice:bob" || targets[0].Badge != 5 {
		t.Fatalf("full 模式标题正文异常: %+v", targets)
	}

	hideTargets := BuildDeviceTargets(ev, "Bob", "", "hide_content", RecipientSettings{UID: "alice"}, devices, map[string]OnlineRoute{}, false, 5)
	if len(hideTargets) != 1 || strings.Contains(hideTargets[0].Body, "机密") || !hideTargets[0].HideContent {
		t.Fatalf("全局隐私模式应隐藏正文: %+v", hideTargets)
	}

	// 用户级覆盖：全局 hide_content 但用户隐私设为 full → 显示摘要
	override := BuildDeviceTargets(ev, "Bob", "群A", "hide_content", RecipientSettings{UID: "alice", Privacy: "full"}, devices, map[string]OnlineRoute{}, false, 5)
	if len(override) != 1 || override[0].Title != "群A" || !strings.Contains(override[0].Body, "机密") {
		t.Fatalf("用户隐私覆盖未生效: %+v", override)
	}
	// extra JSON 覆盖
	extraTarget := BuildDeviceTargets(ev, "Bob", "", "full", RecipientSettings{UID: "alice", Extra: `{"hide_push_content":true}`}, devices, map[string]OnlineRoute{}, false, 5)
	if len(extraTarget) != 1 || strings.Contains(extraTarget[0].Body, "机密") {
		t.Fatalf("extra JSON 隐私覆盖未生效: %+v", extraTarget)
	}
}

func TestMessageBodySummaryTypes(t *testing.T) {
	img, _ := proto.Marshal(&messagev1.ImageContent{Url: "https://x/a.jpg"})
	file, _ := proto.Marshal(&messagev1.FileContent{Name: "合同.pdf"})
	cases := []struct {
		typ  messagev1.MsgType
		data []byte
		want string
		ok   bool
	}{
		{messagev1.MsgType_MSG_IMAGE, img, "[图片]", true},
		{messagev1.MsgType_MSG_FILE, file, "[文件] 合同.pdf", true},
		{messagev1.MsgType_MSG_COMMAND, []byte{}, "", false},
	}
	for _, tc := range cases {
		s, ok := MessageBodySummary(&messagev1.Message{Type: tc.typ, Content: tc.data, Status: messagev1.MsgStatus_MSG_STATUS_NORMAL})
		if s != tc.want || ok != tc.ok {
			t.Fatalf("type=%v summary=%q ok=%v want %q/%v", tc.typ, s, ok, tc.want, tc.ok)
		}
	}
}
