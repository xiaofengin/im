package conn

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
)

type pingCall struct {
	cmd framev1.Cmd
	err error
}

type fakePinger struct {
	calls chan pingCall
	err   error
	block bool
}

func newFakePinger() *fakePinger {
	return &fakePinger{calls: make(chan pingCall, 128)}
}

func (p *fakePinger) Request(ctx context.Context, cmd framev1.Cmd, _, _ proto.Message) error {
	p.calls <- pingCall{cmd: cmd, err: ctx.Err()}
	if p.block {
		<-ctx.Done()
		return ctx.Err()
	}
	return p.err
}

func waitPing(t *testing.T, p *fakePinger) pingCall {
	t.Helper()
	select {
	case call := <-p.calls:
		if call.cmd != framev1.Cmd_CMD_PING {
			t.Fatalf("cmd = %d", call.cmd)
		}
		return call
	case <-time.After(2 * time.Second):
		t.Fatal("等待 PING 超时")
		return pingCall{}
	}
}

func TestHeartbeatIntervalAndProbe(t *testing.T) {
	p := newFakePinger()
	h, err := NewHeartbeat(p, HeartbeatOptions{Interval: 20 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	h.Start()
	_ = waitPing(t, p)
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}

	p = newFakePinger()
	h, _ = NewHeartbeat(p, HeartbeatOptions{Interval: time.Hour})
	h.Start()
	h.Probe()
	h.Probe()
	_ = waitPing(t, p)
	select {
	case call := <-p.calls:
		t.Fatalf("重复 Probe 应合并: %+v", call)
	case <-time.After(30 * time.Millisecond):
	}
	_ = h.Stop()
	h.Probe()
}

func TestHeartbeatTimeoutAndFailure(t *testing.T) {
	p := newFakePinger()
	p.block = true
	failure := make(chan error, 1)
	h, _ := NewHeartbeat(p, HeartbeatOptions{
		Interval: time.Hour, Timeout: 20 * time.Millisecond,
		OnFailure: func(err error) { failure <- err },
	})
	h.Start()
	h.Probe()
	if err := <-failure; !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("失败错误 = %v", err)
	}
	select {
	case <-h.Done():
	default:
		t.Fatal("失败后 Done 未关闭")
	}
	if !errors.Is(h.Err(), context.DeadlineExceeded) {
		t.Fatalf("Err = %v", h.Err())
	}
	_ = h.Stop()
}

func TestHeartbeatFailureStopsAndCallbackCanStop(t *testing.T) {
	p := newFakePinger()
	p.err = errors.New("network down")
	failure := make(chan error, 1)
	var h *Heartbeat
	h, _ = NewHeartbeat(p, HeartbeatOptions{
		Interval: time.Hour,
		OnFailure: func(err error) {
			failure <- err
			_ = h.Stop()
		},
	})
	h.Start()
	h.Probe()
	if err := <-failure; err == nil || err.Error() != "network down" {
		t.Fatalf("失败错误 = %v", err)
	}
	_ = waitPing(t, p)
	select {
	case call := <-p.calls:
		t.Fatalf("失败后不应继续 PING: %+v", call)
	case <-time.After(30 * time.Millisecond):
	}
	_ = h.Stop()
}

func TestHeartbeatStopCancelsInFlight(t *testing.T) {
	p := newFakePinger()
	p.block = true
	failure := make(chan error, 1)
	h, _ := NewHeartbeat(p, HeartbeatOptions{
		Interval: time.Hour, Timeout: time.Hour,
		OnFailure: func(err error) { failure <- err },
	})
	h.Start()
	h.Probe()
	_ = waitPing(t, p)
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-failure:
		t.Fatalf("主动停止不应通知失败: %v", err)
	default:
	}
	if h.Err() != nil {
		t.Fatalf("主动停止 Err = %v", h.Err())
	}
}

func TestHeartbeatPlatformSignals(t *testing.T) {
	p := newFakePinger()
	h, _ := NewHeartbeat(p, HeartbeatOptions{Interval: time.Hour})
	h.Start()
	defer h.Stop()

	h.SetAppState(false)
	h.SetAppState(true)
	_ = waitPing(t, p)
	h.SetAppState(true)
	h.SetAppState(false)
	h.SetAppState(true)
	_ = waitPing(t, p)

	h.SetNetworkState(true, "wifi")
	_ = waitPing(t, p)
	h.SetNetworkState(true, "wifi")
	h.SetNetworkState(true, "cell")
	_ = waitPing(t, p)
	h.SetNetworkState(false, "cell")
	h.SetNetworkState(true, "cell")
	_ = waitPing(t, p)

	select {
	case call := <-p.calls:
		t.Fatalf("重复平台状态不应触发: %+v", call)
	case <-time.After(30 * time.Millisecond):
	}
}

func TestHeartbeatValidationAndConcurrentStartStop(t *testing.T) {
	if _, err := NewHeartbeat(nil, HeartbeatOptions{}); err == nil {
		t.Fatal("nil Pinger 应报错")
	}
	if _, err := NewHeartbeat(newFakePinger(), HeartbeatOptions{Interval: -1}); err == nil {
		t.Fatal("负 Interval 应报错")
	}
	if _, err := NewHeartbeat(newFakePinger(), HeartbeatOptions{Timeout: -1}); err == nil {
		t.Fatal("负 Timeout 应报错")
	}
	var nilHeartbeat *Heartbeat
	if nilHeartbeat.Err() == nil {
		t.Fatal("nil Heartbeat Err 应非空")
	}
	nilHeartbeat.Start()
	nilHeartbeat.Probe()
	nilHeartbeat.SetAppState(true)
	nilHeartbeat.SetNetworkState(true, "wifi")
	_ = nilHeartbeat.Stop()

	h, _ := NewHeartbeat(newFakePinger(), HeartbeatOptions{Interval: time.Hour})
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Go(func() {
			if i%3 == 0 {
				h.Start()
			} else if i%3 == 1 {
				h.Probe()
			} else {
				_ = h.Stop()
			}
		})
	}
	wg.Wait()
	_ = h.Stop()
}
