package push

import (
	"context"
	"testing"

	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

type fakeBadgeQuerier struct {
	rows []sqlcgen.ListUserBadgeUnreadsRow
	err  error
	uid  string
}

func (f *fakeBadgeQuerier) ListUserBadgeUnreads(_ context.Context, uid string) ([]sqlcgen.ListUserBadgeUnreadsRow, error) {
	f.uid = uid
	return f.rows, f.err
}

func TestBadgeCalculatorCompute(t *testing.T) {
	q := &fakeBadgeQuerier{rows: []sqlcgen.ListUserBadgeUnreadsRow{
		{MsgCount: 10, ReadMsgIndex: 7},
		{MsgCount: 5, ReadMsgIndex: 5},
		{MsgCount: 3, ReadMsgIndex: 9}, // 防御 read > msg_count 不扣成负数
	}}
	c, err := NewBadgeCalculator(q)
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.Compute(context.Background(), "alice")
	if err != nil || got != 3 || q.uid != "alice" {
		t.Fatalf("角标计算 = %d, err=%v, want 3", got, err)
	}
}
