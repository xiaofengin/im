// Package discovery 提供服务注册与发现（P2-10）。
//
// # 键布局
//
// 每个服务实例在 etcd 中登记一个带租约的键：
//
//	{prefix}/registry/{service}/{instance_id} = grpc 地址
//
// prefix 来自配置 etcd.prefix（默认 /im），服务名见 ServiceGateway /
// ServiceLogic。值是该实例的 gRPC 地址（如 "10.0.0.12:9090"）。地址变化
// 表现为同键 PUT 事件，watcher 会更新快照。
//
// # 生命周期
//
// Registry 启动时申请租约并写入注册键，后台 KeepAlive 自动续期。进程正常
// 下线时调用 Deregister/Close 撤销租约，etcd 立即删除键并通知各 watcher；
// 进程崩溃或与 etcd 失联超过 TTL 后租约被回收，键自动消失。KeepAlive 通道
// 关闭说明租约已失效，Lost() 被关闭，调用方应停止对外服务（与
// pkg/snowflake/etcdnode 的约定一致）。
//
// Watcher 先 Get 全量快照，再从该次响应的 revision+1 开始 Watch，保证
// 列举与监听之间不丢事件；watch 被取消（如历史被压缩）或通道关闭时，
// 退避后重新列举并重建 watch。回调收到按实例 ID 排序的完整快照，首次
// 调用一定发生（即使为空）；成员或地址没有变化时不会重复回调。
//
// Directory 是给读多写少的消费者（如网关客户端池）用的内存快照，通常由
// Watcher 的回调调用 Replace 更新。
package discovery

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
)

const (
	// ServiceGateway 是网关服务名（gateway_id → gRPC 地址）。
	ServiceGateway = "gateway"
	// ServiceLogic 是 Logic 服务名（logic 实例 → gRPC 地址）。
	ServiceLogic = "logic"

	// DefaultPrefix 是注册键的默认前缀。
	DefaultPrefix = "/im"
	// DefaultTTL 是注册租约的默认时长。
	DefaultTTL = 30 * time.Second

	// registrySegment 是服务注册在 prefix 下的固定路径段。
	registrySegment = "registry"
)

// Client 是本包用到的 etcd 能力子集。
// 抽成接口是为了单测能注入假实现，不必启动真 etcd；*clientv3.Client 天然满足它。
type Client interface {
	Grant(ctx context.Context, ttl int64) (*clientv3.LeaseGrantResponse, error)
	Revoke(ctx context.Context, id clientv3.LeaseID) (*clientv3.LeaseRevokeResponse, error)
	KeepAlive(ctx context.Context, id clientv3.LeaseID) (<-chan *clientv3.LeaseKeepAliveResponse, error)
	Put(ctx context.Context, key, val string, opts ...clientv3.OpOption) (*clientv3.PutResponse, error)
	Get(ctx context.Context, key string, opts ...clientv3.OpOption) (*clientv3.GetResponse, error)
	Watch(ctx context.Context, key string, opts ...clientv3.OpOption) clientv3.WatchChan
}

// 编译期确认 *clientv3.Client 满足 Client。
var _ Client = (*clientv3.Client)(nil)

// Instance 是一个已注册的服务实例。
type Instance struct {
	ID   string
	Addr string
}

// Directory 保存各服务的成员快照，可被多个 goroutine 并发读取。
type Directory struct {
	mu       sync.RWMutex
	services map[string]map[string]string // service → instance_id → addr
}

// NewDirectory 创建空目录。
func NewDirectory() *Directory {
	return &Directory{services: make(map[string]map[string]string)}
}

// Replace 用完整列表替换某个服务的成员表。空 ID 或空地址的条目被忽略。
func (d *Directory) Replace(service string, list []Instance) {
	m := make(map[string]string, len(list))
	for _, inst := range list {
		if inst.ID == "" || inst.Addr == "" {
			continue
		}
		m[inst.ID] = inst.Addr
	}
	d.mu.Lock()
	if d.services == nil {
		d.services = make(map[string]map[string]string)
	}
	d.services[service] = m
	d.mu.Unlock()
}

// Instances 返回某个服务的当前成员（按 ID 排序）；没有成员时返回 nil。
func (d *Directory) Instances(service string) []Instance {
	d.mu.RLock()
	defer d.mu.RUnlock()
	m := d.services[service]
	if len(m) == 0 {
		return nil
	}
	out := make([]Instance, 0, len(m))
	for id, addr := range m {
		out = append(out, Instance{ID: id, Addr: addr})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Resolve 查询某个服务实例的地址。
func (d *Directory) Resolve(service, id string) (string, bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	addr, ok := d.services[service][id]
	return addr, ok
}

// normalizePrefix 规范化注册键前缀：空值使用默认 /im，去掉末尾多余的 "/"。
// 输入 "/" 表示根前缀，规范化为空串。
func normalizePrefix(prefix string) string {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return DefaultPrefix
	}
	return strings.TrimRight(prefix, "/")
}

func servicePrefix(prefix, service string) string {
	return prefix + "/" + registrySegment + "/" + service + "/"
}

func instanceKey(prefix, service, id string) string {
	return servicePrefix(prefix, service) + id
}

// validateName 校验 service / instance_id 这类会进入 etcd 键的片段。
// 不允许 "/"（会破坏前缀解析）和空白/控制字符（etcdctl 排查不便）。
func validateName(kind, v string) error {
	if v == "" {
		return fmt.Errorf("discovery: %s 不能为空", kind)
	}
	if v == "." || v == ".." {
		return fmt.Errorf("discovery: %s 不能是 %q", kind, v)
	}
	if strings.ContainsAny(v, "/\x00 \t\r\n") {
		return fmt.Errorf("discovery: %s 不能包含斜杠或空白字符: %q", kind, v)
	}
	return nil
}

// loggerOr 返回传入的 logger，nil 时使用 slog.Default()。
func loggerOr(l *slog.Logger) *slog.Logger {
	if l == nil {
		return slog.Default()
	}
	return l
}

// ttlSeconds 把租约时长换算成 etcd 需要的秒数，至少 1 秒。
func ttlSeconds(ttl time.Duration) int64 {
	secs := int64(ttl / time.Second)
	if secs < 1 {
		return 1
	}
	return secs
}

// sleepCtx 等待 d 或 ctx 取消；ctx 先取消返回 false。
func sleepCtx(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
