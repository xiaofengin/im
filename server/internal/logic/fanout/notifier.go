package fanout

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
)

const notifyWindow = 200 * time.Millisecond

type notifyState struct {
	recipients []string
	maxSeq     uint64
	createdAt  int64
	timer      *time.Timer
}

type Notifier struct {
	publisher EventPublisher
	window    time.Duration
	log       *slog.Logger
	mu        sync.Mutex
	pending   map[string]*notifyState
}

func NewNotifier(publisher EventPublisher, window time.Duration, log *slog.Logger) *Notifier {
	if window <= 0 {
		window = notifyWindow
	}
	if log == nil {
		log = slog.Default()
	}
	return &Notifier{publisher: publisher, window: window, log: log, pending: make(map[string]*notifyState)}
}

func (n *Notifier) Notify(cid string, recipients []string, maxSeq uint64, createdAt int64) {
	if cid == "" || len(recipients) == 0 {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if state := n.pending[cid]; state != nil {
		state.recipients = append(state.recipients[:0], recipients...)
		if maxSeq > state.maxSeq {
			state.maxSeq = maxSeq
			state.createdAt = createdAt
		}
		return
	}
	state := &notifyState{recipients: append([]string(nil), recipients...), maxSeq: maxSeq, createdAt: createdAt}
	state.timer = time.AfterFunc(n.window, func() { n.flush(cid) })
	n.pending[cid] = state
}

func (n *Notifier) flush(cid string) {
	n.mu.Lock()
	state := n.pending[cid]
	delete(n.pending, cid)
	n.mu.Unlock()
	if state != nil {
		n.publish(cid, state)
	}
}

func (n *Notifier) publish(cid string, state *notifyState) {
	event := &eventv1.Event{
		Type: eventv1.EventType_EVENT_CHANNEL_NOTIFY, Cid: cid, CreatedAt: state.createdAt,
		Payload: &eventv1.Event_ChannelNotify{ChannelNotify: &eventv1.ChannelNotify{Cid: cid, MaxSeq: state.maxSeq}},
	}
	if err := n.publisher.PublishEvent(context.Background(), state.recipients, event); err != nil {
		n.log.Error("大群合并通知投递失败", "cid", cid, "err", err)
	}
}

func (n *Notifier) Close() error {
	n.mu.Lock()
	pending := n.pending
	n.pending = make(map[string]*notifyState)
	for _, state := range pending {
		state.timer.Stop()
	}
	n.mu.Unlock()
	var errs []error
	for cid, state := range pending {
		n.publish(cid, state)
	}
	return errors.Join(errs...)
}
