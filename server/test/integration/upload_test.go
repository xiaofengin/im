//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/xiaofeng/im/server/internal/api"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/storage"
)

type staticUploadCfg struct{ cfg *config.Config }

func (s staticUploadCfg) Get() *config.Config { return s.cfg }

func TestS3PresignMultipartResumeAndThumbnail(t *testing.T) {
	endpoint := os.Getenv("IM_TEST_S3_ENDPOINT")
	if endpoint == "" {
		endpoint = "http://127.0.0.1:9000"
	}
	cfg := config.Default()
	cfg.Upload.Endpoint = endpoint
	cfg.Upload.PublicEndpoint = endpoint
	cfg.Upload.Bucket = "im-attachments-test"
	cfg.Upload.PartSize = 5 << 20
	cfg.Upload.MultipartThreshold = 16 << 20 // 先测默认分流阈值，小图片走单 PUT
	cfg.Upload.ThumbMaxSide = 256

	s3c, err := storage.NewS3(cfg.Upload, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	// MinIO 未启动时跳过；CI/验收环境启动 MinIO 后真实执行
	ensureErr := s3c.EnsureBucket(ctx)
	if ensureErr != nil {
		t.Skipf("S3/MinIO 不可达，跳过真实上传集成测试: %v", ensureErr)
	}

	fh := &api.FileHandler{Store: s3c, Config: staticUploadCfg{cfg}}
	mux := http.NewServeMux()
	fh.Register(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	call := func(path string, body any) map[string]any {
		raw, _ := json.Marshal(body)
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, bytes.NewReader(raw))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("POST %s 返回 %d: %s", path, resp.StatusCode, string(data))
		}
		var m map[string]any
		_ = json.Unmarshal(data, &m)
		return m["data"].(map[string]any)
	}
	putDirect := func(rawURL string, content []byte) string {
		req, _ := http.NewRequest(http.MethodPut, rawURL, bytes.NewReader(content))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("预签名 PUT 失败: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			b, _ := io.ReadAll(resp.Body)
			t.Fatalf("预签名 PUT 返回 %d: %s", resp.StatusCode, string(b[:min(len(b), 300)]))
		}
		return resp.Header.Get("ETag")
	}
	getDirect := func(rawURL string) []byte {
		resp, err := http.Get(rawURL)
		if err != nil {
			t.Fatalf("预签名 GET 失败: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			b, _ := io.ReadAll(resp.Body)
			t.Fatalf("预签名 GET 返回 %d: %s", resp.StatusCode, string(b[:min(len(b), 300)]))
		}
		b, _ := io.ReadAll(resp.Body)
		return b
	}

	// 1) 单 PUT 图片上传 + 预签名 GET 下载 + JPEG 缩略图
	img := image.NewRGBA(image.Rect(0, 0, 800, 400))
	for y := 0; y < 400; y++ {
		for x := 0; x < 800; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 255, G: uint8(x / 4), B: 20, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	single := call("/api/v1/files/uploads", map[string]any{"filename": "avatar.png", "mime": "image/png", "size": pngBuf.Len()})
	if single["upload_mode"] != "put" {
		t.Fatalf("小图片应走单 PUT: %v", single["upload_mode"])
	}
	putDirect(single["put_url"].(string), pngBuf.Bytes())
	comp := call("/api/v1/files/complete", map[string]any{"key": single["key"]})
	if got := getDirect(comp["url"].(string)); !bytes.Equal(got, pngBuf.Bytes()) {
		t.Fatalf("预签名下载内容与原图不一致: got=%d want=%d", len(got), pngBuf.Len())
	}
	thumbBytes := getDirect(comp["thumb_url"].(string))
	thumbImg, err := jpeg.Decode(bytes.NewReader(thumbBytes))
	if err != nil {
		t.Fatalf("缩略图不是合法 JPEG: %v", err)
	}
	if thumbImg.Bounds().Dx() != 256 || thumbImg.Bounds().Dy() != 128 {
		t.Fatalf("缩略图尺寸 = %v, want 256x128", thumbImg.Bounds())
	}
	if comp["width"] != float64(800) || comp["height"] != float64(400) {
		t.Fatalf("complete 返回原图尺寸 = %v x %v", comp["width"], comp["height"])
	}

	// 2) 分片上传 + 模拟中断断点续传（ListParts 只返回缺失分片 URL）+ 合并校验
	cfg.Upload.MultipartThreshold = 1 // 调低阈值验证超过阈值自动切 multipart
	part1 := make([]byte, 5<<20)
	part2 := []byte("%PDF-1.4 tail-content")
	for i := range part1 {
		part1[i] = byte(i % 251)
	}
	full := append(append([]byte(nil), part1...), part2...)
	mInit := call("/api/v1/files/uploads", map[string]any{"filename": "book.pdf", "mime": "application/pdf", "size": len(full)})
	if mInit["upload_mode"] != "multipart" || mInit["part_count"] != float64(2) {
		t.Fatalf("分片初始化响应 = %v", mInit)
	}
	upID := mInit["upload_id"].(string)
	key := mInit["key"].(string)
	mParts := mInit["parts"].([]any)
	url1 := mParts[0].(map[string]any)["url"].(string)

	etag1 := putDirect(url1, part1)
	// 断点续传：查询已传分片与剩余待传 URL
	resume := call("/api/v1/files/parts", map[string]any{"key": key, "upload_id": upID, "size": len(full)})
	uploadedList := resume["uploaded_parts"].([]any)
	missingList := resume["parts"].([]any)
	if len(uploadedList) != 1 || len(missingList) != 1 {
		t.Fatalf("续传分片状态不符: uploaded=%d missing=%d", len(uploadedList), len(missingList))
	}
	if missingList[0].(map[string]any)["part_number"] != float64(2) {
		t.Fatalf("缺失分片应为 part 2: %v", missingList[0])
	}
	etag2 := putDirect(missingList[0].(map[string]any)["url"].(string), part2)
	compMulti := call("/api/v1/files/complete", map[string]any{
		"key": key, "upload_id": upID,
		"parts": []map[string]any{
			{"part_number": 1, "etag": etag1},
			{"part_number": 2, "etag": etag2},
		},
	})
	if got := getDirect(compMulti["url"].(string)); !bytes.Equal(got, full) {
		t.Fatalf("合并后的分片文件内容不一致: got=%d want=%d", len(got), len(full))
	}
}
