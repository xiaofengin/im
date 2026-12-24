package main

import (
	"math"
	"sync/atomic"
	"time"
)

const (
	histSubBuckets = 4
	histMaxOctave  = 32 // 覆盖到 2^32 ns ≈ 4.29s；溢出桶为最后一个
	histBuckets    = histMaxOctave*histSubBuckets + 1
)

// LatencyHist 是无锁对数分桶延迟直方图，支持并发高吞吐 Observe 与快照差值分位数计算。
type LatencyHist struct {
	counts [histBuckets]atomic.Uint64
	sumNs  atomic.Int64
	maxNs  atomic.Int64
}

// histIndex 把纳秒值映射到 4 子桶/倍程的分桶索引。
func histIndex(ns time.Duration) int {
	if ns <= 0 {
		return 0
	}
	v := uint64(ns)
	oct := 0
	// 找最高有效位位置（2^oct <= v < 2^(oct+1)）
	oct = bitsLen64(v) - 1
	base := uint64(1) << oct
	subSize := base / uint64(histSubBuckets)
	sub := int((v - base) / subSize)
	idx := oct*histSubBuckets + sub
	if idx >= histBuckets-1 {
		return histBuckets - 1
	}
	return idx
}

func bitsLen64(v uint64) int {
	n := 0
	for v > 0 {
		v >>= 1
		n++
	}
	return n
}

func bucketUpperNs(idx int) time.Duration {
	oct := idx / histSubBuckets
	sub := idx % histSubBuckets
	base := uint64(1) << oct
	upper := base + uint64(sub+1)*base/uint64(histSubBuckets)
	if upper > math.MaxInt64/2 {
		return 24 * time.Hour
	}
	return time.Duration(upper)
}

func (h *LatencyHist) Observe(d time.Duration) {
	if d < 0 {
		d = 0
	}
	h.counts[histIndex(d)].Add(1)
	h.sumNs.Add(int64(d))
	for {
		old := h.maxNs.Load()
		if int64(d) <= old || h.maxNs.CompareAndSwap(old, int64(d)) {
			return
		}
	}
}

// HistSummary 是一段时间内的延迟统计快照。
type HistSummary struct {
	Count  uint64  `json:"count"`
	MeanMs float64 `json:"mean_ms"`
	P50Ms  float64 `json:"p50_ms"`
	P95Ms  float64 `json:"p95_ms"`
	P99Ms  float64 `json:"p99_ms"`
	MaxMs  float64 `json:"max_ms"`
}

// Delta 计算 curr - prev 的差值摘要（prev 为 nil 时直接对 curr 求值）。
func DeltaSummary(curr, prev *LatencyHist) HistSummary {
	var c, p [histBuckets]uint64
	var sumNs, maxNs int64
	if curr != nil {
		sumNs = curr.sumNs.Load()
		maxNs = curr.maxNs.Load()
		for i := range c {
			c[i] = curr.counts[i].Load()
		}
	}
	if prev != nil {
		var prevSum int64 = prev.sumNs.Load()
		for i := range p {
			p[i] = prev.counts[i].Load()
			if c[i] >= p[i] {
				c[i] -= p[i]
			}
		}
		sumNs -= prevSum
	}
	var out HistSummary
	var total uint64
	for i := range c {
		total += c[i]
	}
	out.Count = total
	if total == 0 {
		return out
	}
	out.MeanMs = float64(sumNs) / float64(total) / float64(time.Millisecond)
	out.P50Ms = quantileMs(c[:], total, 0.50)
	out.P95Ms = quantileMs(c[:], total, 0.95)
	out.P99Ms = quantileMs(c[:], total, 0.99)
	if maxNs > 0 {
		out.MaxMs = float64(maxNs) / float64(time.Millisecond)
	}
	return out
}

func quantileMs(counts []uint64, total uint64, q float64) float64 {
	target := uint64(math.Ceil(q * float64(total)))
	var acc uint64
	for i := 0; i < len(counts); i++ {
		acc += counts[i]
		if acc >= target {
			upper := float64(bucketUpperNs(i)) / float64(time.Millisecond)
			return math.Round(upper*100) / 100
		}
	}
	return 0
}
