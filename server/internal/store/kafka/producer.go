// Package kafka 封装 Logic 角色的 Kafka 事件生产（P3-13）。
//
// # Topic 与分区键（docs/PLAN.md §6.3）
//
//	im.channel.events  key = cid  会话事件（message.new / edited / recalled / group ...）
//	im.user.events     key = uid  用户事件（conversation.read / settings / cleared ...）
//
// 事件 value 是完整 Event protobuf（与 channel_events / user_events 中存储的
// payload 以及 EVENT_PUSH 推送的事件一致），消费者直接反序列化为 Event。
// 按 cid / uid 做分区键，保证同一会话 / 同一用户的事件在分区内有序。
//
// # 投递语义
//
// Publish* 只负责校验与入队（Non-blocking enqueue，franz-go 内部异步批量发送），
// 返回错误仅表示事件非法或序列化失败；真正的投递失败（broker 不可达、超时等）
// 通过回调记录警告日志。Kafka 是下游 push / webhook / analytics 的异步来源，
// 不阻塞主链路，也不影响 ACK 或已落库事件；消费者侧以 MySQL 中的
// channel_events / user_events 为事实来源补偿。关闭时先 Flush 再 Close。
package kafka

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
)

const (
	// TopicChannelEvents 是会话事件 Topic，分区键为 cid。
	TopicChannelEvents = "im.channel.events"
	// TopicUserEvents 是用户事件 Topic，分区键为 uid。
	TopicUserEvents = "im.user.events"

	defaultClientID      = "imserver"
	defaultProducerLinge = 5 * time.Millisecond
)

// kgoClient 抽出 Producer 用到的 franz-go 客户端方法，便于单测替换。
type kgoClient interface {
	Produce(ctx context.Context, r *kgo.Record, promise func(*kgo.Record, error))
	Flush(ctx context.Context) error
	Close()
}

// Options 是 NewProducer 的参数。Brokers 必填。
type Options struct {
	Brokers  []string
	ClientID string
	// ChannelTopic / UserTopic 为空时使用默认 Topic 名。
	ChannelTopic string
	UserTopic    string
	// Logger 可为 nil（使用 slog.Default）。
	Logger *slog.Logger
}

// Producer 是 Kafka 事件生产者，并发安全。
type Producer struct {
	client       kgoClient
	topicChannel string
	topicUser    string
	log          *slog.Logger

	closeOnce sync.Once
	closeErr  error
}

// NewProducer 创建 Producer。brokers 为空返回错误。
func NewProducer(opts Options) (*Producer, error) {
	brokers := make([]string, 0, len(opts.Brokers))
	for _, b := range opts.Brokers {
		if b = strings.TrimSpace(b); b != "" {
			brokers = append(brokers, b)
		}
	}
	if len(brokers) == 0 {
		return nil, errors.New("kafka: brokers 不能为空")
	}
	clientID := strings.TrimSpace(opts.ClientID)
	if clientID == "" {
		clientID = defaultClientID
	}
	chTopic := strings.TrimSpace(opts.ChannelTopic)
	if chTopic == "" {
		chTopic = TopicChannelEvents
	}
	userTopic := strings.TrimSpace(opts.UserTopic)
	if userTopic == "" {
		userTopic = TopicUserEvents
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ClientID(clientID),
		kgo.ProducerLinger(defaultProducerLinge),
		kgo.AllowAutoTopicCreation(),
	)
	if err != nil {
		return nil, fmt.Errorf("kafka: 创建客户端: %w", err)
	}
	return &Producer{
		client:       cl,
		topicChannel: chTopic,
		topicUser:    userTopic,
		log:          log,
	}, nil
}

// PublishChannelEvent 把会话事件写入 im.channel.events（key=cid）。
// 事件为空或缺少 cid、序列化失败时返回错误，不投递。
func (p *Producer) PublishChannelEvent(ctx context.Context, event *eventv1.Event) error {
	if p == nil || p.client == nil {
		return errors.New("kafka: Producer 未初始化")
	}
	if event == nil {
		return errors.New("kafka: channel event 不能为空")
	}
	cid := event.GetCid()
	if cid == "" {
		return errors.New("kafka: channel event 缺少 cid")
	}
	payload, err := proto.Marshal(event)
	if err != nil {
		return fmt.Errorf("kafka: 序列化 channel event: %w", err)
	}
	p.produce(ctx, p.topicChannel, []byte(cid), payload, "channel")
	return nil
}

// PublishUserEvent 把用户事件写入 im.user.events（key=uid）。
// 事件为空、uid 为空或序列化失败时返回错误，不投递。
func (p *Producer) PublishUserEvent(ctx context.Context, uid string, event *eventv1.Event) error {
	if p == nil || p.client == nil {
		return errors.New("kafka: Producer 未初始化")
	}
	if uid == "" {
		return errors.New("kafka: user event 缺少 uid")
	}
	if event == nil {
		return errors.New("kafka: user event 不能为空")
	}
	payload, err := proto.Marshal(event)
	if err != nil {
		return fmt.Errorf("kafka: 序列化 user event: %w", err)
	}
	p.produce(ctx, p.topicUser, []byte(uid), payload, "user")
	return nil
}

func (p *Producer) produce(ctx context.Context, topic string, key, value []byte, kind string) {
	if ctx == nil {
		ctx = context.Background()
	}
	rec := &kgo.Record{Topic: topic, Key: key, Value: value}
	// 请求 ctx 常在本函数返回后取消；异步投递必须存活到 broker 确认或 Close Flush。
	p.client.Produce(context.WithoutCancel(ctx), rec, func(r *kgo.Record, err error) {
		if err == nil {
			return
		}
		if p.log != nil {
			rctx := context.Background()
			if r != nil && r.Context != nil {
				rctx = r.Context
			}
			topicName := topic
			partition := int32(-1)
			offset := int64(-1)
			if r != nil {
				topicName, partition, offset = r.Topic, r.Partition, r.Offset
			}
			p.log.WarnContext(rctx, "Kafka 事件投递失败",
				"topic", topicName, "kind", kind, "partition", partition, "offset", offset, "err", err)
		}
	})
}

// Close 先 Flush 尚未发送的记录（受 ctx 限制），再关闭客户端。可重复调用。
// Flush 失败时仍会关闭客户端并返回该错误。
func (p *Producer) Close(ctx context.Context) error {
	if p == nil || p.client == nil {
		return nil
	}
	p.closeOnce.Do(func() {
		if ctx == nil {
			ctx = context.Background()
		}
		if err := p.client.Flush(ctx); err != nil {
			p.closeErr = fmt.Errorf("kafka: flush 未发送事件: %w", err)
		}
		p.client.Close()
	})
	return p.closeErr
}
