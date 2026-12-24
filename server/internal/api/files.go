package api

import (
	"context"
	"log/slog"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	"github.com/xiaofeng/im/server/internal/storage"
	"github.com/xiaofeng/im/server/pkg/errs"
)

// ObjectUploader 是 FileHandler 依赖的对象存储能力（*storage.S3 满足）。
type ObjectUploader interface {
	PresignPut(key string, ttl time.Duration) string
	PresignPart(key, uploadID string, partNumber int, ttl time.Duration) string
	PresignGet(key string, ttl time.Duration) string
	CreateMultipart(ctx context.Context, key, mime string) (string, error)
	ListParts(ctx context.Context, key, uploadID string) ([]storage.PartInfo, error)
	CompleteMultipart(ctx context.Context, key, uploadID string, parts []storage.PartInfo) (string, error)
	AbortMultipart(ctx context.Context, key, uploadID string) error
	GetObject(ctx context.Context, key string, maxBytes int64) ([]byte, error)
	PutObject(ctx context.Context, key, contentType string, data []byte) error
}

// FileHandler 实现 P12-4 文件上传 REST：预签名 URL、分片与断点续传、类型/大小限制、图片缩略图。
type FileHandler struct {
	Store  ObjectUploader
	Config configProvider
	Now    func() time.Time
	Logger *slog.Logger
}

func (h *FileHandler) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

func (h *FileHandler) log() *slog.Logger {
	if h.Logger != nil {
		return h.Logger
	}
	return slog.Default()
}

func (h *FileHandler) Register(mux *http.ServeMux) {
	mux.Handle("POST /api/v1/files/uploads", http.HandlerFunc(h.initUpload))
	mux.Handle("POST /api/v1/files/parts", http.HandlerFunc(h.resumeParts))
	mux.Handle("POST /api/v1/files/complete", http.HandlerFunc(h.completeUpload))
	mux.Handle("POST /api/v1/files/abort", http.HandlerFunc(h.abortUpload))
	mux.Handle("GET /api/v1/files/download", http.HandlerFunc(h.downloadRedirect))
}

// downloadRedirect 提供不过期的下载地址：校验 key 前缀后 302 跳转到最新的预签名 GET URL。
func (h *FileHandler) downloadRedirect(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	if (!strings.HasPrefix(key, "uploads/") && !strings.HasPrefix(key, "thumbs/")) || strings.Contains(key, "..") {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "key 非法"))
		return
	}
	if h.Store == nil {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INTERNAL_ERROR, "存储未配置"))
		return
	}
	w.Header().Set("Cache-Control", "private, no-cache")
	http.Redirect(w, r, h.Store.PresignGet(key, 15*time.Minute), http.StatusFound)
}

var extPattern = regexp.MustCompile(`^\.[a-z0-9]{1,8}$`)

func safeExt(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if extPattern.MatchString(ext) {
		return ext
	}
	return ""
}

func mimeAllowed(mime string, allowed []string) bool {
	mt := strings.ToLower(strings.TrimSpace(strings.SplitN(mime, ";", 2)[0]))
	if mt == "" || !strings.Contains(mt, "/") {
		return false
	}
	for _, rule := range allowed {
		r := strings.ToLower(strings.TrimSpace(rule))
		if r == "*/*" || r == mt {
			return true
		}
		if strings.HasSuffix(r, "/*") && strings.HasPrefix(mt, strings.TrimSuffix(r, "*")) {
			return true
		}
	}
	return false
}

func validateFilename(name string) error {
	if name == "" || utf8.RuneCountInString(name) > 255 {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "文件名长度必须在 1–255 字符之间")
	}
	if filepath.Base(name) != name || strings.Contains(name, `\`) || strings.Contains(name, "..") {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "文件名包含非法路径字符")
	}
	for i := 0; i < len(name); i++ {
		if name[i] < 0x20 || name[i] == 0x7f {
			return errs.New(commonv1.Code_CODE_INVALID_PARAM, "文件名包含控制字符")
		}
	}
	return nil
}

type uploadInitRequest struct {
	Filename string `json:"filename"`
	MIME     string `json:"mime"`
	Size     int64  `json:"size"`
}

type partURL struct {
	PartNumber int    `json:"part_number"`
	URL        string `json:"url"`
}

type initUploadResponse struct {
	Key        string            `json:"key"`
	UploadMode string            `json:"upload_mode"` // put / multipart
	UploadID   string            `json:"upload_id,omitempty"`
	PartSize   int64             `json:"part_size,omitempty"`
	PartCount  int               `json:"part_count,omitempty"`
	PutURL     string            `json:"put_url,omitempty"`
	Parts      []partURL         `json:"parts,omitempty"`
	Headers    map[string]string `json:"headers"`
	ExpiresAt  int64             `json:"expires_at"`
}

func (h *FileHandler) initUpload(w http.ResponseWriter, r *http.Request) {
	var req uploadInitRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeAPIError(w, err)
		return
	}
	if h.Store == nil || h.Config == nil {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INTERNAL_ERROR, "上传服务未配置"))
		return
	}
	conf := h.Config.Get().Upload
	if err := validateFilename(req.Filename); err != nil {
		writeAPIError(w, err)
		return
	}
	if !mimeAllowed(req.MIME, conf.AllowedMIMEs) {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "文件类型不允许上传: "+req.MIME))
		return
	}
	if req.Size <= 0 || req.Size > conf.MaxFileBytes {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "文件大小超出限制"))
		return
	}
	partSize := conf.PartSize
	if partSize < 5<<20 {
		partSize = 8 << 20
	}
	threshold := conf.MultipartThreshold
	if threshold <= 0 {
		threshold = 16 << 20
	}
	key := "uploads/" + h.now().Format("20060102") + "/" + randomHex(16) + safeExt(req.Filename)
	ttl := conf.PresignTTL.Std()
	if ttl <= 0 {
		ttl = time.Hour
	}
	mimeType := strings.TrimSpace(strings.SplitN(req.MIME, ";", 2)[0])
	resp := &initUploadResponse{
		Key:       key,
		Headers:   map[string]string{"Content-Type": mimeType},
		ExpiresAt: h.now().Add(ttl).UnixMilli(),
	}

	if req.Size < threshold {
		resp.UploadMode = "put"
		resp.PutURL = h.Store.PresignPut(key, ttl)
		writeOK(w, resp)
		return
	}
	partCount := int((req.Size + partSize - 1) / partSize)
	if partCount > 10000 {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "分片数量超过 S3 上限 10000"))
		return
	}
	uploadID, err := h.Store.CreateMultipart(r.Context(), key, mimeType)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	resp.UploadMode = "multipart"
	resp.UploadID = uploadID
	resp.PartSize = partSize
	resp.PartCount = partCount
	// 预签发前 100 个分片 URL；其余通过 /files/parts 按需获取
	limitParts := min(partCount, 100)
	resp.Parts = make([]partURL, 0, limitParts)
	for i := 1; i <= limitParts; i++ {
		resp.Parts = append(resp.Parts, partURL{PartNumber: i, URL: h.Store.PresignPart(key, uploadID, i, ttl)})
	}
	writeOK(w, resp)
}

type resumePartsRequest struct {
	Key         string `json:"key"`
	UploadID    string `json:"upload_id"`
	Size        int64  `json:"size"`
	PartNumbers []int  `json:"part_numbers"`
}

func (h *FileHandler) resumeParts(w http.ResponseWriter, r *http.Request) {
	var req resumePartsRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeAPIError(w, err)
		return
	}
	if !strings.HasPrefix(req.Key, "uploads/") || req.UploadID == "" {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "key 或 upload_id 非法"))
		return
	}
	conf := h.Config.Get().Upload
	ttl := conf.PresignTTL.Std()
	if ttl <= 0 {
		ttl = time.Hour
	}
	partSize := conf.PartSize
	if partSize < 5<<20 {
		partSize = 8 << 20
	}
	uploaded, err := h.Store.ListParts(r.Context(), req.Key, req.UploadID)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	doneSet := make(map[int]bool, len(uploaded))
	for _, p := range uploaded {
		doneSet[p.PartNumber] = true
	}
	var want []int
	if len(req.PartNumbers) > 0 {
		want = req.PartNumbers
	} else {
		if req.Size <= 0 {
			writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "未指定 part_numbers 时需携带 size"))
			return
		}
		partCount := int((req.Size + partSize - 1) / partSize)
		for i := 1; i <= partCount; i++ {
			want = append(want, i)
		}
	}
	missing := make([]partURL, 0, len(want))
	seen := map[int]bool{}
	for _, n := range want {
		if n <= 0 || n > 10000 || seen[n] {
			continue
		}
		seen[n] = true
		if doneSet[n] {
			continue
		}
		missing = append(missing, partURL{PartNumber: n, URL: h.Store.PresignPart(req.Key, req.UploadID, n, ttl)})
	}
	writeOK(w, map[string]any{"uploaded_parts": uploaded, "parts": missing})
}

type completePartItem struct {
	PartNumber int    `json:"part_number"`
	ETag       string `json:"etag"`
}

type completeUploadRequest struct {
	Key      string             `json:"key"`
	UploadID string             `json:"upload_id"`
	Parts    []completePartItem `json:"parts"`
}

func (h *FileHandler) completeUpload(w http.ResponseWriter, r *http.Request) {
	var req completeUploadRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeAPIError(w, err)
		return
	}
	if !strings.HasPrefix(req.Key, "uploads/") {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "key 非法"))
		return
	}
	conf := h.Config.Get().Upload
	ttl := conf.PresignTTL.Std()
	if ttl <= 0 {
		ttl = time.Hour
	}
	var etag string
	if req.UploadID != "" {
		parts := make([]storage.PartInfo, 0, len(req.Parts))
		for _, p := range req.Parts {
			if p.PartNumber <= 0 || p.ETag == "" {
				writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "分片 part_number / etag 非法"))
				return
			}
			parts = append(parts, storage.PartInfo{PartNumber: p.PartNumber, ETag: p.ETag})
		}
		var err error
		etag, err = h.Store.CompleteMultipart(r.Context(), req.Key, req.UploadID, parts)
		if err != nil {
			writeAPIError(w, err)
			return
		}
	}

	out := map[string]any{
		"key":       req.Key,
		"url":       h.Store.PresignGet(req.Key, ttl),
		"thumb_url": "",
	}
	if etag != "" {
		out["etag"] = etag
	}

	// 图片对象下载后检测真实 MIME 并生成 JPEG 缩略图；过大或非图片跳过
	const maxThumbSource = 32 << 20
	data, err := h.Store.GetObject(r.Context(), req.Key, maxThumbSource)
	if err == nil && len(data) > 0 {
		out["size"] = len(data)
		detected := http.DetectContentType(data[:min(len(data), 512)])
		if strings.HasPrefix(detected, "image/") {
			thumbBytes, wPx, hPx, tErr := storage.MakeThumbnail(data, conf.ThumbMaxSide)
			if tErr == nil {
				thumbKey := "thumbs/" + req.Key + ".jpg"
				if pErr := h.Store.PutObject(r.Context(), thumbKey, "image/jpeg", thumbBytes); pErr == nil {
					out["thumb_url"] = h.Store.PresignGet(thumbKey, ttl)
					out["thumb_key"] = thumbKey
					out["thumb_size"] = len(thumbBytes)
					out["width"], out["height"] = wPx, hPx
					out["format"] = strings.TrimPrefix(detected, "image/")
				} else {
					h.log().Warn("缩略图上传失败", "key", req.Key, "err", pErr)
				}
			} else {
				h.log().Info("图片格式暂不支持缩略图解码", "key", req.Key, "mime", detected)
			}
		}
	} else if err != nil {
		h.log().Warn("complete 后读取原对象失败，跳过缩略图", "key", req.Key, "err", err)
	}
	writeOK(w, out)
}

func (h *FileHandler) abortUpload(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key      string `json:"key"`
		UploadID string `json:"upload_id"`
	}
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeAPIError(w, err)
		return
	}
	if !strings.HasPrefix(req.Key, "uploads/") || req.UploadID == "" {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "key 或 upload_id 非法"))
		return
	}
	if err := h.Store.AbortMultipart(r.Context(), req.Key, req.UploadID); err != nil {
		writeAPIError(w, err)
		return
	}
	writeOK(w, map[string]any{"aborted": true})
}
