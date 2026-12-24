package upload

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
)

type fakeBackend struct {
	mu         sync.Mutex
	objects    map[string][]byte
	etags      map[string]string
	uploads    int
	putCalls   int
	failPartPn int
	failTimes  int
	slowPut    bool
	aborted    int
}

func newFakeBackend() *fakeBackend {
	return &fakeBackend{objects: map[string][]byte{}, etags: map[string]string{}}
}

func (b *fakeBackend) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/files/uploads", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer good-jwt" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req struct {
			Filename string `json:"filename"`
			MIME     string `json:"mime"`
			Size     int64  `json:"size"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		b.mu.Lock()
		b.uploads++
		mode := "put"
		if req.Size > 1024 {
			mode = "multipart"
		}
		b.mu.Unlock()
		base := "http://" + r.Host
		if mode == "put" {
			writeJSON(w, map[string]any{"key": "uploads/k1", "upload_mode": "put", "put_url": base + "/s3/uploads/k1"})
			return
		}
		pc := int((req.Size + 1023) / 1024)
		parts := make([]map[string]any, 0, pc)
		for i := 1; i <= pc; i++ {
			parts = append(parts, map[string]any{"part_number": i, "url": base + fmt.Sprintf("/s3/uploads/k1?pn=%d", i)})
		}
		writeJSON(w, map[string]any{
			"key": "uploads/k1", "upload_mode": "multipart", "upload_id": "upl-1", "part_size": 1024, "part_count": pc, "parts": parts,
		})
	})

	mux.HandleFunc("POST /api/v1/files/parts", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Key         string `json:"key"`
			UploadID    string `json:"upload_id"`
			PartNumbers []int  `json:"part_numbers"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		b.mu.Lock()
		defer b.mu.Unlock()
		upList := []map[string]any{}
		pList := []map[string]any{}
		want := map[int]bool{}
		for _, n := range req.PartNumbers {
			want[n] = true
		}
		for _, k := range []string{"1", "2", "3"} {
			pn, _ := strconv.Atoi(k)
			if !want[pn] {
				continue
			}
			etagKey := "pn:" + k
			if e, ok := b.etags[etagKey]; ok {
				upList = append(upList, map[string]any{"part_number": pn, "etag": e, "size": len(b.objects[etagKey])})
			} else {
				pList = append(pList, map[string]any{"part_number": pn, "url": fmt.Sprintf("http://%s/s3/%s?pn=%d", r.Host, req.Key, pn)})
			}
		}
		writeJSON(w, map[string]any{"uploaded_parts": upList, "parts": pList})
	})

	mux.HandleFunc("POST /api/v1/files/complete", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"key": "uploads/k1", "size": 2048, "width": 640, "height": 480, "format": "png", "thumb_key": "thumbs/k1.jpg"})
	})

	mux.HandleFunc("POST /api/v1/files/abort", func(w http.ResponseWriter, r *http.Request) {
		b.mu.Lock()
		b.aborted++
		b.mu.Unlock()
		writeJSON(w, map[string]any{"aborted": true})
	})

	mux.HandleFunc("PUT /s3/", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		q := r.URL.Query().Get("pn")
		pn, _ := strconv.Atoi(q)
		if b.slowPut {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(3 * time.Second):
			}
		}
		b.mu.Lock()
		b.putCalls++
		b.mu.Unlock()
		if pn == b.failPartPn {
			b.mu.Lock()
			b.failTimes--
			remaining := b.failTimes
			if remaining >= 0 {
				// 模拟“服务端已收到并保存分片但响应 500”的歧义场景
				b.etags["pn:"+q] = fmt.Sprintf(`"etag-saved-%s"`, q)
				b.objects["pn:"+q] = raw
			}
			b.mu.Unlock()
			if remaining >= 0 {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
		}
		b.mu.Lock()
		b.etags["pn:"+q] = fmt.Sprintf(`"etag-%s"`, q)
		b.objects["pn:"+q] = raw
		b.mu.Unlock()
		w.Header().Set("ETag", fmt.Sprintf(`"etag-%s"`, q))
		w.WriteHeader(http.StatusOK)
	})
	return mux
}

func writeJSON(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": data})
}

func TestUploaderSinglePutRetryAndContent(t *testing.T) {
	fb := newFakeBackend()
	fb.failPartPn = 0 // 单 PUT pn=0：第一次 500，第二次成功
	fb.failTimes = 1
	srv := httptest.NewServer(fb.handler())
	defer srv.Close()

	u, err := New(Config{BaseURL: srv.URL, TokenFunc: func() (string, error) { return "good-jwt", nil }})
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var progress []int64
	req := Request{FileName: "a.png", MIMEType: "image/png", MessageType: uint32(messagev1.MsgType_MSG_IMAGE), Data: make([]byte, 100), MaxRetries: 2}
	res, err := u.Upload(context.Background(), req, func(sent, total int64) {
		mu.Lock()
		progress = append(progress, sent)
		mu.Unlock()
	})
	if err != nil {
		t.Fatalf("单 PUT 重试后应成功: %v", err)
	}
	if res.URL == "" || res.ThumbURL == "" {
		t.Fatalf("上传结果 URL 为空: %+v", res)
	}
	// 注：complete 返回 640x480，缩略图 URL 用 thumb_key 拼稳定地址
	mt, content, err := u.BuildContent(req, res)
	if err != nil || mt != messagev1.MsgType_MSG_IMAGE {
		t.Fatalf("BuildContent 失败: %v", err)
	}
	imgContent := &messagev1.ImageContent{}
	if err := proto.Unmarshal(content, imgContent); err != nil || imgContent.GetUrl() == "" {
		t.Fatalf("ImageContent 解析失败: %v", err)
	}
	for i := 1; i < len(progress); i++ {
		if progress[i] < progress[i-1] {
			t.Fatalf("进度回退: %v", progress)
		}
	}
}

func TestUploaderMultipartResumeViaListParts(t *testing.T) {
	fb := newFakeBackend()
	// part 2 第一次请求服务端已落盘但回 500；重试前查询 ListParts 应直接复用 ETag 不再重传 part 2
	fb.failPartPn = 2
	fb.failTimes = 0
	srv := httptest.NewServer(fb.handler())
	defer srv.Close()
	u, _ := New(Config{BaseURL: srv.URL, TokenFunc: func() (string, error) { return "good-jwt", nil }})

	data := bytes.Repeat([]byte("x"), 2500) // 3 个分片（1024+1024+452）
	res, err := u.Upload(context.Background(), Request{
		FileName: "f.bin", MIMEType: "application/octet-stream", FileSize: int64(len(data)), Data: data, MaxRetries: 2,
	}, nil)
	if err != nil {
		t.Fatalf("分片上传失败: %v", err)
	}
	if res.ObjectKey != "uploads/k1" {
		t.Fatalf("object key = %s", res.ObjectKey)
	}
	fb.mu.Lock()
	totalPuts := fb.putCalls
	fb.mu.Unlock()
	// 3 个分片，其中第 2 片 PUT 1 次失败（已落盘），重试走 ListParts 不再 PUT => 总 PUT 应为 3（而不是 4）
	if totalPuts != 3 {
		t.Fatalf("PUT 总次数 = %d, want 3（已落盘分片不应重传）", totalPuts)
	}
}

func TestUploaderCancel(t *testing.T) {
	fb := newFakeBackend()
	fb.slowPut = true
	srv := httptest.NewServer(fb.handler())
	defer srv.Close()
	u, _ := New(Config{BaseURL: srv.URL, TokenFunc: func() (string, error) { return "good-jwt", nil }})

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	data := bytes.Repeat([]byte("y"), 2048)
	_, err := u.Upload(ctx, Request{FileName: "f.bin", MIMEType: "video/mp4", FileSize: int64(len(data)), Data: data, MaxRetries: 3}, nil)
	if CodeOf(err) != CodeCanceled {
		t.Fatalf("取消上传错误码 = %d (%v), want %d", CodeOf(err), err, CodeCanceled)
	}
	fb.mu.Lock()
	aborted := fb.aborted
	fb.mu.Unlock()
	if aborted < 1 {
		t.Fatal("分片上传取消后应尽力调用 abort")
	}
}
