// Package api 是 Go Core 的 gomobile 导出层，只暴露受支持的类型。
package api

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	coreclient "github.com/xiaofeng/im/sdk/core/client"
	"github.com/xiaofeng/im/sdk/core/conn"
	"github.com/xiaofeng/im/sdk/core/event"
	"github.com/xiaofeng/im/sdk/core/protocol"
	"github.com/xiaofeng/im/sdk/core/sender"
	"github.com/xiaofeng/im/sdk/core/store"
	"github.com/xiaofeng/im/sdk/core/syncer"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
)

// Listener 接收连接状态和事件。
type Listener interface {
	OnConnectionState(state int, reason int)
	OnEvent(eventType string, payload []byte)
}

// TokenProvider 由原生层向业务服务器获取 token。
type TokenProvider interface {
	FetchToken() (string, error)
}

// Callback 接收异步方法结果。
type Callback interface {
	OnSuccess(data []byte)
	OnError(code int, msg string)
}

// Client 是 gomobile 导出的客户端。
type Client struct {
	cfg     *framev1.SDKConfig
	dataDir string

	mu         sync.RWMutex
	listener   Listener
	tokens     TokenProvider
	state      conn.State
	platform   commonv1.Platform
	deviceName string
	appVersion string
	sdkVersion string

	store      *store.Store
	conn       *protocol.Conn
	business   *coreclient.Client
	sync       *syncer.Syncer
	sender     *sender.Sender
	heartbeat  *conn.Heartbeat
	groupPages map[string]*groupPageState
	cancel     context.CancelFunc

	lifeCtx          context.Context
	lifeCancel       context.CancelFunc
	activeUID        string
	networkUp        bool
	reconnectRunning bool
	reconnectGen     uint64

	uploadMu       sync.RWMutex
	uploadCancels  map[string]context.CancelFunc
	uploadProgress UploadProgress
	httpDNS        HTTPDNSResolver
}

// NewClient 解析 configPB 并创建实例，不做网络操作。
func NewClient(configPB []byte, dataDir string) (*Client, error) {
	if dataDir == "" {
		return nil, errors.New("api: dataDir 不能为空")
	}
	var cfg framev1.SDKConfig
	if err := proto.Unmarshal(configPB, &cfg); err != nil {
		return nil, fmt.Errorf("api: 解析 SDKConfig: %w", err)
	}
	if len(cfg.WsUrls) == 0 {
		return nil, errors.New("api: ws_urls 不能为空")
	}
	if cfg.HeartbeatSec == 0 {
		cfg.HeartbeatSec = 30
	}
	return &Client{cfg: &cfg, dataDir: dataDir, state: conn.StateIdle, platform: commonv1.Platform_PLATFORM_IOS,
		networkUp: true, groupPages: make(map[string]*groupPageState)}, nil
}

// SetListener 设置连接状态和事件监听器。
func (c *Client) SetListener(listener Listener) {
	c.mu.Lock()
	c.listener = listener
	c.mu.Unlock()
}

// SetTokenProvider 设置 token 提供者。
func (c *Client) SetTokenProvider(provider TokenProvider) {
	c.mu.Lock()
	c.tokens = provider
	c.mu.Unlock()
}

// SetDeviceInfo 设置平台与版本信息。
func (c *Client) SetDeviceInfo(platform int, deviceName, appVersion, sdkVersion string) {
	c.mu.Lock()
	c.platform = commonv1.Platform(platform)
	c.deviceName = deviceName
	c.appVersion = appVersion
	c.sdkVersion = sdkVersion
	c.mu.Unlock()
}

// GetConnectionState 返回 conn.State 的整数值。
func (c *Client) GetConnectionState() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return int(c.state)
}

// Login 建立连接、AUTH、恢复同步并启动心跳。
func (c *Client) Login(uid string, cb Callback) {
	go c.login(uid, cb)
}

func (c *Client) login(uid string, cb Callback) {
	if uid == "" {
		fail(cb, sender.CodeInvalidArgument, errors.New("api: uid 不能为空"))
		return
	}
	c.mu.RLock()
	provider := c.tokens
	c.mu.RUnlock()
	if provider == nil {
		fail(cb, sender.CodeAuth, errors.New("api: TokenProvider 未配置"))
		return
	}
	token, err := provider.FetchToken()
	if err != nil {
		fail(cb, sender.CodeAuth, fmt.Errorf("api: 获取 token: %w", err))
		return
	}
	if token == "" {
		fail(cb, sender.CodeAuth, errors.New("api: token 为空"))
		return
	}
	c.mu.Lock()
	hasSession := c.store != nil || c.lifeCancel != nil || c.conn != nil
	c.mu.Unlock()
	if hasSession {
		c.cleanup(false)
	}
	lifeCtx, lifeCancel := context.WithCancel(context.Background())
	c.mu.Lock()
	c.lifeCtx, c.lifeCancel, c.activeUID = lifeCtx, lifeCancel, uid
	c.networkUp = true
	c.reconnectGen++
	c.reconnectRunning = false
	c.mu.Unlock()

	c.transition(conn.StateConnecting, 0)
	bundle, err := c.connectAndRecover(lifeCtx, uid, token)
	if err != nil {
		c.cleanup(false)
		fail(cb, sender.CodeNetworkUnavailable, err)
		return
	}
	c.mu.Lock()
	if c.lifeCtx != lifeCtx {
		c.mu.Unlock()
		bundle.close()
		fail(cb, sender.CodeNetworkUnavailable, errors.New("api: 登录已被取消"))
		return
	}
	c.store = bundle.st
	c.conn = bundle.pc
	c.sync = bundle.sync
	c.sender = bundle.sender
	c.business = bundle.biz
	c.mu.Unlock()

	c.transition(conn.StateConnected, 0)
	c.startHeartbeat(bundle.pc)
	c.onEvent("connection.recovered", nil)
	c.startEventLoop(bundle.pc, bundle.applier)
	success(cb, bundle.authResp)
}

func (c *Client) startHeartbeat(pc *protocol.Conn) {
	heartbeat, err := conn.NewHeartbeat(pc, conn.HeartbeatOptions{
		Interval:  time.Duration(c.cfg.HeartbeatSec) * time.Second,
		OnFailure: func(err error) { c.scheduleReconnect(pc, err) },
	})
	if err != nil {
		return
	}
	c.mu.Lock()
	if c.conn != pc {
		c.mu.Unlock()
		return
	}
	c.heartbeat = heartbeat
	c.mu.Unlock()
	heartbeat.Start()
}

func (c *Client) startEventLoop(pc *protocol.Conn, applier *event.StoreApplier) {
	bus := event.NewBus(applier, nil)
	bus.Subscribe(nil, func(_ context.Context, ev *eventv1.Event) {
		c.onEvent(ev.Type.String(), ev)
	})
	ctx, cancel := context.WithCancel(context.Background())
	c.mu.Lock()
	if c.conn != pc {
		c.mu.Unlock()
		cancel()
		return
	}
	c.cancel = cancel
	c.mu.Unlock()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case frame, ok := <-pc.Events():
				if !ok {
					if ctx.Err() == nil {
						c.scheduleReconnect(pc, pc.Err())
					}
					return
				}
				if frame.Cmd == uint32(framev1.Cmd_CMD_EVENT_PUSH) {
					var push eventv1.EventPush
					if proto.Unmarshal(frame.Body, &push) == nil {
						for _, ev := range push.Events {
							_ = bus.Publish(ctx, ev)
						}
					}
				}
			}
		}
	}()
}

// Logout 通知服务端登出（清理推送绑定）后停止连接并删除当前用户本地数据。
func (c *Client) Logout(cb Callback) {
	c.mu.RLock()
	pc := c.conn
	c.mu.RUnlock()
	if pc != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = pc.Request(ctx, framev1.Cmd_CMD_LOGOUT, nil, nil)
		cancel()
	}
	c.cleanup(true)
	success(cb, nil)
}

func (c *Client) cleanup(destroy bool) {
	c.mu.Lock()
	heartbeat := c.heartbeat
	pc := c.conn
	st := c.store
	cancel := c.cancel
	lifeCancel := c.lifeCancel
	c.heartbeat, c.conn, c.store, c.cancel = nil, nil, nil, nil
	c.business, c.sync, c.sender = nil, nil, nil
	c.lifeCtx, c.lifeCancel, c.activeUID = nil, nil, ""
	c.reconnectGen++
	c.reconnectRunning = false
	c.mu.Unlock()
	if lifeCancel != nil {
		lifeCancel()
	}
	if heartbeat != nil {
		_ = heartbeat.Stop()
	}
	if cancel != nil {
		cancel()
	}
	if pc != nil {
		_ = pc.CloseNow()
	}
	if st != nil {
		if destroy {
			_ = st.Destroy()
		} else {
			_ = st.Close()
		}
	}
	c.transition(conn.StateClosed, 0)
}

// SetAppState 通知前后台变化：调整本地心跳探测节奏，并通过 PING 上报服务端用于离线推送判断（含 iOS 后台）。
func (c *Client) SetAppState(foreground bool) {
	if c == nil {
		return
	}
	c.mu.RLock()
	heartbeat := c.heartbeat
	pc := c.conn
	lifeCtx := c.lifeCtx
	c.mu.RUnlock()
	if heartbeat != nil {
		heartbeat.SetAppState(foreground)
	}
	if pc != nil {
		go func() {
			ctx := lifeCtx
			if ctx == nil {
				ctx = context.Background()
			}
			reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			_ = pc.Request(reqCtx, framev1.Cmd_CMD_PING, &framev1.PingReq{Background: proto.Bool(!foreground)}, nil)
		}()
	}
}

// SetNetworkState 通知网络可用性和类型变化。
func (c *Client) SetNetworkState(available bool, networkType int) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.networkUp = available
	heartbeat := c.heartbeat
	active := c.lifeCtx != nil && !c.state.IsTerminal()
	c.mu.Unlock()
	if heartbeat != nil {
		heartbeat.SetNetworkState(available, fmt.Sprintf("%d", networkType))
		if available {
			heartbeat.Probe()
		}
	}
	if !available && active {
		c.transition(conn.StateWaitingNetwork, 0)
	}
}

func (c *Client) transition(state conn.State, reason int) {
	c.mu.Lock()
	c.state = state
	listener := c.listener
	c.mu.Unlock()
	if listener != nil {
		listener.OnConnectionState(int(state), reason)
	}
}

func (c *Client) onEvent(eventType string, ev *eventv1.Event) {
	c.mu.RLock()
	listener := c.listener
	c.mu.RUnlock()
	if listener == nil {
		return
	}
	var payload []byte
	if ev != nil {
		payload, _ = proto.Marshal(ev)
	}
	listener.OnEvent(eventType, payload)
}

func deviceID(st *store.Store) (string, error) {
	id, err := st.Meta(context.Background(), "device_id")
	if err == nil && id != "" {
		return id, nil
	}
	value, err := uuid.NewV7()
	if err != nil {
		return "", err
	}
	id = value.String()
	return id, st.SetMeta(context.Background(), "device_id", id)
}

func success(cb Callback, msg proto.Message) {
	if cb == nil {
		return
	}
	if msg == nil {
		cb.OnSuccess(nil)
		return
	}
	data, err := proto.Marshal(msg)
	if err != nil {
		cb.OnError(sender.CodeInvalidArgument, err.Error())
		return
	}
	cb.OnSuccess(data)
}

func fail(cb Callback, code int, err error) {
	if cb == nil {
		return
	}
	message := ""
	if err != nil {
		message = err.Error()
	}
	cb.OnError(code, message)
}
