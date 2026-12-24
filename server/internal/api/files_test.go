package api

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/xiaofeng/im/server/internal/storage"
)

type fakeObjectUploader struct {
	objects    map[string][]byte
	uploaded   []storage.PartInfo
	lastPartID string
	completeIn []storage.PartInfo
}

func newFakeObjectUploader() *fakeObjectUploader {
	return &fakeObjectUploader{objects: map[string][]byte{}}
}

func (f *fakeObjectUploader) PresignPut(key string, _ time.Duration) string {
	return "https://s3.local/" + key + "?put=1"
}
func (f *fakeObjectUploader) PresignPart(key, uploadID string, partNumber int, _ time.Duration) string {
	return "https://s3.local/" + key + "?uploadId=" + uploadID + "&part=" + strconv.Itoa(partNumber)
}
func (f *fakeObjectUploader) PresignGet(key string, _ time.Duration) string {
	return "https://s3.local/" + key + "?get=1"
}
func (f *fakeObjectUploader) CreateMultipart(_ context.Context, _, _ string) (string, error) {
	f.lastPartID = "s3-upload-123"
	return "s3-upload-123", nil
}
func (f *fakeObjectUploader) ListParts(_ context.Context, _, _ string) ([]storage.PartInfo, error) {
	return f.uploaded, nil
}
func (f *fakeObjectUploader) CompleteMultipart(_ context.Context, _, _ string, parts []storage.PartInfo) (string, error) {
	f.completeIn = parts
	return `"etag-final"`, nil
}
func (f *fakeObjectUploader) AbortMultipart(_ context.Context, _, _ string) error { return nil }
func (f *fakeObjectUploader) GetObject(_ context.Context, key string, _ int64) ([]byte, error) {
	return f.objects[key], nil
}
func (f *fakeObjectUploader) PutObject(_ context.Context, key, _ string, data []byte) error {
	f.objects[key] = data
	return nil
}

func makePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 200, G: uint8(x % 255), B: 10, A: 255})
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

func TestFileUploadValidationAndResume(t *testing.T) {
	up := newFakeObjectUploader()
	fh := &FileHandler{Store: up, Config: staticConfig{testCfg()}}
	mux := http.NewServeMux()
	fh.Register(mux)
	h := mux

	// 非白名单 MIME
	w, _ := doSignedRequest(h, http.MethodPost, "/api/v1/files/uploads", map[string]any{"filename": "a.exe", "mime": "application/x-msdownload", "size": 100})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("非法 MIME 状态码 = %d", w.Code)
	}
	// 路径穿越文件名
	w, _ = doSignedRequest(h, http.MethodPost, "/api/v1/files/uploads", map[string]any{"filename": "../a.png", "mime": "image/png", "size": 100})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("路径穿越文件名状态码 = %d", w.Code)
	}
	// 超大小
	w, _ = doSignedRequest(h, http.MethodPost, "/api/v1/files/uploads", map[string]any{"filename": "a.png", "mime": "image/png", "size": 200 << 20})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("超大文件状态码 = %d", w.Code)
	}

	// 强制 multipart（PartSize 最小 5MiB，size = 5MiB + 100 => 2 分片）
	cfg := testCfg()
	cfg.Upload.PartSize = 5 << 20
	cfg.Upload.MultipartThreshold = 1
	fh.Config = staticConfig{cfg}
	size := int64(5<<20 + 100)
	w, m := doSignedRequest(h, http.MethodPost, "/api/v1/files/uploads", map[string]any{"filename": "doc.pdf", "mime": "application/pdf", "size": size})
	if w.Code != http.StatusOK {
		t.Fatalf("multipart 初始化失败: %d %s", w.Code, w.Body.String())
	}
	data := m["data"].(map[string]any)
	if data["upload_mode"] != "multipart" || data["part_count"] != float64(2) || data["upload_id"] != "s3-upload-123" {
		t.Fatalf("multipart 响应 = %v", data)
	}
	key := data["key"].(string)

	// 模拟 part 1 已上传，resume 应只返回 part 2 的 URL
	up.uploaded = []storage.PartInfo{{PartNumber: 1, ETag: `"e1"`, Size: 5 << 20}}
	w, m = doSignedRequest(h, http.MethodPost, "/api/v1/files/parts", map[string]any{"key": key, "upload_id": "s3-upload-123", "size": size})
	if w.Code != http.StatusOK {
		t.Fatalf("resume 失败: %d", w.Code)
	}
	rd := m["data"].(map[string]any)
	if len(rd["parts"].([]any)) != 1 {
		t.Fatalf("续传缺失分片数错误: %v", rd)
	}

	// complete 触发图片缩略图（用一个有对象的 key 测试）
	pngBytes := makePNG(t, 500, 250)
	imgKey := "uploads/20261224/pic.png"
	up.objects[imgKey] = pngBytes
	w, m = doSignedRequest(h, http.MethodPost, "/api/v1/files/complete", map[string]any{"key": imgKey})
	if w.Code != http.StatusOK {
		t.Fatalf("complete 失败: %d %s", w.Code, w.Body.String())
	}
	cd := m["data"].(map[string]any)
	if cd["thumb_url"] == "" || cd["width"] != float64(500) || cd["height"] != float64(250) {
		t.Fatalf("图片 complete 未生成缩略图: %v", cd)
	}
	thumbData := up.objects["thumbs/"+imgKey+".jpg"]
	if len(thumbData) == 0 {
		t.Fatal("缩略图对象未写入")
	}
	if _, err := json.Marshal(cd); err != nil {
		t.Fatal(err)
	}
}

func doSignedRequest(h http.Handler, method, path string, body any) (*httptest.ResponseRecorder, map[string]any) {
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	req := signedRequest(method, path, "k1", "secret-one", "", raw, time.Now())
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var m map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	return w, m
}
