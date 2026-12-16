# 进度

> 状态取值：未开始 / 进行中 / 待审核 / 完成
> 每完成一个任务更新本表；提交信息带任务编号（见 PLAN §15）。

## P0 工程基建

| 编号 | 任务 | 状态 | 提交 | 备注 |
|---|---|---|---|---|
| P0-1 | 初始化 monorepo：目录结构、go.mod、.gitignore、README | 完成 | | 模块路径暂定 `github.com/xiaofeng/im/{server,sdk/core}` |
| P0-2 | Makefile 与脚本 | 完成 | | `make help` 列出全部目标；dev-up/build/test/lint 可用 |
| P0-3 | docker-compose 本地环境 | 完成 | | MySQL 8.4 / Redis 7.4 / Kafka 3.9(KRaft) / etcd 3.5 / MinIO / Prometheus / Grafana / Jaeger |
| P0-4 | golangci-lint、buf、pre-commit 配置 | 完成 | | golangci v2 格式；buf v2；pre-commit 见 `.pre-commit-config.yaml` |
| P0-5 | CI 流水线 | 完成 | | GitHub Actions：lint / test / build |
| P0-6 | ADR 模板 + PROGRESS | 完成 | | 见 docs/adr/ |
| P0-7 | imserver 单二进制骨架（--roles、生命周期、优雅退出） | 完成 | | 六个角色为空壳，按 P2/P3/P9/P10/P12 替换 |

### P0 验收

- [x] `make build` 生成 `bin/imserver`
- [x] `imserver --roles=all` 启动 6 个角色，SIGTERM 后按相反顺序优雅退出
- [x] `imserver --roles=foo` 返回明确错误
- [x] `go test -race ./...` 通过
- [x] 新成员 clone 后 30 分钟内跑通：`make dev-up && make build && make run`

## P1 协议与公共库

| 编号 | 任务 | 状态 | 提交 | 备注 |
|---|---|---|---|---|
| P1-1 | proto 全部定义 | 完成 | | 14 个 proto 文件，`buf lint` 通过；契约测试锁定命令号/事件码/错误码/关闭码与废弃区间 |
| P1-2 | 代码生成（Go/Swift/Kotlin/Dart） | 进行中 | | Go 已接入（`buf generate` → `server/gen/proto`）；Swift/Kotlin/Dart 待 P11 |
| P1-3 | pkg/errs | 完成 | | 哨兵错误 + `errors.Is` 按码匹配；gRPC status details 透传业务码；REST 的 HTTP 状态映射（已同步 protocol.md §11）；`Message()` 只含安全文案，内部原因只进日志。覆盖率 96.9% |
| P1-4 | pkg/snowflake | 完成 | | 41/10/12 位；回拨 ≤5ms 等待追上、超过拒绝发号；序号用尽借下一毫秒。`pkg/snowflake/etcdnode` 用 etcd 租约分配 0–1023 节点号，租约丢失关闭 `Lost()` 要求调用方停止发号。覆盖率 92.7% / 95.2% |
| P1-5 | pkg/logx、metrics、tracing、config（koanf 热加载） | 完成 | | `pkg/config` 泛型 Store（koanf+fsnotify，校验失败保留旧值）；logx 加 trace_id/文件轮转/采样；`pkg/metrics` Prometheus；`pkg/tracing` OTLP+noop；main 已接线热更新、/metrics、tracing |
| P1-6 | pkg/timewheel、shardmap、ratelimit | 完成 | | timewheel 按 deadline 入槽、跨圈重入、panic 隔离；shardmap 64 片并发吞吐 56ns/op（单锁 206ns）；ratelimit 令牌桶 + Wait + 运行时调速。覆盖率 93.9% / 100% / 98.2% |
| P1-7 | internal/auth（JWT） | 完成 | | ES256 签验；kid 派生自公钥、支持多把旧公钥验签；拒绝 alg=none/HS*；token 带 uid/tv/role；错误映射 11001/11002；密钥不匹配在启动期失败。覆盖率 92.1%。token 规格见 protocol.md §7.1 |
| P1-8 | 迁移脚本与 sqlc | 完成 | | `server/migrations/0001_init.sql`（goose 单文件 Up/Down，11 张表）；内嵌迁移 + `imserver --migrate=up/down/status/version`；`sqlc.yaml` + `queries/*.sql` 生成 `internal/store/sqlcgen`；CI 增加 sqlc 漂移检查。集成测试 `test/integration/migrate_test.go` 验证正向/反向（需 `make dev-up`） |
| P1-9 | docs/design/protocol.md 定稿 | 完成 | | 已在设计阶段完成，实现中如有变更同步更新 |

## P2 网关

| 编号 | 任务 | 状态 | 提交 | 备注 |
|---|---|---|---|---|
| P2-1 | Conn 接口与 coder/websocket 实现；读循环、写循环、缓冲区复用 | 完成 | b289937 | framecode + conn：帧编解码（gzip 阈值、炸弹防护）、WSConn 双循环、慢消费者断开、Close 排空队列。race 通过 |
| P2-2 | ConnManager：分片 map，按 conn_id / uid / device_id 查找 | 完成 | d75193a | 三索引（byID/byDevice/byUID）+ devKeys 反查；Add 串行裁决同设备替换并返回被踢旧连接；Remove 全链路比对删除。竞态压测 1000 并发重连无悬挂。shardmap 新增 Upsert/DeleteIf。race 通过 |
| P2-3 | 鉴权流程：首帧 AUTH、5s 超时、JWT 校验、版本检查（4004） | 完成 | 291114f | authflow 包：Handler 装饰器（首帧 AUTH 拦截→鉴权→转交 inner）；AfterFunc 超时 4006；11005/11001/11002/11004/10002 精确关闭码；成功写 Meta（含 role/tv）回 AuthResp（user_seq 走 UserSeqQuerier 接口，nil 时填 0）。config 新增 gateway.* 段。race 通过，92.6% |
| P2-4 | 心跳：时间轮驱动、90s 空闲超时、任意帧刷新 | 完成 | | heartbeat 包：单周期扫描任务挂时间轮（非每连接定时器，5万连接O(N)扫描远便宜于簿记），IdleTimeout(90s)/SweepInterval(15s) 可配，关闭码 1001；未鉴权连接跳过。踩坑：回调阻塞会卡死整个时间轮（共享 goroutine）→ 取消回调设计；stub ID 冲突导致 Manager 内互相覆盖。race×5 通过，82.5% |
| P2-5 | 路由注册：Redis Hash、TTL 续期、**Lua 比对删除**、同一设备旧连接替换（4005）；多端策略（D8）：按配置把平台映射到端类型并计数，超出数量时踢掉最早登录的设备（4002）或拒绝新登录；配置热更新 | 完成 | | route 包：Registry 用 Lua 原子完成注册/比对删除（conn_id 按字符串存，避开 Lua 双精度）/pipeline 续期；Manager 按 device key 串行「ConnManager.Add + 路由写入」，同设备 4005、同类端超限踢最早 4002、reject 回 11006。多端配置改为 `limits` map + `mode`，每次登录读最新配置（热更新）。authflow 增加 OnAuthenticated 钩子。踩坑：Add 与 Redis 写入不同步会让本地索引与路由分裂（200 并发重连可复现）→ per-device 串行锁。跨网关踢人留接口，P2-9 装配。race×3 通过，88.9% |
| P2-6 | 准入控制：握手令牌桶、4010 + 随机 retry_after | 完成 | | admit 包：令牌桶（P1-6 ratelimit）限制单网关新握手（默认 2000/s、burst 2000），超限以 4010 + `{"retry_after":N}` 关闭（N 在配置区间内随机，默认 1–10s，摊平重连风暴）；Check(ws) 在升级后、建 WSConn 前调用；速率与重试区间每次握手读配置热更新，burst 启动固定。config 新增 gateway.admit。含真实 WebSocket 关闭帧测试，92.1% |
| P2-7 | 单连接限流、帧大小限制、慢消费者断开 | 完成 | | conn 读循环内置帧闸门：令牌桶（默认 50/s、burst 50）覆盖所有入站帧（含 PING/AUTH），超限回 10003 错误帧（同 cmd/req_id）且不交 handler，连续拒绝 20 次断开 4007；帧上限可配（WS 读上限 + protobuf/gzip 解压上限 `framecode.UnmarshalLimit`），超限 4007；慢消费者写队列满直接关闭 4007（去掉每帧起 goroutine）。修复 gzip 解压上限在 Read 同返 EOF 时漏检的绕过漏洞。config 新增 gateway.limits。conn 87.5%、framecode 91.4%，race×3 通过 |
| P2-8 | 上行：gRPC 双向流到 Logic，按 uid 一致性哈希；Logic 实例变化时平滑迁移 | 完成 | | uplink 包：每个 Logic 实例一条 gRPC 双向流（唯一写者 + 读者，发送队列满非阻塞回 10006），160 虚拟节点一致性哈希环按 uid 路由（同 uid 同实例同流保序）；UpdateInstances 热切换实例表，摘除/改址实例先排空在途（DrainTimeout，超时回 10006）再关流，流断开在途回 10006 并指数退避重连。踩坑：gen/proto/im/internal/v1 因路径含 internal 段违反 Go internal 可见性规则无法导入 → go_package 改到 gen/proto/im/rpc/v1（buf.gen 改 paths=import + module，proto package 不变）。config 新增 gateway.uplink。race×5 通过，87.1% |
| P2-9 | 下行：实现 `internal.Gateway` gRPC 服务（Push、Kick、Broadcast，支持批量） | 完成 | | downlink 包：Server 实现 internal.Gateway（嵌入 Unimplemented，网关侧只开放下行）——Push 按 targets（uid ± device_id）推 EVENT_PUSH，批内按连接去重、单点失败不拖累其他目标；Kick 按 uid + 可选 device_class/device_id 过滤，先发 103 KickNotify 再按 CloseCode 关闭（0 默认 4002）；Broadcast 遍历本机全部已鉴权连接按端类型过滤广播。proto 补 Broadcast RPC 与 KickReq.device_id；RemoteKicker 适配器实现 route.RemoteKicker，经目标网关 Kick RPC 精确踢跨网关连接（P2-5 装配点）。config.MultiDevice.ClassOf 统一 platform→端类型映射。92.9%，race×3 通过 |
| P2-10 | etcd 注册与发现 | 完成 | | discovery 包：Registry 用 etcd 租约注册 `{prefix}/registry/{service}/{id}` = gRPC 地址（默认 TTL 30s，后台 KeepAlive，Deregister/Close 撤销租约立即摘除，KeepAlive 通道意外关闭关 `Lost()` 通知调用方停服）；Watcher 先 Get 再按 revision+1 Watch（列举与监听间不丢事件），watch 取消/关闭退避后重新列举，仅成员或地址变化时回调排序后的完整快照；Directory 内存成员表。downlink.ClientPool 实现 ClientProvider：经 Resolver（discovery.Directory）按网关 ID 解析地址并缓存 gRPC 连接，地址变化时重建并关闭旧连接，补齐 P2-9 留的跨网关踢人客户端池。config 新增 etcd.register_ttl。92.2%，race×5 通过 |
| P2-11 | 优雅下线：摘除 → 分批 4011 → 等待 → 退出 | 完成 | | drain 包：Drainer 按序执行「etcd Deregister 摘除 → 按 BatchSize/BatchInterval 分批 Close(4011, `{"spread":N}`) → 等待连接完全关闭」，摘除失败/超时仍继续关闭并汇总错误，Drain 幂等可并发，Draining()/Reason() 供接受层拒绝新连接。WSConn 新增 WaitClosed：在底层 ws.Close（关闭帧写出+握手结束）后关闭，比 Done（onClose 清理完成）更晚；等它才能避免进程退出时客户端收到 1006。config 新增 gateway.drain（batch_size 1000 / batch_interval 100ms / spread 60s / wait_timeout 15s）。真实 WebSocket 端到端验证全部客户端收到 4011+spread 原因且无 1006。96.1%，race×3 通过 |
| P2-12 | 指标：连接数、握手速率、各关闭码计数、写队列长度、帧收发量 | 完成 | | metrics 新增网关指标：`im_handshake_total`（握手次数，速率用 rate() 计算）、`im_admit_rejected_total`（准入拒绝）、`im_conn_close_total{code}`（各关闭码，WSConn.Close 一次计入；4010 在 admit.Check 计入）、`im_send_queue_length`（入队时写队列深度直方图）、`im_slow_consumer_total`（每连接首次队列满计一次）；修复 `im_connections_active` 只减不增（NewWSConn 创建时 ConnInc，finishClose 先 ConnDec/onClose 再 close(finished)）；帧收发复用 `im_frames_total{direction,cmd}`，goroutine 数由 GoCollector 的 go_goroutines 提供。metrics 88.6%、conn 89.0%、admit 92.4%，race 通过 |
| P2-13 | 单元测试 + 集成测试（模拟客户端） | 完成 | | 网关装配：`internal/gateway` 把 WS 升级/准入/鉴权/连接/路由/心跳/上行/下行/发现/注册/优雅下线拼成可运行实例（`/ws`、`/healthz`、PING 本地响应、etcd 租约丢失 Fatal、Stop=drain→清理）；authflow 新增 `Bind` 解决「超时关闭需要 Conn、Conn 构造需要 handler」的循环依赖；config 新增 `gateway.id` / `gateway.listen.{ws,grpc,advertise}`（默认 :8080 / :9091）；`app.NewGatewayRole` 接入 Redis/etcd/snowflake（含 etcdnode 自动分配）/discovery，main 传 ConfigStore 使热更新生效。模拟客户端 e2e（`test/e2e`，无外部依赖：miniredis + 假 Logic gRPC + 假发现/注册 + 真实 JWT）：AUTH→PING→业务转发→上行流推送→下行 gRPC Push/Kick；4010/4001/4004/4006；同设备 4005、多端 4002、reject 11006；优雅下线 4011+spread 无 1006 且下线中新连接被拒；goroutine 泄漏测试；可配置连接规模测试 `IM_E2E_CONNS`（本地 2000 连接通过）。新增 route 快速重连 1000 次路由始终指向最新连接、authflow Bind 单测；gateway 86.1% |

### P2 验收

- [x] 单网关连接规模与 goroutine 泄漏初步验证：e2e `TestGatewayGoroutineLeak`（40 连接建连/断开/优雅下线后 goroutine 回落到基线 ±25）通过；`IM_E2E_CONNS=2000 go test -run TestGatewayScaleConnections ./test/e2e/` 通过（完整 5 万连接压测留给 P13-1/P13-11 压测工具）
- [x] 路由竞态测试：`TestManagerRapidReconnect1000RouteLatest` 快速重连 1000 次，Redis 路由始终指向最新连接，旧连接 OnClose 比对删除不误删新路由
- [x] 优雅下线：`TestGatewayGracefulShutdownNo1006`（真实 WS 端到端）与 `TestGracefulDrainRealWebSocketNo1006` 中所有连接收到 4011 + `{"spread":60}`，无连接收到 1006

## P3 Logic 消息主链路

| 编号 | 任务 | 状态 | 提交 | 备注 |
|---|---|---|---|---|
| P3-1 | gRPC 服务骨架，接收网关上行帧，按 cmd 分发到处理器 | 完成 | | `internal/logic`：Server 实现 `internal.Gateway.Uplink` 双向流（独立读/写循环，gRPC 单写者），`Register(cmd, Handler)` 命令注册表；handler 收到 `Request{uid,device_id,conn_id,cmd,req_id,body,trace_id}` 与带 `logic.request_timeout` 超时的 ctx，返回 protobuf 响应（nil=空 body）。按 uid 串行的 keyedExecutor（不同 uid 并行、同一 uid 跨多条网关流也保持顺序，队列上限 `logic.queue_size` 满回 10006，队列空回收 worker 不泄漏）；错误经 `errs.From` 归一化（业务码原样、普通错误 10001 脱敏、超时 10004），panic recover 成 10001 且不影响同流后续请求；未注册命令 10005，缺 uid/conn_id 10002。etcd 注册 `ServiceLogic`、租约丢失 Fatal。config 新增 `logic.{id,listen,advertise,request_timeout,queue_size}`；`app.NewLogicRole` 装配监听与 etcd。测试含真实 gRPC 客户端：分发/错误/panic/序列化失败、单流与跨流 uid 顺序、不同 uid 并行、队列满、启停/注册/租约丢失；e2e 网关↔真实 Logic 冒烟。覆盖率 90.3%，race×3 通过 |
| P3-2 | `channeltype`：配置模型、内置 messaging / group / system 三种类型、热加载 | 完成 | | `internal/logic/channeltype`：内置 messaging（单聊 CONV_TYPE_SINGLE=1，cid 前缀 `s:`）、group（群聊 CONV_TYPE_GROUP=2，`g:`）、system（系统通知 CONV_TYPE_SYSTEM=4，`n:`）三种类型，固定元数据与可调参数分离；`Type` 含 Enabled / MaxMembers / FullPushThreshold / AllowUserSend / ReadReceipts；`Snapshot` 为不可变类型表（Get / ByConvType / All / Names），`Registry` 通过 `Provider.Get()` 配置指针比对实现无锁缓存：热加载（config.Store 原子替换指针）后下次读取自动重建生效，非法配置（绕过 Validate）保留上一次快照并记日志，`Reload` 显式返回错误。config 新增 `channel_types.{messaging,group,system}`（默认 group.max_members=500、full_push_threshold=1000、system.allow_user_send/read_receipts=false，部分字段覆盖保留默认值）及 max_members 非负校验。测试覆盖内置映射、默认值/部分覆盖、非法配置、config.Store 热加载与失败回退、并发读+热切换。覆盖率 97.3%，race×3 通过 |
| P3-3 | `seqgen`：MySQL 事务内分配（连续性单测） | 完成 | | `internal/logic/seqgen`：`Allocator` 提供 `AllocChannelSeq`（非消息事件，仅推进 max_seq/updated_at）、`AllocChannelSeqForMessage`（message.new，同时 msg_count+1/last_msg_seq/last_msg_at）、`AllocUserSeq`（user_seqs 首次插入返回 1，之后自增）；全部只接受 `*sql.Tx`，保证 UPDATE 与 `SELECT LAST_INSERT_ID()` 在同一连接同一事务，回滚时 seq 一并回滚复用（连续无空洞）；读取前检查 RowsAffected，会话不存在/已解散返回 ErrChannelNotFound，避免读到连接上残留的 LAST_INSERT_ID。sqlc 将 `AllocChannelSeq` / `AllocChannelSeqForMessage` 改为 `:execrows` 并重新生成。单测内置内存版 MySQL 驱动模拟 LAST_INSERT_ID 连接级语义、事务回滚与 RowsAffected：200 次连续分配、消息/非消息混用+回滚复用、未命中不读残留值、用户 seq 连续性、16×25 与 12×20 并发分配严格 1..N、参数/已结束事务/ctx 取消/异常 seq 路径。覆盖率 98.0%，race 通过 |
| P3-4 | 单聊频道：按 cid 规则自动创建，成员为双方 | 完成 | | `internal/logic/channel`：按 database.md §1.1 实现 cid 规则——`ValidateUID`（`[a-z0-9_-]`，1..64）、`SingleCID`（`s:{较小 uid}:{较大 uid}` 字节序排序）、`ParseSingleCID`（严格规范形式校验）、`SinglePeer`（单聊对方查询/成员校验）。`Service.CreateSingle(ctx, tx, uidA, uidB)` 在事务内幂等创建单聊：`CreateChannel` 改为 `:execrows` 区分新建/已存在（ON DUP 0 行），channels 行 type=1/member_count=2/status=1/create_req_id=NULL；新建时双方各写 user_conversations（peer_uid 对方、joined_seq=1、read_seq=1、read_msg_index=当前 msg_count、无未读）；幂等重入保留用户已读/置顶/免打扰/clear_seq 状态并补写缺失成员行；检查 messaging 类型启用（感知 channeltype 热更新）、cid 已有类型/状态一致性；按 conversation.md 明确创建原语定位（不在发消息时隐式创建，事件 110 与 left_seq 恢复由 P7-2 组合）。测试覆盖 cid 排序/解析/校验、新建字段与双方成员行、幂等保留状态、补缺失行、热更新禁用类型、错误路径。覆盖率 96.8%，race×3 通过 |
| P3-5 | 发送消息：幂等 → 校验 → seq → 事务落库 → ACK | 完成 | | `internal/logic/message`：`Service.Handle/Send` 实现 SEND_MSG(200)。参数校验（cid/client_msg_id/类型/content）；幂等预检查 `(cid,sender,client_msg_id)` 命中直接返回原 seq/msg_id/created_at，并发重复请求命中 `uk_client` 后回滚事务并重查胜者返回同一 ACK；内容按 MsgType 解码校验（文本按 `gateway.client.text_max_len` 热更新限制、命令文本 ≤500、拒绝 system 类型）；ChannelCheck（会话存在/status=1、频道类型启用且允许用户发送、单聊 cid 成员/群成员/system 归属）；Snowflake 生成 msg_id；`MySQLStore.SendMessage` 在 READ COMMITTED 事务内：seqgen 分配 seq → 读回 msg_index → 写 messages → 写 channel_events（完整 Event{message.new, Message}）→ `AdvanceConversationRead`（GREATEST 推进发送者 read_seq/read_msg_index 不回退）→ commit，失败全回滚无空洞。sqlc 新增 `AdvanceConversationRead`。`app.logicRole` 装配 MySQL 连接池、Snowflake（etcd 自动分配节点号，租约丢失 Fatal）、channeltype 与 message 服务并注册 SEND_MSG。单测内置内存 SQL 驱动（事务快照回滚、唯一索引 1062、LAST_INSERT_ID、5 张表）：落库字段与事件载荷、幂等重试/跨发送者作用域、并发重复、群/单聊成员与配置、全部内容类型、校验错误不改状态、文本 rune 限制与热更新、各步骤失败回滚、唯一键冲突、上下文取消与构造校验。覆盖率 95.1%，race×3 通过 |
| P3-6 | `fanout`：查路由 → 按网关聚合 → 批量推送完整事件 | 完成 | | `internal/logic/fanout`：`Publisher` 接收者去重（忽略空/重复），`route.Registry.LookupMany` 用 pipeline HGETALL 批量查 Redis 路由（每批 1000，跳过损坏字段）；按网关聚合，同一网关同一 uid 只生成一个 `PushTarget`（device_id 留空，由网关向本机该用户全部连接投递，避免同网关多设备重复与残留路由误投）；每个网关并行一次 `internal.Gateway.Push`（完整 `EventPush`，单网关超时 3s），单网关未注册/RPC 失败/超时不影响其他网关，错误经 errors.Join 汇总；返回 Recipients/Gateways/Delivered 统计，`PublishEvent` 便捷方法带日志。`message.Service` 在事务提交后异步触发 fanout（脱离请求取消的 context + 5s 超时，不阻塞 ACK，失败不回滚消息；幂等重试与并发败者不重复投递）：单聊 recipients 为 cid 双方（含发送者其他设备），群聊查 `ListChannelMemberUIDs`（sqlc 新增），system 为 cid 属主；`SendOutput` 携带与 channel_events 相同的 Event 复用。`app.logicRole` 装配 Redis/route/Watcher+Directory/ClientPool/fanout。测试覆盖聚合/去重/无路由/查询失败/部分网关失败/超时/取消、async 不阻塞 ACK 与事件一致、群/system 接收者、成员查询失败仍 ACK、fanout 失败不影响 ACK。fanout 98.0%，message 93.3%，race×3 通过 |
| P3-7 | 同步接口：`SYNC_USER_EVENTS`、`SYNC_CHANNEL_EVENTS`（按 seq 区间分页）、`SYNC_CONVERSATIONS` | 完成 | | `internal/logic/sync`：`Service` 实现三个同步命令（Handler 解码 + 业务方法），`MySQLStore` 封装只读查询。300：读 user_seqs（无行默认 max=0/min=1），查 [max(since+1,min_seq), max_seq] 事件 limit+1 判 has_more；truncated 严格 `min_seq > since_seq+1`（无溢出实现），max_seq 为页内最后一条 seq（空页回显游标，避免游标回退/回绕）。301：校验会话存在（30001）与 user_conversations 行（30002）；start_seq=max(min_seq, joined_seq, clear_seq+1)，end=channels.max_seq；left_seq>0 返回空列表+has_more=false；按 [max(after+1,start), end] 分页，truncated=`start_seq > after_seq+1`，事件 payload 解析为完整 Event。302：since_ts=0 全量（threshold=-1），>0 回看 5 分钟（since-300000）；cid 游标 + limit+1 判 has_more 并返回 next_cursor=最后一条 cid；sync_ts 查询前取服务端时间；实时计算 start_seq/unread_count/peer_read_seq（单聊查对方 read_seq）、群聊 my_role/my_muted_until（查 channel_members）、按 last_msg_seq 查 messages 填 last_msg（seq<start_seq 为空）。sqlc `ListUserConversationsSince` 补充 c.extra 并重新生成。`app.logicRole` 注册三个处理器。测试覆盖分页游标、截断边界、可见区间/已退出、limit 默认与钳制、未读/已读/最后消息/对方已读/群角色、5 分钟回看与全量、全部错误路径、Handler 与 SQL 扫描（脚本化驱动）。覆盖率 96.8%，race×3 通过 |
