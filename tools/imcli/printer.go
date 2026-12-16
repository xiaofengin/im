package main

import (
	"encoding/json"
	"fmt"
	"io"
	"sync"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
)

// printer 统一输出人类可读文本或 protojson JSON 行，并发安全。
type printer struct {
	mu   sync.Mutex
	w    io.Writer
	json bool
}

func newPrinter(w io.Writer, jsonOut bool) *printer {
	return &printer{w: w, json: jsonOut}
}

func (p *printer) protoLine(m proto.Message, human func() string) {
	if p == nil || p.w == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.json {
		b, err := protojson.MarshalOptions{EmitUnpopulated: false}.Marshal(m)
		if err != nil {
			fmt.Fprintf(p.w, `{"error":%q}`+"\n", err.Error())
			return
		}
		fmt.Fprintln(p.w, string(b))
		return
	}
	fmt.Fprintln(p.w, human())
}

func (p *printer) jsonLine(v any, human func() string) {
	if p == nil || p.w == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.json {
		b, err := json.Marshal(v)
		if err != nil {
			fmt.Fprintf(p.w, `{"error":%q}`+"\n", err.Error())
			return
		}
		fmt.Fprintln(p.w, string(b))
		return
	}
	fmt.Fprintln(p.w, human())
}

func eventName(t eventv1.EventType) string {
	switch t {
	case eventv1.EventType_EVENT_MESSAGE_NEW:
		return "message.new"
	case eventv1.EventType_EVENT_MESSAGE_EDITED:
		return "message.edited"
	case eventv1.EventType_EVENT_MESSAGE_RECALLED:
		return "message.recalled"
	case eventv1.EventType_EVENT_MESSAGE_DELETED:
		return "message.deleted"
	case eventv1.EventType_EVENT_CHANNEL_CREATED:
		return "channel.created"
	case eventv1.EventType_EVENT_CHANNEL_UPDATED:
		return "channel.updated"
	case eventv1.EventType_EVENT_CHANNEL_OWNER_TRANSFERRED:
		return "channel.owner_transferred"
	case eventv1.EventType_EVENT_CHANNEL_DISMISSED:
		return "channel.dismissed"
	case eventv1.EventType_EVENT_MEMBER_ADDED:
		return "member.added"
	case eventv1.EventType_EVENT_MEMBER_REMOVED:
		return "member.removed"
	case eventv1.EventType_EVENT_MEMBER_UPDATED:
		return "member.updated"
	case eventv1.EventType_EVENT_CONVERSATION_READ:
		return "conversation.read"
	case eventv1.EventType_EVENT_CONVERSATION_SETTINGS:
		return "conversation.settings"
	case eventv1.EventType_EVENT_CONVERSATION_CLEARED:
		return "conversation.cleared"
	case eventv1.EventType_EVENT_CONVERSATION_LEFT:
		return "conversation.left"
	case eventv1.EventType_EVENT_MESSAGE_HIDDEN:
		return "message.hidden"
	case eventv1.EventType_EVENT_USER_PROFILE_UPDATED:
		return "user.profile_updated"
	case eventv1.EventType_EVENT_PEER_READ:
		return "peer.read"
	case eventv1.EventType_EVENT_CHANNEL_NOTIFY:
		return "channel.notify"
	case eventv1.EventType_EVENT_CUSTOM_SIGNAL:
		return "custom.signal"
	default:
		return t.String()
	}
}

func messageSummary(m *messagev1.Message) string {
	if m == nil {
		return "<nil>"
	}
	text := ""
	if m.GetType() == messagev1.MsgType_MSG_TEXT {
		var tc messagev1.TextContent
		if err := proto.Unmarshal(m.GetContent(), &tc); err == nil {
			text = tc.GetText()
		}
	}
	return fmt.Sprintf("cid=%s seq=%d msg_index=%d sender=%s msg_id=%d client_msg_id=%s type=%s status=%s text=%q",
		m.GetCid(), m.GetSeq(), m.GetMsgIndex(), m.GetSenderUid(), m.GetMsgId(),
		m.GetClientMsgId(), m.GetType().String(), m.GetStatus().String(), text)
}

func (p *printer) Event(ev *eventv1.Event) {
	if ev == nil {
		return
	}
	p.protoLine(ev, func() string {
		name := eventName(ev.GetType())
		switch pl := ev.GetPayload().(type) {
		case *eventv1.Event_MessageNew:
			return fmt.Sprintf("[event] %s %s channel_seq=%d user_seq=%d created_at=%d",
				name, messageSummary(pl.MessageNew), ev.GetChannelSeq(), ev.GetUserSeq(), ev.GetCreatedAt())
		case *eventv1.Event_ConversationRead:
			cr := pl.ConversationRead
			return fmt.Sprintf("[event] %s cid=%s read_seq=%d read_msg_index=%d user_seq=%d created_at=%d",
				name, cr.GetCid(), cr.GetReadSeq(), cr.GetReadMsgIndex(), ev.GetUserSeq(), ev.GetCreatedAt())
		case *eventv1.Event_ConversationSettings:
			cs := pl.ConversationSettings
			return fmt.Sprintf("[event] %s cid=%s pinned=%v pinned_at=%d muted=%v user_seq=%d created_at=%d",
				name, cs.GetCid(), cs.GetPinned(), cs.GetPinnedAt(), cs.GetMuted(), ev.GetUserSeq(), ev.GetCreatedAt())
		case *eventv1.Event_PeerRead:
			pr := pl.PeerRead
			return fmt.Sprintf("[event] %s cid=%s uid=%s read_seq=%d created_at=%d",
				name, pr.GetCid(), pr.GetUid(), pr.GetReadSeq(), ev.GetCreatedAt())
		default:
			return fmt.Sprintf("[event] %s cid=%s channel_seq=%d user_seq=%d msg_index=%d operator=%s created_at=%d payload=%s",
				name, ev.GetCid(), ev.GetChannelSeq(), ev.GetUserSeq(), ev.GetMsgIndex(),
				ev.GetOperatorUid(), ev.GetCreatedAt(), fmt.Sprintf("%v", ev.GetPayload()))
		}
	})
}

func (p *printer) SendAck(resp *messagev1.SendMsgResp) {
	if resp == nil {
		return
	}
	p.protoLine(resp, func() string {
		return fmt.Sprintf("ACK cid=%s seq=%d msg_id=%d created_at=%d client_msg_id=%s",
			resp.GetCid(), resp.GetSeq(), resp.GetMsgId(), resp.GetCreatedAt(), resp.GetClientMsgId())
	})
}

func (p *printer) MarkReadAck(resp *messagev1.MarkReadResp) {
	if resp == nil {
		return
	}
	p.protoLine(resp, func() string {
		return fmt.Sprintf("MARK_READ cid=%s read_seq=%d", resp.GetCid(), resp.GetReadSeq())
	})
}

func (p *printer) Conversation(c *channelv1.Conversation) {
	if c == nil {
		return
	}
	p.protoLine(c, func() string {
		last := ""
		if lm := c.GetLastMsg(); lm != nil {
			last = " " + messageSummary(lm)
		}
		return fmt.Sprintf("CONV cid=%s type=%s unread=%d read_seq=%d read_msg_index=%d peer_read_seq=%d max_seq=%d start_seq=%d pinned=%v muted=%v member_count=%d status=%d%s",
			c.GetCid(), c.GetType().String(), c.GetUnreadCount(), c.GetReadSeq(), c.GetReadMsgIndex(),
			c.GetPeerReadSeq(), c.GetMaxSeq(), c.GetStartSeq(), c.GetPinned(), c.GetMuted(),
			c.GetMemberCount(), c.GetStatus(), last)
	})
}

func (p *printer) Auth(resp *framev1.AuthResp) {
	if resp == nil {
		return
	}
	p.protoLine(resp, func() string {
		return fmt.Sprintf("AUTH_OK uid=%s user_seq=%d server_time=%d heartbeat_sec=%d",
			resp.GetUid(), resp.GetUserSeq(), resp.GetServerTime(), resp.GetHeartbeatSec())
	})
}

func (p *printer) Kick(k *framev1.KickNotify) {
	if k == nil {
		return
	}
	p.protoLine(k, func() string {
		return fmt.Sprintf("KICK reason=%d by_platform=%s by_device=%s at=%d",
			k.GetReason(), k.GetByPlatform().String(), k.GetByDeviceName(), k.GetAt())
	})
}

func (p *printer) Info(msg string, kv ...any) {
	if p == nil || p.w == nil {
		return
	}
	if p.json {
		obj := map[string]any{"info": msg}
		for i := 0; i+1 < len(kv); i += 2 {
			if k, ok := kv[i].(string); ok {
				obj[k] = kv[i+1]
			}
		}
		p.jsonLine(obj, func() string { return msg })
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	fmt.Fprint(p.w, msg)
	for i := 0; i+1 < len(kv); i += 2 {
		fmt.Fprintf(p.w, " %v=%v", kv[i], kv[i+1])
	}
	fmt.Fprintln(p.w)
}
