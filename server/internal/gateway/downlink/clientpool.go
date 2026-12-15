package downlink

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	internalv1 "github.com/xiaofeng/im/server/gen/proto/im/rpc/v1"
	"github.com/xiaofeng/im/server/internal/discovery"
)

// Resolver 按 (service, id) 查询实例的 gRPC 地址。discovery.Directory 满足它。
type Resolver interface {
	Resolve(service, id string) (addr string, ok bool)
}

// 对外错误。
var (
	// ErrGatewayNotFound 表示服务发现中没有该网关的注册地址。
	ErrGatewayNotFound = errors.New("downlink: 网关未注册")
	// ErrClientPoolClosed 表示 ClientPool 已关闭。
	ErrClientPoolClosed = errors.New("downlink: 网关客户端池已关闭")
)

// ClientPoolOptions 是 NewClientPool 的参数。
type ClientPoolOptions struct {
	// Resolver 提供服务发现查询，不能为 nil。
	Resolver Resolver
	// Logger 可为 nil。
	Logger *slog.Logger
	// DialOptions 是 gRPC 拨号选项；为空时使用明文（集群内网）。
	DialOptions []grpc.DialOption
}

// ClientPool 按网关 ID 缓存到各网关 internal.Gateway 服务的 gRPC 客户端，
// 地址来自服务发现（etcd）。同一网关地址不变时复用连接；发现地址变化时
// 创建新连接并关闭旧连接。并发安全。
//
// 实现 downlink.ClientProvider，供 RemoteKicker 等跨网关调用使用。
type ClientPool struct {
	resolver Resolver
	log      *slog.Logger
	dialOpts []grpc.DialOption

	mu     sync.Mutex
	closed bool
	conns  map[string]*pooledConn
}

type pooledConn struct {
	addr string
	cc   *grpc.ClientConn
}

// NewClientPool 创建客户端池。opts.Resolver 不能为 nil。
func NewClientPool(opts ClientPoolOptions) (*ClientPool, error) {
	if opts.Resolver == nil {
		return nil, errors.New("downlink: resolver 不能为 nil")
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	dialOpts := opts.DialOptions
	if len(dialOpts) == 0 {
		dialOpts = []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}
	}
	return &ClientPool{
		resolver: opts.Resolver,
		log:      log,
		dialOpts: dialOpts,
		conns:    make(map[string]*pooledConn),
	}, nil
}

// GatewayClient 实现 ClientProvider：解析目标网关地址并返回其 gRPC 客户端。
func (p *ClientPool) GatewayClient(_ context.Context, gatewayID string) (internalv1.GatewayClient, error) {
	if gatewayID == "" {
		return nil, errors.New("downlink: 网关 ID 不能为空")
	}
	addr, ok := p.resolver.Resolve(discovery.ServiceGateway, gatewayID)
	if !ok || addr == "" {
		return nil, fmt.Errorf("%w: %s", ErrGatewayNotFound, gatewayID)
	}

	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil, ErrClientPoolClosed
	}
	if pc, exists := p.conns[gatewayID]; exists && pc.addr == addr {
		p.mu.Unlock()
		return internalv1.NewGatewayClient(pc.cc), nil
	}
	cc, err := grpc.NewClient(addr, p.dialOpts...)
	if err != nil {
		p.mu.Unlock()
		return nil, fmt.Errorf("downlink: 创建网关 %s 客户端（%s）: %w", gatewayID, addr, err)
	}
	old := p.conns[gatewayID]
	p.conns[gatewayID] = &pooledConn{addr: addr, cc: cc}
	p.mu.Unlock()

	if old != nil {
		if err := old.cc.Close(); err != nil {
			p.log.Warn("关闭旧网关连接失败", "gw", gatewayID, "addr", old.addr, "err", err)
		}
	}
	p.log.Debug("已为网关创建客户端", "gw", gatewayID, "addr", addr)
	return internalv1.NewGatewayClient(cc), nil
}

// Close 关闭池内全部连接并拒绝后续查询。可重复调用。
func (p *ClientPool) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	conns := p.conns
	p.conns = nil
	p.mu.Unlock()

	var errs []error
	for id, pc := range conns {
		if err := pc.cc.Close(); err != nil {
			errs = append(errs, fmt.Errorf("关闭网关 %s 连接: %w", id, err))
		}
	}
	return errors.Join(errs...)
}

// 编译期确认实现 ClientProvider。
var _ ClientProvider = (*ClientPool)(nil)
