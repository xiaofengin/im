//go:build integration

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	imapi "github.com/xiaofeng/im/server/internal/api"
	"github.com/xiaofeng/im/server/internal/logic/channel"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/tools/imcli/internal/client"
)

func TestM1ConversationCreateAndRecover(t *testing.T) {
	env := newM1Env(t)
	alice, bob := env.uidBase+"a", env.uidBase+"b"
	aliceClient := env.dial(t, alice, "alice-phone", commonv1.Platform_PLATFORM_IOS)
	bobClient := env.dial(t, bob, "bob-phone", commonv1.Platform_PLATFORM_IOS)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	createWS := func(c *client.Client, peer string) (*channelv1.Conversation, error) {
		t.Helper()
		resp := &channelv1.Conversation{}
		err := c.Request(ctx, framev1.Cmd_CMD_CREATE_CONVERSATION, &channelv1.CreateConversationReq{PeerUid: peer}, resp)
		return resp, err
	}
	created, err := createWS(aliceClient, bob)
	if err != nil {
		t.Fatalf("WS 创建会话: %v", err)
	}
	if created.GetCid() != "s:"+min(alice, bob)+":"+max(alice, bob) || created.GetMaxSeq() != 1 {
		t.Fatalf("创建会话响应 = %+v", created)
	}
	for _, c := range []*client.Client{aliceClient, bobClient} {
		ev := m1WaitEvent(t, c, func(ev *eventv1.Event) bool { return ev.GetType() == eventv1.EventType_EVENT_CHANNEL_CREATED })
		if ev.GetCid() != created.GetCid() {
			t.Fatalf("创建事件 = %+v", ev)
		}
	}
	duplicate, err := createWS(bobClient, alice)
	if err != nil || duplicate.GetCid() != created.GetCid() {
		t.Fatalf("反向幂等创建 = %+v, %v", duplicate, err)
	}
	assertEvents := func(cid string, want int) {
		t.Helper()
		var got int
		if err := env.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM channel_events WHERE cid = ?", cid).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("cid %s channel_events = %d, want %d", cid, got, want)
		}
	}
	assertEvents(created.GetCid(), 1)

	if _, err := env.db.ExecContext(ctx, "UPDATE user_conversations SET left_seq = 20, read_seq = 99, clear_seq = 4 WHERE uid = ? AND cid = ?", bob, created.GetCid()); err != nil {
		t.Fatal(err)
	}
	recovered, err := createWS(bobClient, alice)
	if err != nil || recovered.GetMaxSeq() != 2 {
		t.Fatalf("left_seq 恢复 = %+v, %v", recovered, err)
	}
	m1WaitEvent(t, bobClient, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_CHANNEL_CREATED && ev.GetChannelSeq() == 2
	})
	assertEvents(created.GetCid(), 2)
	var leftSeq, joinedSeq uint64
	if err := env.db.QueryRowContext(ctx,
		"SELECT left_seq, joined_seq FROM user_conversations WHERE uid = ? AND cid = ?", bob, created.GetCid(),
	).Scan(&leftSeq, &joinedSeq); err != nil {
		t.Fatal(err)
	}
	if leftSeq != 0 || joinedSeq != 2 {
		t.Fatalf("恢复后的会话关系 left=%d joined=%d", leftSeq, joinedSeq)
	}
	ack, err := bobClient.SendText(ctx, created.GetCid(), "after recovery", "after-recover")
	if err != nil || ack.GetSeq() != 3 {
		t.Fatalf("恢复后发送 = %+v, %v", ack, err)
	}
	bobSync, err := bobClient.SyncChannelEvents(ctx, created.GetCid(), 0, 50)
	if err != nil || len(bobSync.GetEvents()) != 2 || bobSync.GetEvents()[0].GetChannelSeq() != 2 {
		t.Fatalf("恢复成员可见起点 = %+v, %v", bobSync, err)
	}
	selfErr := &channelv1.Conversation{}
	err = aliceClient.Request(ctx, framev1.Cmd_CMD_CREATE_CONVERSATION, &channelv1.CreateConversationReq{PeerUid: alice}, selfErr)
	var rpcErr *client.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_CANNOT_SELF {
		t.Fatalf("自己创建错误 = %v, want 30010", err)
	}

	singleCreator, err := channel.NewConversationService(channel.ConversationOptions{DB: env.db, Single: env.channel})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	(&imapi.ConversationHandler{Single: singleCreator}).Register(mux)
	server := httptest.NewServer(mux)
	defer server.Close()
	carol := env.uidBase + "c"
	payload := []byte(`{"type":"single","uid_a":"` + alice + `","uid_b":"` + carol + `"}`)
	carolCid := ""
	for i := 0; i < 2; i++ {
		resp, err := http.Post(server.URL+"/api/v1/conversations", "application/json", bytes.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("REST 状态 = %d body=%s", resp.StatusCode, string(body))
		}
		var decoded struct {
			Code int                     `json:"code"`
			Data *channelv1.Conversation `json:"data"`
		}
		if err := json.Unmarshal(body, &decoded); err != nil || decoded.Code != 0 || decoded.Data.GetCid() == "" {
			t.Fatalf("REST 响应 = %s err=%v", string(body), err)
		}
		if i == 0 {
			carolCid = decoded.Data.GetCid()
		} else if decoded.Data.GetCid() != carolCid {
			t.Fatalf("REST 幂等 cid 不一致: %s vs %s", carolCid, decoded.Data.GetCid())
		}
	}
	assertEvents(carolCid, 1)
	selfResp, err := http.Post(server.URL+"/api/v1/conversations", "application/json",
		bytes.NewBufferString(`{"type":"single","uid_a":"`+alice+`","uid_b":"`+alice+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer selfResp.Body.Close()
	selfBody, _ := io.ReadAll(selfResp.Body)
	var selfDecoded struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(selfBody, &selfDecoded); err != nil || selfResp.StatusCode != http.StatusBadRequest || selfDecoded.Code != 30010 {
		t.Fatalf("REST self 错误 status=%d body=%s", selfResp.StatusCode, string(selfBody))
	}
}
