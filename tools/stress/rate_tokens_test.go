package main

import "testing"

func TestRateTokensNeverOverdrawAndCapBurst(t *testing.T) {
	r := newRateTokens(100) // 初始 burst = 100*0.1+32 = 42
	got := 0
	for r.tryTake() {
		got++
	}
	if got != int(r.burst) || got < 32 {
		t.Fatalf("初始可取 token 应等于 burst=%d，实际 %d", r.burst, got)
	}
	if r.tryTake() {
		t.Fatal("桶空时不应继续取出 token")
	}
}
