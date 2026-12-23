package protocol

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"errors"
	"strings"
	"sync"
	"testing"

	"google.golang.org/protobuf/proto"

	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
)

func TestFrameRoundTrip(t *testing.T) {
	for name, body := range map[string]string{
		"小帧不压缩": "hello",
		"大帧压缩":  strings.Repeat("a", 4096),
	} {
		t.Run(name, func(t *testing.T) {
			src := &framev1.Frame{Cmd: 200, ReqId: 42, Body: []byte(body), TraceId: "trace"}
			originalFlags := src.Flags
			originalLen := len(src.Body)
			data, err := Marshal(src)
			if err != nil {
				t.Fatal(err)
			}
			if src.Flags != originalFlags || len(src.Body) != originalLen {
				t.Fatal("Marshal 修改了输入")
			}
			got, err := Unmarshal(data)
			if err != nil {
				t.Fatal(err)
			}
			if got.Cmd != 200 || got.ReqId != 42 || got.TraceId != "trace" || string(got.Body) != body {
				t.Fatalf("往返结果 = %+v", got)
			}
			compressed := got.Flags&uint32(framev1.FrameFlag_FLAG_GZIP) != 0
			if compressed != (len(body) >= GzipThreshold) {
				t.Fatalf("gzip flag = %v, body len = %d", compressed, len(body))
			}
		})
	}
	if _, err := Marshal(nil); err == nil {
		t.Fatal("nil Frame 应报错")
	}
}

func TestFrameLimitsAndInvalidData(t *testing.T) {
	f := &framev1.Frame{Cmd: 101, Body: []byte("hello")}
	data, err := proto.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := UnmarshalLimit(data, len(data)); err != nil {
		t.Fatalf("恰好等于上限: %v", err)
	}
	if _, err := UnmarshalLimit(data, len(data)-1); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("超过上限: %v", err)
	}
	if _, err := UnmarshalLimit(data, 0); err != nil {
		t.Fatalf("默认上限: %v", err)
	}
	if _, err := Unmarshal([]byte{0xff, 0xfe}); err == nil {
		t.Fatal("垃圾数据应报错")
	}
	randomBody := make([]byte, MaxEncodeBytes+1)
	if _, err := rand.Read(randomBody); err != nil {
		t.Fatal(err)
	}
	tooLarge := &framev1.Frame{Body: randomBody}
	if _, err := Marshal(tooLarge); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("超大上行帧: %v", err)
	}
}

func TestGzipBombAndCorruption(t *testing.T) {
	zeros := make([]byte, 4<<20)
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(zeros); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	f := &framev1.Frame{Flags: uint32(framev1.FrameFlag_FLAG_GZIP), Body: buf.Bytes()}
	data, err := proto.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Unmarshal(data); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("gzip 炸弹: %v", err)
	}
	f.Body = []byte("not-gzip")
	data, err = proto.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Unmarshal(data); err == nil {
		t.Fatal("损坏 gzip 应报错")
	}
}

func TestFrameConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	errCh := make(chan error, 32)
	for i := range 32 {
		wg.Go(func() {
			body := strings.Repeat(string(rune('a'+i%26)), 2048)
			for range 50 {
				data, err := Marshal(&framev1.Frame{Cmd: uint32(i), Body: []byte(body)})
				if err != nil {
					errCh <- err
					return
				}
				if _, err := Unmarshal(data); err != nil {
					errCh <- err
					return
				}
			}
		})
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Error(err)
	}
}
