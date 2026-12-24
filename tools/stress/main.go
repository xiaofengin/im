// Command stress 是 IM 全链路压测与重连风暴客户端（P13-1）。
// 支持 N 万连接爬升、可配置收发比例、单聊/群聊混合发送、ACK RTT 与端到端延迟统计、掉线自动重连与 4010/4011 退避。
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/logic/channel"
)

type Summary struct {
	Label             string           `json:"label"`
	TargetConns       int              `json:"target_conns"`
	OnlinePeak        int64            `json:"online_peak"`
	OnlineEnd         int64            `json:"online_end"`
	ConnectTotal      int64            `json:"connect_total"`
	ConnectFails      int64            `json:"connect_fails"`
	Reconnects        int64            `json:"reconnects"`
	ClosedBy4011      int64            `json:"closed_by_4011"`
	AdmitRejected4010 int64            `json:"admit_rejected_4010"`
	ClosedBy4010      int64            `json:"closed_by_4010"`
	ClosedBy4002      int64            `json:"closed_by_4002"`
	OtherCloses       int64            `json:"other_closes"`
	AckCount          int64            `json:"ack_ok_total"` // 区间增量见 ack_window 之外的最终汇总
	MsgsReceived      int64            `json:"msgs_received_total"`
	DurationSec       float64          `json:"duration_sec"`
	SendRateCfg       float64          `json:"send_rate_cfg"`
	SendRatio         float64          `json:"send_ratio"`
	GroupRatio        float64          `json:"group_ratio"`
	AckOKTotal        int64            `json:"ack_ok_count"`
	AttemptedTotal    int64            `json:"attempted_total"`
	SendBizFail       int64            `json:"send_biz_fail"`
	SendTimeout       int64            `json:"send_timeout"`
	SendWriteErr      int64            `json:"send_write_err"`
	BizErrorCodes     map[string]int64 `json:"biz_error_codes"`
	AckRTT            HistSummary      `json:"ack_rtt"`
	E2ELatency        HistSummary      `json:"e2e_latency"`
	ThroughputIn      float64          `json:"avg_msgs_per_sec_recv"`
	NumCPU            int              `json:"num_cpu"`
	GOMAXPROCS        int              `json:"gomaxprocs"`
}

func main() {
	var (
		wsList        = flag.String("ws", "ws://127.0.0.1:8080/ws", "逗号分隔的网关 WS 地址列表（多网关轮询分摊）")
		conns         = flag.Int("conns", 10000, "目标连接数")
		dialRate      = flag.Int("dial-rate", 500, "每秒建立连接数上限（爬坡速率）")
		duration      = flag.Duration("duration", 30*time.Second, "正式压测时长（不含爬坡与 warmup）")
		warmup        = flag.Duration("warmup", 3*time.Second, "爬坡完成后的预热时长")
		sendRatio     = flag.Float64("send-ratio", 0.2, "主动发送连接占比（0..1），其余连接为纯接收")
		rate          = flag.Float64("rate", 1000, "目标每秒发送消息数（SEND_MSG 请求数），<=0 表示全速压满")
		groupRatio    = flag.Float64("group-ratio", 0.3, "单聊/群聊混合：发送中群聊消息占比（0..1）")
		groupCount    = flag.Int("groups", 100, "压测群数量")
		groupSize     = flag.Int("group-size", 50, "每群成员数")
		payloadSize   = flag.Int("payload", 32, "文本附加填充字节数")
		srcIPsFlag    = flag.String("src-ips", "", "可选逗号分隔的本地源 IP 列表（用于多 IP 交叉突破单 IP 临时端口数上限）")
		srcPortBase   = flag.Int("src-port-base", 10240, "显式源端口起始值（<0 表示用 OS 自动端口）")
		uidPrefix     = flag.String("uid-prefix", "stress", "压测用户 UID 前缀")
		groupPrefix   = flag.String("group-prefix", "sg", "压测群 cid 中段前缀（cid 为 g:<group-prefix><序号>）")
		jwtKey        = flag.String("jwt-key", "deploy/dev/keys/jwt_private.pem", "JWT ES256 私钥 PEM 路径")
		jwtPub        = flag.String("jwt-pub", "deploy/dev/keys/jwt_public.pem", "JWT ES256 公钥 PEM 路径")
		mysqlDSN      = flag.String("mysql-dsn", "im:im123456@tcp(127.0.0.1:3306)/im?charset=utf8mb4&parseTime=true", "MySQL DSN（用于 -seed 预建数据）")
		doSeed        = flag.Bool("seed", false, "压测前通过 SQL 幂等预建用户、单聊会话和群聊数据")
		autoReconnect = flag.Bool("auto-reconnect", false, "断线后自动重连（支持 4010/4011 服务端延迟提示）")
		reconnectRate = flag.Int("reconnect-rate", 2000, "自动重连最大并发拨号数（限制风暴客户端侧并发）")
		dropAt        = flag.Duration("drop-at", 0, "若 >0，在正式测量第 N 秒主动断开全部客户端连接以触发重连风暴")
		inflight      = flag.Int("inflight", 20000, "最大并发在途发送请求数（流水线背压上限）")
		statsInterval = flag.Duration("stats-interval", 5*time.Second, "实时统计打印周期")
		outPath       = flag.String("out", "", "JSON 压测结果输出路径")
		label         = flag.String("label", "stress-run", "本次压测标签（写入 JSON 摘要）")
	)
	flag.Parse()

	if *conns <= 0 || *duration <= 0 || *dialRate <= 0 {
		log.Fatal("conns / duration / dial-rate 必须为正数")
	}
	wsURLs := splitWSURLs(*wsList)
	if len(wsURLs) == 0 {
		log.Fatal("-ws 至少需要一个有效 WS 地址")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	poolSize := maxInt(*conns, maxInt(2, *groupSize))
	if *groupCount <= 0 {
		*groupCount = 1
	}

	var db *sql.DB
	var singleCIDs, groupCIDs []string
	if *doSeed {
		var err error
		db, err = sql.Open("mysql", *mysqlDSN)
		if err != nil {
			log.Fatalf("连接 MySQL: %v", err)
		}
		defer db.Close()
		db.SetMaxOpenConns(32)
		seedCtx, seedCancel := context.WithTimeout(ctx, 10*time.Minute)
		log.Printf("[stress] 预建 %d 个压测用户...", poolSize)
		if err := SeedUsers(seedCtx, db, *uidPrefix, poolSize); err != nil {
			seedCancel()
			log.Fatalf("SeedUsers: %v", err)
		}
		log.Printf("[stress] 预建单聊会话...")
		singleCIDs, err = EnsureSingleChannels(seedCtx, db, *uidPrefix, poolSize)
		if err != nil {
			seedCancel()
			log.Fatalf("EnsureSingleChannels: %v", err)
		}
		log.Printf("[stress] 预建 %d 个群聊（每群 %d 人）...", *groupCount, *groupSize)
		groupCIDs, err = SeedGroups(seedCtx, db, *uidPrefix, *groupPrefix, *groupCount, *groupSize, poolSize)
		seedCancel()
		if err != nil {
			log.Fatalf("SeedGroups: %v", err)
		}
	} else {
		// 未执行 seed 时仍然生成逻辑 ID（用户需已存在或由调用方预先 seed 过）
		singleCIDs = buildSingleCIDs(*uidPrefix, poolSize)
		groupCIDs = make([]string, *groupCount)
		for i := range groupCIDs {
			groupCIDs[i] = fmt.Sprintf("g:%s%05d", *groupPrefix, i)
		}
	}

	// 并行签发 JWT（每连接一个独立 uid，避免多端互踢）
	log.Printf("[stress] 并行签发 %d 个用户 JWT...", poolSize)
	tokens := make([]string, poolSize)
	var signWg sync.WaitGroup
	nextSign := make(chan int, poolSize)
	for i := 0; i < poolSize; i++ {
		nextSign <- i
	}
	close(nextSign)
	signErr := make(chan error, 8)
	for w := 0; w < runtime.NumCPU(); w++ {
		signWg.Add(1)
		go func() {
			defer signWg.Done()
			keys, err := auth.New(auth.FromConfig(config.JWTConfig{
				PrivateKey: *jwtKey, PublicKey: *jwtPub, Issuer: "im", AccessTTL: config.Duration(time.Hour),
			}))
			if err != nil {
				signErr <- err
				return
			}
			for i := range nextSign {
				tok, _, err := keys.Issue(userID(*uidPrefix, i), auth.IssueOptions{})
				if err != nil {
					select {
					case signErr <- err:
					default:
					}
					continue
				}
				tokens[i] = tok
			}
		}()
	}
	signWg.Wait()
	close(signErr)
	for err := range signErr {
		if err != nil {
			log.Fatalf("签发 JWT 失败: %v（请确认 -jwt-key/-jwt-pub 路径存在）", err)
		}
	}

	m := newConnMetrics()
	m.inflightSem = make(chan struct{}, maxInt(*inflight, 16))
	// 构造 (dst URL × src IP) 叉乘对并按槽位均匀分配，避免 dst/src 同步步进只覆盖对角线组合
	srcIPs := []string{""}
	if strings.TrimSpace(*srcIPsFlag) != "" {
		srcIPs = strings.Split(*srcIPsFlag, ",")
		for i := range srcIPs {
			srcIPs[i] = strings.TrimSpace(srcIPs[i])
		}
	}
	type dstSrc struct{ url, src string }
	var pairs []dstSrc
	for _, u := range wsURLs {
		for _, s := range srcIPs {
			pairs = append(pairs, dstSrc{u, s})
		}
	}
	clientsByIP := make(map[string]*http.Client)
	for _, s := range srcIPs {
		clientsByIP[s] = sharedHTTPClientForIP(maxInt(*conns*2, 10000), s)
	}
	slots := make([]atomic.Pointer[StressConn], poolSize)
	slotURLs := make([]string, poolSize)
	slotClients := make([]*http.Client, poolSize)
	slotLocalIP := make([]string, poolSize)
	slotLocalPort := make([]int, poolSize)
	// 每个槽位分配唯一 (srcIP, srcPort)：srcIP = srcIPs[i % n]，srcPort = base + i/n
	for i := 0; i < poolSize; i++ {
		p := pairs[i%len(pairs)]
		slotURLs[i] = p.url
		slotClients[i] = clientsByIP[p.src]
		slotLocalIP[i] = p.src
		if *srcPortBase >= 0 && p.src != "" {
			port := *srcPortBase + i/len(srcIPs)
			if port < 49000 {
				slotLocalPort[i] = port
			}
		}
	}
	hc := clientsByIP[""]
	_ = hc
	// 后台清扫超时未 ACK 的在途项，回收 inflight token
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			for i := range slots {
				if c := slots[i].Load(); c != nil {
					c.SweepExpired(15 * time.Second)
				}
			}
		}
	}()

	// 阶段 1：按 -dial-rate 爬坡建立 N 连接
	log.Printf("[stress] 开始爬坡建立 %d 连接（rate=%d/s，网关数 %d）...", *conns, *dialRate, len(wsURLs))
	dialJobs := make(chan int, *conns)
	dialInterval := time.Duration(float64(time.Second) / float64(*dialRate))
	if dialInterval < time.Microsecond {
		dialInterval = time.Microsecond
	}
	ticker := time.NewTicker(dialInterval)
	dialWorkers := minInt(*dialRate, 512)
	var dialWg sync.WaitGroup
	for w := 0; w < dialWorkers; w++ {
		dialWg.Add(1)
		go func() {
			defer dialWg.Done()
			for idx := range dialJobs {
				c, err := dialAuth(ctx, slotURLs[idx], tokens[idx], userID(*uidPrefix, idx), fmt.Sprintf("sdev-%s-%06d", *uidPrefix, idx), slotClients[idx], m, slotLocalIP[idx], slotLocalPort[idx])
				if err != nil {
					m.ConnectFails.Add(1)
					continue
				}
				slots[idx].Store(c)
			}
		}()
	}
	go func() {
		defer close(dialJobs)
		for i := 0; i < *conns; i++ {
			<-ticker.C
			dialJobs <- i
		}
	}()
	dialWg.Wait()
	ticker.Stop()
	log.Printf("[stress] 爬坡完成: 成功=%d 失败=%d 当前在线=%d", m.ConnectTotal.Load(), m.ConnectFails.Load(), m.Connected.Load())

	// 重连监督循环（贯穿全程，直至 ctx 取消）
	if *autoReconnect {
		go reconnectLoop(ctx, slots, wsURLs, slotURLs, slotClients, slotLocalIP, slotLocalPort, tokens, *uidPrefix, *groupPrefix, *conns, m, maxInt(*reconnectRate, 16))
	}

	// 预热期：维持连接，不开发送 worker
	time.Sleep(*warmup)

	// 记录正式测量起点（发送与延迟统计在正式阶段采样）
	startMeasure := time.Now()
	startRecv := m.MsgsReceived.Load()
	// 清零延迟直方图使摘要只统计正式压测窗口
	for i := range m.ackHist.counts {
		m.ackHist.counts[i].Store(0)
	}
	m.ackHist.sumNs.Store(0)
	m.ackHist.maxNs.Store(0)
	for i := range m.e2eHist.counts {
		m.e2eHist.counts[i].Store(0)
	}
	m.e2eHist.sumNs.Store(0)
	m.e2eHist.maxNs.Store(0)

	measureCtx, stopMeasure := context.WithTimeout(ctx, *duration)
	defer stopMeasure()

	// 发送 worker 池
	numWorkers := 0
	if *sendRatio > 0 {
		numWorkers = maxInt(32, minInt(int(float64(*conns)*(*sendRatio)), 2000))
	}
	if *rate <= 0 && *sendRatio > 0 {
		numWorkers = maxInt(200, minInt(int(float64(*conns)*(*sendRatio)), 4000))
	}
	padding := strings.Repeat("x", maxInt(*payloadSize, 0))
	var sharedTokens *rateTokens
	if *rate > 0 {
		sharedTokens = newRateTokens(*rate)
	}
	var sendWG sync.WaitGroup
	for w := 0; w < numWorkers; w++ {
		sendWG.Add(1)
		go func(seed int64) {
			defer sendWG.Done()
			rng := rand.New(rand.NewSource(seed))
			for {
				if sharedTokens != nil {
					for !sharedTokens.tryTake() {
						select {
						case <-measureCtx.Done():
							return
						case <-time.After(2 * time.Millisecond):
						}
					}
				} else {
					select {
					case <-measureCtx.Done():
						return
					default:
					}
				}
				select {
				case m.inflightSem <- struct{}{}:
				case <-measureCtx.Done():
					return
				}
				c, cid := pickSenderTarget(slots, *conns, poolSize, groupCIDs, singleCIDs, groupMemberIndicesList(*groupCount, *groupSize, poolSize), *groupRatio, rng)
				if c == nil {
					releaseInflight(m)
					continue
				}
				c.SendAsync(cid, "stress-msg "+padding)
			}
		}(int64(w + 1))
	}

	// 重连风暴主动断开注入
	if *dropAt > 0 && *autoReconnect {
		go func() {
			t := time.NewTimer(*dropAt)
			defer t.Stop()
			select {
			case <-measureCtx.Done():
				return
			case <-t.C:
				log.Printf("[stress] 到达 drop-at (%s)，主动断开全部当前连接触发重连风暴！", *dropAt)
				n := 0
				for i := range slots {
					if c := slots[i].Load(); c != nil {
						c.Drop()
						n++
					}
				}
				log.Printf("[stress] 已断开 %d 条连接", n)
			}
		}()
	}

	statsT := time.NewTicker(*statsInterval)
	defer statsT.Stop()
	peakOnline := m.PeakConnected.Load()
	loopDone := make(chan struct{})
	go func() {
		defer close(loopDone)
		prevAckInt := int64(0)
		prevRecv := startRecv
		prevT := time.Now()
		for {
			select {
			case <-measureCtx.Done():
				return
			case now := <-statsT.C:
				online := m.Connected.Load()
				if online > peakOnline {
					peakOnline = online
				}
				ackSnap := DeltaSummary(m.ackHist, nil)
				recvNow := m.MsgsReceived.Load()
				dt := now.Sub(prevT).Seconds()
				ackNow := m.AckOK.Load()
				dAck := ackNow - prevAckInt
				dRecv := recvNow - prevRecv
				log.Printf("[stats] online=%d ack_ok/s=%.0f recv/s=%.0f | RTT p50=%.2fms p99=%.2fms | E2E p50=%.2fms p99=%.2fms | 4011=%d 4010=%d 4002=%d",
					online, float64(dAck)/dt, float64(dRecv)/dt,
					ackSnap.P50Ms, ackSnap.P99Ms, DeltaSummary(m.e2eHist, nil).P50Ms, DeltaSummary(m.e2eHist, nil).P99Ms,
					m.ClosedBy4011.Load(), m.ClosedBy4010.Load(), m.ClosedBy4002.Load())
				prevAckInt = ackNow
				prevRecv = recvNow
				prevT = now
			}
		}
	}()

	sendWG.Wait()
	<-loopDone

	onlineEnd := m.Connected.Load()
	if m.PeakConnected.Load() > peakOnline {
		peakOnline = m.PeakConnected.Load()
	}
	elapsed := time.Since(startMeasure).Seconds()
	summary := Summary{
		Label: *label, TargetConns: *conns, OnlinePeak: peakOnline, OnlineEnd: onlineEnd,
		ConnectTotal: m.ConnectTotal.Load(), ConnectFails: m.ConnectFails.Load(), Reconnects: m.Reconnects.Load(),
		ClosedBy4011: m.ClosedBy4011.Load(), ClosedBy4010: m.ClosedBy4010.Load(), ClosedBy4002: m.ClosedBy4002.Load(), AdmitRejected4010: m.Admit4010.Load(),
		OtherCloses: m.OtherCloses.Load(), AckCount: int64(DeltaSummary(m.ackHist, nil).Count),
		MsgsReceived: m.MsgsReceived.Load() - startRecv, DurationSec: elapsed,
		SendRateCfg: *rate, SendRatio: *sendRatio, GroupRatio: *groupRatio,
		AckOKTotal: m.AckOK.Load(), AttemptedTotal: m.Attempted.Load(), SendBizFail: m.SendBizFail.Load(),
		SendTimeout: m.SendTimeout.Load(), SendWriteErr: m.SendWriteErr.Load(),
		BizErrorCodes: m.bizCodeMap(),
		AckRTT:        DeltaSummary(m.ackHist, nil), E2ELatency: DeltaSummary(m.e2eHist, nil),
		ThroughputIn: float64(m.MsgsReceived.Load()-startRecv) / elapsed,
		NumCPU:       runtime.NumCPU(), GOMAXPROCS: runtime.GOMAXPROCS(0),
	}
	fmt.Println("========== STRESS SUMMARY ==========")
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(summary)
	if *outPath != "" {
		_ = os.MkdirAll(filepath.Dir(*outPath), 0o755)
		if f, err := os.Create(*outPath); err == nil {
			encF := json.NewEncoder(f)
			encF.SetIndent("", "  ")
			_ = encF.Encode(summary)
			_ = f.Close()
		}
	}

	// 收尾关闭所有连接
	var closeWg sync.WaitGroup
	sem := make(chan struct{}, 512)
	for i := range slots {
		if c := slots[i].Load(); c != nil {
			closeWg.Add(1)
			sem <- struct{}{}
			go func(conn *StressConn) {
				defer closeWg.Done()
				conn.Drop()
				<-sem
			}(c)
		}
	}
	closeWg.Wait()
}

func buildSingleCIDs(prefix string, poolSize int) []string {
	var out []string
	for i := 0; i+1 < poolSize; i += 2 {
		cid, err := channel.SingleCID(userID(prefix, i), userID(prefix, i+1))
		if err == nil {
			out = append(out, cid)
		}
	}
	return out
}

func isConnClosed(c *StressConn) bool {
	if c == nil {
		return true
	}
	select {
	case <-c.Done():
		return true
	default:
		return false
	}
}

func reconnectLoop(ctx context.Context, slots []atomic.Pointer[StressConn], allURLs []string, slotURLs []string, slotClients []*http.Client, slotLocalIP []string, slotLocalPort []int, tokens []string, uidPrefix, groupPrefix string, targetConns int, m *connMetrics, maxConcurrent int) {
	if maxConcurrent < 1 {
		maxConcurrent = 1
	}
	sem := make(chan struct{}, maxConcurrent)
	var flags []atomic.Bool = make([]atomic.Bool, len(slots))
	go func() {
		t := time.NewTicker(100 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			limit := minInt(targetConns, len(slots))
			for i := 0; i < limit; i++ {
				c := slots[i].Load()
				if !isConnClosed(c) || !flags[i].CompareAndSwap(false, true) {
					continue
				}
				select {
				case sem <- struct{}{}:
				default:
					flags[i].Store(false)
					continue
				}
				go func(idx int, prev *StressConn) {
					defer func() { <-sem; flags[idx].Store(false) }()
					rng := rand.New(rand.NewSource(time.Now().UnixNano() + int64(idx)))
					delay := time.Duration(rng.Intn(500)) * time.Millisecond
					if prev != nil {
						if d, ok := CloseCodeHintDelay(prev.closeStatus, prev.closeReason, rng.Float64); ok && d > 0 {
							delay = d
						}
					}
					if delay > 0 {
						tm := time.NewTimer(delay)
						select {
						case <-ctx.Done():
							tm.Stop()
							return
						case <-tm.C:
						}
					}
					failCount := 0
					for ctx.Err() == nil {
						failCount++
						targetURL := slotURLs[idx]
						if len(allURLs) > 1 {
							targetURL = allURLs[(idx+failCount-1)%len(allURLs)] // 首次尝试原槽位，失败后轮换其他网关 URL
						}
						nc, err := dialAuth(ctx, targetURL, tokens[idx], userID(uidPrefix, idx), fmt.Sprintf("sdev-%s-%06d", uidPrefix, idx), slotClients[idx], m, slotLocalIP[idx], slotLocalPort[idx])
						if err == nil {
							m.Reconnects.Add(1)
							slots[idx].Store(nc)
							return
						}
						// 准入拒绝（4010 retry_after）或服务端迁移（4011 spread）严格按服务端提示退避
						var waitDur time.Duration
						var che *closeHintError
						if errors.As(err, &che) {
							if che.status == 4010 {
								m.Admit4010.Add(1)
							}
							if d, ok := CloseCodeHintDelay(che.status, che.reason, rng.Float64); ok {
								waitDur = d
							}
						}
						if waitDur <= 0 {
							baseSec := float64(failCount)
							if baseSec > 5 {
								baseSec = 5
							}
							waitDur = time.Duration((baseSec+rng.Float64())*1000) * time.Millisecond
						}
						tm := time.NewTimer(waitDur)
						select {
						case <-ctx.Done():
							tm.Stop()
							return
						case <-tm.C:
						}
					}
				}(i, c)
			}
		}
	}()
	_ = groupPrefix
}

func pickSenderTarget(slots []atomic.Pointer[StressConn], targetConns, poolSize int, groupCIDs, singleCIDs []string, groupMembers [][]int, groupRatio float64, rng *rand.Rand) (*StressConn, string) {
	tryGet := func(idx int) *StressConn {
		if idx < 0 || idx >= len(slots) {
			return nil
		}
		return slots[idx].Load()
	}
	if len(groupCIDs) > 0 && rng.Float64() < groupRatio {
		g := rng.Intn(len(groupCIDs))
		members := groupMembers[g]
		if len(members) > 0 {
			for tries := 0; tries < 4; tries++ {
				idx := members[rng.Intn(len(members))]
				if c := tryGet(idx); c != nil {
					return c, groupCIDs[g]
				}
			}
		}
	}
	if len(singleCIDs) > 0 {
		k := rng.Intn(len(singleCIDs))
		for _, off := range [2]int{0, 1} {
			if c := tryGet(2*k + off); c != nil {
				return c, singleCIDs[k]
			}
		}
	}
	_ = targetConns
	return nil, ""
}

func groupMemberIndicesList(groupCount, groupSize, poolSize int) [][]int {
	out := make([][]int, groupCount)
	for g := 0; g < groupCount; g++ {
		out[g] = groupMemberIndices(g, groupSize, poolSize)
	}
	return out
}

// rateTokens 是全局共享的原子令牌桶，用于平滑聚合发送速率（避免大量微秒 ticker 抖动）。
type rateTokens struct {
	tokens atomic.Int64
	burst  int64
}

func newRateTokens(rate float64) *rateTokens {
	r := &rateTokens{burst: int64(rate*0.1) + 32}
	r.tokens.Store(r.burst) // 初始允许短暂突发，随后每 10ms 匀速补充
	go r.refillLoop(rate)
	return r
}

func (r *rateTokens) refillLoop(rate float64) {
	t := time.NewTicker(10 * time.Millisecond)
	defer t.Stop()
	frac := 0.0
	for range t.C {
		add := rate * 0.01
		n := int64(add)
		frac += add - float64(n)
		if frac >= 1.0 {
			n++
			frac -= 1.0
		}
		for {
			cur := r.tokens.Load()
			next := cur + n
			if next > r.burst {
				next = r.burst
			}
			if next == cur || r.tokens.CompareAndSwap(cur, next) {
				break
			}
		}
	}
}

func (r *rateTokens) tryTake() bool {
	for {
		cur := r.tokens.Load()
		if cur <= 0 {
			return false
		}
		if r.tokens.CompareAndSwap(cur, cur-1) {
			return true
		}
	}
}
