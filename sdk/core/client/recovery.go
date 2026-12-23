// Package client 提供客户端恢复流程编排。
package client

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/xiaofeng/im/sdk/core/conn"
	"github.com/xiaofeng/im/sdk/core/syncer"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
)

// AuthParams 是 AUTH 请求参数。
type AuthParams struct {
	Token        string
	DeviceID     string
	Platform     commonv1.Platform
	DeviceName   string
	AppVersion   string
	SDKVersion   string
	ProtoVersion uint32
}

// RecoveryOptions 配置状态与恢复通知。
type RecoveryOptions struct {
	Machine      *conn.Machine
	OnTransition func(conn.Transition)
	OnRecovered  func()
}

// Recoverer 在一条新连接上执行一次完整恢复。
type Recoverer struct {
	requester    syncer.Requester
	syncer       *syncer.Syncer
	machine      *conn.Machine
	onTransition func(conn.Transition)
	onRecovered  func()

	mu       sync.Mutex
	done     bool
	authResp *framev1.AuthResp
}

// NewRecoverer 创建恢复器。requester 和 sync 必须属于同一条新连接。
func NewRecoverer(requester syncer.Requester, sync *syncer.Syncer, opts RecoveryOptions) (*Recoverer, error) {
	if requester == nil || sync == nil {
		return nil, errors.New("client: requester 与 syncer 不能为空")
	}
	if opts.Machine == nil {
		opts.Machine = conn.NewMachine()
	}
	if opts.OnTransition == nil {
		opts.OnTransition = func(conn.Transition) {}
	}
	if opts.OnRecovered == nil {
		opts.OnRecovered = func() {}
	}
	return &Recoverer{
		requester: requester, syncer: sync, machine: opts.Machine,
		onTransition: opts.OnTransition, onRecovered: opts.OnRecovered,
	}, nil
}

// Recover 执行 AUTH → 用户事件 → 会话摘要 → 频道事件 → connection.recovered。
// 成功后重复调用直接返回缓存的 AuthResp，不重复同步或通知。
func (r *Recoverer) Recover(ctx context.Context, params AuthParams) (*framev1.AuthResp, error) {
	if r == nil {
		return nil, errors.New("client: Recoverer 未初始化")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done {
		return r.authResp, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if params.Token == "" || params.DeviceID == "" {
		return nil, r.fail(errors.New("client: token 与 device_id 不能为空"))
	}
	if params.ProtoVersion == 0 {
		params.ProtoVersion = 1
	}
	if err := r.start(); err != nil {
		return nil, err
	}

	resp := &framev1.AuthResp{}
	if err := r.requester.Request(ctx, framev1.Cmd_CMD_AUTH, &framev1.AuthReq{
		Token: params.Token, DeviceId: params.DeviceID, Platform: params.Platform,
		DeviceName: params.DeviceName, AppVersion: params.AppVersion,
		SdkVersion: params.SDKVersion, ProtoVersion: params.ProtoVersion,
	}, resp); err != nil {
		return nil, r.fail(fmt.Errorf("client: AUTH: %w", err))
	}
	if resp.Uid == "" {
		return nil, r.fail(errors.New("client: AUTH 响应缺少 uid"))
	}
	if err := r.transition(conn.EventAuthSuccess, "鉴权成功"); err != nil {
		return nil, err
	}
	if err := r.syncer.SyncAll(ctx); err != nil {
		return nil, r.fail(fmt.Errorf("client: 同步: %w", err))
	}
	if err := r.transition(conn.EventSyncSuccess, "恢复完成"); err != nil {
		return nil, err
	}
	r.done = true
	r.authResp = resp
	r.onRecovered()
	return resp, nil
}

func (r *Recoverer) start() error {
	snapshot := r.machine.Snapshot()
	if snapshot.State == conn.StateIdle {
		if err := r.transition(conn.EventConnect, "开始连接"); err != nil {
			return err
		}
		snapshot = r.machine.Snapshot()
	}
	if snapshot.State == conn.StateConnecting || snapshot.State == conn.StateReconnecting {
		return r.transition(conn.EventDialSuccess, "WebSocket 已连接")
	}
	if snapshot.State == conn.StateAuthenticating {
		return nil
	}
	return fmt.Errorf("client: 当前状态 %s 不能开始恢复", snapshot.State)
}

func (r *Recoverer) fail(cause error) error {
	if r.machine != nil && conn.CanTransition(r.machine.Snapshot().State, conn.EventFailure) {
		_ = r.transition(conn.EventFailure, cause.Error())
	}
	return cause
}

func (r *Recoverer) transition(event conn.Event, reason string) error {
	tr, err := r.machine.Apply(event, reason)
	if err == nil {
		r.onTransition(tr)
	}
	return err
}
