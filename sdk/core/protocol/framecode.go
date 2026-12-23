package protocol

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

const (
	// MaxEncodeBytes 是客户端上行帧上限，与协议 64KB 约定一致。
	MaxEncodeBytes = 64 << 10
	// MaxDecodeBytes 是下行帧及解压后 body 的默认上限，给批量事件预留空间。
	MaxDecodeBytes = 2 << 20
	GzipThreshold  = 1 << 10
	gzipLevel      = 6
)

var ErrTooLarge = errors.New("protocol: 帧超过大小上限")

var gzipWriterPool = sync.Pool{New: func() any {
	w, _ := gzip.NewWriterLevel(nil, gzipLevel)
	return w
}}

var gzipReaderPool sync.Pool

// Marshal 编码 Frame。body 达到 1KB 时自动 gzip，不修改调用方对象。
func Marshal(f *framev1.Frame) ([]byte, error) {
	if f == nil {
		return nil, errors.New("protocol: Frame 不能为 nil")
	}
	if len(f.Body) >= GzipThreshold {
		compressed, err := gzipBody(f.Body)
		if err != nil {
			return nil, fmt.Errorf("protocol: 压缩 body: %w", err)
		}
		f = proto.Clone(f).(*framev1.Frame)
		f.Body = compressed
		f.Flags |= uint32(framev1.FrameFlag_FLAG_GZIP)
	}
	data, err := proto.Marshal(f)
	if err != nil {
		return nil, fmt.Errorf("protocol: 编码 Frame: %w", err)
	}
	if len(data) > MaxEncodeBytes {
		return nil, ErrTooLarge
	}
	return data, nil
}

// Unmarshal 按默认下行上限解码 Frame。
func Unmarshal(data []byte) (*framev1.Frame, error) {
	return UnmarshalLimit(data, MaxDecodeBytes)
}

// UnmarshalLimit 解码 Frame，并同时限制压缩输入与解压后 body 大小。
// maxBytes <= 0 时使用 MaxDecodeBytes。
func UnmarshalLimit(data []byte, maxBytes int) (*framev1.Frame, error) {
	if maxBytes <= 0 {
		maxBytes = MaxDecodeBytes
	}
	if len(data) > maxBytes {
		return nil, ErrTooLarge
	}
	f := &framev1.Frame{}
	if err := proto.Unmarshal(data, f); err != nil {
		return nil, fmt.Errorf("protocol: 解码 Frame: %w", err)
	}
	if f.Flags&uint32(framev1.FrameFlag_FLAG_GZIP) != 0 {
		body, err := gunzipBody(f.Body, maxBytes)
		if err != nil {
			return nil, fmt.Errorf("protocol: 解压 body: %w", err)
		}
		f.Body = body
	}
	return f, nil
}

func gzipBody(body []byte) ([]byte, error) {
	w := gzipWriterPool.Get().(*gzip.Writer)
	defer gzipWriterPool.Put(w)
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
	r, ok := gzipReaderPool.Get().(*gzip.Reader)
	if !ok || r == nil {
		var err error
		r, err = gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
	} else if err := r.Reset(bytes.NewReader(body)); err != nil {
		return nil, err
	}
	defer gzipReaderPool.Put(r)

	out := make([]byte, 0, min(len(body)*2, limit))
	buf := make([]byte, 4096)
	for {
		n, err := r.Read(buf)
		out = append(out, buf[:n]...)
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
