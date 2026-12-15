package gateway

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"google.golang.org/grpc"

	internalv1 "github.com/xiaofeng/im/server/gen/proto/im/rpc/v1"
	"github.com/xiaofeng/im/server/internal/discovery"
	"github.com/xiaofeng/im/server/internal/gateway/heartbeat"
	"github.com/xiaofeng/im/server/internal/gateway/uplink"
	"github.com/xiaofeng/im/server/pkg/timewheel"
)

// Start 绑定监听、启动各组件并注册到 etcd。可调用一次；失败会清理已启动部分。
func (g *Gateway) Start(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	g.mu.Lock()
	if g.started {
		g.mu.Unlock()
		return errors.New("gateway: 已启动")
	}
	if g.stopped {
		g.mu.Unlock()
		return errors.New("gateway: 已停止")
	}
	g.mu.Unlock()

	fail := func(err error) error {
		g.cleanupFailedStart()
		return err
	}

	g.lifeCtx, g.lifeCancel = context.WithCancel(context.Background())

	// 心跳：时间轮 1s 刻度，扫描周期由配置决定。
	wheel, err := timewheel.New(time.Second, 60)
	if err != nil {
		return fail(fmt.Errorf("gateway: 创建时间轮: %w", err))
	}
	g.wheel = wheel
	wheel.Start()

	conf := g.cfg.Get()
	hb, err := heartbeat.New(wheel, g.conns, heartbeat.Config{
		IdleTimeout:   time.Duration(conf.Gateway.IdleTimeout),
		SweepInterval: time.Duration(conf.Gateway.SweepInterval),
	}, g.log)
	if err != nil {
		return fail(fmt.Errorf("gateway: 创建心跳监控: %w", err))
	}
	g.heartbeat = hb
	hb.Start()

	g.routeMgr.Start(g.lifeCtx)

	// 内部 gRPC：internal.Gateway 下行服务。
	grpcLis, err := net.Listen("tcp", g.grpcListenAddr)
	if err != nil {
		return fail(fmt.Errorf("gateway: 监听 gRPC %s: %w", g.grpcListenAddr, err))
	}
	g.grpcLis = grpcLis
	gs := grpc.NewServer()
	internalv1.RegisterGatewayServer(gs, g.downlink)
	g.grpcSrv = gs
	g.serveWG.Add(1)
	go func() {
		defer g.serveWG.Done()
		if err := gs.Serve(grpcLis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			g.log.Error("网关 gRPC 服务退出", "err", err)
		}
	}()

	// WebSocket HTTP 监听。
	wsLis, err := net.Listen("tcp", g.wsListenAddr)
	if err != nil {
		return fail(fmt.Errorf("gateway: 监听 WS %s: %w", g.wsListenAddr, err))
	}
	g.wsLis = wsLis
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", g.handleWS)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	hs := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	g.httpSrv = hs
	g.serveWG.Add(1)
	go func() {
		defer g.serveWG.Done()
		if err := hs.Serve(wsLis); err != nil && !errors.Is(err, http.ErrServerClosed) {
			g.log.Error("网关 WS 服务退出", "err", err)
		}
	}()

	// 服务发现：Logic 实例（上行一致性哈希）与网关实例（跨网关踢人连接池）。
	if g.watcher != nil {
		g.watchWG.Add(2)
		go func() {
			defer g.watchWG.Done()
			err := g.watcher.Watch(g.lifeCtx, discovery.ServiceLogic, g.onLogicInstances)
			if err != nil && g.lifeCtx.Err() == nil {
				g.log.Error("Logic 服务发现退出", "err", err)
			}
		}()
		go func() {
			defer g.watchWG.Done()
			err := g.watcher.WatchInto(g.lifeCtx, discovery.ServiceGateway, g.directory)
			if err != nil && g.lifeCtx.Err() == nil {
				g.log.Error("网关服务发现退出", "err", err)
			}
		}()
	}

	// etcd 注册必须在监听就绪之后，保证发现方拿到地址即可连接。
	if g.registrar != nil {
		advertise := g.advertiseAddr
		if advertise == "" {
			advertise = grpcLis.Addr().String()
		}
		regCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := g.registrar.Register(regCtx, discovery.ServiceGateway, g.id, advertise)
		cancel()
		if err != nil {
			return fail(fmt.Errorf("gateway: 注册到 etcd: %w", err))
		}
		reg := g.registrar
		g.watchWG.Add(1)
		go func() {
			defer g.watchWG.Done()
			select {
			case <-reg.Lost():
				g.log.Error("网关 etcd 注册租约丢失，报告致命错误")
				select {
				case g.fatal <- errors.New("gateway: etcd 注册租约丢失"):
				default:
				}
			case <-g.lifeCtx.Done():
			}
		}()
		g.log.Info("网关已注册到 etcd", "id", g.id, "addr", advertise)
	}

	g.mu.Lock()
	g.started = true
	g.mu.Unlock()
	g.log.Info("网关已启动",
		"version", g.version,
		"ws", wsLis.Addr().String(),
		"grpc", grpcLis.Addr().String(),
		"id", g.id)
	return nil
}

// cleanupFailedStart 清理 Start 中途失败时已启动的组件。
func (g *Gateway) cleanupFailedStart() {
	if g.lifeCancel != nil {
		g.lifeCancel()
	}
	g.watchWG.Wait()
	if g.routeMgr != nil {
		g.routeMgr.Stop()
	}
	if g.heartbeat != nil {
		g.heartbeat.Stop()
	}
	if g.wheel != nil {
		g.wheel.Stop()
	}
	if g.grpcSrv != nil {
		g.grpcSrv.Stop()
	}
	if g.httpSrv != nil {
		_ = g.httpSrv.Close()
	}
	if g.grpcLis != nil {
		_ = g.grpcLis.Close()
	}
	if g.wsLis != nil {
		_ = g.wsLis.Close()
	}
	g.serveWG.Wait()
	if g.uplinkMgr != nil {
		g.uplinkMgr.Close()
	}
	if g.clientPool != nil {
		_ = g.clientPool.Close()
	}
	g.started = false
}

// Stop 优雅下线：从 etcd 摘除 → 分批 4011 → 等待连接关闭，再停镜像/服务。
// 可重复调用，第二次直接返回 nil。
func (g *Gateway) Stop(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	g.mu.Lock()
	if g.stopped {
		g.mu.Unlock()
		return nil
	}
	if !g.started {
		g.stopped = true
		g.mu.Unlock()
		if g.clientPool != nil {
			_ = g.clientPool.Close()
		}
		return nil
	}
	if g.stopping {
		done := g.stopDone
		g.mu.Unlock()
		select {
		case <-done:
			g.mu.Lock()
			err := g.stopErr
			g.mu.Unlock()
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	g.stopping = true
	g.stopDone = make(chan struct{})
	g.mu.Unlock()

	err := g.stop(ctx)

	g.mu.Lock()
	g.stopping = false
	g.stopped = true
	g.stopErr = err
	close(g.stopDone)
	g.mu.Unlock()
	return err
}

func (g *Gateway) stop(ctx context.Context) error {
	var errs []error

	// 1. 优雅下线（drainer 内部先 Deregister etcd，再分批 4011 并等待关闭帧送出）。
	if g.drainer != nil {
		if err := g.drainer.Drain(ctx); err != nil {
			errs = append(errs, err)
		}
	}

	// 2. 停止服务发现、心跳与路由续期。
	if g.lifeCancel != nil {
		g.lifeCancel()
	}
	g.watchWG.Wait()
	if g.heartbeat != nil {
		g.heartbeat.Stop()
	}
	if g.wheel != nil {
		g.wheel.Stop()
	}
	if g.routeMgr != nil {
		g.routeMgr.Stop()
	}

	// 3. 关闭上行流与网关客户端池。
	if g.uplinkMgr != nil {
		g.uplinkMgr.Close()
	}
	if g.clientPool != nil {
		if err := g.clientPool.Close(); err != nil {
			errs = append(errs, err)
		}
	}

	// 4. 关闭 gRPC / HTTP 服务与监听。
	if g.grpcSrv != nil {
		g.grpcSrv.Stop()
	}
	if g.httpSrv != nil {
		shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		err := g.httpSrv.Shutdown(shutCtx)
		cancel()
		if err != nil {
			_ = g.httpSrv.Close()
			errs = append(errs, fmt.Errorf("gateway: 关闭 HTTP 服务: %w", err))
		}
	}
	if g.wsLis != nil {
		_ = g.wsLis.Close()
	}
	if g.grpcLis != nil {
		_ = g.grpcLis.Close()
	}
	g.serveWG.Wait()

	// 5. 释放注册器（Deregister 已由 drainer 完成；Close 停止续期 goroutine）。
	if g.registrar != nil {
		if err := g.registrar.Close(); err != nil {
			errs = append(errs, fmt.Errorf("gateway: 关闭注册器: %w", err))
		}
	}
	return errors.Join(errs...)
}

// WSAddr 返回实际监听的 WebSocket 地址（Start 成功后才有效）。
func (g *Gateway) WSAddr() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.wsLis == nil {
		return ""
	}
	return g.wsLis.Addr().String()
}

// GRPCAddr 返回实际监听的内部 gRPC 地址（Start 成功后才有效）。
func (g *Gateway) GRPCAddr() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.grpcLis == nil {
		return ""
	}
	return g.grpcLis.Addr().String()
}

// GatewayID 返回本网关实例 ID。
func (g *Gateway) GatewayID() string { return g.id }

// Conns 返回当前已鉴权在线连接数（ConnManager 中的连接数）。
func (g *Gateway) Conns() int {
	if g.conns == nil {
		return 0
	}
	return g.conns.Len()
}

// Draining 返回是否已开始优雅下线。
func (g *Gateway) Draining() bool { return g.drainer != nil && g.drainer.Draining() }

// Fatal 在 etcd 注册租约丢失等致命错误时收到错误（缓冲 1）。
func (g *Gateway) Fatal() <-chan error { return g.fatal }

func (g *Gateway) onLogicInstances(list []discovery.Instance) {
	out := make([]uplink.Instance, 0, len(list))
	for _, in := range list {
		out = append(out, uplink.Instance{ID: in.ID, Addr: in.Addr})
	}
	g.uplinkMgr.UpdateInstances(out)
	g.log.Info("Logic 实例列表已更新", "count", len(out))
}
