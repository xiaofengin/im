package push

import (
	"context"
	"errors"
	"math"

	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

// BadgeQuerier 是角标未读查询依赖（*sqlcgen.Queries 实现）。
type BadgeQuerier interface {
	ListUserBadgeUnreads(ctx context.Context, uid string) ([]sqlcgen.ListUserBadgeUnreadsRow, error)
}

// BadgeCalculator 计算用户总角标未读数，排除免打扰与已离开会话（SQL 侧过滤）。
type BadgeCalculator struct {
	q BadgeQuerier
}

func NewBadgeCalculator(q BadgeQuerier) (*BadgeCalculator, error) {
	if q == nil {
		return nil, errors.New("push: BadgeQuerier 不能为 nil")
	}
	return &BadgeCalculator{q: q}, nil
}

// Compute 计算 uid 当前总角标：仅累加 max(0, msg_count - read_msg_index)。
func (c *BadgeCalculator) Compute(ctx context.Context, uid string) (int64, error) {
	rows, err := c.q.ListUserBadgeUnreads(ctx, uid)
	if err != nil {
		return 0, err
	}
	var total uint64
	for _, r := range rows {
		if r.MsgCount > r.ReadMsgIndex {
			total += r.MsgCount - r.ReadMsgIndex
		}
		if total > 1_000_000 || total > math.MaxInt32 {
			return 1_000_000, nil
		}
	}
	return int64(total), nil
}
