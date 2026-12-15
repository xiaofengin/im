// Package framecode 负责 Frame 的编解码。
//
// 规则（docs/design/protocol.md §1~§2）：
//   - 只走 Binary 帧；Text 帧由上层拒绝（4007）
//   - body 超过阈值时用 gzip 压缩并设置 FLAG_GZIP
package framecode

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"sync"

	"google.golang.org/protobuf/proto"

	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
)

// 上行帧大小上限。这是内存的硬防线：解码用的缓冲区按这个上限分配。
// 下行批量事件由服务端控制，因此更大（1MB，见 protocol.md §1）。
const (
	MaxDecodeBytes = 64 << 10
	MaxEncodeBytes = 1 << 20
	GzipThreshold  = 1 << 10
	gzipLevel      = 6
)

var (
	// ErrTooLarge 表示帧超过上限。
	ErrTooLarge = errors.New("framecode: 帧超过大小上限")
	// ErrTextFrame 表示收到了文本帧。
	ErrTextFrame = errors.New("framecode: 只支持二进制帧")
)

var gzipPool = sync.Pool{New: func() any {
	w, _ := gzip.NewWriterLevel(nil, gzipLevel)
	return w
}}

// readerPool 复用 gzip.Reader。注意 New 不能预创建 reader（空输入会报错），
// 首次解压时创建并放回池中。
var readerPool sync.Pool

// Marshal 把 Frame 编码为字节。body 超过 1KB 时自动 gzip。
func Marshal(f *framev1.Frame) ([]byte, error) {
	if len(f.Body) >= GzipThreshold {
		compressed, err := gzipBody(f.Body)
		if err != nil {
			return nil, fmt.Errorf("framecode: 压缩 body: %w", err)
		}
		f = proto.Clone(f).(*framev1.Frame)
		f.Body = compressed
		f.Flags |= uint32(framev1.FrameFlag_FLAG_GZIP)
	}
	return proto.Marshal(f)
}

// Unmarshal 把字节解码为 Frame。超过 MaxDecodeBytes 的输入直接拒绝，
// 防止恶意构造的大 buffer 撑爆内存。
func Unmarshal(data []byte) (*framev1.Frame, error) {
	return UnmarshalLimit(data, MaxDecodeBytes)
}

// UnmarshalLimit 与 Unmarshal 相同，但按调用方给定的大小上限校验
// （包括 gzip 解压后的 body 上限），用于网关把帧上限做成可配置的。
// maxBytes <= 0 时退回 MaxDecodeBytes。
func UnmarshalLimit(data []byte, maxBytes int) (*framev1.Frame, error) {
	if maxBytes <= 0 {
		maxBytes = MaxDecodeBytes
	}
	if len(data) > maxBytes {
		return nil, ErrTooLarge
	}
	f := &framev1.Frame{}
	if err := proto.Unmarshal(data, f); err != nil {
		return nil, fmt.Errorf("framecode: 解码 Frame: %w", err)
	}
	if f.Flags&uint32(framev1.FrameFlag_FLAG_GZIP) != 0 {
		body, err := gunzipBody(f.Body, maxBytes)
		if err != nil {
			return nil, fmt.Errorf("framecode: 解压 body: %w", err)
		}
		f.Body = body
	}
	return f, nil
}

func gzipBody(body []byte) ([]byte, error) {
	w := gzipPool.Get().(*gzip.Writer)
	defer gzipPool.Put(w)

	var buf bytes.Buffer
	buf.Grow(len(body)/2 + 64)
	w.Reset(&buf)
	if _, err := w.Write(body); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func gunzipBody(body []byte, limit int) ([]byte, error) {
	r, ok := readerPool.Get().(*gzip.Reader)
	if !ok || r == nil {
		var err error
		r, err = gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			return nil, fmt.Errorf("framecode: 解压 body: %w", err)
		}
	} else if err := r.Reset(bytes.NewReader(body)); err != nil {
		// Reset 失败后 reader 状态未定义，丢弃它而不是放回池中。
		return nil, fmt.Errorf("framecode: 解压 body: %w", err)
	}
	defer readerPool.Put(r)

	// 上限之内解不出来就是损坏的帧。
	out, err := readAllLimit(r, limit)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func readAllLimit(r *gzip.Reader, limit int) ([]byte, error) {
	var out []byte
	buf := make([]byte, 4096)
	for {
		n, err := r.Read(buf)
		out = append(out, buf[:n]...)
		// 先检查上限再处理 err：Read 可能在同一调用里返回最后一段数据
		// 与 io.EOF，若先按 EOF 返回就会漏掉最后一次长度检查
		// （一次读 <= len(buf) 的解压炸弹会绕过上限）。
		if len(out) > limit {
			return nil, ErrTooLarge
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return out, nil
			}
			return nil, err
		}
	}
}
