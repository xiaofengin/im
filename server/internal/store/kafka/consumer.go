package kafka

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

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
	// AtEndOnReset 在消费组无已提交 offset 时从最新位置开始消费（适合离线推送避免首次上线重放历史消息）。
	AtEndOnReset bool
}

type Consumer struct {
	client       pollClient
	log          *slog.Logger
	group        string
	topic        string
	closeTimeout time.Duration
	once         sync.Once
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
	kopts := []kgo.Opt{
		kgo.SeedBrokers(opts.Brokers...), kgo.ConsumerGroup(groupID), kgo.ConsumeTopics(topic),
		kgo.ClientID("imserver-fanout-worker"),
	}
	if opts.AtEndOnReset {
		kopts = append(kopts, kgo.ConsumeResetOffset(kgo.NewOffset().AtEnd()))
	}
	client, err := kgo.NewClient(kopts...)
	if err != nil {
		return nil, fmt.Errorf("kafka: 创建消费者: %w", err)
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	return &Consumer{client: kgoPollClient{client: client}, log: log, group: groupID, topic: topic}, nil
}

func (c *Consumer) Run(ctx context.Context, handle func(context.Context, *eventv1.Event) error) error {
	if handle == nil {
		return errors.New("kafka: 事件处理器不能为空")
	}
	return c.RunWithKey(ctx, func(ctx context.Context, _ string, ev *eventv1.Event) error {
		return handle(ctx, ev)
	})
}

// RunWithKey 与 Run 相同，但把 Kafka record key 一并传给处理器（如 im.user.events 的 key 为目标 uid）。
func (c *Consumer) RunWithKey(ctx context.Context, handle func(context.Context, string, *eventv1.Event) error) error {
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
			if err := handle(ctx, string(record.Key), &event); err != nil {
				return fmt.Errorf("kafka: 处理事件 %s/%s: %w", event.GetCid(), event.GetType(), err)
			}
			c.client.MarkCommitRecords(record)
		}
	}
}

// Close 关闭消费者并退出消费组。底层 franz-go Close 在重平衡或 broker 连接异常时可能阻塞数秒，
// 此处最多同步等待 3s，超时后让 Close 在后台 goroutine 中继续完成，保证角色 Stop 不被拖死。
func (c *Consumer) Close() {
	if c == nil {
		return
	}
	c.once.Do(func() {
		if c.client == nil {
			return
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			c.client.Close()
		}()
		timeout := c.closeTimeout
		if timeout <= 0 {
			timeout = 3 * time.Second
		}
		t := time.NewTimer(timeout)
		defer t.Stop()
		select {
		case <-done:
		case <-t.C:
			c.log.Warn("Kafka 消费者 Close 超过 3s，转为后台继续关闭", "topic", c.topic, "group", c.group)
		}
	})
}
