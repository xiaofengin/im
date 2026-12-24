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
	"github.com/xiaofeng/im/sdk/core/transport"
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
		groupPages: make(map[string]*groupPageState)}, nil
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
	c.transition(conn.StateConnecting, 0)
	st, err := store.Open(context.Background(), c.dataDir, uid)
	if err != nil {
		fail(cb, sender.CodeDatabase, err)
		return
	}
	dialer, err := transport.NewDialer(transport.Config{})
	if err != nil {
		_ = st.Close()
		fail(cb, sender.CodeNetworkUnavailable, err)
		return
	}
	c.mu.RLock()
	httpDNS := c.httpDNS
	c.mu.RUnlock()
	var endpointSource *conn.EndpointSource
	if httpDNS != nil {
		endpointSource, err = conn.NewEndpointSource(conn.EndpointOptions{Resolver: &httpDNSBridge{resolver: httpDNS}})
		if err != nil {
			_ = st.Close()
			fail(cb, sender.CodeNetworkUnavailable, err)
			return
		}
	}
	racer, err := conn.NewWebSocketRacer(dialer, endpointSource)
	if err != nil {
		_ = st.Close()
		fail(cb, sender.CodeNetworkUnavailable, err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	result, err := racer.Dial(ctx, c.cfg.WsUrls)
	if err != nil {
		_ = st.Close()
		fail(cb, sender.CodeNetworkUnavailable, err)
		return
	}
	pc, err := protocol.NewConn(result.Conn, protocol.Options{RequestTimeout: dialer.AuthTimeout()})
	if err != nil {
		_ = st.Close()
		fail(cb, sender.CodeNetworkUnavailable, err)
		return
	}
	deviceID, err := deviceID(st)
	if err != nil {
		_ = st.Close()
		_ = pc.CloseNow()
		fail(cb, sender.CodeDatabase, err)
		return
	}
	applier, err := event.NewStoreApplier(st, uid)
	if err != nil {
		_ = st.Close()
		_ = pc.CloseNow()
		fail(cb, sender.CodeDatabase, err)
		return
	}
	syncService, err := syncer.New(pc, st, applier, syncer.Options{})
	if err != nil {
		_ = st.Close()
		_ = pc.CloseNow()
		fail(cb, sender.CodeDatabase, err)
		return
	}
	c.mu.Lock()
	c.store = st
	c.conn = pc
	c.sync = syncService
	c.sender = mustSender(pc, st, uid)
	c.business, err = coreclient.NewClient(pc, st, c.sender, syncService)
	if err != nil {
		c.mu.Unlock()
		_ = st.Close()
		_ = pc.CloseNow()
		fail(cb, sender.CodeDatabase, err)
		return
	}
	c.mu.Unlock()
	recovery, err := coreclient.NewRecoverer(pc, syncService, coreclient.RecoveryOptions{
		OnTransition: func(tr conn.Transition) { c.transition(tr.To, 0) },
		OnRecovered: func() {
			c.onEvent("connection.recovered", nil)
			c.startHeartbeat(pc)
			c.startEventLoop(pc, applier)
		},
	})
	if err != nil {
		c.cleanup(false)
		fail(cb, sender.CodeDatabase, err)
		return
	}
	resp, err := recovery.Recover(ctx, coreclient.AuthParams{
		Token: token, DeviceID: deviceID, Platform: c.platform,
		DeviceName: c.deviceName, AppVersion: c.appVersion, SDKVersion: c.sdkVersion,
	})
	if err != nil {
		c.cleanup(false)
		fail(cb, sender.CodeNetworkUnavailable, err)
		return
	}
	success(cb, resp)
}

func (c *Client) startHeartbeat(pc *protocol.Conn) {
	heartbeat, err := conn.NewHeartbeat(pc, conn.HeartbeatOptions{
		Interval:  time.Duration(c.cfg.HeartbeatSec) * time.Second,
		OnFailure: func(error) { c.transition(conn.StateReconnecting, 1001) },
	})
	if err != nil {
		return
	}
	c.mu.Lock()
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
	c.cancel = cancel
	c.mu.Unlock()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case frame, ok := <-pc.Events():
				if !ok {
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

// Logout 停止连接并删除当前用户本地数据。
func (c *Client) Logout(cb Callback) {
	c.cleanup(true)
	success(cb, nil)
}

func (c *Client) cleanup(destroy bool) {
	c.mu.Lock()
	heartbeat := c.heartbeat
	pc := c.conn
	st := c.store
	cancel := c.cancel
	c.heartbeat, c.conn, c.store, c.cancel = nil, nil, nil, nil
	c.business, c.sync, c.sender = nil, nil, nil
	c.mu.Unlock()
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

// SetAppState 通知前后台变化。
func (c *Client) SetAppState(foreground bool) {
	if c == nil {
		return
	}
	c.mu.RLock()
	heartbeat := c.heartbeat
	c.mu.RUnlock()
	if heartbeat != nil {
		heartbeat.SetAppState(foreground)
	}
}

// SetNetworkState 通知网络可用性和类型变化。
func (c *Client) SetNetworkState(available bool, networkType int) {
	if c == nil {
		return
	}
	c.mu.RLock()
	heartbeat := c.heartbeat
	c.mu.RUnlock()
	if heartbeat != nil {
		heartbeat.SetNetworkState(available, fmt.Sprintf("%d", networkType))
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

func mustSender(pc *protocol.Conn, st *store.Store, uid string) *sender.Sender {
	snd, _ := sender.New(pc, st, uid)
	return snd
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
