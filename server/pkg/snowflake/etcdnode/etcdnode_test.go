package etcdnode

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"

	"github.com/xiaofeng/im/server/pkg/snowflake"
)

// fakeClient 用内存 map 模拟 etcd 的「创建即独占」语义。
type fakeClient struct {
	mu       sync.Mutex
	taken    map[string]string
	revoked  []clientv3.LeaseID
	nextID   clientv3.LeaseID
	grantErr error
	txnErr   error
	kaErr    error
	kaCh     chan *clientv3.LeaseKeepAliveResponse
}

func newFakeClient() *fakeClient {
	return &fakeClient{
		taken: make(map[string]string),
		kaCh:  make(chan *clientv3.LeaseKeepAliveResponse),
	}
}

func (f *fakeClient) Grant(context.Context, int64) (*clientv3.LeaseGrantResponse, error) {
	if f.grantErr != nil {
		return nil, f.grantErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	return &clientv3.LeaseGrantResponse{ID: f.nextID}, nil
}

func (f *fakeClient) Revoke(_ context.Context, id clientv3.LeaseID) (*clientv3.LeaseRevokeResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revoked = append(f.revoked, id)
	return &clientv3.LeaseRevokeResponse{}, nil
}

func (f *fakeClient) KeepAlive(context.Context, clientv3.LeaseID) (<-chan *clientv3.LeaseKeepAliveResponse, error) {
	if f.kaErr != nil {
		return nil, f.kaErr
	}
	return f.kaCh, nil
}

func (f *fakeClient) Txn(context.Context) clientv3.Txn { return &fakeTxn{f: f} }

type fakeTxn struct {
	f    *fakeClient
	key  string
	val  string
	then bool
}

func (t *fakeTxn) If(...clientv3.Cmp) clientv3.Txn { return t }

func (t *fakeTxn) Then(ops ...clientv3.Op) clientv3.Txn {
	for _, op := range ops {
		if op.IsPut() {
			t.key = string(op.KeyBytes())
			t.val = string(op.ValueBytes())
		}
	}
	return t
}

func (t *fakeTxn) Else(...clientv3.Op) clientv3.Txn { return t }

func (t *fakeTxn) Commit() (*clientv3.TxnResponse, error) {
	if t.f.txnErr != nil {
		return nil, t.f.txnErr
	}
	t.f.mu.Lock()
	defer t.f.mu.Unlock()
	if _, ok := t.f.taken[t.key]; ok {
		return &clientv3.TxnResponse{Succeeded: false}, nil
	}
	t.f.taken[t.key] = t.val
	return &clientv3.TxnResponse{Succeeded: true}, nil
}

func (f *fakeClient) occupy(node int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.taken[DefaultPrefix+"/"+fmt.Sprint(node)] = "other"
}

func (f *fakeClient) revokedCopy() []clientv3.LeaseID {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]clientv3.LeaseID(nil), f.revoked...)
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestAllocateTakesFirstFreeNode(t *testing.T) {
	f := newFakeClient()
	a := newWithClient(f, WithLogger(quietLogger()), WithValue("host-a"))

	node, err := a.Allocate(context.Background())
	if err != nil {
		t.Fatalf("Allocate: %v", err)
	}
	if node != 0 {
		t.Errorf("node = %d, want 0", node)
	}
	if got := a.Node(); got != 0 {
		t.Errorf("Node() = %d, want 0", got)
	}
	if got := f.taken[DefaultPrefix+"/0"]; got != "host-a" {
		t.Errorf("etcd 中登记的值 = %q, want host-a", got)
	}
}

// 前面几个节点号被占用时，要跳过并撤回自己申请的临时租约。
func TestAllocateSkipsOccupiedNodes(t *testing.T) {
	f := newFakeClient()
	f.occupy(0)
	f.occupy(1)

	a := newWithClient(f, WithLogger(quietLogger()))
	node, err := a.Allocate(context.Background())
	if err != nil {
		t.Fatalf("Allocate: %v", err)
	}
	if node != 2 {
		t.Errorf("node = %d, want 2", node)
	}
	// 0、1 各申请过一次租约，被占用后必须撤回，否则会泄漏租约。
	if got, want := len(f.revokedCopy()), 2; got != want {
		t.Errorf("撤回租约 %d 次, want %d", got, want)
	}
}

func TestAllocateNoFreeNode(t *testing.T) {
	f := newFakeClient()
	for node := int64(0); node <= snowflake.MaxNode; node++ {
		f.occupy(node)
	}

	a := newWithClient(f, WithLogger(quietLogger()), WithTTL(5*time.Second))
	if _, err := a.Allocate(context.Background()); !errors.Is(err, ErrNoFreeNode) {
		t.Fatalf("err = %v, want ErrNoFreeNode", err)
	}
	if got := a.Node(); got != -1 {
		t.Errorf("未分配时 Node() = %d, want -1", got)
	}
}

// 重复调用必须返回同一个节点号，不能重复登记。
func TestAllocateIsIdempotent(t *testing.T) {
	f := newFakeClient()
	a := newWithClient(f, WithLogger(quietLogger()))

	first, err := a.Allocate(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	before := f.nextID

	second, err := a.Allocate(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if second != first {
		t.Errorf("第二次分配得到 %d, want %d", second, first)
	}
	if f.nextID != before {
		t.Errorf("第二次调用又申请了租约")
	}
}

func TestAllocateGrantError(t *testing.T) {
	f := newFakeClient()
	f.grantErr = errors.New("etcd down")
	a := newWithClient(f, WithLogger(quietLogger()))

	_, err := a.Allocate(context.Background())
	if err == nil || !errors.Is(err, f.grantErr) {
		t.Fatalf("err = %v, want 包装后的 grant 错误", err)
	}
}

func TestAllocateClaimError(t *testing.T) {
	f := newFakeClient()
	f.txnErr = errors.New("txn failed")
	a := newWithClient(f, WithLogger(quietLogger()))

	_, err := a.Allocate(context.Background())
	if err == nil || !errors.Is(err, f.txnErr) {
		t.Fatalf("err = %v, want 包装后的 txn 错误", err)
	}
	if len(f.revokedCopy()) != 1 {
		t.Errorf("失败后应撤回租约")
	}
}

func TestAllocateKeepAliveError(t *testing.T) {
	f := newFakeClient()
	f.kaErr = errors.New("keepalive rejected")
	a := newWithClient(f, WithLogger(quietLogger()))

	_, err := a.Allocate(context.Background())
	if err == nil || !errors.Is(err, f.kaErr) {
		t.Fatalf("err = %v, want 包装后的 keepalive 错误", err)
	}
	if got := a.Node(); got != -1 {
		t.Errorf("失败后 Node() = %d, want -1", got)
	}
	if len(f.revokedCopy()) != 1 {
		t.Errorf("续期失败后应撤回租约，否则节点号会被白占一个 TTL")
	}
}

// 续期通道关闭 = 租约丢失，必须通知调用方停止发号。
func TestLostOnLeaseExpiry(t *testing.T) {
	f := newFakeClient()
	a := newWithClient(f, WithLogger(quietLogger()))
	if _, err := a.Allocate(context.Background()); err != nil {
		t.Fatal(err)
	}

	close(f.kaCh)

	select {
	case <-a.Lost():
	case <-time.After(2 * time.Second):
		t.Fatal("租约丢失后 Lost() 未关闭")
	}
}

// 主动 Close 不算租约丢失。
func TestCloseDoesNotReportLost(t *testing.T) {
	f := newFakeClient()
	a := newWithClient(f, WithLogger(quietLogger()))
	if _, err := a.Allocate(context.Background()); err != nil {
		t.Fatal(err)
	}

	if err := a.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if len(f.revokedCopy()) != 1 {
		t.Errorf("Close 应撤销租约")
	}
	select {
	case <-a.Lost():
		t.Fatal("主动 Close 不应触发 Lost()")
	case <-time.After(100 * time.Millisecond):
	}
	if got := a.Node(); got != -1 {
		t.Errorf("Close 后 Node() = %d, want -1", got)
	}
	// 幂等：再关一次不报错、不重复撤销。
	if err := a.Close(); err != nil {
		t.Fatalf("第二次 Close: %v", err)
	}
	if len(f.revokedCopy()) != 1 {
		t.Errorf("重复 Close 重复撤销了租约")
	}
}

func TestOptions(t *testing.T) {
	a := newWithClient(newFakeClient(),
		WithPrefix("/custom"),
		WithTTL(90*time.Second),
		WithValue("v"),
		WithLogger(nil), // nil 时保留默认
	)
	if a.prefix != "/custom" || a.ttl != 90*time.Second || a.value != "v" || a.log == nil {
		t.Errorf("选项未生效: %+v", a)
	}
	if got := a.key(1023); got != "/custom/1023" {
		t.Errorf("key(1023) = %q", got)
	}
	// 非法值被忽略。
	WithPrefix("")(a)
	WithTTL(0)(a)
	if a.prefix != "/custom" || a.ttl != 90*time.Second {
		t.Error("空值不应覆盖已有配置")
	}
	// 小于 1 秒的 TTL 按 1 秒申请，避免 etcd 拒绝。
	WithTTL(time.Millisecond)(a)
	if got := a.ttlSeconds(); got != 1 {
		t.Errorf("ttlSeconds() = %d, want 1", got)
	}
}

func TestNewPanicsOnNilClient(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("New(nil) 应当 panic")
		}
	}()
	New(nil)
}
