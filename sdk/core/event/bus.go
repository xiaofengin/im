// Package event 提供幂等事件应用与有序监听分发。
package event

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"google.golang.org/protobuf/proto"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
)

// Listener 接收已成功落库的事件。
type Listener func(ctx context.Context, ev *eventv1.Event)

type subscription struct {
	id    uint64
	types map[eventv1.EventType]bool
	fn    Listener
}

// Bus 在 StoreApplier 成功后按注册顺序同步分发事件。
type Bus struct {
	applier *StoreApplier
	applyMu sync.Mutex
	mu      sync.RWMutex
	nextID  uint64
	subs    []*subscription
	onError func(error)
}

// NewBus 创建事件总线。onError 可为 nil，用于接收监听器 panic。
func NewBus(applier *StoreApplier, onError func(error)) *Bus {
	if onError == nil {
		onError = func(error) {}
	}
	return &Bus{applier: applier, onError: onError}
}

// Subscribe 注册监听器。types 为空表示全部事件，返回取消函数。
func (b *Bus) Subscribe(types []eventv1.EventType, fn Listener) func() {
	if b == nil || fn == nil {
		return func() {}
	}
	b.mu.Lock()
	b.nextID++
	id := b.nextID
	sub := &subscription{id: id, fn: fn, types: make(map[eventv1.EventType]bool, len(types))}
	for _, typ := range types {
		sub.types[typ] = true
	}
	b.subs = append(b.subs, sub)
	b.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			b.mu.Lock()
			for i, existing := range b.subs {
				if existing.id == id {
					b.subs = append(b.subs[:i], b.subs[i+1:]...)
					break
				}
			}
			b.mu.Unlock()
		})
	}
}

// Publish 先应用并持久化事件，再通知监听器。重复事件不重复分发。
func (b *Bus) Publish(ctx context.Context, ev *eventv1.Event) error {
	if b == nil || b.applier == nil {
		return errors.New("event: Bus 未初始化")
	}
	if ev == nil {
		return errors.New("event: 事件不能为 nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var err error
	b.applyMu.Lock()
	if ev.ChannelSeq > 0 {
		var duplicate bool
		duplicate, err = b.applier.duplicateChannel(ctx, ev)
		if err != nil {
			b.applyMu.Unlock()
			return err
		}
		if duplicate {
			b.applyMu.Unlock()
			return nil
		}
		err = b.applier.ApplyChannelEvent(ctx, ev)
	} else if ev.UserSeq > 0 {
		var duplicate bool
		duplicate, err = b.applier.duplicateUser(ctx, ev)
		if err != nil {
			b.applyMu.Unlock()
			return err
		}
		if duplicate {
			b.applyMu.Unlock()
			return nil
		}
		err = b.applier.ApplyUserEvent(ctx, ev)
	} else {
		err = b.applier.ApplyInstantEvent(ctx, ev)
	}
	b.applyMu.Unlock()
	if err != nil {
		return err
	}

	b.mu.RLock()
	listeners := make([]Listener, 0, len(b.subs))
	for _, sub := range b.subs {
		if len(sub.types) == 0 || sub.types[ev.Type] {
			listeners = append(listeners, sub.fn)
		}
	}
	b.mu.RUnlock()
	for _, listener := range listeners {
		b.call(ctx, listener, proto.Clone(ev).(*eventv1.Event))
	}
	return nil
}

func (b *Bus) call(ctx context.Context, listener Listener, ev *eventv1.Event) {
	defer func() {
		if recovered := recover(); recovered != nil {
			b.onError(fmt.Errorf("event: 监听器 panic: %v", recovered))
		}
	}()
	listener(ctx, ev)
}
