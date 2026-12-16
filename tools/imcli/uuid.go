package main

import (
	"crypto/rand"
	"fmt"
	"time"
)

// newUUIDv7 生成一个 UUID v7（48 位毫秒时间戳 + 版本/变体 + 随机位），
// 用作 client_msg_id（协议要求 UUID v7，服务端按 (cid,sender,client_msg_id) 幂等）。
func newUUIDv7() (string, error) {
	return newUUIDv7At(time.Now())
}

func newUUIDv7At(t time.Time) (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[6:]); err != nil {
		return "", fmt.Errorf("生成 UUID: %w", err)
	}
	ms := uint64(t.UnixMilli())
	b[0] = byte(ms >> 40)
	b[1] = byte(ms >> 32)
	b[2] = byte(ms >> 24)
	b[3] = byte(ms >> 16)
	b[4] = byte(ms >> 8)
	b[5] = byte(ms)
	b[6] = (b[6] & 0x0f) | 0x70 // version 7
	b[8] = (b[8] & 0x3f) | 0x80 // variant RFC 4122
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
