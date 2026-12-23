// Package conn 提供连接状态机；实际拨号、退避、心跳与恢复由后续任务实现。
package conn

import (
	"fmt"
	"sync"
)

// State 是 SDK 对外暴露的连接状态。
type State int

const (
	StateIdle State = iota
	StateConnecting
	StateAuthenticating
	StateSyncing
	StateConnected
	StateReconnecting
	StateWaitingNetwork
	StateKicked
	StateBanned
	StateTokenExpired
	StateFatal
	StateClosed
)

var states = []State{
	StateIdle, StateConnecting, StateAuthenticating, StateSyncing,
	StateConnected, StateReconnecting, StateWaitingNetwork,
	StateKicked, StateBanned, StateTokenExpired, StateFatal, StateClosed,
}

// String 返回状态名称。
func (s State) String() string {
	names := map[State]string{
		StateIdle: "Idle", StateConnecting: "Connecting", StateAuthenticating: "Authenticating",
		StateSyncing: "Syncing", StateConnected: "Connected", StateReconnecting: "Reconnecting",
		StateWaitingNetwork: "WaitingNetwork", StateKicked: "Kicked", StateBanned: "Banned",
		StateTokenExpired: "TokenExpired", StateFatal: "Fatal", StateClosed: "Closed",
	}
	if name, ok := names[s]; ok {
		return name
	}
	return fmt.Sprintf("State(%d)", int(s))
}

// IsTerminal 表示状态是否只能通过 Logout 进入 Closed。
func (s State) IsTerminal() bool {
	switch s {
	case StateKicked, StateBanned, StateTokenExpired, StateFatal, StateClosed:
		return true
	default:
		return false
	}
}

func (s State) valid() bool {
	return s >= StateIdle && s <= StateClosed
}

// Event 是驱动状态机的抽象事件，不包含具体 I/O。
type Event int

const (
	EventConnect Event = iota
	EventDialSuccess
	EventAuthSuccess
	EventSyncSuccess
	EventFailure
	EventNetworkDown
	EventNetworkUp
	EventKicked
	EventBanned
	EventTokenExpired
	EventFatal
	EventLogout
)

var events = []Event{
	EventConnect, EventDialSuccess, EventAuthSuccess, EventSyncSuccess,
	EventFailure, EventNetworkDown, EventNetworkUp, EventKicked,
	EventBanned, EventTokenExpired, EventFatal, EventLogout,
}

// String 返回事件名称。
func (e Event) String() string {
	names := map[Event]string{
		EventConnect: "Connect", EventDialSuccess: "DialSuccess", EventAuthSuccess: "AuthSuccess",
		EventSyncSuccess: "SyncSuccess", EventFailure: "Failure", EventNetworkDown: "NetworkDown",
		EventNetworkUp: "NetworkUp", EventKicked: "Kicked", EventBanned: "Banned",
		EventTokenExpired: "TokenExpired", EventFatal: "Fatal", EventLogout: "Logout",
	}
	if name, ok := names[e]; ok {
		return name
	}
	return fmt.Sprintf("Event(%d)", int(e))
}

// Snapshot 是某一代状态机状态。Generation 只在实际状态变化时递增。
type Snapshot struct {
	State      State
	Reason     string
	Generation uint64
}

// Transition 描述一次事件处理结果。
type Transition struct {
	From       State
	To         State
	Event      Event
	Reason     string
	Changed    bool
	Generation uint64
}

// TransitionError 表示事件不能应用于当前状态。
type TransitionError struct {
	State State
	Event Event
}

func (e *TransitionError) Error() string {
	return fmt.Sprintf("conn: 状态 %s 不支持事件 %s", e.State, e.Event)
}

var transitions = buildTransitions()

func buildTransitions() map[State]map[Event]State {
	table := map[State]map[Event]State{
		StateIdle:           {EventConnect: StateConnecting},
		StateConnecting:     {EventDialSuccess: StateAuthenticating, EventFailure: StateReconnecting},
		StateAuthenticating: {EventAuthSuccess: StateSyncing, EventFailure: StateReconnecting},
		StateSyncing:        {EventSyncSuccess: StateConnected, EventFailure: StateReconnecting},
		StateConnected:      {EventFailure: StateReconnecting},
		StateReconnecting:   {EventDialSuccess: StateAuthenticating, EventFailure: StateReconnecting},
		StateWaitingNetwork: {EventNetworkUp: StateReconnecting, EventNetworkDown: StateWaitingNetwork},
	}
	active := []State{StateConnecting, StateAuthenticating, StateSyncing, StateConnected, StateReconnecting, StateWaitingNetwork}
	terminalEvents := map[Event]State{
		EventKicked: StateKicked, EventBanned: StateBanned,
		EventTokenExpired: StateTokenExpired, EventFatal: StateFatal,
	}
	for _, state := range active {
		if table[state] == nil {
			table[state] = make(map[Event]State)
		}
		table[state][EventNetworkDown] = StateWaitingNetwork
		for event, target := range terminalEvents {
			table[state][event] = target
		}
	}
	return table
}

// CanTransition 返回状态与事件组合是否合法。Logout 在包括 Closed 在内的所有状态都合法。
func CanTransition(state State, event Event) bool {
	if !state.valid() || event < EventConnect || event > EventLogout {
		return false
	}
	if event == EventLogout {
		return true
	}
	next, ok := transitions[state][event]
	return ok && next.valid()
}

// Machine 是无 I/O 的并发安全状态机。零值处于 Idle。
type Machine struct {
	mu         sync.RWMutex
	state      State
	reason     string
	generation uint64
}

// NewMachine 创建 Idle 状态机。
func NewMachine() *Machine {
	return &Machine{}
}

// Snapshot 原子读取状态、原因和代数。
func (m *Machine) Snapshot() Snapshot {
	if m == nil {
		return Snapshot{State: StateClosed, Reason: "状态机未初始化"}
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return Snapshot{State: m.state, Reason: m.reason, Generation: m.generation}
}

// Apply 原子应用事件。非法转换不会改变状态、原因或代数。
func (m *Machine) Apply(event Event, reason string) (Transition, error) {
	if m == nil {
		return Transition{}, fmt.Errorf("conn: 状态机未初始化，事件 %s", event)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !CanTransition(m.state, event) {
		return Transition{}, &TransitionError{State: m.state, Event: event}
	}
	next := StateClosed
	if event != EventLogout {
		next = transitions[m.state][event]
	}
	transition := Transition{
		From: m.state, To: next, Event: event, Reason: reason,
		Changed: next != m.state, Generation: m.generation,
	}
	if transition.Changed {
		m.state = next
		m.reason = reason
		m.generation++
		transition.Generation = m.generation
	}
	return transition, nil
}
