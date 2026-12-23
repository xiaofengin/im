package protocol

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/xiaofeng/im/sdk/core/transport"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
)

func TestProtocolOverWebSocket(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{transport.Subprotocol}})
		if err != nil {
			return
		}
		defer ws.CloseNow()
		typ, data, err := ws.Read(context.Background())
		if err != nil || typ != websocket.MessageBinary {
			return
		}
		var req framev1.Frame
		if err := proto.Unmarshal(data, &req); err != nil {
			return
		}
		respBody, _ := proto.Marshal(wrapperspb.String("ws-response"))
		resp, _ := proto.Marshal(&framev1.Frame{
			Cmd: req.Cmd, ReqId: req.ReqId, Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE), Body: respBody,
		})
		_ = ws.Write(context.Background(), websocket.MessageBinary, resp)
	}))
	defer srv.Close()

	dialer, err := transport.NewDialer(transport.Config{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ws, err := dialer.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := NewConn(ws, Options{RequestTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	var resp wrapperspb.StringValue
	if err := conn.Request(ctx, framev1.Cmd_CMD_PING, wrapperspb.String("ws-request"), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Value != "ws-response" {
		t.Fatalf("响应 = %q", resp.Value)
	}
}
