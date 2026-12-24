package kafka

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
	"github.com/xiaofeng/im/server/pkg/metrics"
)

type kafkaRequester interface {
	Request(ctx context.Context, req kmsg.Request) (kmsg.Response, error)
}

// LagMonitor 定期查询消费组已提交 offset 与主题末端 offset，计算真实的 im_kafka_consumer_lag 指标。
type LagMonitor struct {
	client *kgo.Client
	req    kafkaRequester
}

func NewLagMonitor(brokers []string) (*LagMonitor, error) {
	if len(brokers) == 0 {
		return nil, errors.New("kafka: lag monitor brokers 不能为空")
	}
	cl, err := kgo.NewClient(kgo.SeedBrokers(brokers...), kgo.ClientID("imserver-lag-monitor"))
	if err != nil {
		return nil, err
	}
	return &LagMonitor{client: cl, req: cl}, nil
}

func (m *LagMonitor) Close() {
	if m != nil && m.client != nil {
		m.client.Close()
	}
}

// Run 每 interval（默认 15s）采样一次 lag，随 ctx 取消退出。
func (m *LagMonitor) Run(ctx context.Context, groups []string, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = 15 * time.Second
	}
	if log == nil {
		log = slog.Default()
	}
	t := time.NewTimer(3 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		sctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		for _, g := range groups {
			if g == "" || sctx.Err() != nil {
				continue
			}
			lagMap, err := m.computeLag(sctx, g)
			if err != nil {
				log.Debug("采集 Kafka lag 失败", "group", g, "err", err)
				continue
			}
			for topic, lag := range lagMap {
				metrics.KafkaLag.WithLabelValues(topic, g).Set(float64(lag))
			}
		}
		cancel()
		t.Reset(interval)
	}
}

func (m *LagMonitor) computeLag(ctx context.Context, group string) (map[string]int64, error) {
	if m == nil || m.req == nil {
		return nil, errors.New("kafka: LagMonitor 未初始化")
	}
	ofReq := &kmsg.OffsetFetchRequest{Version: 2, Group: group}
	ofResp, err := m.req.Request(ctx, ofReq)
	if err != nil {
		return nil, err
	}
	ofr, ok := ofResp.(*kmsg.OffsetFetchResponse)
	if !ok || ofr == nil {
		return nil, fmt.Errorf("kafka: 非预期 OffsetFetch 响应类型 %T", ofResp)
	}
	committed := make(map[string]map[int32]int64)
	loReq := &kmsg.ListOffsetsRequest{Version: 3}
	loReq.Default()
	for _, t := range ofr.Topics {
		committedTopic := make(map[int32]int64)
		for _, p := range t.Partitions {
			if p.ErrorCode != 0 || p.Offset < 0 {
				continue
			}
			committedTopic[p.Partition] = p.Offset
		}
		if len(committedTopic) == 0 {
			continue
		}
		committed[t.Topic] = committedTopic
		lTopic := kmsg.ListOffsetsRequestTopic{Topic: t.Topic}
		for pid := range committedTopic {
			lTopic.Partitions = append(lTopic.Partitions, kmsg.ListOffsetsRequestTopicPartition{
				Partition: pid, Timestamp: -1, CurrentLeaderEpoch: -1,
			})
		}
		loReq.Topics = append(loReq.Topics, lTopic)
	}
	if len(loReq.Topics) == 0 {
		return map[string]int64{}, nil
	}
	loResp, err := m.req.Request(ctx, loReq)
	if err != nil {
		return nil, err
	}
	lr, ok := loResp.(*kmsg.ListOffsetsResponse)
	if !ok || lr == nil {
		return nil, fmt.Errorf("kafka: 非预期 ListOffsets 响应类型 %T", loResp)
	}
	endOffsets := make(map[string]map[int32]int64)
	for _, t := range lr.Topics {
		endOffsets[t.Topic] = make(map[int32]int64)
		for _, p := range t.Partitions {
			if p.ErrorCode == 0 && p.Offset >= 0 {
				endOffsets[t.Topic][p.Partition] = p.Offset
			}
		}
	}
	return lagFromOffsets(committed, endOffsets), nil
}

func lagFromOffsets(committed, end map[string]map[int32]int64) map[string]int64 {
	out := make(map[string]int64, len(committed))
	for topic, cmap := range committed {
		em, ok := end[topic]
		if !ok {
			continue
		}
		var lag int64
		for pid, coff := range cmap {
			eoff, exists := em[pid]
			if !exists {
				continue
			}
			if eoff > coff {
				lag += eoff - coff
			}
		}
		out[topic] = lag
	}
	return out
}
