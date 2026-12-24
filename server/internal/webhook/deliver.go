// Package webhook 实现事件订阅投递（P12-3）：HMAC-SHA256 签名、指数退避重试、
// 死信落库和订阅过滤。
package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"math/rand/v2"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/config"
)

// SignHeader 计算 "sha256=<hex(HMAC-SHA256(secret, timestamp + '.' + body))>"。
func SignHeader(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = io.WriteString(mac, timestamp+".")
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// EventName 返回事件类型对应的点分名称（与 PLAN §4.5 对齐）。
func EventName(t eventv1.EventType) string {
	switch t {
	case eventv1.EventType_EVENT_MESSAGE_NEW:
		return "message.new"
	case eventv1.EventType_EVENT_MESSAGE_EDITED:
		return "message.edited"
	case eventv1.EventType_EVENT_MESSAGE_RECALLED:
		return "message.recalled"
	case eventv1.EventType_EVENT_MESSAGE_DELETED:
		return "message.deleted"
	case eventv1.EventType_EVENT_CHANNEL_CREATED:
		return "channel.created"
	case eventv1.EventType_EVENT_CHANNEL_UPDATED:
		return "channel.updated"
	case eventv1.EventType_EVENT_CHANNEL_OWNER_TRANSFERRED:
		return "channel.owner_transferred"
	case eventv1.EventType_EVENT_CHANNEL_DISMISSED:
		return "channel.dismissed"
	case eventv1.EventType_EVENT_MEMBER_ADDED:
		return "member.added"
	case eventv1.EventType_EVENT_MEMBER_REMOVED:
		return "member.removed"
	case eventv1.EventType_EVENT_MEMBER_UPDATED:
		return "member.updated"
	case eventv1.EventType_EVENT_CONVERSATION_READ:
		return "conversation.read"
	case eventv1.EventType_EVENT_CONVERSATION_SETTINGS:
		return "conversation.settings"
	case eventv1.EventType_EVENT_CONVERSATION_CLEARED:
		return "conversation.cleared"
	case eventv1.EventType_EVENT_CONVERSATION_LEFT:
		return "conversation.left"
	case eventv1.EventType_EVENT_MESSAGE_HIDDEN:
		return "message.hidden"
	case eventv1.EventType_EVENT_USER_PROFILE_UPDATED:
		return "user.profile_updated"
	case eventv1.EventType_EVENT_PEER_READ:
		return "peer.read"
	case eventv1.EventType_EVENT_CHANNEL_NOTIFY:
		return "channel.notify"
	case eventv1.EventType_EVENT_CUSTOM_SIGNAL:
		return "custom.signal"
	default:
		return t.String()
	}
}

// DeadLetter 是一次最终投递失败（或重试被关闭打断）后记录的死信。
type DeadLetter struct {
	WebhookID string
	EventType int16
	CID       string
	Seq       uint64
	Payload   []byte
	LastError string
	Attempts  int
	CreatedAt time.Time
}

// DeadLetterSink 持久化死信记录。
type DeadLetterSink interface {
	RecordDeadLetter(ctx context.Context, dl DeadLetter) error
}

// HTTPDoer 抽象 http.Client，便于测试注入。
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// DispatcherOptions 是 Dispatcher 的装配参数。
type DispatcherOptions struct {
	Provider configProvider
	Sink     DeadLetterSink
	Client   HTTPDoer
	Sleep    func(ctx context.Context, d time.Duration) error // 默认 timer sleep，单测可注入记录器
	Now      func() time.Time
	Logger   *slog.Logger
}

type configProvider interface {
	Get() *config.Config
}

type job struct {
	sub        config.WebhookSubscription
	ev         *eventv1.Event
	deliveryID string
	body       []byte
}

// Stats 是投递统计快照。
type Stats struct {
	Queued    uint64
	Succeeded uint64
	DLQ       uint64
	Attempts  uint64
}

// Dispatcher 管理固定 worker 池、重试退避和死信写入。
type Dispatcher struct {
	provider configProvider
	sink     DeadLetterSink
	client   HTTPDoer
	sleep    func(context.Context, time.Duration) error
	now      func() time.Time
	log      *slog.Logger

	jobs   chan job
	wg     sync.WaitGroup
	closed atomic.Bool

	queued    atomic.Uint64
	succeeded atomic.Uint64
	dlq       atomic.Uint64
	attempts  atomic.Uint64
}

func NewDispatcher(opts DispatcherOptions) *Dispatcher {
	provider := opts.Provider
	if provider == nil {
		provider = staticProvider{config.Default()}
	}
	conf := provider.Get().Webhook
	qsize := conf.QueueSize
	if qsize <= 0 {
		qsize = 1024
	}
	client := opts.Client
	if client == nil {
		client = &http.Client{Timeout: conf.Timeout.Std()}
	}
	sleep := opts.Sleep
	if sleep == nil {
		sleep = func(ctx context.Context, d time.Duration) error {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-t.C:
				return nil
			}
		}
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	return &Dispatcher{
		provider: provider, sink: opts.Sink, client: client, sleep: sleep, now: now, log: log,
		jobs: make(chan job, qsize),
	}
}

type staticProvider struct{ cfg *config.Config }

func (s staticProvider) Get() *config.Config { return s.cfg }

// Start 启动 worker 池，直到 ctx 取消后退出。
func (d *Dispatcher) Start(ctx context.Context) {
	workers := d.provider.Get().Webhook.Workers
	if workers <= 0 {
		workers = 16
	}
	for i := 0; i < workers; i++ {
		d.wg.Go(func() { d.worker(ctx) })
	}
}

// Stop 取消队列调度并等待 worker 在 ctx 超时前退出。
func (d *Dispatcher) Stop(ctx context.Context) {
	d.closed.Store(true)
	done := make(chan struct{})
	go func() { d.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func (d *Dispatcher) Stats() Stats {
	return Stats{
		Queued:    d.queued.Load(),
		Succeeded: d.succeeded.Load(),
		DLQ:       d.dlq.Load(),
		Attempts:  d.attempts.Load(),
	}
}

// Enqueue 投递到内部队列；队列满时阻塞以形成背压（不丢弃事件）。
func (d *Dispatcher) Enqueue(ctx context.Context, sub config.WebhookSubscription, ev *eventv1.Event) error {
	if d.closed.Load() {
		return context.Canceled
	}
	raw, err := proto.Marshal(ev)
	if err != nil {
		return err
	}
	h := sha256.Sum256(append([]byte(sub.ID+"\x00"), raw...))
	deliveryID := hex.EncodeToString(h[:16])
	dataJSON, err := protojson.Marshal(ev)
	if err != nil {
		return err
	}
	seq := ev.GetChannelSeq()
	if seq == 0 {
		seq = ev.GetUserSeq()
	}
	body, err := json.Marshal(map[string]any{
		"webhook_id":  sub.ID,
		"delivery_id": deliveryID,
		"event_type":  EventName(ev.GetType()),
		"event_code":  int32(ev.GetType()),
		"cid":         ev.GetCid(),
		"seq":         seq,
		"data":        json.RawMessage(dataJSON),
	})
	if err != nil {
		return err
	}
	j := job{sub: sub, ev: proto.Clone(ev).(*eventv1.Event), deliveryID: deliveryID, body: body}
	select {
	case d.jobs <- j:
		d.queued.Add(1)
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (d *Dispatcher) worker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case j := <-d.jobs:
			d.deliverWithRetry(ctx, j)
		}
	}
}

func (d *Dispatcher) deliverWithRetry(ctx context.Context, j job) {
	conf := d.provider.Get().Webhook
	maxAttempts := conf.MaxAttempts
	if maxAttempts < 1 {
		maxAttempts = 6
	}
	base := conf.BaseBackoff.Std()
	if base <= 0 {
		base = 2 * time.Second
	}
	maxB := conf.MaxBackoff.Std()
	if maxB < base {
		maxB = base
	}

	var lastErr error
	attempts := 0
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		attempts = attempt
		d.attempts.Add(1)
		lastErr = d.postOnce(ctx, j)
		if lastErr == nil {
			d.succeeded.Add(1)
			return
		}
		if attempt == maxAttempts {
			break
		}
		delay := base
		// 指数退避，防溢出并封顶 maxBackoff，叠加 ±10% 抖动
		power := float64(uint64(1) << uint(min(attempt-1, 20)))
		delay = time.Duration(math.Min(float64(maxB), float64(base)*power))
		jitter := (rand.Float64() - 0.5) * 0.2
		delay = time.Duration(float64(delay) * (1 + jitter))
		if err := d.sleep(ctx, delay); err != nil {
			break
		}
	}

	d.dlq.Add(1)
	d.log.Warn("webhook 投递重试耗尽，写入死信",
		"webhook_id", j.sub.ID, "event", EventName(j.ev.GetType()), "cid", j.ev.GetCid(), "attempts", attempts, "err", lastErr)
	if d.sink != nil {
		raw, _ := proto.Marshal(j.ev)
		seq := j.ev.GetChannelSeq()
		if seq == 0 {
			seq = j.ev.GetUserSeq()
		}
		msg := ""
		if lastErr != nil {
			msg = lastErr.Error()
		}
		dl := DeadLetter{
			WebhookID: j.sub.ID, EventType: int16(j.ev.GetType()), CID: j.ev.GetCid(), Seq: seq,
			Payload: raw, LastError: msg, Attempts: attempts, CreatedAt: d.now(),
		}
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := d.sink.RecordDeadLetter(sctx, dl); err != nil {
			d.log.Error("webhook 死信写入失败", "webhook_id", j.sub.ID, "err", err)
		}
	}
}

func (d *Dispatcher) postOnce(ctx context.Context, j job) error {
	timeout := d.provider.Get().Webhook.Timeout.Std()
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, j.sub.URL, bytesReader(j.body))
	if err != nil {
		return err
	}
	ts := strconv.FormatInt(d.now().Unix(), 10)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-IM-Webhook-Id", j.sub.ID)
	req.Header.Set("X-IM-Event", EventName(j.ev.GetType()))
	req.Header.Set("X-IM-Delivery-Id", j.deliveryID)
	req.Header.Set("X-IM-Timestamp", ts)
	req.Header.Set("X-IM-Signature", SignHeader(j.sub.Secret, ts, j.body))

	resp, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil
	}
	bodySnippet, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
	return fmt.Errorf("http status %d: %s", resp.StatusCode, string(bodySnippet))
}

func bytesReader(b []byte) io.Reader { return &byteReader{b: b} }

type byteReader struct{ b []byte }

func (r *byteReader) Read(p []byte) (int, error) {
	if len(r.b) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.b)
	r.b = r.b[n:]
	return n, nil
}

// MatchSubscription 判断事件是否命中订阅过滤条件（events 与 cids 同时满足）。
func MatchSubscription(sub config.WebhookSubscription, ev *eventv1.Event) bool {
	if ev == nil {
		return false
	}
	if len(sub.Events) > 0 {
		name := EventName(ev.GetType())
		enumName := ev.GetType().String()
		matched := false
		for _, want := range sub.Events {
			if want == "*" || want == name || want == enumName {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if len(sub.CIDs) > 0 {
		cid := ev.GetCid()
		found := false
		for _, want := range sub.CIDs {
			if want == cid {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
