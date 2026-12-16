package read

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/redis/go-redis/v9"
)

const (
	// PendingKeyPrefix 是已读合并写缓冲的 Redis 键前缀：read:pending:{uid}。
	// Hash 的 field 是 cid，value 是待写入的 read_seq（十进制字符串）。
	PendingKeyPrefix = "read:pending:"
)

// PendingStore 是已读合并写缓冲。生产实现为 RedisPending；Redis 不可用时
// Service 会退回直接落库，保证已读不丢。
type PendingStore interface {
	// Merge 把 (uid, cid) 的待写位置合并为 max(现有, seq)，返回合并后的值。
	Merge(ctx context.Context, uid, cid string, seq uint64) (uint64, error)
	// Get 读取当前待写位置；不存在返回 (0, false, nil)。
	Get(ctx context.Context, uid, cid string) (uint64, bool, error)
	// CompareAndDelete 仅当当前待写位置仍等于 seq 时删除该字段（防止覆盖
	// 清理期间新上报的更大值）。
	CompareAndDelete(ctx context.Context, uid, cid string, seq uint64) error
}

// RedisPending 用 Redis Hash 实现 PendingStore。
type RedisPending struct {
	client redis.UniversalClient
}

// NewRedisPending 创建 RedisPending。client 不能为 nil。
func NewRedisPending(client redis.UniversalClient) (*RedisPending, error) {
	if client == nil {
		return nil, errors.New("read: redis client 不能为 nil")
	}
	return &RedisPending{client: client}, nil
}

var _ PendingStore = (*RedisPending)(nil)

func pendingHashKey(uid string) string { return PendingKeyPrefix + uid }

// mergeScript 原子地取最大值并写入。
//
// seq 以十进制字符串传递并在 Lua 中按「长度 → 字典序」比较，避免超过
// 2^53 的 uint64 转成 Lua number 后丢精度（与路由表 conn_id 的处理一致）。
var mergeScript = redis.NewScript(`
local cur = redis.call('HGET', KEYS[1], ARGV[1])
local new = ARGV[2]
if (not cur) or (#new > #cur) or (#new == #cur and new > cur) then
  redis.call('HSET', KEYS[1], ARGV[1], new)
  return new
end
return cur
`)

// compareAndDeleteScript 比对后删除，避免删掉清理期间新上报的更大值。
var compareAndDeleteScript = redis.NewScript(`
local cur = redis.call('HGET', KEYS[1], ARGV[1])
if cur == ARGV[2] then
  redis.call('HDEL', KEYS[1], ARGV[1])
  return 1
end
return 0
`)

func (p *RedisPending) Merge(ctx context.Context, uid, cid string, seq uint64) (uint64, error) {
	if uid == "" || cid == "" {
		return 0, errors.New("read: Merge 的 uid/cid 不能为空")
	}
	res, err := mergeScript.Run(ctx, p.client, []string{pendingHashKey(uid)},
		cid, strconv.FormatUint(seq, 10)).Text()
	if err != nil {
		return 0, fmt.Errorf("read: 合并待写已读(%s, %s): %w", uid, cid, err)
	}
	merged, err := strconv.ParseUint(res, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("read: 解析待写已读 %q: %w", res, err)
	}
	return merged, nil
}

func (p *RedisPending) Get(ctx context.Context, uid, cid string) (uint64, bool, error) {
	if uid == "" || cid == "" {
		return 0, false, errors.New("read: Get 的 uid/cid 不能为空")
	}
	res, err := p.client.HGet(ctx, pendingHashKey(uid), cid).Result()
	if errors.Is(err, redis.Nil) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("read: 读取待写已读(%s, %s): %w", uid, cid, err)
	}
	seq, err := strconv.ParseUint(res, 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("read: 解析待写已读 %q: %w", res, err)
	}
	return seq, true, nil
}

func (p *RedisPending) CompareAndDelete(ctx context.Context, uid, cid string, seq uint64) error {
	if uid == "" || cid == "" {
		return errors.New("read: CompareAndDelete 的 uid/cid 不能为空")
	}
	if _, err := compareAndDeleteScript.Run(ctx, p.client, []string{pendingHashKey(uid)},
		cid, strconv.FormatUint(seq, 10)).Result(); err != nil {
		return fmt.Errorf("read: 清理待写已读(%s, %s): %w", uid, cid, err)
	}
	return nil
}
