// Package protocol_test 锁定协议契约。
//
// 这些编号一旦发布就不能改（见 docs/PLAN.md §15 编码规范第 7 条、
// docs/design/protocol.md §12）。测试在这里显式列出期望值，
// 任何无意的重新编号或删除都会让 CI 失败，必须同步改测试并在
// 评审中说明。
package protocol_test

import (
	"testing"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
)

// TestCmdNumbers 校验命令号与 docs/design/protocol.md §4 一致。
func TestCmdNumbers(t *testing.T) {
	want := map[framev1.Cmd]int32{
		// 1xx 连接
		framev1.Cmd_CMD_AUTH:          100,
		framev1.Cmd_CMD_PING:          101,
		framev1.Cmd_CMD_KICK:          103,
		framev1.Cmd_CMD_LOGOUT:        104,
		framev1.Cmd_CMD_REFRESH_TOKEN: 105,
		// 2xx 消息
		framev1.Cmd_CMD_SEND_MSG:      200,
		framev1.Cmd_CMD_EDIT_MSG:      201,
		framev1.Cmd_CMD_RECALL_MSG:    202,
		framev1.Cmd_CMD_DELETE_MSG:    203,
		framev1.Cmd_CMD_CLEAR_HISTORY: 204,
		framev1.Cmd_CMD_MARK_READ:     205,
		// 3xx 同步
		framev1.Cmd_CMD_SYNC_USER_EVENTS:    300,
		framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS: 301,
		framev1.Cmd_CMD_SYNC_CONVERSATIONS:  302,
		framev1.Cmd_CMD_GET_CONVERSATION:    303,
		framev1.Cmd_CMD_GET_MESSAGES:        304,
		framev1.Cmd_CMD_GET_READ_RECEIPT:    305,
		// 4xx 推送
		framev1.Cmd_CMD_EVENT_PUSH: 400,
		// 5xx 会话与群组
		framev1.Cmd_CMD_SET_CONV_SETTINGS:   500,
		framev1.Cmd_CMD_CREATE_CONVERSATION: 501,
		framev1.Cmd_CMD_CREATE_GROUP:        510,
		framev1.Cmd_CMD_UPDATE_GROUP:        511,
		framev1.Cmd_CMD_DISMISS_GROUP:       512,
		framev1.Cmd_CMD_TRANSFER_GROUP:      513,
		framev1.Cmd_CMD_ADD_MEMBERS:         514,
		framev1.Cmd_CMD_REMOVE_MEMBERS:      515,
		framev1.Cmd_CMD_QUIT_GROUP:          516,
		framev1.Cmd_CMD_SET_MEMBER_ROLE:     517,
		framev1.Cmd_CMD_MUTE_MEMBER:         518,
		framev1.Cmd_CMD_MUTE_ALL:            519,
		framev1.Cmd_CMD_GET_GROUP:           520,
		framev1.Cmd_CMD_GET_MEMBERS:         521,
		// 7xx 用户
		framev1.Cmd_CMD_GET_USERS:       700,
		framev1.Cmd_CMD_UPDATE_PROFILE:  701,
		framev1.Cmd_CMD_GET_SETTINGS:    702,
		framev1.Cmd_CMD_UPDATE_SETTINGS: 703,
		framev1.Cmd_CMD_SET_PUSH_TOKEN:  704,
		framev1.Cmd_CMD_GET_UPLOAD_URL:  705,
		// 8xx 管理
		framev1.Cmd_CMD_ADMIN_DISABLE_USER: 800,
		framev1.Cmd_CMD_ADMIN_ENABLE_USER:  801,
		framev1.Cmd_CMD_ADMIN_KICK_USER:    802,
		framev1.Cmd_CMD_ADMIN_SEND_NOTICE:  803,
		// 9xx 自定义信令
		framev1.Cmd_CMD_CUSTOM_SIGNAL: 900,
	}

	for cmd, num := range want {
		if int32(cmd) != num {
			t.Errorf("%s = %d, want %d", cmd, int32(cmd), num)
		}
	}

	// 反向检查：每个已定义命令都在表里（新增命令必须同步更新本测试）。
	for _, cmd := range framev1.Cmd_name {
		c := framev1.Cmd(framev1.Cmd_value[cmd])
		if c == framev1.Cmd_CMD_UNSPECIFIED {
			continue
		}
		if _, ok := want[c]; !ok {
			t.Errorf("命令 %s(%d) 未在契约测试中登记，新增命令请同步更新协议文档与本测试", cmd, int32(c))
		}
	}
}

// TestEventNumbers 校验事件码与 protocol.md §5.2 一致。
func TestEventNumbers(t *testing.T) {
	want := map[eventv1.EventType]int32{
		// 会话事件
		eventv1.EventType_EVENT_MESSAGE_NEW:               101,
		eventv1.EventType_EVENT_MESSAGE_EDITED:            102,
		eventv1.EventType_EVENT_MESSAGE_RECALLED:          103,
		eventv1.EventType_EVENT_MESSAGE_DELETED:           104,
		eventv1.EventType_EVENT_CHANNEL_CREATED:           110,
		eventv1.EventType_EVENT_CHANNEL_UPDATED:           111,
		eventv1.EventType_EVENT_CHANNEL_OWNER_TRANSFERRED: 112,
		eventv1.EventType_EVENT_CHANNEL_DISMISSED:         113,
		eventv1.EventType_EVENT_MEMBER_ADDED:              120,
		eventv1.EventType_EVENT_MEMBER_REMOVED:            121,
		eventv1.EventType_EVENT_MEMBER_UPDATED:            122,
		// 用户事件
		eventv1.EventType_EVENT_CONVERSATION_READ:     201,
		eventv1.EventType_EVENT_CONVERSATION_SETTINGS: 202,
		eventv1.EventType_EVENT_CONVERSATION_CLEARED:  203,
		eventv1.EventType_EVENT_CONVERSATION_LEFT:     204,
		eventv1.EventType_EVENT_MESSAGE_HIDDEN:        205,
		eventv1.EventType_EVENT_USER_PROFILE_UPDATED:  230,
		// 瞬时事件
		eventv1.EventType_EVENT_PEER_READ:      301,
		eventv1.EventType_EVENT_CHANNEL_NOTIFY: 302,
		eventv1.EventType_EVENT_CUSTOM_SIGNAL:  303,
	}
	for et, num := range want {
		if int32(et) != num {
			t.Errorf("%s = %d, want %d", et, int32(et), num)
		}
	}
	for _, name := range eventv1.EventType_name {
		et := eventv1.EventType(eventv1.EventType_value[name])
		if et == eventv1.EventType_EVENT_TYPE_UNSPECIFIED {
			continue
		}
		if _, ok := want[et]; !ok {
			t.Errorf("事件 %s(%d) 未在契约测试中登记", name, int32(et))
		}
	}
}

// TestEventPayloadCoversAllTypes 校验每个事件类型都有对应的 oneof 载荷，
// 避免新增事件却忘了加 payload。
func TestEventPayloadCoversAllTypes(t *testing.T) {
	ev := &eventv1.Event{}
	oneof := ev.ProtoReflect().Descriptor().Oneofs().ByName("payload")
	if oneof == nil {
		t.Fatal("Event 缺少 payload oneof")
	}

	// oneof 字段号必须等于事件类型码，这样映射是无状态的。
	covered := make(map[int32]bool)
	fields := oneof.Fields()
	for i := 0; i < fields.Len(); i++ {
		covered[int32(fields.Get(i).Number())] = true
	}

	for num, name := range eventv1.EventType_name {
		if num == 0 {
			continue
		}
		if !covered[num] {
			t.Errorf("事件 %s(%d) 在 Event.payload 中没有对应字段", name, num)
		}
	}
}

// TestErrorCodes 校验错误码数值。
func TestErrorCodes(t *testing.T) {
	want := map[commonv1.Code]int32{
		commonv1.Code_CODE_UNSPECIFIED:           0,
		commonv1.Code_CODE_INTERNAL_ERROR:        10001,
		commonv1.Code_CODE_INVALID_PARAM:         10002,
		commonv1.Code_CODE_RATE_LIMITED:          10003,
		commonv1.Code_CODE_TIMEOUT:               10004,
		commonv1.Code_CODE_UNSUPPORTED_CMD:       10005,
		commonv1.Code_CODE_BUSY:                  10006,
		commonv1.Code_CODE_TOKEN_INVALID:         11001,
		commonv1.Code_CODE_TOKEN_EXPIRED:         11002,
		commonv1.Code_CODE_ACCOUNT_DISABLED:      11003,
		commonv1.Code_CODE_SDK_TOO_OLD:           11004,
		commonv1.Code_CODE_UNAUTHENTICATED:       11005,
		commonv1.Code_CODE_DEVICE_LIMIT:          11006,
		commonv1.Code_CODE_MSG_NOT_FOUND:         20001,
		commonv1.Code_CODE_MSG_INVALID:           20002,
		commonv1.Code_CODE_RECALL_WINDOW_EXPIRED: 20003,
		commonv1.Code_CODE_EDIT_WINDOW_EXPIRED:   20004,
		commonv1.Code_CODE_MSG_FORBIDDEN:         20005,
		commonv1.Code_CODE_MSG_TYPE_NOT_EDITABLE: 20006,
		commonv1.Code_CODE_MSG_GONE:              20007,
		commonv1.Code_CODE_CONV_NOT_FOUND:        30001,
		commonv1.Code_CODE_NOT_MEMBER:            30002,
		commonv1.Code_CODE_GROUP_DISMISSED:       30003,
		commonv1.Code_CODE_GROUP_FULL:            30004,
		commonv1.Code_CODE_YOU_ARE_MUTED:         30005,
		commonv1.Code_CODE_GROUP_MUTED:           30006,
		commonv1.Code_CODE_NO_ADMIN_ROLE:         30007,
		commonv1.Code_CODE_ALREADY_MEMBER:        30008,
		commonv1.Code_CODE_OWNER_CANNOT_QUIT:     30009,
		commonv1.Code_CODE_CANNOT_SELF:           30010,
		commonv1.Code_CODE_USER_NOT_FOUND:        30011,
		commonv1.Code_CODE_CONTENT_VIOLATION:     50001,
		commonv1.Code_CODE_ADMIN_REQUIRED:        60001,
	}
	for c, num := range want {
		if int32(c) != num {
			t.Errorf("%s = %d, want %d", c, int32(c), num)
		}
	}
}

// TestCloseCodes 校验关闭码。
func TestCloseCodes(t *testing.T) {
	want := map[commonv1.CloseCode]int32{
		commonv1.CloseCode_CLOSE_NORMAL:         1000,
		commonv1.CloseCode_CLOSE_GOING_AWAY:     1001,
		commonv1.CloseCode_CLOSE_ABNORMAL:       1006,
		commonv1.CloseCode_CLOSE_TOKEN_EXPIRED:  4001,
		commonv1.CloseCode_CLOSE_KICKED:         4002,
		commonv1.CloseCode_CLOSE_BANNED:         4003,
		commonv1.CloseCode_CLOSE_SDK_TOO_OLD:    4004,
		commonv1.CloseCode_CLOSE_REPLACED:       4005,
		commonv1.CloseCode_CLOSE_AUTH_TIMEOUT:   4006,
		commonv1.CloseCode_CLOSE_PROTOCOL_ERROR: 4007,
		commonv1.CloseCode_CLOSE_OVERLOADED:     4010,
		commonv1.CloseCode_CLOSE_MIGRATING:      4011,
	}
	for c, num := range want {
		if int32(c) != num {
			t.Errorf("%s = %d, want %d", c, int32(c), num)
		}
	}
}

// TestReservedRanges 校验已废弃的编号区间没有被重新分配。
func TestReservedRanges(t *testing.T) {
	// 600–699：原好友关系命令，废弃不复用。
	for num, name := range framev1.Cmd_name {
		if num >= 600 && num <= 699 {
			t.Errorf("命令 %s(%d) 落在废弃区间 600–699", name, num)
		}
	}
	// 40xxx：原好友关系错误码，废弃不复用。
	for num, name := range commonv1.Code_name {
		if num >= 40000 && num <= 49999 {
			t.Errorf("错误码 %s(%d) 落在废弃区间 40xxx", name, num)
		}
	}
}
