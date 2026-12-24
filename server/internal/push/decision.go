package push

import (
	"encoding/json"
	"strings"

	"google.golang.org/protobuf/proto"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
)

// PrivacyMode 推送正文隐私模式。
type PrivacyMode string

const (
	PrivacyFull     PrivacyMode = "full"         // 展示正文摘要
	PrivacyHideBody PrivacyMode = "hide_content" // 不显示正文，只提示有新消息
)

const (
	AppStateBackground = "background"
	AppStateForeground = "foreground"
)

// DeviceToken 是一条设备推送 token 记录。
type DeviceToken struct {
	UID         string
	DeviceID    string
	Platform    int8
	DeviceClass string
	Provider    string
	Token       string
}

// OnlineRoute 是推送决策需要的在线路由摘要（按 device_id 索引）。
type OnlineRoute struct {
	Class    string
	Platform int32
	AppState string
}

// RecipientSettings 是收件人在某会话中的设置与隐私偏好。
type RecipientSettings struct {
	UID     string
	Muted   bool
	LeftSeq uint64
	Privacy string // 用户级隐私覆盖："full" / "hide_content"，空表示跟随全局
	Extra   string // 用户 extra JSON（兼容 push_privacy / hide_push_content 字段）
}

// DevicePushTarget 一条需要下发的离线推送目标。
type DevicePushTarget struct {
	Device      DeviceToken
	Title       string
	Body        string
	CID         string
	Seq         uint64
	Idx         uint64
	Badge       int64
	CollapseID  string
	HideContent bool
	// Silent 为 true 时表示纯角标刷新（无 alert 弹窗、无声音），仅 APNs/FCM 下发。
	Silent bool
}

// ResolvePrivacyMode 计算收件人最终隐私模式：用户显式设置 / extra JSON 覆盖优先于全局模式。
func ResolvePrivacyMode(globalMode string, s RecipientSettings) PrivacyMode {
	switch strings.ToLower(strings.TrimSpace(s.Privacy)) {
	case "hide_content", "hide":
		return PrivacyHideBody
	case "full":
		return PrivacyFull
	}
	if s.Extra != "" {
		var extra map[string]any
		if err := json.Unmarshal([]byte(s.Extra), &extra); err == nil {
			if hide, ok := extra["hide_push_content"].(bool); ok && hide {
				return PrivacyHideBody
			}
			if p, ok := extra["push_privacy"].(string); ok {
				switch strings.ToLower(strings.TrimSpace(p)) {
				case "hide_content", "hide":
					return PrivacyHideBody
				case "full":
					return PrivacyFull
				}
			}
		}
	}
	if strings.ToLower(strings.TrimSpace(globalMode)) == string(PrivacyHideBody) {
		return PrivacyHideBody
	}
	return PrivacyFull
}

// MessageBodySummary 按消息类型生成通知正文摘要（不含隐私判断）。
func MessageBodySummary(msg *messagev1.Message) (string, bool) {
	if msg == nil || msg.Status != messagev1.MsgStatus_MSG_STATUS_NORMAL {
		return "", false
	}
	switch msg.Type {
	case messagev1.MsgType_MSG_TEXT:
		var tc messagev1.TextContent
		if proto.Unmarshal(msg.Content, &tc) != nil {
			return "[消息]", true
		}
		return truncateRunes(tc.Text, 120), true
	case messagev1.MsgType_MSG_IMAGE:
		return "[图片]", true
	case messagev1.MsgType_MSG_VOICE:
		return "[语音]", true
	case messagev1.MsgType_MSG_VIDEO:
		return "[视频]", true
	case messagev1.MsgType_MSG_FILE:
		var fc messagev1.FileContent
		if proto.Unmarshal(msg.Content, &fc) == nil && fc.Name != "" {
			return truncateRunes("[文件] "+fc.Name, 120), true
		}
		return "[文件]", true
	case messagev1.MsgType_MSG_SYSTEM:
		var sc messagev1.SystemNoticeContent
		if proto.Unmarshal(msg.Content, &sc) == nil && sc.Text != "" {
			return truncateRunes(sc.Text, 120), true
		}
		return "[系统通知]", true
	case messagev1.MsgType_MSG_CUSTOM:
		return "[自定义消息]", true
	default:
		// MSG_COMMAND 等指令消息不触发离线厂商通知，由在线通道透传
		return "", false
	}
}

func truncateRunes(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) == 0 {
		return "[消息]"
	}
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max]) + "…"
}

// RecipientShouldReceive 判断事件是否对某收件人产生离线通知（未判断设备在线状态）：
// 仅 EVENT_MESSAGE_NEW、收件人未退会、未开启会话免打扰、非本人发送、消息类型可推送。
func RecipientShouldReceive(ev *eventv1.Event, uid string, conv RecipientSettings) (*messagev1.Message, bool) {
	if ev == nil || ev.Type != eventv1.EventType_EVENT_MESSAGE_NEW || uid == "" {
		return nil, false
	}
	msg := ev.GetMessageNew()
	if msg == nil || msg.Status != messagev1.MsgStatus_MSG_STATUS_NORMAL {
		return nil, false
	}
	if msg.SenderUid == uid || conv.LeftSeq != 0 || conv.Muted {
		return nil, false
	}
	_, ok := MessageBodySummary(msg)
	if !ok {
		return nil, false
	}
	return msg, true
}

// ShouldPushToDevice 判断具体设备是否应走厂商离线推送：
// - 设备不在线（Redis 路由中不存在该 device_id）→ 推送；
// - 移动设备在线且 App 处于后台（含 iOS 后台保活 WS 期间）→ 推送；
// - 移动设备前台在线 → 默认不推（foregroundPush=true 时也推）；
// - 非移动端设备在线 → 不推该设备的移动厂商通道。
func ShouldPushToDevice(device DeviceToken, online map[string]OnlineRoute, foregroundPush bool) bool {
	route, isOnline := online[device.DeviceID]
	if !isOnline {
		return true
	}
	if route.Class != "" && route.Class != "mobile" {
		return false
	}
	if route.AppState == AppStateBackground {
		return true
	}
	return foregroundPush
}

// BuildDeviceTargets 为一个收件人过滤出应推送的设备并生成标题/正文（隐私模式不显示正文）。
func BuildDeviceTargets(
	ev *eventv1.Event,
	senderName, channelName string,
	globalPrivacy string,
	conv RecipientSettings,
	devices []DeviceToken,
	online map[string]OnlineRoute,
	foregroundPush bool,
	badge int64,
) []DevicePushTarget {
	msg, ok := RecipientShouldReceive(ev, conv.UID, conv)
	if !ok {
		return nil
	}
	summary, _ := MessageBodySummary(msg)
	privacy := ResolvePrivacyMode(globalPrivacy, conv)
	hide := privacy == PrivacyHideBody

	title := strings.TrimSpace(senderName)
	if channelName != "" {
		title = strings.TrimSpace(channelName)
	}
	if title == "" {
		title = "新消息"
	}
	body := summary
	if hide {
		body = "你收到一条新消息"
	}

	out := make([]DevicePushTarget, 0, len(devices))
	for _, d := range devices {
		if d.Token == "" || d.Provider == "" || !ShouldPushToDevice(d, online, foregroundPush) {
			continue
		}
		out = append(out, DevicePushTarget{
			Device:      d,
			Title:       title,
			Body:        body,
			CID:         ev.Cid,
			Seq:         ev.ChannelSeq,
			Idx:         ev.MsgIndex,
			Badge:       badge,
			CollapseID:  ev.Cid,
			HideContent: hide,
		})
	}
	return out
}
