//go:build integration

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"database/sql"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/app"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/logic/channel"
	"github.com/xiaofeng/im/server/internal/logic/channeltype"
	"github.com/xiaofeng/im/server/internal/store/migrate"
	"github.com/xiaofeng/im/server/tools/imcli/internal/client"
)

type rollURLPool struct {
	mu   sync.RWMutex
	urls []string
	next atomic.Uint64
}

func (p *rollURLPool) Add(u string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.urls = append(p.urls, u)
}

func (p *rollURLPool) Replace(oldURL, newURL string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.urls[:0]
	for _, u := range p.urls {
		if u != oldURL {
			out = append(out, u)
		}
	}
	if newURL != "" {
		out = append(out, newURL)
	}
	p.urls = out
}

func (p *rollURLPool) Pick() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if len(p.urls) == 0 {
		return ""
	}
	idx := int(p.next.Add(1)) % len(p.urls)
	if idx < 0 {
		idx = -idx
	}
	return p.urls[idx]
}

type rollHandle struct {
	name string
	ws   string
	grpc string
	url  string
	c    context.CancelFunc
	done chan error
}

func startRoleApp(ctx context.Context, cfg *config.Config, rolesSpec string, keys *auth.Keys, log *slog.Logger) (context.CancelFunc, chan error) {
	roleNames, err := app.ParseRoles(rolesSpec)
	if err != nil {
		return nil, nil
	}
	resolved, err := app.Resolve(roleNames, app.Deps{
		Cfg: cfg, Log: log, Version: "p13-10-rolling", Auth: keys,
	})
	if err != nil {
		return nil, nil
	}
	rctx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() {
		done <- app.Run(rctx, resolved, log, app.Options{StopTimeout: 15 * time.Second})
	}()
	return cancel, done
}

func TestM1GatewayRollingRestartZeroMessageLoss(t *testing.T) {
	if os.Getenv("IM_TEST_INTEGRATION") != "1" {
		t.Skip("设置 IM_TEST_INTEGRATION=1 并先执行 make dev-up")
	}
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法定位仓库根目录")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(filename), "..", ".."))
	dsn := os.Getenv("IM_TEST_MYSQL_DSN")
	if dsn == "" {
		dsn = m1DefaultDSN
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	base := config.Default()
	base.MySQL.DSN = dsn
	base.JWT.PrivateKey = filepath.Join(root, "deploy", "dev", "keys", "jwt_private.pem")
	base.JWT.PublicKey = filepath.Join(root, "deploy", "dev", "keys", "jwt_public.pem")
	base.Etcd.Prefix = fmt.Sprintf("/im-m1-roll/%d", time.Now().UnixNano())
	base.Logic.FanoutGroup = fmt.Sprintf("im-fanout-roll-%d", time.Now().UnixNano())
	base.Server.RoleStopTimeout = config.Duration(10 * time.Second)
	base.Logic.RateLimit.SendPerSecond = 5000
	base.Logic.RateLimit.SendBurst = 5000
	base.Gateway.Limits.FrameRate = 5000
	base.Gateway.Limits.FrameBurst = 5000
	base.Gateway.Admit.HandshakeRate = 20000
	base.Gateway.Admit.HandshakeBurst = 20000
	base.Gateway.Drain.BatchSize = 50
	base.Gateway.Drain.BatchInterval = config.Duration(5 * time.Millisecond)
	base.Gateway.Drain.Spread = config.Duration(200 * time.Millisecond)
	base.Gateway.Drain.WaitTimeout = config.Duration(5 * time.Second)
	base.Observability.Metrics.Enabled = false
	base.Gateway.HeartbeatSec = 30

	addrs := m1FreeAddresses(t, 2)
	base.Logic.Listen = addrs[0]
	base.Logic.Advertise = addrs[0]
	if err := base.Validate(); err != nil {
		t.Fatalf("配置校验失败: %v", err)
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(20)
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Fatalf("MySQL 不可达: %v", err)
	}
	mg, err := migrate.New(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if err := mg.Up(); err != nil {
		_ = mg.Close()
		t.Fatal(err)
	}
	_ = mg.Close()
	keys, err := auth.New(auth.FromConfig(base.JWT))
	if err != nil {
		t.Fatal(err)
	}
	types, err := channeltype.New(m1ConfigProvider{cfg: base}, log)
	if err != nil {
		t.Fatal(err)
	}
	chSvc, err := channel.New(types)
	if err != nil {
		t.Fatal(err)
	}

	// 独立 goroutine 检查意外退出。
	logicCtx, logicCancel := context.WithCancel(context.Background())
	logicDone := make(chan error, 1)
	go func() {
		roles, rerr := app.Resolve([]string{"logic"}, app.Deps{Cfg: base, Log: log, Version: "p13-10-logic", Auth: keys})
		if rerr != nil {
			logicDone <- rerr
			return
		}
		logicDone <- app.Run(logicCtx, roles, log, app.Options{StopTimeout: 15 * time.Second})
	}()

	var liveHandlesMu sync.Mutex
	liveHandles := map[string]*rollHandle{}
	startGW := func(name string) *rollHandle {
		ga := m1FreeAddresses(t, 2)
		gc := *base
		gc.Gateway.ID = fmt.Sprintf("%s-%d", name, time.Now().UnixNano())
		gc.Gateway.Listen.WS = ga[0]
		gc.Gateway.Listen.GRPC = ga[1]
		gc.Gateway.Listen.Advertise = ga[1]
		c, done := startRoleApp(logicCtx, &gc, "gateway", keys, log)
		if c == nil {
			t.Fatalf("构造网关 %s 失败", name)
		}
		h := &rollHandle{
			name: name, ws: ga[0], grpc: ga[1],
			url: "ws://" + ga[0] + "/ws", c: c, done: done,
		}
		liveHandlesMu.Lock()
		liveHandles[name] = h
		liveHandlesMu.Unlock()

		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			select {
			case err := <-done:
				t.Fatalf("网关 %s 启动失败提前退出: %v", name, err)
			default:
			}
			resp, herr := http.Get("http://" + h.ws + "/healthz")
			if herr == nil && resp.StatusCode == http.StatusOK {
				_ = resp.Body.Close()
				return h
			}
			if resp != nil {
				_ = resp.Body.Close()
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("网关 %s /healthz 就绪超时", name)
		return nil
	}
	stopGW := func(h *rollHandle, label string) {
		start := time.Now()
		h.c()
		select {
		case err := <-h.done:
			if err != nil {
				t.Errorf("网关 %s(%s) 停机返回错误: %v", h.name, label, err)
			}
		case <-time.After(20 * time.Second):
			t.Errorf("网关 %s(%s) 停机超时", h.name, label)
		}
		liveHandlesMu.Lock()
		delete(liveHandles, h.name)
		liveHandlesMu.Unlock()
		t.Logf("滚动停机 %s(%s) 完成，耗时 %s", h.name, label, time.Since(start).Round(time.Millisecond))
	}

	defer func() {
		liveHandlesMu.Lock()
		hs := make([]*rollHandle, 0, len(liveHandles))
		for _, h := range liveHandles {
			hs = append(hs, h)
		}
		liveHandlesMu.Unlock()
		for _, h := range hs {
			h.c()
			select {
			case <-h.done:
			case <-time.After(5 * time.Second):
			}
		}
		logicCancel()
		select {
		case <-logicDone:
		case <-time.After(15 * time.Second):
			t.Error("Logic 停机超时")
		}
	}()

	// 先启动 3 个业务网关 + 1 个不参与滚动的观测网关。
	gw := make([]*rollHandle, 3)
	for i := 0; i < 3; i++ {
		gw[i] = startGW(fmt.Sprintf("gw%d", i+1))
	}
	observeGW := startGW("gw-observe")
	pool := &rollURLPool{}
	for _, h := range gw {
		pool.Add(h.url)
	}

	// 预建 8 个独立单聊会话，隔离 seq 行热点。
	const groups = 3
	const perGroup = 3
	const producerCount = groups * perGroup // 9 个发送者，每组 3 个
	const perProducer = 100
	runID := fmt.Sprintf("roll%d", time.Now().UnixNano())

	seedSingle := func(a, b string) string {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := chSvc.CreateSingle(ctx, tx, a, b)
		if err != nil {
			_ = tx.Rollback()
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		return res.CID
	}

	issueToken := func(uid string) string {
		tok, _, err := keys.Issue(uid, auth.IssueOptions{})
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}

	dialReady := func(ctx context.Context, wsURL, token, deviceID string, platform commonv1.Platform) (*client.Client, error) {
		c, err := client.Dial(ctx, client.Config{
			URL: wsURL, Token: token, DeviceID: deviceID, Platform: platform,
			RequestTimeout: 5 * time.Second, DialTimeout: 2 * time.Second, Logger: log,
		})
		if err != nil {
			return nil, err
		}
		// 确认 Logic 上行流已就绪（避免连上后立刻遇到 10006 CODE_BUSY）。
		dl := time.Now().Add(5 * time.Second)
		for time.Now().Before(dl) {
			pctx, pcancel := context.WithTimeout(ctx, 1*time.Second)
			_, serr := c.SyncUserEvents(pctx, 0, 1)
			pcancel()
			if serr == nil {
				return c, nil
			}
			var rpcErr *client.RPCError
			if !errors.As(serr, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_BUSY {
				_ = c.Close()
				return nil, serr
			}
			time.Sleep(50 * time.Millisecond)
		}
		_ = c.Close()
		return nil, errors.New("连接后 Logic 就绪检查超时")
	}

	// 接收端全部挂在永不重启的 observe 网关上，实时接收并记录消息 seq。
	receivers := make([]*client.Client, producerCount)
	cids := make([]string, producerCount)
	receivedMu := make([]sync.Mutex, producerCount)
	receivedSeq := make([]map[uint64]bool, producerCount)
	ctxAll, cancelAll := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancelAll()

	for i := 0; i < producerCount; i++ {
		uidS := fmt.Sprintf("%s_u%d", runID, i)
		uidR := fmt.Sprintf("%s_r%d", runID, i)
		cids[i] = seedSingle(uidS, uidR)
		receivedSeq[i] = map[uint64]bool{}

		rc, err := dialReady(ctxAll, observeGW.url, issueToken(uidR), fmt.Sprintf("roll-r-%d", i), commonv1.Platform_PLATFORM_IOS)
		if err != nil {
			t.Fatalf("接收端 %d 连接观测网关失败: %v", i, err)
		}
		receivers[i] = rc
		defer func(c *client.Client) { _ = c.Close() }(rc)

		cid := cids[i]
		go func(idx int, r *client.Client) {
			var after uint64
			for {
				select {
				case <-ctxAll.Done():
					return
				case ev, ok := <-r.Events():
					if !ok {
						return
					}
					if ev.GetType() != eventv1.EventType_EVENT_CHANNEL_NOTIFY || ev.GetCid() != cid {
						continue
					}
					sctx, scancel := context.WithTimeout(context.Background(), 3*time.Second)
					resp, serr := r.SyncChannelEvents(sctx, cid, after, 200)
					scancel()
					if serr != nil {
						continue
					}
					receivedMu[idx].Lock()
					for _, ce := range resp.GetEvents() {
						if ce.GetChannelSeq() > after {
							after = ce.GetChannelSeq()
						}
						if ce.GetType() == eventv1.EventType_EVENT_MESSAGE_NEW {
							receivedSeq[idx][ce.GetChannelSeq()] = true
						}
					}
					receivedMu[idx].Unlock()
				}
			}
		}(i, rc)
	}

	// 发送端分组：组 g 的 3 个发送端初始全部连到业务网关 gw[g]。
	groupGates := make([]chan struct{}, groups)
	for g := 0; g < groups; g++ {
		groupGates[g] = make(chan struct{})
	}
	progress := make([]atomic.Int64, producerCount)
	reconnects := make([]atomic.Int64, producerCount)
	ackSeqsMu := make([]sync.Mutex, producerCount)
	ackSeqs := make([]map[string]uint64, producerCount)
	for i := range ackSeqs {
		ackSeqs[i] = map[string]uint64{}
	}

	var prodWG sync.WaitGroup
	prodErrs := make(chan error, producerCount)
	milestones := []int64{30, 60, 85}

	for i := 0; i < producerCount; i++ {
		uid := fmt.Sprintf("%s_u%d", runID, i)
		token := issueToken(uid)
		deviceID := fmt.Sprintf("roll-s-%d", i)
		cid := cids[i]
		g := i / perGroup
		gate := groupGates[g]

		initialURL := gw[g].url
		c0, err := dialReady(ctxAll, initialURL, token, deviceID, commonv1.Platform_PLATFORM_ANDROID)
		if err != nil {
			t.Fatalf("发送端 %d 初始连接失败: %v", i, err)
		}

		prodWG.Add(1)
		go func(idx int, cur *client.Client, devID, cmBase string) {
			defer prodWG.Done()
			group := idx / perGroup
			m := milestones[group]
			for k := 0; k < perProducer; k++ {
				cmID := fmt.Sprintf("%s-%03d", cmBase, k)
				text := fmt.Sprintf("rolling-body-%d-%d", idx, k)
				for {
					if ctxAll.Err() != nil {
						prodErrs <- fmt.Errorf("发送端 %d 全局超时中止（已发送 %d 条）", idx, k)
						_ = cur.Close()
						return
					}
					tryCtx, tryCancel := context.WithTimeout(ctxAll, 5*time.Second)
					resp, serr := cur.SendText(tryCtx, cid, text, cmID)
					tryCancel()
					if serr == nil && resp != nil && resp.GetSeq() > 0 {
						ackSeqsMu[idx].Lock()
						ackSeqs[idx][cmID] = resp.GetSeq()
						ackSeqsMu[idx].Unlock()
						progress[idx].Store(int64(k + 1))
						break
					}
					// 断连或 ACK 超时：关闭旧连接，用同一 client_msg_id 幂等重试到成功。
					_ = cur.Close()
					reconnects[idx].Add(1)
					var nextC *client.Client
					for dtry := 0; dtry < 50; dtry++ {
						url := pool.Pick()
						if url == "" {
							time.Sleep(50 * time.Millisecond)
							continue
						}
						dctx, dcancel := context.WithTimeout(ctxAll, 2*time.Second)
						nc, derr := dialReady(dctx, url, token, devID, commonv1.Platform_PLATFORM_ANDROID)
						dcancel()
						if derr == nil {
							nextC = nc
							break
						}
						// pool.Pick() 内部轮询游标自增，下一轮自动轮换到其他网关
						time.Sleep(time.Duration(20+(dtry%5)*20) * time.Millisecond)
					}
					if nextC == nil {
						// 池里单个 URL 反复失败时显式遍历整个池快照重试。
						pool.mu.RLock()
						snapshot := append([]string(nil), pool.urls...)
						pool.mu.RUnlock()
						for _, u := range snapshot {
							dctx, dcancel := context.WithTimeout(ctxAll, 2*time.Second)
							nc, derr := dialReady(dctx, u, token, devID, commonv1.Platform_PLATFORM_ANDROID)
							dcancel()
							if derr == nil {
								nextC = nc
								break
							}
						}
					}
					if nextC == nil {
						prodErrs <- fmt.Errorf("发送端 %d 在第 %d 条重连网关失败", idx, k)
						return
					}
					cur = nextC
					time.Sleep(time.Duration(10+((idx*7+k)%30)) * time.Millisecond)
				}
				// 本组里程碑：暂停本组后续发送，由主测试在该窗口做本组网关优雅下线与替换。
				if k+1 == int(m) {
					<-gate
				}
				// 轻量节流让流量在整个滚动窗口持续均匀分布
				time.Sleep(3 * time.Millisecond)
			}
		}(i, c0, deviceID, fmt.Sprintf("%s-g%d-p%d", runID, g, i))
	}

	waitGroupProgress := func(g int, target int64, timeout time.Duration) {
		deadline := time.Now().Add(timeout)
		for time.Now().Before(deadline) {
			all := true
			for i := g * perGroup; i < (g+1)*perGroup; i++ {
				if progress[i].Load() < target {
					all = false
					break
				}
			}
			if all {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("组 %d 等待进度达到 %d 超时（当前进度 %v）", g, target, func() []int64 {
			out := []int64{}
			for i := 0; i < producerCount; i++ {
				out = append(out, progress[i].Load())
			}
			return out
		}())
	}

	// 依序对 3 个业务网关执行优雅滚动下线 + 替换为新实例（其余组全程继续发送）。
	for g := 0; g < groups; g++ {
		waitGroupProgress(g, milestones[g], 30*time.Second)
		// 先确认组 g 在滚动前已分配 seq 落库一部分（流量确实在进行）。
		oldURL := gw[g].url
		stopGW(gw[g], fmt.Sprintf("第%d轮优雅发布下线", g+1))

		// 轮内替换实例：换新 WS/gRPC 端口与 gateway.id（同 Helm 滚动新建 ReplicaSet pod 语义）。
		var newH *rollHandle
		func() {
			// 网关角色名在测试内注册 liveHandles 需唯一，先移除旧名再复用 gwN。
			name := fmt.Sprintf("gw%d", g+1)
			_ = name
			newH = startGW(fmt.Sprintf("gw%d-r%d", g+1, g+1))
		}()
		pool.Replace(oldURL, newH.url)
		gw[g] = newH
		t.Logf("第 %d 轮网关滚动完成：新实例 %s 已加入连接池，释放组 %d 继续发送", g+1, newH.url, g)
		close(groupGates[g])
	}

	prodWG.Wait()
	close(prodErrs)
	for err := range prodErrs {
		t.Fatal(err)
	}

	// 1) 每个发送端都经历过断连重连且最终 100 条全部拿到服务端 ACK。
	totalReconnects := int64(0)
	for i := 0; i < producerCount; i++ {
		r := reconnects[i].Load()
		totalReconnects += r
		if r < 1 {
			t.Errorf("发送端 %d 滚动发布期间未发生重连（r=%d）", i, r)
		}
		ackSeqsMu[i].Lock()
		if len(ackSeqs[i]) != perProducer {
			t.Errorf("发送端 %d ACK 数 = %d, 期望 %d", i, len(ackSeqs[i]), perProducer)
		}
		ackSeqsMu[i].Unlock()
	}
	t.Logf("滚动演练客户端统计：%d 个发送端累计重连 %d 次，ACK 总数 %d", producerCount, totalReconnects, producerCount*perProducer)

	// 2) 服务端 MySQL 落库核对：零丢失、零重复、每会话 seq 严格连续 1..100。
	var dbCount int
	if err := db.QueryRowContext(ctxAll, "SELECT COUNT(*) FROM messages WHERE client_msg_id LIKE ?", runID+"-%").Scan(&dbCount); err != nil {
		t.Fatal(err)
	}
	if dbCount != producerCount*perProducer {
		t.Fatalf("MySQL messages 行数 = %d, 期望 %d（消息丢失或重复）", dbCount, producerCount*perProducer)
	}
	var dupGroups int
	if err := db.QueryRowContext(ctxAll,
		"SELECT COUNT(*) FROM (SELECT client_msg_id FROM messages WHERE client_msg_id LIKE ? GROUP BY client_msg_id HAVING COUNT(*) > 1) d",
		runID+"-%").Scan(&dupGroups); err != nil {
		t.Fatal(err)
	}
	if dupGroups != 0 {
		t.Fatalf("存在 %d 组重复 client_msg_id", dupGroups)
	}
	for i := 0; i < producerCount; i++ {
		var cnt, minSeq, maxSeq int
		if err := db.QueryRowContext(ctxAll,
			"SELECT COUNT(*), COALESCE(MIN(seq),0), COALESCE(MAX(seq),0) FROM messages WHERE cid = ? AND client_msg_id LIKE ?",
			cids[i], runID+"-%").Scan(&cnt, &minSeq, &maxSeq); err != nil {
			t.Fatal(err)
		}
		if cnt != perProducer || minSeq != 1 || maxSeq != perProducer {
			t.Errorf("会话 %d MySQL 消息 seq 不连续或有缺失: count=%d min=%d max=%d", i, cnt, minSeq, maxSeq)
		}
		var evCnt int
		if err := db.QueryRowContext(ctxAll, "SELECT COUNT(*) FROM channel_events WHERE cid = ?", cids[i]).Scan(&evCnt); err != nil {
			t.Fatal(err)
		}
		if evCnt != perProducer {
			t.Errorf("会话 %d channel_events 行数 = %d, 期望 %d", i, evCnt, perProducer)
		}
	}

	// 3) 在线接收端核对：观测网关上的 8 个接收端通过 EVENT_CHANNEL_NOTIFY + SyncChannelEvents 收齐全部 seq。
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		allOK := true
		for i := 0; i < producerCount; i++ {
			receivedMu[i].Lock()
			n := len(receivedSeq[i])
			receivedMu[i].Unlock()
			if n != perProducer {
				allOK = false
				break
			}
		}
		if allOK {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	for i := 0; i < producerCount; i++ {
		receivedMu[i].Lock()
		got := len(receivedSeq[i])
		receivedMu[i].Unlock()
		if got != perProducer {
			// 兜底用 WS 同步再确认一次服务端事件完整性（区分在线实时扇出延迟与数据丢失）
			resp, err := receivers[i].SyncChannelEvents(ctxAll, cids[i], 0, 200)
			if err != nil {
				t.Fatalf("接收端 %d 兜底 SyncChannelEvents 失败: %v", i, err)
			}
			seqsFound := []uint64{}
			for _, ce := range resp.GetEvents() {
				if ce.GetType() == eventv1.EventType_EVENT_MESSAGE_NEW {
					seqsFound = append(seqsFound, ce.GetChannelSeq())
				}
			}
			sort.Slice(seqsFound, func(a, b int) bool { return seqsFound[a] < seqsFound[b] })
			if len(seqsFound) != perProducer || seqsFound[0] != 1 || seqsFound[len(seqsFound)-1] != perProducer {
				t.Errorf("接收端 %d 在线收到 %d 条，同步也只拿到 %d 条", i, got, len(seqsFound))
			} else {
				t.Logf("接收端 %d 在线实时收到 %d 条（经同步补齐确认服务端完整）", i, got)
			}
		}
	}
}
