package uplink_test

import (
	"fmt"
	"testing"

	"github.com/xiaofeng/im/server/internal/gateway/uplink"
)

func TestRingLookupDistributionAndDeterminism(t *testing.T) {
	insts := []uplink.Instance{
		{ID: "l1", Addr: "10.0.0.1:9000"},
		{ID: "l2", Addr: "10.0.0.2:9000"},
		{ID: "l3", Addr: "10.0.0.3:9000"},
	}
	r := uplink.NewRing(0, insts)
	if r.Len() != 3 {
		t.Fatalf("Len = %d, want 3", r.Len())
	}

	counts := map[string]int{}
	const n = 3000
	for i := 0; i < n; i++ {
		uid := fmt.Sprintf("user-%d", i)
		in, ok := r.Lookup(uid)
		if !ok {
			t.Fatalf("uid %q 无映射", uid)
		}
		counts[in.ID]++
	}
	for _, id := range []string{"l1", "l2", "l3"} {
		if c := counts[id]; c < n/5 || c > n/2 {
			t.Errorf("实例 %s 分到 %d/%d 个 key，分布明显不均: %v", id, c, n, counts)
		}
	}

	// 实例输入顺序不同，构建出的环映射必须完全一致。
	r2 := uplink.NewRing(0, []uplink.Instance{insts[2], insts[0], insts[1]})
	for i := 0; i < 200; i++ {
		uid := fmt.Sprintf("user-%d", i)
		a, _ := r.Lookup(uid)
		b, _ := r2.Lookup(uid)
		if a != b {
			t.Fatalf("同一实例集合、不同顺序的环映射不一致: %s: %+v vs %+v", uid, a, b)
		}
	}

	// Instances 按 ID 排序返回。
	got := r.Instances()
	if len(got) != 3 || got[0].ID != "l1" || got[1].ID != "l2" || got[2].ID != "l3" {
		t.Errorf("Instances() = %+v", got)
	}
}

// 移除实例只影响原本属于它的 key；新增实例只影响落到新实例的 key。
func TestRingMigration(t *testing.T) {
	insts := []uplink.Instance{
		{ID: "l1", Addr: "a:1"},
		{ID: "l2", Addr: "a:2"},
		{ID: "l3", Addr: "a:3"},
	}
	r := uplink.NewRing(0, insts)
	const n = 3000
	uids := make([]string, n)
	for i := range uids {
		uids[i] = fmt.Sprintf("u-%d", i)
	}

	// 移除 l3：变化的 key 数必须恰好等于原本属于 l3 的 key 数，
	// 且没有任何原本属于 l1/l2 的 key 改变映射。
	ownedByL3 := 0
	for _, uid := range uids {
		if in, _ := r.Lookup(uid); in.ID == "l3" {
			ownedByL3++
		}
	}
	r2 := uplink.NewRing(0, insts[:2])
	moved := 0
	for _, uid := range uids {
		before, _ := r.Lookup(uid)
		after, _ := r2.Lookup(uid)
		if before.ID == after.ID {
			continue
		}
		moved++
		if before.ID != "l3" {
			t.Fatalf("移除 l3 却让原本属于 %s 的 key %s 迁移了", before.ID, uid)
		}
		if after.ID == "l3" {
			t.Fatalf("l3 已移除仍被映射: %s", uid)
		}
	}
	if moved != ownedByL3 {
		t.Errorf("迁移 key 数 = %d, 原属 l3 的 key 数 = %d", moved, ownedByL3)
	}

	// 新增 l4：变化的 key 全部是落入新实例的；未变的保持原映射。
	r4 := uplink.NewRing(0, append([]uplink.Instance{{ID: "l4", Addr: "a:4"}}, insts...))
	changed, newOwned := 0, 0
	for _, uid := range uids {
		before, _ := r.Lookup(uid)
		after, _ := r4.Lookup(uid)
		if after.ID == "l4" {
			newOwned++
		}
		if before.ID != after.ID {
			changed++
			if after.ID != "l4" {
				t.Fatalf("新增 l4 却把 key %s 从 %s 迁到了 %s", uid, before.ID, after.ID)
			}
		}
	}
	if changed != newOwned {
		t.Errorf("变化 key 数 = %d, 新实例分到 = %d", changed, newOwned)
	}
	if changed == 0 || changed >= n {
		t.Errorf("新增一个实例的迁移比例异常: %d/%d", changed, n)
	}
}

func TestRingEdgeCases(t *testing.T) {
	// 空实例集合。
	empty := uplink.NewRing(0, nil)
	if _, ok := empty.Lookup("u1"); ok {
		t.Error("空环不应返回实例")
	}
	if empty.Len() != 0 || empty.Instances() != nil {
		t.Errorf("空环 Len=%d Instances=%v", empty.Len(), empty.Instances())
	}
	var nilRing *uplink.Ring
	if _, ok := nilRing.Lookup("u1"); ok {
		t.Error("nil 环不应返回实例")
	}
	if nilRing.Len() != 0 || nilRing.Instances() != nil {
		t.Error("nil 环应安全返回空")
	}

	// 忽略空 ID/Addr；重复 ID 后者覆盖前者。
	r := uplink.NewRing(4, []uplink.Instance{
		{ID: "", Addr: "a:1"},
		{ID: "x", Addr: ""},
		{ID: "l1", Addr: "old:1"},
		{ID: "l1", Addr: "new:1"},
	})
	if r.Len() != 1 {
		t.Fatalf("Len = %d, want 1", r.Len())
	}
	got := r.Instances()
	if len(got) != 1 || got[0].Addr != "new:1" {
		t.Errorf("实例 = %+v, want 去重后最后一个", got)
	}
}
