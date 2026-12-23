package conn

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/xiaofeng/im/sdk/core/transport"
)

// Connection 是竞速建连返回的连接，*transport.WSConn 满足。
type Connection interface {
	Read(ctx context.Context) ([]byte, error)
	Write(ctx context.Context, data []byte) error
	Close(code transport.CloseCode, reason string) error
	CloseNow() error
}

// DialFunc 建立一个地址的连接。
type DialFunc func(ctx context.Context, rawURL string) (Connection, error)

// DialResult 包含首胜连接及其地址。
type DialResult struct {
	Conn Connection
	URL  string
}

// Racer 并发连接多个地址，返回首个成功连接。
type Racer struct {
	dial   DialFunc
	source *EndpointSource
}

// NewRacer 创建竞速拨号器。
func NewRacer(dial DialFunc, source *EndpointSource) (*Racer, error) {
	if dial == nil {
		return nil, errors.New("conn: DialFunc 不能为 nil")
	}
	if source == nil {
		var err error
		source, err = NewEndpointSource(EndpointOptions{})
		if err != nil {
			return nil, err
		}
	}
	return &Racer{dial: dial, source: source}, nil
}

// NewWebSocketRacer 使用 transport.Dialer 创建竞速拨号器。
func NewWebSocketRacer(dialer *transport.Dialer, source *EndpointSource) (*Racer, error) {
	if dialer == nil {
		return nil, errors.New("conn: transport.Dialer 不能为 nil")
	}
	return NewRacer(func(ctx context.Context, rawURL string) (Connection, error) {
		return dialer.Dial(ctx, rawURL)
	}, source)
}

type dialOutcome struct {
	url  string
	conn Connection
	err  error
}

// Dial 并发连接全部候选地址。首胜后取消其他拨号，并异步关闭迟到的成功连接。
func (r *Racer) Dial(ctx context.Context, seeds []string) (DialResult, error) {
	if r == nil || r.dial == nil || r.source == nil {
		return DialResult{}, errors.New("conn: Racer 未初始化")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	key, urls, err := r.source.Endpoints(ctx, seeds)
	if err != nil {
		return DialResult{}, err
	}
	if len(urls) == 0 {
		return DialResult{}, errors.New("conn: 没有可竞速的地址")
	}

	raceCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	outcomes := make(chan dialOutcome, len(urls))
	var wg sync.WaitGroup
	for _, rawURL := range urls {
		url := rawURL
		wg.Go(func() {
			conn, err := r.dial(raceCtx, url)
			outcomes <- dialOutcome{url: url, conn: conn, err: err}
		})
	}
	go func() {
		wg.Wait()
		close(outcomes)
	}()

	remaining := len(urls)
	errs := make([]error, 0, len(urls))
	for remaining > 0 {
		select {
		case <-ctx.Done():
			cancel()
			go discardOutcomes(outcomes)
			return DialResult{}, ctx.Err()
		case outcome, ok := <-outcomes:
			if !ok {
				return DialResult{}, fmt.Errorf("conn: 全部地址连接失败: %w", errors.Join(errs...))
			}
			remaining--
			if outcome.err == nil && outcome.conn != nil {
				cancel()
				r.source.MarkPreferred(key, outcome.url)
				go discardOutcomes(outcomes)
				return DialResult{Conn: outcome.conn, URL: outcome.url}, nil
			}
			if outcome.err != nil {
				if outcome.conn != nil {
					_ = outcome.conn.CloseNow()
				}
				errs = append(errs, fmt.Errorf("%s: %w", outcome.url, outcome.err))
			} else {
				errs = append(errs, fmt.Errorf("%s: 返回空连接", outcome.url))
			}
		}
	}
	return DialResult{}, fmt.Errorf("conn: 全部地址连接失败: %w", errors.Join(errs...))
}

func discardOutcomes(outcomes <-chan dialOutcome) {
	for outcome := range outcomes {
		if outcome.conn != nil {
			_ = outcome.conn.CloseNow()
		}
	}
}
