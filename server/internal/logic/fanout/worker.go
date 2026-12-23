package fanout

import (
	"context"
	"errors"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/logic/channeltype"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

type EventConsumer interface {
	Run(ctx context.Context, handle func(context.Context, *eventv1.Event) error) error
	Close()
}

type EventPublisher interface {
	PublishEvent(ctx context.Context, recipients []string, event *eventv1.Event) error
}

type WorkerTypes interface {
	ByConvType(channelv1.ConvType) (channeltype.Type, bool)
}

type WorkerStore interface {
	GetChannel(ctx context.Context, cid string) (*sqlcgen.Channel, error)
	ListChannelMemberUIDs(ctx context.Context, cid string) ([]string, error)
}

type EventWorker struct {
	consumer  EventConsumer
	store     WorkerStore
	publisher EventPublisher
	types     WorkerTypes
	notifier  *Notifier
}

func NewEventWorker(consumer EventConsumer, store WorkerStore, publisher EventPublisher, types WorkerTypes) (*EventWorker, error) {
	if consumer == nil || store == nil || publisher == nil || types == nil {
		return nil, errors.New("fanout: consumer/store/publisher/types 不能为空")
	}
	return &EventWorker{consumer: consumer, store: store, publisher: publisher, types: types,
		notifier: NewNotifier(publisher, notifyWindow, nil)}, nil
}

func (w *EventWorker) Run(ctx context.Context) error {
	return w.consumer.Run(ctx, func(ctx context.Context, event *eventv1.Event) error {
		switch event.GetType() {
		case eventv1.EventType_EVENT_MESSAGE_NEW, eventv1.EventType_EVENT_MESSAGE_EDITED,
			eventv1.EventType_EVENT_MESSAGE_RECALLED, eventv1.EventType_EVENT_MESSAGE_DELETED:
		default:
			return nil
		}
		ch, err := w.store.GetChannel(ctx, event.GetCid())
		if err != nil {
			return err
		}
		if ch == nil || ch.Type != 2 {
			return nil
		}
		typ, ok := w.types.ByConvType(channelv1.ConvType_CONV_TYPE_GROUP)
		if !ok || typ.FullPushThreshold == 0 || ch.MemberCount <= int32(typ.FullPushThreshold) {
			return nil
		}
		recipients, err := w.store.ListChannelMemberUIDs(ctx, event.GetCid())
		if err != nil {
			return err
		}
		if len(recipients) == 0 {
			return nil
		}
		w.notifier.Notify(event.GetCid(), recipients, event.GetChannelSeq(), event.GetCreatedAt())
		return nil
	})
}

func (w *EventWorker) Close() {
	if w != nil {
		w.consumer.Close()
		_ = w.notifier.Close()
	}
}
