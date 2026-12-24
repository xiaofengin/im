package api

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	internalv1 "github.com/xiaofeng/im/server/gen/proto/im/rpc/v1"
	"github.com/xiaofeng/im/server/pkg/errs"
)

type fakeLogicGRPC struct {
	internalv1.UnimplementedGatewayServer

	mu   sync.Mutex
	seen []*internalv1.UplinkFrame
}

func (f *fakeLogicGRPC) Uplink(stream internalv1.Gateway_UplinkServer) error {
	for {
		uf, err := stream.Recv()
		if err != nil {
			return nil
		}
		f.mu.Lock()
		f.seen = append(f.seen, uf)
		f.mu.Unlock()
		df := &internalv1.DownlinkFrame{ReqId: uf.GetReqId(), ConnId: uf.GetConnId(), Cmd: uf.GetCmd()}
		if uf.GetCmd() == uint32(framev1.Cmd_CMD_CREATE_CONVERSATION) {
			out, _ := proto.Marshal(&channelv1.Conversation{Cid: "s:u1:u2"})
			df.Body = out
		} else {
			df.Code = int32(commonv1.Code_CODE_CONV_NOT_FOUND)
			df.Msg = "会话不存在"
		}
		if err := stream.Send(df); err != nil {
			return err
		}
	}
}

func startFakeLogicGRPC(t *testing.T) (*fakeLogicGRPC, string) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	impl := &fakeLogicGRPC{}
	gs := grpc.NewServer()
	internalv1.RegisterGatewayServer(gs, impl)
	go func() { _ = gs.Serve(lis) }()
	t.Cleanup(gs.Stop)
	return impl, lis.Addr().String()
}

func TestLogicClientCall(t *testing.T) {
	impl, addr := startFakeLogicGRPC(t)
	lc := NewLogicClient(LogicClientOptions{Addrs: []string{addr}})
	defer lc.Close()

	out := &channelv1.Conversation{}
	if err := lc.Call(context.Background(), "u1", "user", framev1.Cmd_CMD_CREATE_CONVERSATION,
		&channelv1.CreateConversationReq{PeerUid: "u2"}, out); err != nil {
		t.Fatal(err)
	}
	if out.GetCid() != "s:u1:u2" {
		t.Fatalf("cid = %s", out.GetCid())
	}
	impl.mu.Lock()
	if len(impl.seen) != 1 || impl.seen[0].GetRole() != "user" || impl.seen[0].GetConnId() == "" {
		t.Fatalf("Logic 收到的帧 = %+v", impl.seen)
	}
	impl.mu.Unlock()

	err := lc.Call(context.Background(), "u1", "admin", framev1.Cmd_CMD_SEND_MSG,
		&channelv1.CreateConversationReq{}, &channelv1.Conversation{})
	if !errs.IsCode(err, commonv1.Code_CODE_CONV_NOT_FOUND) {
		t.Fatalf("业务错误码 = %v, want 30001", err)
	}

	// 无可用 Logic 实例时返回 10006
	lcEmpty := NewLogicClient(LogicClientOptions{})
	defer lcEmpty.Close()
	if err := lcEmpty.Call(context.Background(), "u1", "user", framev1.Cmd_CMD_SEND_MSG, nil, nil); !errs.IsCode(err, commonv1.Code_CODE_BUSY) {
		t.Fatalf("无 Logic 错误 = %v, want 10006", err)
	}

	// 并发多请求通过 req_id 正确配对
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			var resp channelv1.Conversation
			if err := lc.Call(ctx, "u1", "user", framev1.Cmd_CMD_CREATE_CONVERSATION, &channelv1.CreateConversationReq{PeerUid: "u2"}, &resp); err != nil || resp.GetCid() != "s:u1:u2" {
				t.Errorf("并发调用失败: %v", err)
			}
		})
	}
	wg.Wait()
}
