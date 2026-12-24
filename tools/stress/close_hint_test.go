package main

import "testing"

func TestCloseCodeHintDelayParsing(t *testing.T) {
	d, ok := CloseCodeHintDelay(4010, `{"retry_after": 3}`, nil)
	if !ok || d.Seconds() != 3 {
		t.Fatalf("4010 retry_after 解析异常: d=%v ok=%v", d, ok)
	}
	d2, ok2 := CloseCodeHintDelay(4011, `{"spread": 60}`, func() float64 { return 0.5 })
	if !ok2 || d2.Seconds() != 30 {
		t.Fatalf("4011 spread 解析异常: d=%v ok=%v", d2, ok2)
	}
	if _, ok := CloseCodeHintDelay(4002, "kick", nil); ok {
		t.Fatal("4002 踢下线不应给重连延迟提示")
	}
}
