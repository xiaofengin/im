// Package channel 实现频道的创建、成员关系与 cid 规则（P3-4 起）。
//
// # 单聊 cid 规则（docs/design/database.md §1.1）
//
//	s:{较小 uid}:{较大 uid}，按字节序比较
//
// uid 只允许 [a-z0-9_-]、长度 1..64，因此不含冒号，cid 可以无歧义地解析。
// 双方计算结果一致，所以单聊频道的 cid 天然幂等；成员就是 cid 中的两个
// uid（单聊不写 channel_members 表）。
//
// # 先创建会话再聊天
//
// 按 docs/design/conversation.md 的设计，系统不会在发送消息时自动创建会话。
// Service.CreateSingle 是显式创建单聊会话的原语（cmd 501 / REST 创建会话
// 以及后续业务复用它），只负责 channels 行与双方的 user_conversations 行；
// channel.created 事件（110）与重新创建的恢复逻辑由会话创建层（P7-2）组合。
package channel

import (
	"errors"
	"fmt"
	"strings"
)

const (
	// SinglePrefix 是单聊 cid 的前缀。
	SinglePrefix = "s:"
	// MaxUIDLen 是 uid 最大长度（字符）。
	MaxUIDLen = 64
)

var (
	// ErrInvalidUID 表示 uid 为空、超长或包含 [a-z0-9_-] 以外的字符。
	ErrInvalidUID = errors.New("channel: uid 非法")
	// ErrSameUID 表示单聊双方是同一个用户。
	ErrSameUID = errors.New("channel: 单聊双方不能是同一个用户")
	// ErrInvalidCID 表示 cid 不符合单聊 cid 规则（前缀、格式、排序等）。
	ErrInvalidCID = errors.New("channel: 单聊 cid 非法")
	// ErrNotMember 表示 uid 不是该单聊会话的成员。
	ErrNotMember = errors.New("channel: 用户不是会话成员")
)

// ValidateUID 校验 uid 是否符合规范：[a-z0-9_-]，长度 1..64。
func ValidateUID(uid string) error {
	if uid == "" {
		return fmt.Errorf("%w: 不能为空", ErrInvalidUID)
	}
	if len(uid) > MaxUIDLen {
		return fmt.Errorf("%w: 长度 %d 超过 %d", ErrInvalidUID, len(uid), MaxUIDLen)
	}
	for i := 0; i < len(uid); i++ {
		c := uid[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			continue
		}
		return fmt.Errorf("%w: %q 含非法字符 %q", ErrInvalidUID, uid, c)
	}
	return nil
}

// SingleCID 按规则生成单聊 cid：s:{较小 uid}:{较大 uid}（按字节序比较）。
//
// uid 非法返回 ErrInvalidUID；双方相同返回 ErrSameUID。
func SingleCID(uidA, uidB string) (string, error) {
	if err := ValidateUID(uidA); err != nil {
		return "", fmt.Errorf("uid_a: %w", err)
	}
	if err := ValidateUID(uidB); err != nil {
		return "", fmt.Errorf("uid_b: %w", err)
	}
	if uidA == uidB {
		return "", fmt.Errorf("%w: %s", ErrSameUID, uidA)
	}
	low, high := uidA, uidB
	if low > high {
		low, high = high, low
	}
	return SinglePrefix + low + ":" + high, nil
}

// ParseSingleCID 解析并校验单聊 cid，返回排序后的两个 uid（较小者在前）。
//
// 必须是规范形式：前缀 s:、恰好一个分隔冒号、两个合法且不同的 uid、
// 较小 uid 在前。任何不符都返回 ErrInvalidCID。
func ParseSingleCID(cid string) (uidA, uidB string, err error) {
	rest, ok := strings.CutPrefix(cid, SinglePrefix)
	if !ok {
		return "", "", fmt.Errorf("%w: 缺少前缀 %q: %q", ErrInvalidCID, SinglePrefix, cid)
	}
	a, b, ok := strings.Cut(rest, ":")
	if !ok {
		return "", "", fmt.Errorf("%w: 缺少分隔符: %q", ErrInvalidCID, cid)
	}
	if err := ValidateUID(a); err != nil {
		return "", "", fmt.Errorf("%w: %q", ErrInvalidCID, cid)
	}
	if err := ValidateUID(b); err != nil {
		return "", "", fmt.Errorf("%w: %q", ErrInvalidCID, cid)
	}
	if a == b {
		return "", "", fmt.Errorf("%w: 双方相同: %q", ErrInvalidCID, cid)
	}
	if a > b {
		return "", "", fmt.Errorf("%w: uid 未按字节序排序: %q", ErrInvalidCID, cid)
	}
	return a, b, nil
}

// SinglePeer 返回单聊会话中 uid 的对方 uid。uid 不在会话中返回 ErrNotMember；
// cid 非法返回 ErrInvalidCID。
func SinglePeer(cid, uid string) (string, error) {
	a, b, err := ParseSingleCID(cid)
	if err != nil {
		return "", err
	}
	switch uid {
	case a:
		return b, nil
	case b:
		return a, nil
	default:
		return "", fmt.Errorf("%w: uid=%s cid=%s", ErrNotMember, uid, cid)
	}
}
