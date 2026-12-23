package client

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/xiaofeng/im/sdk/core/conn"
	"github.com/xiaofeng/im/sdk/core/store"
	"github.com/xiaofeng/im/sdk/core/syncer"
	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
)

type requesterFunc func(context.Context, framev1.Cmd, proto.Message, proto.Message) error

func (f requesterFunc) Request(ctx context.Context, cmd framev1.Cmd, req, resp proto.Message) error {
	return f(ctx, cmd, req, resp)
}

func successfulRequester(t *testing.T) requesterFunc {
	t.Helper()
	return func(_ context.Context, cmd framev1.Cmd, _, resp proto.Message) error {
		switch cmd {
		case framev1.Cmd_CMD_AUTH:
			proto.Merge(resp, &framev1.AuthResp{Uid: "alice", HeartbeatSec: 30})
		case framev1.Cmd_CMD_SYNC_USER_EVENTS:
			proto.Merge(resp, &syncv1.SyncUserEventsResp{})
		case framev1.Cmd_CMD_SYNC_CONVERSATIONS:
			proto.Merge(resp, &syncv1.SyncConversationsResp{SyncTs: 100,
				Conversations: []*channelv1.Conversation{{Cid: "g:1", StartSeq: 1}}})
		case framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS:
			proto.Merge(resp, &syncv1.SyncChannelEventsResp{})
		default:
			return errors.New("unexpected cmd")
		}
		return nil
	}
}

func newRecovery(t *testing.T, requester syncer.Requester, machine *conn.Machine) (*Recoverer, *store.Store) {
	t.Helper()
	st, err := store.Open(context.Background(), t.TempDir(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	sync, err := syncer.New(requester, st, nil, syncer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if machine == nil {
		machine = conn.NewMachine()
	}
	r, err := NewRecoverer(requester, sync, RecoveryOptions{Machine: machine})
	if err != nil {
		t.Fatal(err)
	}
	return r, st
}

func authParams() AuthParams {
	return AuthParams{Token: "token", DeviceID: "device", Platform: commonv1.Platform_PLATFORM_IOS}
}

func TestRecoverSuccessAndCachedResult(t *testing.T) {
	r, _ := newRecovery(t, successfulRequester(t), nil)
	resp, err := r.Recover(context.Background(), authParams())
	if err != nil || resp.Uid != "alice" || resp.HeartbeatSec != 30 {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
	if got := r.machine.Snapshot(); got.State != conn.StateConnected {
		t.Fatalf("状态 = %s", got.State)
	}
	resp, err = r.Recover(context.Background(), authParams())
	if err != nil || resp.Uid != "alice" {
		t.Fatalf("缓存结果 = %+v, %v", resp, err)
	}
}

func TestRecoveryNotificationOrder(t *testing.T) {
	machine := conn.NewMachine()
	st, err := store.Open(context.Background(), t.TempDir(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	requester := successfulRequester(t)
	syncService, _ := syncer.New(requester, st, nil, syncer.Options{})
	var states []conn.State
	recovered := 0
	r, _ := NewRecoverer(requester, syncService, RecoveryOptions{
		Machine:      machine,
		OnTransition: func(tr conn.Transition) { states = append(states, tr.To) },
		OnRecovered: func() {
			recovered++
			if len(states) != 4 || states[3] != conn.StateConnected {
				t.Errorf("恢复通知前状态顺序 = %v", states)
			}
		},
	})
	if _, err := r.Recover(context.Background(), authParams()); err != nil {
		t.Fatal(err)
	}
	want := []conn.State{conn.StateConnecting, conn.StateAuthenticating, conn.StateSyncing, conn.StateConnected}
	for i, state := range want {
		if states[i] != state {
			t.Fatalf("状态顺序 = %v, want %v", states, want)
		}
	}
	if recovered != 1 {
		t.Fatalf("恢复通知次数 = %d", recovered)
	}
	_, _ = r.Recover(context.Background(), authParams())
	if recovered != 1 {
		t.Fatal("缓存结果不应重复通知")
	}
}

func TestRecoverAuthAndSyncFailures(t *testing.T) {
	t.Run("AUTH 失败", func(t *testing.T) {
		r, _ := newRecovery(t, requesterFunc(func(context.Context, framev1.Cmd, proto.Message, proto.Message) error {
			return errors.New("denied")
		}), nil)
		if _, err := r.Recover(context.Background(), authParams()); err == nil {
			t.Fatal("AUTH 失败应返回错误")
		}
		if got := r.machine.Snapshot(); got.State != conn.StateReconnecting {
			t.Fatalf("状态 = %s", got.State)
		}
	})

	t.Run("同步失败", func(t *testing.T) {
		r, _ := newRecovery(t, requesterFunc(func(_ context.Context, cmd framev1.Cmd, _, resp proto.Message) error {
			if cmd == framev1.Cmd_CMD_AUTH {
				proto.Merge(resp, &framev1.AuthResp{Uid: "alice"})
				return nil
			}
			return errors.New("sync failed")
		}), nil)
		if _, err := r.Recover(context.Background(), authParams()); err == nil {
			t.Fatal("同步失败应返回错误")
		}
		if got := r.machine.Snapshot(); got.State != conn.StateReconnecting {
			t.Fatalf("状态 = %s", got.State)
		}
	})
}

func TestRecoverValidation(t *testing.T) {
	r, _ := newRecovery(t, successfulRequester(t), nil)
	if _, err := r.Recover(context.Background(), AuthParams{}); err == nil {
		t.Fatal("空参数应报错")
	}
	if _, err := NewRecoverer(nil, nil, RecoveryOptions{}); err == nil {
		t.Fatal("nil 依赖应报错")
	}
	var nilRecoverer *Recoverer
	if _, err := nilRecoverer.Recover(nil, authParams()); err == nil {
		t.Fatal("nil Recoverer 应报错")
	}
}

func TestRecoverConcurrentSingleFlight(t *testing.T) {
	var mu sync.Mutex
	authCalls, syncCalls, recovered := 0, 0, 0
	base := successfulRequester(t)
	requester := requesterFunc(func(ctx context.Context, cmd framev1.Cmd, req, resp proto.Message) error {
		mu.Lock()
		if cmd == framev1.Cmd_CMD_AUTH {
			authCalls++
		} else {
			syncCalls++
		}
		mu.Unlock()
		if cmd == framev1.Cmd_CMD_AUTH {
			time.Sleep(20 * time.Millisecond)
		}
		return base(ctx, cmd, req, resp)
	})
	machine := conn.NewMachine()
	st, err := store.Open(context.Background(), t.TempDir(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	syncService, _ := syncer.New(requester, st, nil, syncer.Options{})
	r, _ := NewRecoverer(requester, syncService, RecoveryOptions{
		Machine: machine,
		OnRecovered: func() {
			mu.Lock()
			recovered++
			mu.Unlock()
		},
	})
	var wg sync.WaitGroup
	errCh := make(chan error, 8)
	for range 8 {
		wg.Go(func() {
			_, err := r.Recover(context.Background(), authParams())
			errCh <- err
		})
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Error(err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if authCalls != 1 {
		t.Fatalf("并发 AUTH 次数 = %d", authCalls)
	}
	if syncCalls != 3 {
		t.Fatalf("同步请求数 = %d, want 3", syncCalls)
	}
	if recovered != 1 {
		t.Fatalf("恢复通知次数 = %d", recovered)
	}
}
