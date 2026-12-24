package api

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	"github.com/xiaofeng/im/sdk/core/sender"
	"github.com/xiaofeng/im/sdk/core/upload"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	userv1 "github.com/xiaofeng/im/server/gen/proto/im/user/v1"
)

// UploadProgress 接收上传进度（回调发生在后台 goroutine，原生层需自行切主线程）。
type UploadProgress interface {
	OnUploadProgress(taskID string, sentBytes, totalBytes int64)
}

func toUploadRequest(r *userv1.UploadFileReq) upload.Request {
	return upload.Request{
		FileName: r.FileName, FileSize: int64(r.FileSize), MIMEType: r.MimeType,
		MessageType: r.MessageType, Data: r.Data, FilePath: r.FilePath,
		MaxRetries: int(r.MaxRetries), DurationMS: r.DurationMs, Width: r.Width, Height: r.Height,
	}
}

func (c *Client) uploadTokenProvider() func() (string, error) {
	return func() (string, error) {
		c.mu.RLock()
		tp := c.tokens
		c.mu.RUnlock()
		if tp == nil {
			return "", errors.New("api: TokenProvider 未配置，无法上传文件")
		}
		return tp.FetchToken()
	}
}

func (c *Client) newUploader(apiURL string) (*upload.Uploader, error) {
	base := c.cfg.ApiUrl
	if apiURL != "" {
		base = apiURL
	}
	return upload.New(upload.Config{BaseURL: base, TokenFunc: c.uploadTokenProvider()})
}

func (c *Client) trackUpload(id string, cancel context.CancelFunc) (string, func()) {
	c.uploadMu.Lock()
	if c.uploadCancels == nil {
		c.uploadCancels = make(map[string]context.CancelFunc)
	}
	c.uploadCancels[id] = cancel
	c.uploadMu.Unlock()
	done := func() {
		c.uploadMu.Lock()
		delete(c.uploadCancels, id)
		c.uploadMu.Unlock()
	}
	return id, done
}

// UploadFile 上传文件到对象存储并返回任务 ID。可用 CancelUpload 取消。
func (c *Client) UploadFile(reqPB []byte, cb Callback) string {
	return c.UploadFileWithBaseURL(reqPB, "", cb)
}

// UploadFileWithBaseURL 允许调用方临时覆盖 API 根地址（为空时使用 SDKConfig.api_url）。
func (c *Client) UploadFileWithBaseURL(reqPB []byte, apiURL string, cb Callback) string {
	var req userv1.UploadFileReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, sender.CodeInvalidArgument, err)
		return ""
	}
	uploader, err := c.newUploader(apiURL)
	if err != nil {
		fail(cb, sender.CodeInvalidArgument, err)
		return ""
	}
	ctx, cancel := context.WithCancel(context.Background())
	taskID := uuid.NewString()
	taskID, done := c.trackUpload(taskID, cancel)
	uploadReq := toUploadRequest(&req)
	msgType := messagev1.MsgType(req.MessageType)

	go func() {
		defer cancel()
		defer done()
		prog := func(sent, total int64) {
			c.uploadMu.RLock()
			l := c.uploadProgress
			c.uploadMu.RUnlock()
			if l != nil {
				l.OnUploadProgress(taskID, sent, total)
			}
		}
		res, err := uploader.Upload(ctx, uploadReq, prog)
		if err != nil {
			fail(cb, upload.CodeOf(err), err)
			return
		}
		resp := &userv1.UploadFileResp{
			ObjectKey: res.ObjectKey, Url: res.URL, ThumbUrl: res.ThumbURL,
			Width: res.Width, Height: res.Height, Size: res.Size, Format: res.Format,
		}
		switch msgType {
		case messagev1.MsgType_MSG_IMAGE, messagev1.MsgType_MSG_FILE, messagev1.MsgType_MSG_VOICE:
			mt, content, bErr := uploader.BuildContent(uploadReq, res)
			if bErr != nil {
				fail(cb, upload.CodeOf(bErr), bErr)
				return
			}
			switch mt {
			case messagev1.MsgType_MSG_IMAGE:
				resp.ImageContent = content
			case messagev1.MsgType_MSG_FILE:
				resp.FileContent = content
			case messagev1.MsgType_MSG_VOICE:
				resp.VoiceContent = content
			}
		}
		success(cb, resp)
	}()
	return taskID
}

// CancelUpload 取消正在上传的任务。未找到对应任务时为空操作。
func (c *Client) CancelUpload(taskID string) {
	c.uploadMu.Lock()
	cancel, ok := c.uploadCancels[taskID]
	c.uploadMu.Unlock()
	if ok {
		cancel()
	}
}

// SetUploadProgress 设置上传进度监听器。
func (c *Client) SetUploadProgress(p UploadProgress) {
	c.uploadMu.Lock()
	c.uploadProgress = p
	c.uploadMu.Unlock()
}

// SendMessageWithAttachment 先上传附件再自动构造内容并发送消息。
// 返回的 client_msg_id 与消息重试共用同一幂等键，发送结果通过 Callback 回调。
func (c *Client) SendMessageWithAttachment(reqPB []byte, cb Callback) string {
	return c.SendMessageWithAttachmentBaseURL(reqPB, "", cb)
}

// SendMessageWithAttachmentBaseURL 与 SendMessageWithAttachment 相同，可指定 API 根地址。
func (c *Client) SendMessageWithAttachmentBaseURL(reqPB []byte, apiURL string, cb Callback) string {
	var req messagev1.SendWithAttachmentReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, sender.CodeInvalidArgument, err)
		return ""
	}
	cmID := req.ClientMsgId
	if cmID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			fail(cb, sender.CodeInvalidArgument, err)
			return ""
		}
		cmID = id.String()
	}
	uploader, err := c.newUploader(apiURL)
	if err != nil {
		fail(cb, sender.CodeInvalidArgument, err)
		return ""
	}
	ctx, cancel := context.WithCancel(context.Background())
	taskID, done := c.trackUpload(cmID, cancel)

	go func() {
		defer cancel()
		defer done()
		upReq := upload.Request{
			FileName: req.FileName, MIMEType: req.MimeType, MessageType: req.MessageType,
			FilePath: req.FilePath, Data: req.Data, DurationMS: req.DurationMs,
			Width: req.Width, Height: req.Height, MaxRetries: int(req.MaxRetries),
		}
		prog := func(sent, total int64) {
			c.uploadMu.RLock()
			l := c.uploadProgress
			c.uploadMu.RUnlock()
			if l != nil {
				l.OnUploadProgress(taskID, sent, total)
			}
		}
		res, uErr := uploader.Upload(ctx, upReq, prog)
		if uErr != nil {
			fail(cb, upload.CodeOf(uErr), uErr)
			return
		}
		msgType, content, bErr := uploader.BuildContent(upReq, res)
		if bErr != nil {
			fail(cb, upload.CodeOf(bErr), bErr)
			return
		}
		result := c.sender.Send(context.Background(), sender.Request{
			CID: req.Cid, Type: msgType, Content: content, ClientMsgID: cmID,
		})
		if result.Err != nil {
			fail(cb, result.Code, result.Err)
			return
		}
		success(cb, &messagev1.SendMsgResp{
			Cid: req.Cid, Seq: result.Seq, MsgId: result.MsgID,
			CreatedAt: result.CreatedAt, ClientMsgId: cmID,
		})
	}()

	return cmID
}
