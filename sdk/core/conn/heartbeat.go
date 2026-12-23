package conn

import (
	"context"
	"errors"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
)

const (
	defaultHeartbeatInterval = 30 * time.Second
	defaultHeartbeatTimeout  = 10 * time.Second
)

// Pinger 是 protocol.Conn 的请求能力。
type Pinger interface {
	Request(ctx context.Context, cmd framev1.Cmd, reqMsg, respMsg proto.Message) error
}

// HeartbeatOptions 配置心跳周期、超时与失败通知。
type HeartbeatOptions struct {
	Interval  time.Duration
	Timeout   time.Duration
	OnFailure func(error)
}

// Heartbeat 管理单条连接上的心跳与快速探测。
type Heartbeat struct {
	pinger   Pinger
	interval time.Duration
	timeout  time.Duration
	onFail   func(error)

	ctx    context.Context
	cancel context.CancelFunc
	probe  chan struct{}
	done   chan struct{}

	startOnce sync.Once
	stopOnce  sync.Once
	doneOnce  sync.Once

	mu          sync.RWMutex
	started     bool
	running     bool
	stopped     bool
	loopErr     error
	foreground  bool
	networkUp   bool
	networkType string
}

// NewHeartbeat 创建心跳；Start 前不会进行网络操作。
func NewHeartbeat(pinger Pinger, opts HeartbeatOptions) (*Heartbeat, error) {
	if pinger == nil {
		return nil, errors.New("conn: Pinger 不能为 nil")
	}
	if opts.Interval == 0 {
		opts.Interval = defaultHeartbeatInterval
	}
	if opts.Timeout == 0 {
		opts.Timeout = defaultHeartbeatTimeout
	}
	if opts.Interval < 0 || opts.Timeout < 0 {
		return nil, errors.New("conn: 心跳间隔与超时不能为负数")
	}
	if opts.OnFailure == nil {
		opts.OnFailure = func(error) {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Heartbeat{
		pinger: pinger, interval: opts.Interval, timeout: opts.Timeout, onFail: opts.OnFailure,
		ctx: ctx, cancel: cancel, probe: make(chan struct{}, 1), done: make(chan struct{}),
	}, nil
}

// Start 启动唯一心跳循环，重复调用无效。
func (h *Heartbeat) Start() {
	if h == nil {
		return
	}
	h.startOnce.Do(func() {
		h.mu.Lock()
		h.started = true
		if !h.stopped {
			h.running = true
			go h.run()
		}
		h.mu.Unlock()
	})
}

// Stop 取消在途 PING 并等待循环退出，不触发失败通知。
func (h *Heartbeat) Stop() error {
	if h == nil {
		return nil
	}
	h.stopOnce.Do(func() {
		h.mu.Lock()
		h.stopped = true
		h.running = false
		started := h.started
		h.mu.Unlock()
		h.cancel()
		if !started {
			h.doneOnce.Do(func() { close(h.done) })
		}
	})
	<-h.done
	return nil
}

// Done 在心跳循环退出后关闭。
func (h *Heartbeat) Done() <-chan struct{} { return h.done }

// Err 返回首个心跳失败原因；主动 Stop 不设置错误。
func (h *Heartbeat) Err() error {
	if h == nil {
		return errors.New("conn: Heartbeat 未初始化")
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.loopErr
}

// Probe 请求尽快发送一次 PING；多个未处理信号会合并。
func (h *Heartbeat) Probe() {
	if h == nil {
		return
	}
	h.mu.RLock()
	running := h.running
	h.mu.RUnlock()
	if !running {
		return
	}
	select {
	case h.probe <- struct{}{}:
	default:
	}
}

// SetAppState 在后台切换到前台时触发快速探测。
func (h *Heartbeat) SetAppState(foreground bool) {
	if h == nil {
		return
	}
	h.mu.Lock()
	changed := foreground && !h.foreground
	h.foreground = foreground
	h.mu.Unlock()
	if changed {
		h.Probe()
	}
}

// SetNetworkState 在网络恢复或在线网络类型变化时触发快速探测。
func (h *Heartbeat) SetNetworkState(available bool, networkType string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	resumed := available && !h.networkUp
	typeChanged := available && h.networkUp && networkType != h.networkType
	h.networkUp = available
	h.networkType = networkType
	h.mu.Unlock()
	if resumed || typeChanged {
		h.Probe()
	}
}

func (h *Heartbeat) run() {
	defer h.doneOnce.Do(func() { close(h.done) })
	timer := time.NewTimer(h.interval)
	defer timer.Stop()
	for {
		select {
		case <-h.ctx.Done():
			return
		case <-timer.C:
		case <-h.probe:
		}
		if err := h.ping(); err != nil {
			if h.ctx.Err() != nil {
				return
			}
			h.fail(err)
			return
		}
		timer.Reset(h.interval)
	}
}

func (h *Heartbeat) ping() error {
	ctx, cancel := context.WithTimeout(h.ctx, h.timeout)
	defer cancel()
	return h.pinger.Request(ctx, framev1.Cmd_CMD_PING, nil, nil)
}

func (h *Heartbeat) fail(err error) {
	h.mu.Lock()
	h.loopErr = err
	h.running = false
	h.mu.Unlock()
	h.doneOnce.Do(func() { close(h.done) })
	h.onFail(err)
}
