//go:build integration

package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	sdkapi "github.com/xiaofeng/im/sdk/core/api"
	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
	userv1 "github.com/xiaofeng/im/server/gen/proto/im/user/v1"
	"github.com/xiaofeng/im/server/internal/app"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/config"
)

type cbChan struct {
	ch chan cbResult
}

type cbResult struct {
	data []byte
	code int
	msg  string
}

func (c *cbChan) OnSuccess(data []byte) { c.ch <- cbResult{data: data} }
func (c *cbChan) OnError(code int, msg string) {
	c.ch <- cbResult{code: code, msg: msg}
}

func (c *cbChan) wait(t *testing.T) []byte {
	t.Helper()
	select {
	case r := <-c.ch:
		if r.code != 0 {
			t.Fatalf("SDK 回调失败 code=%d msg=%s", r.code, r.msg)
		}
		return r.data
	case <-time.After(20 * time.Second):
		t.Fatal("SDK 回调超时")
		return nil
	}
}

type tokenProviderFunc func() (string, error)

func (f tokenProviderFunc) FetchToken() (string, error) { return f() }

type progressRecorder struct {
	mu    sync.Mutex
	calls int
	last  int64
}

func (p *progressRecorder) OnUploadProgress(taskID string, sent, total int64) {
	p.mu.Lock()
	p.calls++
	p.last = sent
	p.mu.Unlock()
}

func TestM1SDKAutoUploadAndSendImageMessage(t *testing.T) {
	// 确认本地 MinIO 可用（不可用时跳过，避免无对象存储环境阻塞其它 M1 测试）
	resp, err := http.Get("http://127.0.0.1:9000/minio/health/ready")
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			_ = resp.Body.Close()
		}
		t.Skipf("MinIO 未在 127.0.0.1:9000 运行，跳过 SDK 上传端到端测试")
	}
	_ = resp.Body.Close()

	env := newM1Env(t)
	cfg := config.Default()
	cfg.MySQL.DSN = env.cfg.MySQL.DSN
	cfg.JWT = env.cfg.JWT
	cfg.API.Listen = "127.0.0.1:0"
	cfg.API.LogicAddrs = []string{env.cfg.Logic.Listen}
	cfg.API.Keys = map[string]string{"biz": "biz-secret"}
	// bucket 用独立测试名避免污染默认桶；由 API 角色 EnsureBucket 自动创建
	cfg.Upload.Bucket = "im-sdk-upload-test"

	role, err := app.NewAPIRole(app.Deps{Cfg: cfg, Log: env.log, Auth: env.keys})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := role.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		sctx, scancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer scancel()
		_ = role.Stop(sctx)
	})

	// 等待 Logic 端口可连接
	deadline := time.Now().Add(10 * time.Second)
	for {
		conn, derr := net.DialTimeout("tcp", env.cfg.Logic.Listen, 200*time.Millisecond)
		if derr == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("等待 Logic 超时")
		}
		time.Sleep(50 * time.Millisecond)
	}

	uid := env.uidBase + "uploader"
	peer := env.uidBase + "peer"
	fetchToken := func() (string, error) {
		tok, _, err := env.keys.Issue(uid, auth.IssueOptions{Role: auth.RoleUser})
		return tok, err
	}

	apiAddr := role.(interface{ Addr() string }).Addr()
	cfgPB, err := proto.Marshal(&framev1.SDKConfig{
		WsUrls: []string{env.wsURL},
		ApiUrl: "http://" + apiAddr,
	})
	if err != nil {
		t.Fatal(err)
	}
	client, err := sdkapi.NewClient(cfgPB, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	client.SetTokenProvider(tokenProviderFunc(fetchToken))
	prog := &progressRecorder{}
	client.SetUploadProgress(prog)

	loginCB := &cbChan{ch: make(chan cbResult, 1)}
	client.Login(uid, loginCB)
	_ = loginCB.wait(t)
	t.Cleanup(func() {
		lc := &cbChan{ch: make(chan cbResult, 1)}
		client.Logout(lc)
		select {
		case <-lc.ch:
		case <-time.After(3 * time.Second):
		}
	})

	// 创建单聊会话
	cc := &cbChan{ch: make(chan cbResult, 1)}
	convPB, _ := proto.Marshal(&channelv1.CreateConversationReq{PeerUid: peer})
	client.CreateConversation(convPB, cc)
	convResp := &channelv1.Conversation{}
	if err := proto.Unmarshal(cc.wait(t), convResp); err != nil {
		t.Fatal(err)
	}

	// 1) 单独 UploadFile 上传图片并自动构造 ImageContent
	img := image.NewRGBA(image.Rect(0, 0, 640, 480))
	for y := 0; y < 480; y++ {
		for x := 0; x < 640; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 12, G: uint8(x / 3), B: uint8(y / 2), A: 255})
		}
	}
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, img)

	upCB := &cbChan{ch: make(chan cbResult, 1)}
	upReqPB, _ := proto.Marshal(&userv1.UploadFileReq{
		FileName: "photo.png", MimeType: "image/png", MessageType: 2, Data: pngBuf.Bytes(),
	})
	taskID := client.UploadFile(upReqPB, upCB)
	if taskID == "" {
		t.Fatal("UploadFile 未返回任务 ID")
	}
	upResp := &userv1.UploadFileResp{}
	if err := proto.Unmarshal(upCB.wait(t), upResp); err != nil {
		t.Fatal(err)
	}
	if upResp.GetUrl() == "" || upResp.GetThumbUrl() == "" || len(upResp.GetImageContent()) == 0 {
		t.Fatalf("UploadFile 响应缺少 URL 或 ImageContent: %v", upResp)
	}
	prog.mu.Lock()
	progCalls, progLast := prog.calls, prog.last
	prog.mu.Unlock()
	if progCalls == 0 || progLast != int64(pngBuf.Len()) {
		t.Fatalf("上传进度回调异常: calls=%d last=%d want=%d", progCalls, progLast, len(pngBuf.Bytes()))
	}

	// 用用户 JWT Bearer 经 /files/download 302 跳转到预签名 GET 下载原图和缩略图
	jwtTok, _ := fetchToken()
	httpClient := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		// 预签名 URL 不能同时携带 Authorization header（S3 拒绝双认证机制）
		if len(via) > 0 {
			req.Header.Del("Authorization")
		}
		return nil
	}}
	dl := func(u string) []byte {
		req, _ := http.NewRequest(http.MethodGet, u, nil)
		req.Header.Set("Authorization", "Bearer "+jwtTok)
		r, err := httpClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		if r.StatusCode != http.StatusOK {
			t.Fatalf("下载失败 HTTP %d: %s (%s)", r.StatusCode, string(b[:min(len(b), 200)]), u)
		}
		return b
	}
	if got := dl(upResp.GetUrl()); !bytes.Equal(got, pngBuf.Bytes()) {
		t.Fatalf("SDK 下载原图不一致: got=%d want=%d", len(got), pngBuf.Len())
	}
	thumbRaw := dl(upResp.GetThumbUrl())
	if len(thumbRaw) == 0 {
		t.Fatal("缩略图内容为空")
	}

	// 2) SendMessageWithAttachment 自动上传并发送图片消息
	sendCB := &cbChan{ch: make(chan cbResult, 1)}
	cmID := client.SendMessageWithAttachment(mustProto(t, &messagev1.SendWithAttachmentReq{
		Cid: convResp.Cid, MessageType: uint32(messagev1.MsgType_MSG_IMAGE),
		Data: pngBuf.Bytes(), FileName: "auto.png", MimeType: "image/png", MaxRetries: -1,
	}), sendCB)
	if cmID == "" {
		t.Fatal("SendMessageWithAttachment 未返回 client_msg_id")
	}
	sendResp := &messagev1.SendMsgResp{}
	if err := proto.Unmarshal(sendCB.wait(t), sendResp); err != nil {
		t.Fatal(err)
	}
	if sendResp.GetClientMsgId() != cmID || sendResp.GetSeq() == 0 {
		t.Fatalf("SendMsgResp 不匹配: %+v cmID=%s", sendResp, cmID)
	}

	// 从服务端拉取历史消息，确认图片内容与自动生成的 ImageContent 已持久化
	getCB := &cbChan{ch: make(chan cbResult, 1)}
	client.GetMessagesRemote(mustProto(t, &syncv1.GetMessagesReq{
		Cid: convResp.Cid, Direction: syncv1.PageDirection_PAGE_AFTER, AnchorSeq: 0, Limit: 50,
	}), getCB)
	msgsResp := &syncv1.GetMessagesResp{}
	if err := proto.Unmarshal(getCB.wait(t), msgsResp); err != nil {
		t.Fatal(err)
	}
	var foundImg *messagev1.Message
	for _, m := range msgsResp.GetMessages() {
		if m.GetClientMsgId() == cmID {
			foundImg = m
		}
	}
	if foundImg == nil || foundImg.GetType() != messagev1.MsgType_MSG_IMAGE {
		t.Fatalf("未找到已发送的图片消息: %+v", foundImg)
	}
	ic := &messagev1.ImageContent{}
	if err := proto.Unmarshal(foundImg.GetContent(), ic); err != nil {
		t.Fatal(err)
	}
	if ic.GetWidth() != 640 || ic.GetHeight() != 480 || ic.GetUrl() == "" || ic.GetThumbUrl() == "" {
		t.Fatalf("消息内 ImageContent 字段不完整: %+v", ic)
	}
	if got := dl(ic.GetUrl()); !bytes.Equal(got, pngBuf.Bytes()) {
		t.Fatalf("消息附件 URL 下载内容不一致: got=%d want=%d", len(got), len(pngBuf.Bytes()))
	}
}

func mustProto(t *testing.T, m proto.Message) []byte {
	t.Helper()
	b, err := proto.Marshal(m)
	if err != nil {
		t.Fatal(fmt.Errorf("marshal: %w", err))
	}
	return b
}
