package api

import (
	"context"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
)

// RemoteConversationCreator 通过 Logic gRPC 调用 CMD_CREATE_CONVERSATION。
type RemoteConversationCreator struct {
	Caller LogicCaller
}

func (c *RemoteConversationCreator) CreateConversation(ctx context.Context, uid, peerUID string) (*channelv1.Conversation, error) {
	out := &channelv1.Conversation{}
	if err := c.Caller.Call(ctx, uid, "user", framev1.Cmd_CMD_CREATE_CONVERSATION,
		&channelv1.CreateConversationReq{PeerUid: peerUID}, out); err != nil {
		return nil, err
	}
	return out, nil
}

// RemoteGroupCreator 通过 Logic gRPC 调用 CMD_CREATE_GROUP。
type RemoteGroupCreator struct {
	Caller LogicCaller
}

func (c *RemoteGroupCreator) CreateGroup(ctx context.Context, ownerUID string, req *channelv1.CreateGroupReq) (*channelv1.Conversation, error) {
	out := &channelv1.Conversation{}
	if err := c.Caller.Call(ctx, ownerUID, "admin", framev1.Cmd_CMD_CREATE_GROUP, req, out); err != nil {
		return nil, err
	}
	return out, nil
}
