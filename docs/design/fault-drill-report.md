# P13-5 故障演练报告（本机实测记录）

- 演练时间：2026-12-24（Asia/Shanghai）
- 演练环境：macOS（arm64 10 核 / 32GB）宿主机运行真实编译的 `imserver` 二进制（含 P13 已合入的 fanout 监督重试与停机预算保护修复），中间件运行在本机 OrbStack Docker 容器：`im-mysql`（MySQL 8.4.11 单实例）、`im-redis`（Redis 8.6 单实例，`appendonly yes` / `noeviction`）、`im-kafka`（Kafka 3.9.1 单节点 KRaft，`replication.factor=1`）、`im-etcd`（etcd 3.5 单节点）。
- 客户端与观测：`tools/stress` 压测客户端（启用 `-auto-reconnect`，多网关故障时按网关 URL 列表轮换重连），每 2–3 秒输出一个窗口的在线连接数、发送 ACK/s、扇出接收/s、RTT 与 E2E 分位数；同时定时直接查询 MySQL `messages` 落库行数做独立交叉验证；每个场景结束后检查服务端进程存活并优雅停止。演练结束后 MySQL / Kafka / Redis / etcd 容器均恢复为 `healthy` 且无残留测试进程。

## 拓扑限制声明（如实记录，不伪造通过）

本地 `deploy/dev/docker-compose.yml` 明确为开发单节点拓扑（MySQL 注释写明 dev 不开 binlog 主从，Kafka 为单 broker 且副本因子 1，Redis 为单实例无 Sentinel）。因此 **Redis 主从切换、MySQL 主从切换、Kafka 集群内多副本 Leader 切换这三项在本地单节点环境下无法按字面多节点拓扑执行**，本报告以「对应实例真实停止→不可用窗口→真实重启恢复」做实例级故障演练并明确标注差异。此外，当前 `newRedisClient` 仅支持单地址或 `ClusterAddrs` 集群地址，未内置 Sentinel 主节点自动发现客户端（若将来接入 Redis Sentinel 需扩展 Sentinel 客户端模式）。

---

## 演练 1：杀网关（`kill -9` 单网关进程，双网关注册同一 etcd）

- **拓扑**：1 个独立 Logic 进程（gRPC `19100`）+ 2 个独立 Gateway 进程（GW1 WS `18301` / gRPC `18302`，GW2 WS `18303` / gRPC `18304`），共享 etcd 前缀 `/im-fault-p135-gw`。
- **负载**：4,000 个已鉴权 WS 连接均匀分配到两个网关，目标发送 300 msg/s（20% 群聊、20 人群），开启自动重连并在重连 URL 列表中轮换两个网关地址。
- **故障注入**：客户端稳定收发 4 秒后（15:23:25）对 GW1 执行 `kill -9`（硬杀，不执行 etcd/Redis 清理）。
- **实测数据**：
  - 存活网关 GW2 全程存活（`GW2_ALIVE=YES`）。
  - 在线连接变化：杀 GW1 前约 4,000 在线 → 故障后首个窗口 2,014 → 下一窗口（约 4 秒后）3,864 → 第 3 个窗口（约 7 秒后）**恢复到 4,000**，此后一直到运行结束稳定保持 **4,000/4,000**。
  - 重连与错误：`reconnects=2,000`（恰好是原连在 GW1 上的 2,000 个客户端全部迁到 GW2），`connect_fails=0`。
  - 延迟：RTT P50 故障前 ~6.3–7.3ms、故障后 ~6.3ms 基本不变；E2E P50 维持 ~7.3ms。
  - 独立数据库交叉验证：MySQL `messages` 中本测试消息数杀 GW1 前 404 → 杀后 6 秒 1,568（+1,164）→ 杀后 12 秒 3,406（再 +1,838），消息持续写入无中断。
- **观察到的瞬态现象**：GW1 被 `kill -9` 时未执行注销，其在 Redis 中的旧路由字段仍在（TTL 180s），客户端迁到 GW2 重连触发同类端互踢时，GW2 对死网关旧连接执行远程 Kick 报 `connection refused` 警告（`跨网关踢人失败`），但按预期流程继续完成新路由覆盖与登录，未阻塞切换。
- **结论**：杀网关场景通过。存活网关接管能力、Redis 路由覆盖与多网关注册发现均正确，客户端自动重连切到存活网关后恢复满连接且消息无中断。

## 演练 2：杀 Logic（双 Logic 注册 etcd，杀其一）

- **拓扑**：2 个独立 Logic 进程（`19120`、`19121`，启动后网关发现 `Logic 实例列表已更新 count=2`）+ 1 个 Gateway（WS `18320`）。
- **负载**：2,000 个 WS 连接挂在同一网关，目标发送 200 msg/s，开启自动重连。
- **故障注入**：稳定运行后对 L1 执行 `kill -9`。
- **实测数据**：
  - 网关 GW 与 L2 全程存活（`GW_ALIVE=YES, L2_ALIVE=YES`）。
  - 网关上的客户端 WS 连接 **2,000/2,000 全程保持不变**：所有窗口 `online=2000`，`reconnects=0`、`connect_fails=0`（客户端到网关连接不受影响，切换发生在网关到 Logic 的上游）。
  - 消息发送与落库：所有窗口 `ack_ok/s` 保持在 191–216/s（目标 200/s），RTT P50 从 6.29ms 到故障后 5.24ms 无劣化；独立 MySQL 计数在杀 L1 前 498 → 6 秒后 1,795 → 12 秒后 3,069（持续稳定落库）。
  - 切换瞬间影响：全窗口合计仅 176 条请求收到 `10006 CODE_BUSY`（`send_biz_fail=176`），发生在一瞬间（各窗口均值未跌破 191/s），**0 条超时（`send_timeout=0`）**。上游流切换由网关连接池/实例发现完成。
- **结论**：杀 Logic 场景通过。多 Logic 部署下单实例宕机不会造成客户端 WS 断开，存活 Logic 在约 1 秒短暂部分 `10006` 拒绝后接管流量，无超时雪崩。

## 演练 3：Redis 实例故障与恢复（实例停止/启动；主从切换拓扑受限）

- **拓扑与注入**：`logic,gateway` 单进程运行，600 客户端目标发送 150 msg/s；在 15:24:53 执行 `docker stop im-redis`，15:25:04 重新 `docker start im-redis` 并确认 `PONG`（约 11 秒 Redis 不可用窗口）。
- **实测数据**：
  - 服务端进程全程存活（`SERVER_ALIVE=YES`），600 个客户端在线连接数全程 `600` 不掉线。
  - **主链路消息写入与 ACK 完全不受影响**：故障窗口内每个统计周期 `ack_ok/s` 均精确为 **150/s**（满额目标速率），RTT P50 全程 **5.24ms**，合计 `biz_fail=0`、各类错误码 `codes={}`、`timeout=0`（限流与路由在 Redis 不可用时按设计 fail-open，消息事实写 MySQL）。
  - **在线扇出短暂降级**：由于在线路由表存于 Redis，Redis 故障期间在线推送扇出 `recv/s` 降为 **0**，服务端记 `在线事件投递失败` 警告（无 Fatal）。断连注销路由失败按日志 `注销路由失败（等待 TTL 过期回收）` 走 TTL 兜底。
  - 恢复时间：Redis 恢复 `PONG` 后第一个 2 秒统计窗口（15:25:06）扇出 `recv/s` 即回升到 657/s，随后恢复到 800–1,000+/s，**2 秒内自动恢复在线投递，无需重启任何服务进程**。
- **主从切换未执行原因**：当前 Redis 为单容器实例，无副本与 Sentinel；且 `newRedisClient` 未实现 Sentinel master 发现。Redis 作为路由/缓存而非事实来源，重启后在线路由在客户端重连或续期后重建（compose 亦注明设计前提）。

## 演练 4：Kafka 单 broker 节点宕机与恢复（单 broker 停机；多 broker 副本切换拓扑受限）

- **拓扑与注入**：Kafka 3.9.1 单 broker KRaft（RF=1），停止容器 `docker stop im-kafka` 制造约 16 秒 broker 不可用窗口后 `docker start im-kafka`。
- **实测数据**：
  - 服务端进程全程存活（`SRV_ALIVE=YES`），客户端 `online=600` 全程不掉线。
  - **主链路落库与 ACK 继续运行**：独立 MySQL 计数显示 Kafka 停机期间 `messages` 仍持续新增（停机前 214 → 停机中 1,198 → 停机末段 2,334，间隔 5s/7s 分别增加约 984 与 1,136 条，接近满额目标 150 msg/s）；所有统计窗口 `ack_ok/s` 保持 149–150/s，RTT P50 5.24ms，合计 `biz_fail=0, timeout=0`。
  - 普通单聊/小群在线扇出不受影响：因为 Logic 对普通会话在提交 MySQL 后直接通过在线 `fanout.Publisher` 直推网关（Kafka 消费者 fanout worker 仅处理超过 `FullPushThreshold` 的大群合并扩散，以及下游 push/webhook 消费），实测扇出 `recv/s` 全程维持 ~780–950/s。
  - **Kafka 异步事件零丢失与自动追平**：服务端日志统计 `Kafka 事件投递失败` 为 **0 条**——broker 停机期间 `kafkastore.Producer`（franz-go 异步批量生产，linger 5ms）在客户端内存中缓冲事件，broker 恢复后自动重连并成功写入，无投递失败日志；同时我们在 P13 加入的 `runFanoutSupervised` 在 Kafka 中断期间自动捕获了 6 次消费循环断开并按 2s 退避重连（日志 `fanout worker 消费循环异常退出，2s 后重试重连` 6 次），Kafka 恢复后消费组正常重入，未触发进程 Fatal。Kafka 容器结束时状态 `healthy`。
- **多 broker 副本切换说明**：单 broker KRaft 停机即整个 broker 停机（等同于单 broker 集群不可用），无法演练生产三 broker RF=3/min.isr=2 的 Leader 自动切换；本演练验证的是「broker 不可用时写主库与在线直推不阻塞、事件生产内存缓冲恢复后补投、消费循环自动重连」。

## 演练 5：MySQL 实例中断与恢复（实例停止/启动；主从切换拓扑受限）

- **拓扑与注入**：`docker stop -t 5 im-mysql`（15:26:36 开始停止）保持停机约 18 秒，`docker start im-mysql`（15:26:54）并于 15:26:56 健康检查 `mysqladmin ping` 通过（从停机到恢复可用约 20 秒，其中停机约 18 秒）。
- **实测数据**：
  - 服务端与客户端存活：停机中段与恢复后进程均存活（`ALIVE_DURING=YES, ALIVE_END=YES`），600 个客户端 WS 连接全程 `online=600` 不掉线。
  - **故障窗口表现**：MySQL 不可用期间 `ack_ok/s=0`（没有数据库无法持久化新消息，符合预期），写请求不挂死——以业务错误码 **`10001`** 快速失败（全窗口合计 `biz_fail=2,932`、错误码分布仅 `{'10001': 2932}`），**`timeout=0`（零请求挂到超时）**。统计窗口内的 RTT 仅统计成功 ACK 样本（因成功数为 0 保留旧样本值 6.29ms，不代表失败请求延迟）。
  - **恢复时间**：MySQL 在 15:26:56 健康后，15:26:56 首个窗口已恢复 18/s ACK，**约 3 秒后（15:26:59 窗口）即恢复满额 150/s ACK**，RTT P50 5.24ms、扇出恢复 840+/s，全程无需重启网关或 Logic、客户端无需断线重连。
  - **数据一致性/幂等**：事务性写入失败整体回滚，演练后直接 SQL 查询 `GROUP BY client_msg_id HAVING COUNT(*)>1` 的结果为 **`MYSQL_DUPLICATE_MSG_ROWS=0`**（没有半事务残留消息，也没有重复消息行）。
- **主从切换未执行原因**：当前 MySQL 为单实例容器，未开启 binlog 主从复制与 GTID/MGR。生产多副本（主从/MGR）切换在 VIP/DNS/ProxySQL 指向不变时，预期表现与本次「连接中断→恢复后自动重连补池」相近，但切库期间的只读/写拒绝窗口需在生产拓扑复测。

## 演练 6：网络分区（Toxiproxy 代理层断开客户端↔网关链路）

- **拓扑与注入**：真实启动本地 Toxiproxy（控制端口 `8474`），建立代理 `im-partition`（监听 `127.0.0.1:18480` → 上游网关 `127.0.0.1:18360`）。400 个客户端经 Toxiproxy 地址连接（模拟 LB/NAT 路径）。在 15:27:53 通过 Toxiproxy API 设置 `enabled=false`（关闭代理监听并切断经代理链路）制造 15 秒网络分区，15:28:08 恢复 `enabled=true`。
- **实测数据**：
  - **隔离路径与正常路径精确区分**：分区后首个窗口（15:27:54）经代理的客户端 `online` 立即从约 400 跌至 **0**，此后整个分区窗口 `online=0`、`ack_ok/s=0`；**在分区持续期间**，另起一个直连网关地址（`ws://127.0.0.1:18360/ws`）的独立对照客户端测试，50 个直连连接 **50/50 在线正常收发**（`DIRECT_GW_ONLINE_DURING_PART=50`）——证明网关与后端服务本身完全健康，故障只影响被隔离的网络路径。
  - 分区期间客户端保持退避重试，不向网关制造额外负载（网关侧无异常告警尖峰）。
  - **恢复时间**：15:28:08 恢复代理后，客户端自动重连：15:28:10 在线 26 → 15:28:12 在线 388 → **15:28:14（恢复后约 6 秒）恢复到满额 400/400 在线**，此后一直稳定保持 400。全窗口 `reconnects=400`（400 个客户端全部重新建立连接并自动鉴权成功），`biz_fail=0, timeout=0`，ACK 恢复到目标 100/s，RTT P50 恢复至 5.2–6.3ms。
- **结论**：网络分区场景通过。分区只影响故障链路、健康路径零影响；分区恢复后客户端自动重连与鉴权在约 6 秒内完成，无需人工干预。

## 汇总结论与后续建议

1. 多实例冗余对「杀网关」「杀 Logic」两类进程级故障均表现出秒级/毫秒级无感或近无感切换（杀网关 ~7 秒全量恢复连接，杀 Logic 客户端 WS 不断连仅瞬间少量 10006 背压拒绝）。
2. Redis 实例故障时主链路「MySQL 持久化 + ACK + 限流降级」全部正常，体现「Redis 非事实来源」设计目标；在线扇出在 Redis 停机期间暂停、恢复后 2 秒内自愈。生产建议：路由查询可增加本地缓存兜底或返回离线语义后补同步提示，并接入 Redis Sentinel/Cluster 高可用。
3. Kafka 单 broker 停机期间主链路零阻塞，在线直推独立运行，Kafka 事件内存缓冲恢复后 0 投递失败；fanout 消费监督重试避免了消费循环一次断开拖垮进程。
4. MySQL 实例恢复后连接池约 3 秒自动恢复满额吞吐，无脏数据无重复消息。生产主从切换仍需多节点拓扑复测。
5. 网络分区恢复后约 6 秒全量自动重连。本次演练还顺带验证了 P13 修复的 `app.Run` 停机预算与 `Consumer.Close` 限时关闭在多轮正常收尾中的稳定表现（所有保留运行到最后的进程均能优雅停机）。

---

## 补充演练：多节点真实切换拓扑（补做原单节点无法覆盖的三项）

前 6 项演练在本报告开头记录时使用的是 dev 默认单节点中间件，因此当时以「实例停止→恢复」替代了多节点切换，并在上文「拓扑限制声明」中做了说明（保留原始声明以便追溯）。随后补起**隔离的多节点 Docker 拓扑**重新实测这三项真实切换：全部使用临时独立 Docker 网络与独立主机端口、真实编译的当前代码 `imserver`（`--roles=logic,gateway`）与真实 `imcli` WS 客户端，演练结束后自动清理所有临时容器和网络，不影响 dev 四件套。

### 补充演练 7：Kafka 3-broker KRaft 多副本 Leader 切换（RF=3）

- **拓扑**：3 个 `apache/kafka:3.9.1` 容器组成独立 KRaft 集群（节点 1/2/3，独立 `CLUSTER_ID`）。内部 broker 互通用 `INTERNAL` 监听（`:29092`），宿主客户端通过各 broker 独立映射端口连接 `PLAINTEXT` 监听（避免广播 `127.0.0.1` 误解析到容器内网）。Topic `im.channel.events`、`im.user.events` 预建为 **6 分区、副本因子 RF=3、`min.insync.replicas=2`**，`offsets` 与事务内部 topic 亦 RF=3 / min ISR 2。压测用独立 `fanout_group`，避免与 dev 消费组抢消息。
- **负载**：4 个客户端各自向其单聊会话持续发消息（约 130 msg/s 稳态）。
- **故障注入与实测结果**：
  - 先用 `--describe` 解析 `im.channel.events` 各分区 Leader，挑选持有 **2 个 Leader 分区**的 **broker 3** 执行 **`docker kill` 硬杀**（非优雅停机）。
  - **Leader 重选**：新集群下 KRaft 控制器与分区完成重新选主，所有 6 个分区的 Leader 均恢复为有效存活节点（不再指向 3）耗时 **10.92s**（与默认 broker session/controller 探测周期一致）。
  - **故障期间业务连续性与零丢失**：
    - 故障观察窗口 15s 内，客户端收到 **1,897 个消息发送 ACK**（约 **126.5 msg/s**，与基线 **130.8 msg/s** 基本持平）；
    - **全程发送错误数 `sendErrorsTotal = 0`**（基线、杀 broker 瞬间、故障保持期均未出现发送失败——RF=3 在损失 1 副本后剩余 2 副本仍满足 `min.insync.replicas=2`）；
    - `imserver` 进程在故障期间保持存活，WS `/healthz` 返回 200（未触发 Fatal 重启，Kafka 监督重连机制亦未遇到断流）。
  - **副本恢复**：随后 `docker start` 重启 broker 3，轮询 `--describe` 确认 **全部 6 个分区的 ISR 集合重新恢复为 3 个副本**（故障节点追平落后日志并回到 ISR）。
- **结果 JSON**：`leaderRecoverSec=10.92, baselineAckPerSec=130.8, outage15sAcks=1897, sendErrorsTotal=0, isrBackTo3AfterRestart=true`。

### 补充演练 8：Redis 主从切换（杀 Master → 提升 Replica）

- **拓扑**：同一独立 Docker 网络中的 2 个 `redis:8.6-alpine`（主 `appendonly yes` + `appendfsync everysec` + `noeviction`，从配置 `--replicaof`）。客户端 `imserver` 的 `redis.addr` 指向一个可控 TCP 代理（扮演 VIP/代理服务发现地址角色）。
  - **架构边界如实说明**：项目当前 `newRedisClient` 为单地址/Cluster 地址客户端，未内置 Redis Sentinel 自动主节点发现；本演练的 TCP 代理模拟了生产常见的「代理/VIP 随主切换指向新主」入口（切换瞬间主动断开旧代理连接促使客户端连接池立即重连）。若生产不使用代理/VIP 而采用纯 Redis Sentinel，客户端侧需接入 Sentinel 发现模式，这一点已在代码审查中记录。
- **前置校验**：确认主从复制链路 `master_link_status:up`，主库 `DBSIZE` 在从库同步可见（切换前从库 `DBSIZE=8` 个路由/状态 key）；另外写入标记 key `ha_sync_marker=replicated-value` 并用 `WAIT 1 3000` 确认已同步到从库。切换前 4 对在线客户端各发送 10 条消息全部成功。
- **故障注入与实测结果**：
  - 对主库容器执行 **`docker kill`**，随后在从库执行 **`REPLICAOF NO ONE`** 提升为独立主库，`INFO replication` 确认 `role:master`；
  - 从库读取标记 key 仍为 `replicated-value`（**已同步数据零丢失**），路由/状态数据仍在从库可被查用；
  - 将 TCP 代理目标切换到新主并关闭旧连接，测量从切换代理开始到 **4 个在线客户端全部恢复发送成功**的耗时：**23.9 ms**（客户端无需断开 WS 重登，直接在新 Redis 上完成路由/限流访问）；
  - 随后的**严格无重试发送阶段**：4 个客户端每人再连续发 20 条共 **80 条全部一次发送成功、零重试**。

### 补充演练 9：MySQL GTID 主从切换（杀 Primary → 提升 Replica）

- **拓扑**：同一独立 Docker 网络中的 2 个 `mysql:8.4` 容器（均开启 `gtid_mode=ON`、`enforce_gtid_consistency=ON`、ROW binlog、`server-id=11/12`）。主库正常初始化 `im` 库和 `im` 用户；**从库容器只传 `MYSQL_ROOT_PASSWORD`，不预建 `im` 用户与库**（否则从库初始化自建用户后回放主库 binlog 的 `CREATE USER` 会报 1396 错误导致 SQL applier 停住——这是首跑复现并修掉的 MySQL 官方镜像初始化坑）。客户端 `imserver` 的 MySQL DSN 指向可控 TCP 代理（模拟 MySQL Router/ProxySQL/VIP 统一入口角色；切换时关闭旧代理连接促使 `database/sql` 连接池立刻重连新主）。
- **前置校验**：IO 线程 `SERVICE_STATE=ON` 且 4 个 SQL worker 全部 `ON`；通过代理对 M1 执行 `--migrate=up` 迁移，确认 13 张表结构全部由 binlog 同步到 S1。4 个在线客户端发送 **120 条**预切换消息全部 ACK，轮询 S1 表确认 **120/120 全部复制到位**（切换前从库零落后，具备 RPO=0 条件）。
- **故障注入与实测结果**：
  - 对 M1 执行 **`docker kill`** 硬杀主库；
  - 在 S1 执行 `STOP REPLICA; RESET REPLICA ALL; SET GLOBAL super_read_only=OFF; SET GLOBAL read_only=OFF;` 完成提升，确认两个 read_only 标志均为 `0`；
  - 切换 TCP 代理指向 S1（关闭旧连接），保持原有 WS 长连接（**WS 连接不断开，只换后端数据库**）继续发送编号消息（同一 `client_msg_id` 幂等重试策略）。
- **实测数据与核验**：
  - 代理切换完成后首条切换后消息拿到服务端 ACK 的时延：**16.2 ms**（`firstPostAckAfterSwitchMs=16.207`）；
  - 切换后 4 个客户端共 **80 条** `post` 消息全部成功 ACK 并持久化到新主 S1；
  - 在新主 S1 上直接查库核验：切换前 120 条消息仍为 **120** 条（**主库已提交数据零丢失**）、切换后 80 条恰好 **80** 条、全测试前缀 `client_msg_id` 分组 `HAVING COUNT(*)>1` 重复组数为 **0**、4 个会话的 `MAX(seq)` 全部超过切换前最大值（seq 分配器在切主后延续正常、无回退或冲突）；
  - 严格无重试阶段再发 40 条（每人 10 条）**40/40 全部一次成功**。
- **范围说明**：本演练验证的是应用层对「代理/VIP 入口指向新主」的数据库切换容忍与数据一致性；未使用 MHA/Orchestrator 或云 RDS 自动故障转移控制器（生产可用该类编排器自动完成探测主库死亡与切 VIP 动作，应用侧行为与本演练等价）。

### 三项补充演练总结

Kafka 多副本 Leader 切换、Redis 主从提升切换、MySQL GTID 主从提升切换三项真实多节点切换均已在隔离多容器拓扑下实测通过，无数据丢失、无重复入库、服务进程稳定存活。所有临时容器、网络与 TCP 代理进程均已清理，dev 四件套全程未受影响。
