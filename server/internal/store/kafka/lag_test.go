package kafka

import (
	"context"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/twmb/franz-go/pkg/kmsg"
	"github.com/xiaofeng/im/server/pkg/metrics"
)

type fakeKafkaReq struct{ calls int }

func (f *fakeKafkaReq) Request(_ context.Context, req kmsg.Request) (kmsg.Response, error) {
	f.calls++
	switch req.(type) {
	case *kmsg.OffsetFetchRequest:
		return &kmsg.OffsetFetchResponse{Topics: []kmsg.OffsetFetchResponseTopic{{
			Topic: "im.channel.events",
			Partitions: []kmsg.OffsetFetchResponseTopicPartition{
				{Partition: 0, Offset: 100, ErrorCode: 0},
				{Partition: 1, Offset: 200, ErrorCode: 0},
				{Partition: 2, Offset: -1, ErrorCode: 0}, // 未提交分区忽略
			},
		}}}, nil
	case *kmsg.ListOffsetsRequest:
		return &kmsg.ListOffsetsResponse{Topics: []kmsg.ListOffsetsResponseTopic{{
			Topic: "im.channel.events",
			Partitions: []kmsg.ListOffsetsResponseTopicPartition{
				{Partition: 0, Offset: 130, ErrorCode: 0},
				{Partition: 1, Offset: 180, ErrorCode: 0}, // end < committed 时按 0 计算
			},
		}}}, nil
	default:
		return nil, nil
	}
}

func TestLagMonitorComputeLagAndMetric(t *testing.T) {
	m := &LagMonitor{req: &fakeKafkaReq{}}
	lag, err := m.computeLag(context.Background(), "g1")
	if err != nil {
		t.Fatal(err)
	}
	if lag["im.channel.events"] != 30 {
		t.Fatalf("lag 应为 (130-100)+(180-200 clamp 0) = 30，实际 %v", lag)
	}
	metrics.Init()
	metrics.KafkaLag.WithLabelValues("im.channel.events", "g1").Set(float64(lag["im.channel.events"]))
	if got := testutil.ToFloat64(metrics.KafkaLag.WithLabelValues("im.channel.events", "g1")); got != 30 {
		t.Fatalf("KafkaLag gauge = %v, 期望 30", got)
	}
}
