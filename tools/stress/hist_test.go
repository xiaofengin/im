package main

import (
	"testing"
	"time"
)

func TestLatencyHistBucketsAndDelta(t *testing.T) {
	h := &LatencyHist{}
	for i := 0; i < 100; i++ {
		h.Observe(1 * time.Millisecond)
	}
	snap := DeltaSummary(h, nil)
	if snap.Count != 100 || snap.P50Ms < 1 || snap.P50Ms > 2.5 {
		t.Fatalf("单值 1ms 统计异常: %+v", snap)
	}
	// 再写 50 个 10ms 样本求差值
	prev := &LatencyHist{}
	for i := range prev.counts {
		prev.counts[i].Store(h.counts[i].Load())
	}
	for i := 0; i < 50; i++ {
		h.Observe(10 * time.Millisecond)
	}
	diff := DeltaSummary(h, prev)
	if diff.Count != 50 || diff.P50Ms < 10 || diff.P50Ms > 16 {
		t.Fatalf("差值分位数异常: %+v", diff)
	}
}
