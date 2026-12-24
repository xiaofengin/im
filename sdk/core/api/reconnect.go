package api

import (
	"context"
	"time"

	coreclient "github.com/xiaofeng/im/sdk/core/client"
	"github.com/xiaofeng/im/sdk/core/conn"
	"github.com/xiaofeng/im/sdk/core/event"
	"github.com/xiaofeng/im/sdk/core/protocol"
	"github.com/xiaofeng/im/sdk/core/sender"
	"github.com/xiaofeng/im/sdk/core/store"
	"github.com/xiaofeng/im/sdk/core/syncer"
	"github.com/xiaofeng/im/sdk/core/transport"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
)

type sessionBundle struct {
	st       *store.Store
	pc       *protocol.Conn
	applier  *event.StoreApplier
	sync     *syncer.Syncer
	sender   *sender.Sender
	biz      *coreclient.Client
	authResp *framev1.AuthResp
}

func (b *sessionBundle) close() {
	if b == nil {
		return
	}
	if b.pc != nil {
		_ = b.pc.CloseNow()
	}
	if b.st != nil {
		_ = b.st.Close()
	}
}

// connectAndRecover 在一条独立的新连接上完成拨号、AUTH 与全量增量同步，不修改 Client 当前会话字段。
func (c *Client) connectAndRecover(ctx context.Context, uid, token string) (*sessionBundle, error) {
	st, err := store.Open(ctx, c.dataDir, uid)
	if err != nil {
		return nil, err
	}
	bundle := &sessionBundle{st: st}
	defer func() {
		if bundle.pc == nil || bundle.authResp == nil {
			bundle.close()
		}
	}()

	dialer, err := transport.NewDialer(transport.Config{})
	if err != nil {
		return nil, err
	}
	c.mu.RLock()
	httpDNS := c.httpDNS
	platform, deviceName, appVersion, sdkVersion := c.platform, c.deviceName, c.appVersion, c.sdkVersion
	c.mu.RUnlock()

	var endpointSource *conn.EndpointSource
	if httpDNS != nil {
		endpointSource, err = conn.NewEndpointSource(conn.EndpointOptions{Resolver: &httpDNSBridge{resolver: httpDNS}})
		if err != nil {
			return nil, err
		}
	}
	racer, err := conn.NewWebSocketRacer(dialer, endpointSource)
	if err != nil {
		return nil, err
	}

	dialCtx, cancelDial := context.WithTimeout(ctx, 30*time.Second)
	result, err := racer.Dial(dialCtx, c.cfg.WsUrls)
	cancelDial()
	if err != nil {
		return nil, err
	}
	pc, err := protocol.NewConn(result.Conn, protocol.Options{RequestTimeout: dialer.AuthTimeout()})
	if err != nil {
		_ = result.Conn.CloseNow()
		return nil, err
	}
	bundle.pc = pc

	devID, err := deviceID(st)
	if err != nil {
		return nil, err
	}
	applier, err := event.NewStoreApplier(st, uid)
	if err != nil {
		return nil, err
	}
	bundle.applier = applier
	syncService, err := syncer.New(pc, st, applier, syncer.Options{})
	if err != nil {
		return nil, err
	}
	bundle.sync = syncService
	snd, err := sender.New(pc, st, uid)
	if err != nil {
		return nil, err
	}
	bundle.sender = snd
	biz, err := coreclient.NewClient(pc, st, snd, syncService)
	if err != nil {
		return nil, err
	}
	bundle.biz = biz

	recovery, err := coreclient.NewRecoverer(pc, syncService, coreclient.RecoveryOptions{
		OnTransition: func(tr conn.Transition) { c.transitionForSession(ctx, tr.To, 0) },
	})
	if err != nil {
		return nil, err
	}
	recoverCtx, cancelRecover := context.WithTimeout(ctx, 45*time.Second)
	defer cancelRecover()
	resp, err := recovery.Recover(recoverCtx, coreclient.AuthParams{
		Token: token, DeviceID: devID, Platform: platform,
		DeviceName: deviceName, AppVersion: appVersion, SDKVersion: sdkVersion,
	})
	if err != nil {
		return nil, err
	}
	bundle.authResp = resp
	return bundle, nil
}

func (c *Client) transitionForSession(lifeCtx context.Context, state conn.State, reason int) {
	c.mu.Lock()
	if c.lifeCtx != lifeCtx || c.lifeCtx.Err() != nil || c.state.IsTerminal() {
		c.mu.Unlock()
		return
	}
	c.state = state
	listener := c.listener
	c.mu.Unlock()
	if listener != nil {
		listener.OnConnectionState(int(state), reason)
	}
}

func (c *Client) scheduleReconnect(failedPC *protocol.Conn, cause error) {
	c.mu.Lock()
	if c.activeUID == "" || c.lifeCtx == nil || c.lifeCtx.Err() != nil || c.conn != failedPC {
		c.mu.Unlock()
		return
	}
	if c.state.IsTerminal() {
		c.mu.Unlock()
		return
	}
	decision := conn.ClassifyClose(cause, nil)
	if decision.Action == conn.CloseFatal {
		heartbeat, cancel := c.heartbeat, c.cancel
		st, pc := c.store, c.conn
		c.heartbeat, c.cancel, c.store, c.conn = nil, nil, nil, nil
		c.business, c.sync, c.sender = nil, nil, nil
		if c.lifeCancel != nil {
			c.lifeCancel()
			c.lifeCancel = nil
		}
		c.lifeCtx = nil
		c.activeUID = ""
		c.reconnectGen++
		c.reconnectRunning = false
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
			_ = st.Close()
		}
		switch decision.Event {
		case conn.EventKicked:
			c.transition(conn.StateKicked, int(transport.CloseKicked))
		case conn.EventBanned:
			c.transition(conn.StateBanned, int(transport.CloseBanned))
		default:
			c.transition(conn.StateFatal, int(sender.CodeAuth))
		}
		return
	}
	if c.reconnectRunning {
		c.mu.Unlock()
		return
	}
	ctx, uid := c.lifeCtx, c.activeUID
	heartbeat, cancel := c.heartbeat, c.cancel
	st, pc := c.store, c.conn
	c.heartbeat, c.cancel, c.store, c.conn = nil, nil, nil, nil
	c.business, c.sync, c.sender = nil, nil, nil
	c.reconnectRunning = true
	c.reconnectGen++
	gen := c.reconnectGen
	networkUp := c.networkUp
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
		_ = st.Close()
	}
	if networkUp {
		c.transition(conn.StateReconnecting, 1001)
	} else {
		c.transition(conn.StateWaitingNetwork, 0)
	}
	go c.runReconnectLoop(ctx, gen, uid, decision)
}

func (c *Client) runReconnectLoop(ctx context.Context, gen uint64, uid string, first conn.CloseDecision) {
	defer func() {
		_ = recover()
		c.mu.Lock()
		if c.reconnectGen == gen {
			c.reconnectRunning = false
		}
		c.mu.Unlock()
	}()

	bo, _ := conn.NewBackoff(conn.BackoffOptions{
		Initial: 500 * time.Millisecond, Max: 15 * time.Second, Stable: 30 * time.Second,
	})
	wait := func(d time.Duration) bool {
		if d <= 0 {
			select {
			case <-ctx.Done():
				return false
			default:
				return true
			}
		}
		timer := time.NewTimer(d)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return false
		case <-timer.C:
			return true
		}
	}

	if first.Action == conn.CloseRetryDelay && first.Delay > 0 {
		if !wait(first.Delay) {
			return
		}
	}

	for {
		if ctx.Err() != nil {
			return
		}
		c.mu.RLock()
		networkUp := c.networkUp
		provider := c.tokens
		c.mu.RUnlock()
		if !networkUp {
			c.transitionForSession(ctx, conn.StateWaitingNetwork, 0)
			if !wait(500 * time.Millisecond) {
				return
			}
			continue
		}
		if provider == nil {
			return
		}
		token, err := provider.FetchToken()
		if err != nil || token == "" {
			if first.Action == conn.CloseRefreshToken {
				c.transitionForSession(ctx, conn.StateTokenExpired, 4001)
				return
			}
			c.transitionForSession(ctx, conn.StateReconnecting, 1001)
			if !wait(bo.Next()) {
				return
			}
			continue
		}
		bundle, cerr := c.connectAndRecover(ctx, uid, token)
		if cerr == nil {
			c.mu.Lock()
			if ctx.Err() != nil || c.lifeCtx != ctx {
				c.mu.Unlock()
				bundle.close()
				return
			}
			c.store, c.conn, c.sync, c.sender, c.business = bundle.st, bundle.pc, bundle.sync, bundle.sender, bundle.biz
			c.mu.Unlock()

			c.transitionForSession(ctx, conn.StateConnected, 0)
			c.startHeartbeat(bundle.pc)
			c.onEvent("connection.recovered", nil)
			c.startEventLoop(bundle.pc, bundle.applier)
			return
		}
		_ = cerr
		c.transitionForSession(ctx, conn.StateReconnecting, 1001)
		if !wait(bo.Next()) {
			return
		}
	}
}
