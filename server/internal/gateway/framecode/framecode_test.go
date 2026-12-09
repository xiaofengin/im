package framecode_test

import (
	"bytes"
	"compress/gzip"
	"errors"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/internal/gateway/framecode"
)

func roundTrip(t *testing.T, f *framev1.Frame) *framev1.Frame {
	t.Helper()
	data, err := framecode.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	got, err := framecode.Unmarshal(data)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestRoundTripSmallBody(t *testing.T) {
	src := &framev1.Frame{
		Cmd:     uint32(framev1.Cmd_CMD_SEND_MSG),
		ReqId:   42,
		Flags:   0,
		Code:    0,
		Msg:     "",
		Body:    []byte("hello"),
		TraceId: "t-1",
	}
	got := roundTrip(t, src)
	if got.Cmd != src.Cmd || got.ReqId != src.ReqId || got.TraceId != src.TraceId {
		t.Errorf("头部字段丢失: %+v", got)
	}
	if string(got.Body) != "hello" {
		t.Errorf("body = %q", got.Body)
	}
	// 小 body 不压缩。
	if got.Flags&uint32(framev1.FrameFlag_FLAG_GZIP) != 0 {
		t.Error("小 body 不应设置 FLAG_GZIP")
	}
}

func TestRoundTripLargeBody(t *testing.T) {
	big := strings.Repeat("a", 4096)
	src := &framev1.Frame{Cmd: 400, Body: []byte(big)}
	got := roundTrip(t, src)
	if got.Flags&uint32(framev1.FrameFlag_FLAG_GZIP) == 0 {
		t.Error("大 body 应设置 FLAG_GZIP")
	}
	if string(got.Body) != big {
		t.Errorf("解压后 body 长度 = %d", len(got.Body))
	}
}

// Marshal 不应修改调用方的 Frame。
func TestMarshalDoesNotMutateInput(t *testing.T) {
	src := &framev1.Frame{Cmd: 400, Body: []byte(strings.Repeat("x", 4096))}
	origFlags := src.Flags
	origLen := len(src.Body)
	if _, err := framecode.Marshal(src); err != nil {
		t.Fatal(err)
	}
	if src.Flags != origFlags {
		t.Error("Marshal 修改了输入的 flags")
	}
	if len(src.Body) != origLen {
		t.Error("Marshal 修改了输入的 body")
	}
}

func TestUnmarshalRejectsOversize(t *testing.T) {
	big := make([]byte, framecode.MaxDecodeBytes+1)
	if _, err := framecode.Unmarshal(big); !errors.Is(err, framecode.ErrTooLarge) {
		t.Errorf("err = %v, want ErrTooLarge", err)
	}
}

func TestUnmarshalRejectsGarbage(t *testing.T) {
	if _, err := framecode.Unmarshal([]byte{0xff, 0xfe, 0x00}); err == nil {
		t.Error("垃圾数据应解码失败")
	}
}

// gzip 炸弹：压缩比极高但解压后超过上限的输入必须被拒绝。
func TestGzipBomb(t *testing.T) {
	zeros := make([]byte, 4<<20) // 4MB 全零，gzip 压缩后只有几 KB
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(zeros); err != nil {
		t.Fatal(err)
	}
	w.Close()

	compressed := buf.Bytes()
	f := &framev1.Frame{Cmd: 400, Flags: uint32(framev1.FrameFlag_FLAG_GZIP), Body: compressed}
	data, err := proto.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := framecode.Unmarshal(data); !errors.Is(err, framecode.ErrTooLarge) {
		t.Errorf("gzip 炸弹应被拒绝, got %v", err)
	}
}

// 损坏的 gzip 数据应报解码错误而不是 panic。
func TestCorruptGzip(t *testing.T) {
	f := &framev1.Frame{Cmd: 400, Flags: uint32(framev1.FrameFlag_FLAG_GZIP), Body: []byte("not-gzip")}
	data, err := proto.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := framecode.Unmarshal(data); err == nil {
		t.Error("损坏的 gzip 应解码失败")
	}
}

// 并发使用必须安全（池的正确性）。
func TestConcurrent(t *testing.T) {
	done := make(chan struct{}, 64)
	for i := range 64 {
		go func(i int) {
			defer func() { done <- struct{}{} }()
			body := strings.Repeat(string(rune('a'+i%26)), 2048)
			for range 100 {
				f := &framev1.Frame{Cmd: uint32(i), Body: []byte(body)}
				data, err := framecode.Marshal(f)
				if err != nil {
					t.Error(err)
					return
				}
				if _, err := framecode.Unmarshal(data); err != nil {
					t.Error(err)
					return
				}
			}
		}(i)
	}
	for range 64 {
		<-done
	}
}
