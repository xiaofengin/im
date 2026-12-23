package conn

import (
	"errors"
	"fmt"
	"sync"
	"testing"
)

func referenceTransition(state State, event Event) (State, bool) {
	if event == EventLogout {
		return StateClosed, true
	}
	switch event {
	case EventConnect:
		if state == StateIdle {
			return StateConnecting, true
		}
	case EventDialSuccess:
		if state == StateConnecting || state == StateReconnecting {
			return StateAuthenticating, true
		}
	case EventAuthSuccess:
		if state == StateAuthenticating {
			return StateSyncing, true
		}
	case EventSyncSuccess:
		if state == StateSyncing {
			return StateConnected, true
		}
	case EventFailure:
		switch state {
		case StateConnecting, StateAuthenticating, StateSyncing, StateConnected:
			return StateReconnecting, true
		case StateReconnecting:
			return StateReconnecting, true
		}
	case EventNetworkDown:
		switch state {
		case StateConnecting, StateAuthenticating, StateSyncing, StateConnected, StateReconnecting:
			return StateWaitingNetwork, true
		case StateWaitingNetwork:
			return StateWaitingNetwork, true
		}
	case EventNetworkUp:
		if state == StateWaitingNetwork {
			return StateReconnecting, true
		}
	case EventKicked, EventBanned, EventTokenExpired, EventFatal:
		switch state {
		case StateConnecting, StateAuthenticating, StateSyncing, StateConnected, StateReconnecting, StateWaitingNetwork:
			targets := map[Event]State{
				EventKicked: StateKicked, EventBanned: StateBanned,
				EventTokenExpired: StateTokenExpired, EventFatal: StateFatal,
			}
			return targets[event], true
		}
	}
	return state, false
}

func TestTransitionTable(t *testing.T) {
	for _, state := range states {
		for _, event := range events {
			name := fmt.Sprintf("%s/%s", state, event)
			t.Run(name, func(t *testing.T) {
				m := NewMachine()
				m.state = state
				m.reason = "before"
				m.generation = 7
				wantState, valid := referenceTransition(state, event)
				if got := CanTransition(state, event); got != valid {
					t.Fatalf("CanTransition = %v, want %v", got, valid)
				}
				tr, err := m.Apply(event, "reason")
				if !valid {
					var transitionErr *TransitionError
					if !errors.As(err, &transitionErr) || transitionErr.State != state || transitionErr.Event != event {
						t.Fatalf("错误 = %#v", err)
					}
					if got := m.Snapshot(); got.State != state || got.Reason != "before" || got.Generation != 7 {
						t.Fatalf("非法转换改变状态: %+v", got)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				wantChanged := wantState != state
				wantGeneration := uint64(7)
				if wantChanged {
					wantGeneration++
				}
				if tr.From != state || tr.To != wantState || tr.Event != event || tr.Reason != "reason" ||
					tr.Changed != wantChanged || tr.Generation != wantGeneration {
					t.Fatalf("转换 = %+v, want to=%s changed=%v generation=%d", tr, wantState, wantChanged, wantGeneration)
				}
				got := m.Snapshot()
				if got.State != wantState || got.Generation != wantGeneration {
					t.Fatalf("快照 = %+v", got)
				}
				if wantChanged && got.Reason != "reason" {
					t.Fatalf("原因 = %q", got.Reason)
				}
				if !wantChanged && got.Reason != "before" {
					t.Fatalf("幂等转换覆盖原因: %q", got.Reason)
				}
			})
		}
	}
}

func TestLoginReconnectAndNetworkFlows(t *testing.T) {
	m := NewMachine()
	for _, step := range []struct {
		event Event
		want  State
	}{
		{EventConnect, StateConnecting},
		{EventDialSuccess, StateAuthenticating},
		{EventAuthSuccess, StateSyncing},
		{EventSyncSuccess, StateConnected},
		{EventFailure, StateReconnecting},
		{EventDialSuccess, StateAuthenticating},
		{EventAuthSuccess, StateSyncing},
		{EventSyncSuccess, StateConnected},
		{EventNetworkDown, StateWaitingNetwork},
		{EventNetworkUp, StateReconnecting},
		{EventDialSuccess, StateAuthenticating},
		{EventAuthSuccess, StateSyncing},
		{EventSyncSuccess, StateConnected},
	} {
		tr, err := m.Apply(step.event, step.event.String())
		if err != nil || tr.To != step.want {
			t.Fatalf("Apply(%s) = %+v, %v, want %s", step.event, tr, err, step.want)
		}
	}
	if got := m.Snapshot(); got.Generation != 13 {
		t.Fatalf("Generation = %d, want 13", got.Generation)
	}

	before := m.Snapshot()
	tr, err := m.Apply(EventFailure, "duplicate")
	if err != nil || !tr.Changed {
		t.Fatalf("首次失败 = %+v, %v", tr, err)
	}
	before = m.Snapshot()
	tr, err = m.Apply(EventFailure, "duplicate")
	if err != nil || tr.Changed || m.Snapshot() != before {
		t.Fatalf("重复失败不幂等: %+v, %v", tr, err)
	}
}

func TestTerminalStates(t *testing.T) {
	for event, want := range map[Event]State{
		EventKicked: StateKicked, EventBanned: StateBanned,
		EventTokenExpired: StateTokenExpired, EventFatal: StateFatal,
	} {
		m := NewMachine()
		m.state = StateConnected
		tr, err := m.Apply(event, "terminal")
		if err != nil || tr.To != want || !want.IsTerminal() {
			t.Fatalf("终态转换 = %+v, %v", tr, err)
		}
		if _, err := m.Apply(EventFailure, "invalid"); err == nil {
			t.Fatalf("%s 不应接受 Failure", want)
		}
		tr, err = m.Apply(EventLogout, "close")
		if err != nil || tr.To != StateClosed {
			t.Fatalf("终态登出 = %+v, %v", tr, err)
		}
		before := m.Snapshot()
		tr, err = m.Apply(EventLogout, "again")
		if err != nil || tr.Changed || m.Snapshot() != before {
			t.Fatalf("重复登出 = %+v, %v", tr, err)
		}
	}
}

func TestConcurrentMachine(t *testing.T) {
	m := NewMachine()
	m.state = StateConnected
	const count = 64
	var wg sync.WaitGroup
	changed := make(chan bool, count)
	for range count {
		wg.Go(func() {
			tr, err := m.Apply(EventNetworkDown, "offline")
			if err != nil {
				t.Error(err)
			}
			changed <- tr.Changed
		})
	}
	wg.Wait()
	close(changed)
	changes := 0
	for changed := range changed {
		if changed {
			changes++
		}
	}
	if changes != 1 {
		t.Fatalf("实际变化次数 = %d, want 1", changes)
	}
	if got := m.Snapshot(); got.State != StateWaitingNetwork || got.Generation != 1 {
		t.Fatalf("并发网络事件后的快照 = %+v", got)
	}

	wg = sync.WaitGroup{}
	changed = make(chan bool, count)
	for range count {
		wg.Go(func() {
			tr, err := m.Apply(EventLogout, "logout")
			if err != nil {
				t.Error(err)
			}
			changed <- tr.Changed
		})
	}
	wg.Wait()
	close(changed)
	changes = 0
	for changed := range changed {
		if changed {
			changes++
		}
	}
	if changes != 1 || m.Snapshot().State != StateClosed || m.Snapshot().Generation != 2 {
		t.Fatalf("并发登出: changes=%d snapshot=%+v", changes, m.Snapshot())
	}
}

func TestNamesAndNilMachine(t *testing.T) {
	for _, state := range states {
		if state.String() == "" {
			t.Errorf("状态 %d 缺少名称", state)
		}
	}
	for _, event := range events {
		if event.String() == "" {
			t.Errorf("事件 %d 缺少名称", event)
		}
	}
	if State(99).String() != "State(99)" || Event(99).String() != "Event(99)" {
		t.Fatal("未知状态或事件名称错误")
	}
	if CanTransition(State(99), EventConnect) || CanTransition(StateIdle, Event(99)) {
		t.Fatal("未知状态或事件不应合法")
	}
	var m *Machine
	if got := m.Snapshot(); got.State != StateClosed {
		t.Fatalf("nil Snapshot = %+v", got)
	}
	if _, err := m.Apply(EventConnect, ""); err == nil {
		t.Fatal("nil Apply 应报错")
	}
}
