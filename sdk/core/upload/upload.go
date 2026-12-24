// Package upload 实现 SDK 文件直传与附件自动上传（P12-5）。
//
// 鉴权使用终端用户自己的 JWT（Authorization: Bearer），通过 REST /api/v1/files/*
// 获取预签名 URL 后直传 S3/MinIO，大文件分片上传，断点/重试经 ListParts 查询已传分片。
package upload

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
)

// 本地错误码（与 sender 包保持一致）。
const (
	CodeNetwork         = 1001
	CodeTimeout         = 1002
	CodeAuth            = 1003
	CodeCanceled        = 1006
	CodeInvalidArgument = 1007
)

// Error 携带映射后的本地错误码。
type Error struct {
	Code int
	Err  error
}

func (e *Error) Error() string {
	if e.Err == nil {
		return fmt.Sprintf("upload: 错误码 %d", e.Code)
	}
	return e.Err.Error()
}

func (e *Error) Unwrap() error { return e.Err }

// CodeOf 返回错误对应的本地错误码。
func CodeOf(err error) int {
	var ue *Error
	if errors.As(err, &ue) {
		return ue.Code
	}
	if errors.Is(err, context.Canceled) {
		return CodeCanceled
	}
	return CodeNetwork
}

// Config 配置 Uploader。
type Config struct {
	// BaseURL 是 API 角色根地址（如 http://127.0.0.1:8081）。
	BaseURL string
	// HTTPClient 可为 nil（默认 10 分钟超时，单次请求也可通过 ctx 取消）。
	HTTPClient *http.Client
	// TokenFunc 每次请求前获取用户 JWT（支持自动刷新后的新 token）。
	TokenFunc func() (string, error)
}

// Request 描述一次上传。
type Request struct {
	FileName    string
	FileSize    int64
	MIMEType    string
	MessageType uint32 // 2=图片 3=语音 4=视频 5=文件
	Data        []byte
	FilePath    string
	MaxRetries  int // <0 使用默认 2 次，0=不重试，>0 指定次数
	DurationMS  uint64
	Width       uint32 // 视频宽高（图片自动获取）
	Height      uint32
}

// Result 是上传完成结果。
type Result struct {
	ObjectKey string
	URL       string
	ThumbURL  string
	Width     uint32
	Height    uint32
	Size      uint64
	Format    string
}

// Progress 报告已上传字节数（单调不减）。
type Progress func(sentBytes, totalBytes int64)

// Uploader 执行预签名直传。
type Uploader struct {
	cfg    Config
	client *http.Client
}

func New(cfg Config) (*Uploader, error) {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return nil, errors.New("upload: BaseURL 不能为空")
	}
	if cfg.TokenFunc == nil {
		return nil, errors.New("upload: TokenFunc 不能为空")
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Minute}
	}
	return &Uploader{cfg: cfg, client: client}, nil
}

type initRespData struct {
	Key        string `json:"key"`
	UploadMode string `json:"upload_mode"`
	UploadID   string `json:"upload_id"`
	PartSize   int64  `json:"part_size"`
	PartCount  int    `json:"part_count"`
	PutURL     string `json:"put_url"`
	Parts      []struct {
		PartNumber int    `json:"part_number"`
		URL        string `json:"url"`
	} `json:"parts"`
}

type resumeRespData struct {
	UploadedParts []struct {
		PartNumber int    `json:"part_number"`
		ETag       string `json:"etag"`
		Size       int64  `json:"size"`
	} `json:"uploaded_parts"`
	Parts []struct {
		PartNumber int    `json:"part_number"`
		URL        string `json:"url"`
	} `json:"parts"`
}

type completeRespData struct {
	Key      string `json:"key"`
	URL      string `json:"url"`
	ThumbURL string `json:"thumb_url"`
	ThumbKey string `json:"thumb_key"`
	Size     uint64 `json:"size"`
	Width    uint32 `json:"width"`
	Height   uint32 `json:"height"`
	Format   string `json:"format"`
}

type envelope struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

type partItem struct {
	PartNumber int    `json:"part_number"`
	ETag       string `json:"etag"`
}

// Upload 执行上传并返回结果。ctx 取消会立即中止在途请求并尽力通知服务端中止分片会话。
func (u *Uploader) Upload(ctx context.Context, req Request, progress Progress) (*Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	var file *os.File
	if req.FilePath != "" {
		f, err := os.Open(req.FilePath)
		if err != nil {
			return nil, &Error{Code: CodeInvalidArgument, Err: fmt.Errorf("upload: 打开文件失败: %w", err)}
		}
		defer f.Close()
		file = f
		st, err := f.Stat()
		if err != nil || st.Size() <= 0 {
			return nil, &Error{Code: CodeInvalidArgument, Err: errors.New("upload: 文件不存在或为空")}
		}
		if req.FileSize == 0 {
			req.FileSize = st.Size()
		}
		if req.FileName == "" {
			req.FileName = filepath.Base(req.FilePath)
		}
	}
	if req.FileSize <= 0 {
		req.FileSize = int64(len(req.Data))
	}
	if req.FileName == "" || req.FileSize <= 0 || req.MIMEType == "" {
		return nil, &Error{Code: CodeInvalidArgument, Err: errors.New("upload: file_name、mime_type 与正数大小必填")}
	}

	var ra io.ReaderAt
	if file != nil {
		ra = file
	} else if len(req.Data) > 0 {
		ra = bytes.NewReader(req.Data)
	} else {
		return nil, &Error{Code: CodeInvalidArgument, Err: errors.New("upload: 缺少文件数据（data 或 file_path）")}
	}

	maxRetries := req.MaxRetries
	if maxRetries < 0 {
		maxRetries = 2
	}

	var initData initRespData
	if err := u.postJSON(ctx, "/api/v1/files/uploads", map[string]any{
		"filename": req.FileName, "mime": req.MIMEType, "size": req.FileSize,
	}, &initData); err != nil {
		return nil, err
	}

	tracker := &progressTracker{total: req.FileSize, cb: progress}
	var parts []partItem
	uploadID := ""

	switch initData.UploadMode {
	case "put":
		if initData.PutURL == "" {
			return nil, &Error{Code: CodeNetwork, Err: errors.New("upload: 服务端未返回 put_url")}
		}
		buf := make([]byte, req.FileSize)
		if _, err := ra.ReadAt(buf, 0); err != nil && !errors.Is(err, io.EOF) {
			return nil, &Error{Code: CodeInvalidArgument, Err: err}
		}
		var lastErr error
		for attempt := 0; ; attempt++ {
			_, err := u.putObject(ctx, initData.PutURL, buf, req.MIMEType, func(delta int64) {
				tracker.setCurrent(tracker.completed + delta)
			})
			if err == nil {
				tracker.completed = req.FileSize
				tracker.report()
				lastErr = nil
				break
			}
			lastErr = err
			if ctx.Err() != nil {
				return nil, &Error{Code: CodeCanceled, Err: ctx.Err()}
			}
			if attempt >= maxRetries {
				return nil, wrapNetErr(lastErr)
			}
			if err := u.sleepBackoff(ctx, attempt); err != nil {
				return nil, &Error{Code: CodeCanceled, Err: err}
			}
		}
	case "multipart":
		if initData.UploadID == "" || initData.PartSize <= 0 {
			return nil, &Error{Code: CodeNetwork, Err: errors.New("upload: multipart 响应缺少 upload_id / part_size")}
		}
		uploadID = initData.UploadID
		partSize := initData.PartSize
		partCount := initData.PartCount
		if partCount <= 0 {
			partCount = int((req.FileSize + partSize - 1) / partSize)
		}
		partURLs := map[int]string{}
		for _, p := range initData.Parts {
			partURLs[p.PartNumber] = p.URL
		}
		parts = make([]partItem, 0, partCount)

		for pn := 1; pn <= partCount; pn++ {
			if err := ctx.Err(); err != nil {
				u.abortBestEffort(initData.Key, uploadID)
				return nil, &Error{Code: CodeCanceled, Err: err}
			}
			offset := int64(pn-1) * partSize
			chunkLen := min(partSize, req.FileSize-offset)
			buf := make([]byte, chunkLen)
			if _, err := ra.ReadAt(buf, offset); err != nil && !errors.Is(err, io.EOF) {
				u.abortBestEffort(initData.Key, uploadID)
				return nil, &Error{Code: CodeInvalidArgument, Err: err}
			}

			baseCompleted := tracker.completed
			var etag string
			for attempt := 0; ; attempt++ {
				if attempt > 0 || partURLs[pn] == "" {
					knownETag, rErr := u.refreshPart(ctx, initData.Key, uploadID, pn, partURLs)
					if rErr == nil && knownETag != "" {
						etag = knownETag
						break
					}
					if rErr != nil {
						if ctx.Err() != nil {
							u.abortBestEffort(initData.Key, uploadID)
							return nil, &Error{Code: CodeCanceled, Err: ctx.Err()}
						}
						if attempt >= maxRetries {
							u.abortBestEffort(initData.Key, uploadID)
							return nil, rErr
						}
						if sErr := u.sleepBackoff(ctx, attempt); sErr != nil {
							u.abortBestEffort(initData.Key, uploadID)
							return nil, &Error{Code: CodeCanceled, Err: sErr}
						}
						continue
					}
				}
				gotETag, pErr := u.putObject(ctx, partURLs[pn], buf, req.MIMEType, func(delta int64) {
					tracker.setCurrent(baseCompleted + delta)
				})
				if pErr == nil && gotETag != "" {
					etag = gotETag
					break
				}
				if pErr == nil {
					pErr = errors.New("upload: S3 响应缺少 ETag")
				}
				if ctx.Err() != nil {
					u.abortBestEffort(initData.Key, uploadID)
					return nil, &Error{Code: CodeCanceled, Err: ctx.Err()}
				}
				if attempt >= maxRetries {
					u.abortBestEffort(initData.Key, uploadID)
					return nil, wrapNetErr(pErr)
				}
				if sErr := u.sleepBackoff(ctx, attempt); sErr != nil {
					u.abortBestEffort(initData.Key, uploadID)
					return nil, &Error{Code: CodeCanceled, Err: sErr}
				}
			}
			parts = append(parts, partItem{PartNumber: pn, ETag: etag})
			tracker.completed = offset + chunkLen
			tracker.report()
		}
	default:
		return nil, &Error{Code: CodeNetwork, Err: fmt.Errorf("upload: 未知 upload_mode %q", initData.UploadMode)}
	}

	var comp completeRespData
	if err := u.postJSON(ctx, "/api/v1/files/complete", map[string]any{
		"key": initData.Key, "upload_id": uploadID, "parts": parts,
	}, &comp); err != nil {
		return nil, err
	}
	size := comp.Size
	if size == 0 {
		size = uint64(req.FileSize)
	}
	format := comp.Format
	if format == "" {
		format = formatFromMIME(req.MIMEType, req.FileName)
	}
	thumbURL := ""
	if comp.ThumbKey != "" {
		thumbURL = u.stableDownloadURL(comp.ThumbKey)
	} else if comp.ThumbURL != "" {
		thumbURL = comp.ThumbURL
	}
	return &Result{
		ObjectKey: initData.Key,
		URL:       u.stableDownloadURL(initData.Key),
		ThumbURL:  thumbURL,
		Width:     comp.Width,
		Height:    comp.Height,
		Size:      size,
		Format:    format,
	}, nil
}

// BuildContent 将上传结果编码为对应消息类型的 Content protobuf。
func (u *Uploader) BuildContent(req Request, res *Result) (messagev1.MsgType, []byte, error) {
	if req.MessageType == 0 {
		req.MessageType = uint32(messagev1.MsgType_MSG_FILE)
	}
	mt := messagev1.MsgType(req.MessageType)
	format := res.Format
	if format == "" {
		format = formatFromMIME(req.MIMEType, req.FileName)
	}
	switch mt {
	case messagev1.MsgType_MSG_IMAGE:
		b, err := proto.Marshal(&messagev1.ImageContent{
			Url: res.URL, ThumbUrl: res.ThumbURL, Width: res.Width, Height: res.Height,
			Size: res.Size, Format: format,
		})
		return mt, b, err
	case messagev1.MsgType_MSG_FILE:
		b, err := proto.Marshal(&messagev1.FileContent{
			Url: res.URL, Name: filepath.Base(req.FileName), Size: res.Size, Mime: strings.SplitN(req.MIMEType, ";", 2)[0],
		})
		return mt, b, err
	case messagev1.MsgType_MSG_VOICE:
		if req.DurationMS == 0 {
			return 0, nil, &Error{Code: CodeInvalidArgument, Err: errors.New("upload: 语音附件缺少 duration_ms")}
		}
		b, err := proto.Marshal(&messagev1.VoiceContent{
			Url: res.URL, DurationMs: uint32(min(req.DurationMS, uint64(0xffffffff))), Size: res.Size, Format: format,
		})
		return mt, b, err
	case messagev1.MsgType_MSG_VIDEO:
		w, h := res.Width, res.Height
		if w == 0 {
			w = req.Width
		}
		if h == 0 {
			h = req.Height
		}
		if req.DurationMS == 0 || w == 0 || h == 0 {
			return 0, nil, &Error{Code: CodeInvalidArgument, Err: errors.New("upload: 视频附件缺少 duration_ms 或宽高")}
		}
		b, err := proto.Marshal(&messagev1.VideoContent{
			Url: res.URL, CoverUrl: res.ThumbURL, DurationMs: uint32(min(req.DurationMS, uint64(0xffffffff))),
			Width: w, Height: h, Size: res.Size,
		})
		return mt, b, err
	default:
		return 0, nil, &Error{Code: CodeInvalidArgument, Err: errors.New("upload: 附件上传不支持该 message_type")}
	}
}

func (u *Uploader) refreshPart(ctx context.Context, key, uploadID string, pn int, urls map[int]string) (string, error) {
	var rd resumeRespData
	if err := u.postJSON(ctx, "/api/v1/files/parts", map[string]any{
		"key": key, "upload_id": uploadID, "part_numbers": []int{pn},
	}, &rd); err != nil {
		return "", err
	}
	for _, up := range rd.UploadedParts {
		if up.PartNumber == pn {
			return up.ETag, nil
		}
	}
	for _, p := range rd.Parts {
		if p.PartNumber == pn {
			urls[pn] = p.URL
			return "", nil
		}
	}
	return "", &Error{Code: CodeNetwork, Err: fmt.Errorf("upload: 未获取到分片 %d 的预签名 URL", pn)}
}

func (u *Uploader) putObject(ctx context.Context, rawURL string, body []byte, mime string, onDelta func(int64)) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	reader := io.Reader(bytes.NewReader(body))
	if onDelta != nil {
		reader = &countingReader{r: bytes.NewReader(body), total: int64(len(body)), cb: onDelta}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, rawURL, reader)
	if err != nil {
		return "", err
	}
	// 显式设置 ContentLength，避免自定义 reader 触发 chunked 编码导致 S3 拒绝。
	req.ContentLength = int64(len(body))
	if mime != "" {
		req.Header.Set("Content-Type", mime)
	}
	resp, err := u.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("upload: S3 PUT 返回 HTTP %d", resp.StatusCode)
	}
	etag := resp.Header.Get("ETag")
	if etag == "" {
		return "", errors.New("upload: S3 响应缺少 ETag")
	}
	return etag, nil
}

type countingReader struct {
	r     io.Reader
	read  int64
	total int64
	cb    func(int64)
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 {
		c.read += int64(n)
		c.cb(c.read)
	}
	return n, err
}

func (u *Uploader) postJSON(ctx context.Context, path string, payload any, outData any) error {
	token, err := u.cfg.TokenFunc()
	if err != nil {
		return &Error{Code: CodeAuth, Err: fmt.Errorf("upload: 获取 token 失败: %w", err)}
	}
	if token == "" {
		return &Error{Code: CodeAuth, Err: errors.New("upload: 用户 token 为空")}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return &Error{Code: CodeInvalidArgument, Err: err}
	}
	reqCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, strings.TrimRight(u.cfg.BaseURL, "/")+path, bytes.NewReader(body))
	if err != nil {
		return &Error{Code: CodeInvalidArgument, Err: err}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := u.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return &Error{Code: CodeCanceled, Err: ctx.Err()}
		}
		return &Error{Code: CodeNetwork, Err: err}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return &Error{Code: CodeAuth, Err: fmt.Errorf("upload: 鉴权失败 HTTP %d", resp.StatusCode)}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &Error{Code: CodeNetwork, Err: fmt.Errorf("upload: API HTTP %d: %s", resp.StatusCode, string(raw[:min(len(raw), 200)]))}
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return &Error{Code: CodeNetwork, Err: fmt.Errorf("upload: 解析 API 响应失败: %w", err)}
	}
	if env.Code != 0 {
		return &Error{Code: CodeNetwork, Err: fmt.Errorf("upload: 服务端拒绝 code=%d msg=%s", env.Code, env.Msg)}
	}
	if outData != nil && len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, outData); err != nil {
			return &Error{Code: CodeNetwork, Err: err}
		}
	}
	return nil
}

func (u *Uploader) abortBestEffort(key, uploadID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = u.postJSON(ctx, "/api/v1/files/abort", map[string]any{"key": key, "upload_id": uploadID}, nil)
}

func (u *Uploader) stableDownloadURL(key string) string {
	return strings.TrimRight(u.cfg.BaseURL, "/") + "/api/v1/files/download?key=" + url.QueryEscape(key)
}

func (u *Uploader) sleepBackoff(ctx context.Context, attempt int) error {
	d := time.Duration(200<<min(attempt, 4)) * time.Millisecond
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func wrapNetErr(err error) error {
	if err == nil {
		return nil
	}
	return &Error{Code: CodeNetwork, Err: err}
}

func formatFromMIME(mime, filename string) string {
	mt := strings.ToLower(strings.TrimSpace(strings.SplitN(mime, ";", 2)[0]))
	if idx := strings.LastIndexByte(mt, '/'); idx >= 0 && idx+1 < len(mt) {
		sub := mt[idx+1:]
		if sub == "jpeg" {
			return "jpeg"
		}
		if isAlphaNum(sub) {
			return sub
		}
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(filename)), ".")
	return ext
}

func isAlphaNum(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			continue
		}
		return false
	}
	return s != ""
}

type progressTracker struct {
	mu        sync.Mutex
	total     int64
	completed int64
	current   int64
	maxSent   int64
	cb        Progress
}

func (t *progressTracker) setCurrent(v int64) {
	t.mu.Lock()
	t.current = v
	sent := max(t.completed, t.current)
	if sent > t.maxSent {
		t.maxSent = sent
	}
	maxS := t.maxSent
	cb := t.cb
	t.mu.Unlock()
	if cb != nil {
		cb(min(maxS, t.total), t.total)
	}
}

func (t *progressTracker) report() {
	t.mu.Lock()
	if t.completed > t.maxSent {
		t.maxSent = t.completed
	}
	sent, cb := t.maxSent, t.cb
	t.mu.Unlock()
	if cb != nil {
		cb(min(sent, t.total), t.total)
	}
}
