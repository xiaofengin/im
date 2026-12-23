package kafka

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
)

type pollClient interface {
	Poll(context.Context) ([]*kgo.Record, error)
	MarkCommitRecords(records ...*kgo.Record)
	Close()
}

type kgoPollClient struct{ client *kgo.Client }

func (c kgoPollClient) Poll(ctx context.Context) ([]*kgo.Record, error) {
	fetches := c.client.PollRecords(ctx, 100)
	if err := fetches.Err(); err != nil {
		return nil, err
	}
	return fetches.Records(), nil
}
func (c kgoPollClient) MarkCommitRecords(records ...*kgo.Record) {
	c.client.MarkCommitRecords(records...)
}
func (c kgoPollClient) Close() { c.client.Close() }

type ConsumerOptions struct {
	Brokers []string
	GroupID string
	Topic   string
	Logger  *slog.Logger
}

type Consumer struct {
	client pollClient
	log    *slog.Logger
	once   sync.Once
}

func NewConsumer(opts ConsumerOptions) (*Consumer, error) {
	if len(opts.Brokers) == 0 {
		return nil, errors.New("kafka: brokers 不能为空")
	}
	groupID := opts.GroupID
	if groupID == "" {
		groupID = "im-fanout-worker"
	}
	topic := opts.Topic
	if topic == "" {
		topic = TopicChannelEvents
	}
	client, err := kgo.NewClient(
		kgo.SeedBrokers(opts.Brokers...), kgo.ConsumerGroup(groupID), kgo.ConsumeTopics(topic),
		kgo.ClientID("imserver-fanout-worker"),
	)
	if err != nil {
		return nil, fmt.Errorf("kafka: 创建消费者: %w", err)
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	return &Consumer{client: kgoPollClient{client: client}, log: log}, nil
}

func (c *Consumer) Run(ctx context.Context, handle func(context.Context, *eventv1.Event) error) error {
	if c == nil || c.client == nil {
		return errors.New("kafka: Consumer 未初始化")
	}
	if handle == nil {
		return errors.New("kafka: 事件处理器不能为空")
	}
	for {
		records, err := c.client.Poll(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("kafka: 拉取事件: %w", err)
		}
		for _, record := range records {
			var event eventv1.Event
			if err := proto.Unmarshal(record.Value, &event); err != nil {
				c.log.Error("Kafka 事件解码失败，跳过", "topic", record.Topic, "partition", record.Partition, "offset", record.Offset, "err", err)
				c.client.MarkCommitRecords(record)
				continue
			}
			if err := handle(ctx, &event); err != nil {
				return fmt.Errorf("kafka: 处理事件 %s/%s: %w", event.GetCid(), event.GetType(), err)
			}
			c.client.MarkCommitRecords(record)
		}
	}
}

func (c *Consumer) Close() {
	if c == nil {
		return
	}
	c.once.Do(func() {
		if c.client != nil {
			c.client.Close()
		}
	})
}
