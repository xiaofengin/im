# IM 值班手册（Runbook）

适用对象：值班 SRE / 后端值班同学。告警规则文件位于 `deploy/dev/prometheus/rules/im-alerts.yml`（JSON 格式的 YAML 1.2 文件，Prometheus 直接加载），Grafana 大盘位于 `deploy/grafana/im-overview.json`（uid `im-overview`）。

## 0. 速查拓扑与常用入口

| 组件 | 默认端口 / 地址 | 说明 |
| --- | --- | --- |
| Gateway WS | `8080`（可配 `gateway.addr`） | 客户端 WebSocket 接入，路径 `/ws`，子协议 `im.v1` |
| Logic | 无直接对外 HTTP，消费 Kafka + 写 MySQL/Redis | 请求分发、消息落库、seq 分配、在线扇出 |
| Push | 消费 `im-push` / `im-push-user` 组 | 离线推送 APNs/FCM/国内六厂商 |
| API（REST） | `8081`（`api.addr`） | HMAC 管理接口 `/api/v1/*` + 用户 JWT 文件/指标接口 |
| Prometheus `/metrics` | `9090`（`metrics.addr`） | 指标端点 |
| 回环 pprof（默认关闭） | 环境变量 `IM_PPROF_ADDR=127.0.0.1:16060` | 显式开启后才监听，避免生产暴露 pprof |
| 本地中间件 | MySQL `3306`、Redis `6379`、Kafka `9092`、etcd `2379` | `deploy/dev/docker-compose.yml` |

通用工具准备：

```bash
export PATH="$HOME/go/bin:$PATH"
# 本机二进制部署：编译服务端与 CLI
go build -o /tmp/imserver ./server/cmd/imserver
# Kubernetes 形态
kubectl -n im get pods -l app=imserver
kubectl -n im logs deploy/im-logic --since=10m --tail=500
```

开启临时 pprof（不影响业务，抓完建议关闭）：

```bash
IM_PPROF_ADDR=127.0.0.1:16060 /path/to/imserver -config /path/to/config.json &
go tool pprof -top http://127.0.0.1:16060/debug/pprof/goroutine?debug=1
go tool pprof -top http://127.0.0.1:16060/debug/pprof/profile?seconds=30
```

通用中间件健康速查：

```bash
docker exec im-mysql mysql -uim -pim123456 -e 'SHOW GLOBAL STATUS LIKE "Threads_running"; SHOW FULL PROCESSLIST;' im
docker exec im-redis redis-cli PING
docker exec im-redis redis-cli INFO stats | grep -E 'rejected_connections|evicted_keys|instantaneous_ops_per_sec'
docker exec im-redis redis-cli SLOWLOG GET 20
docker exec im-kafka /opt/kafka/bin/kafka-consumer-groups.sh --bootstrap-server localhost:9092 --list
curl -s http://127.0.0.1:9090/metrics | grep -E '^im_(connections_active|kafka_consumer_lag|logic_requests_total|db_pool_in_use)'
```

---

## 1. 可用性告警

<a id="imserverdown"></a>
### ImServerDown（critical）

- **现象判断**：`up{job="imserver"} == 0` 持续 1m。Prometheus 抓不到实例，可能进程退出、容器重启中、宿主机断网或 9090 端口被改。
- **排查**：
  - 容器/单机：`docker ps -a --filter name=imserver`、`docker logs --tail 200 imserver`；`ps aux | grep imserver`；`journalctl -u imserver -n 200`。
  - K8s：`kubectl -n im get pods -o wide`、`kubectl -n im describe pod <pod>` 查看 LastState / OOMKilled / CrashLoopBackOff；`kubectl -n im logs <pod> --previous`。
  - 检查退出前日志关键字：`优雅退出超时`、`fatal`、`panic`、`Kafka`、`bind: address already in use`、OOM（`dmesg -T | grep -i oom`）。
- **处置**：
  - OOM 被杀：临时调大容器/pod memory limit 或 `GOMEMLIMIT`，并核查在线连接数是否超出单实例容量。
  - 崩溃重启循环：若是刚发布的新版本导致，立即执行回滚（见 §4 回滚 SOP），不要反复手动重启硬扛。
  - 单实例非容器部署：确认配置无误后 `systemctl restart imserver` 或重新拉起进程；网关角色恢复后观察 `im_connections_active` 是否回升。

<a id="imconnectionsdrop"></a>
### ImConnectionsDrop（critical，连接数骤降 > 10%）

- **现象判断**：某网关实例在线连接数 5 分钟均值低于过去 30 分钟均值的 90%（基线 >100 连接）。
- **排查**：
  1. 先看是单实例掉还是全集群掉：Grafana「在线连接数」面板看 `sum(im_connections_active)` 与实例分布。
  2. 查关闭码分布：`sum by (code) (rate(im_conn_close_total[5m]))`。重点关注 `4010`（准入限流）、`4011`（服务端主动排干/滚动重启）、`4002/4003`（多端互踢/token 失效）、`1001`（对端主动关闭）。
  3. 查准入与握手：`rate(im_handshake_total[5m])`、`rate(im_admit_rejected_total[5m])`。若握手速率顶在 `handshake_rate` 上限且 4010 激增，说明重连风暴被准入限速（属保护生效，但容量不足）。
  4. 查网关到 Redis 路由注册告警日志（`注册路由失败`）、Redis 延迟（`redis-cli --latency`）与 Logic fanout 是否正常（`im_send_msg_total`）。
  5. 检查 Nginx/SLB：确认 Nginx `proxy_read_timeout` 大于客户端心跳间隔（建议 ≥120s），上游健康检查未把节点摘除。
- **处置**：
  - 单实例异常：将流量从该实例摘流（Nginx upstream 权重调 0 或摘除 pod），观察其他实例承接；重启异常网关（先 drain，见 §3）。
  - 全网准入打满（4010 多）：确认 `gateway.admit.handshake_rate` 与 `retry_after` 配置合理，临时把 `handshake_rate` 上调 30%–50%（热更新或滚动重启），切勿一次性放无限流引发 MySQL AUTH 风暴。
  - 若为 4011 集中出现且非人为发布，排查是否有脚本/定时任务误发 SIGTERM。

---

## 2. Logic 与时延告警

<a id="immsglatencyhigh"></a>
### ImMessageLatencyP99High（warning，消息延迟 P99 > 1s）

- **现象判断**：SDK 上报端到端延迟 P99 > 1s 持续 5m，且样本速率 > 1/s。先区分是**全部平台都慢**还是**某单一平台（如弱网地区某运营商）慢**。
- **排查**：
  - 看 Grafana「SDK 上报质量」按 `platform` 拆分的 P95/P99；若只有单平台慢且 Logic P99 正常，多为终端网络/下行弱网。
  - 对比「Logic 处理延迟 P99」与「Logic 处理延迟 P95」：Logic 也慢 → 走 `ImLogicLatencyP99High` 流程查 DB。
  - 查网关写队列：`histogram_quantile(0.95, sum by (le)(rate(im_send_queue_length_bucket[5m])))` 是否接近上限、慢消费者速率是否同步升高。
  - 查扇出积压：普通在线直推不走 Kafka 中转，若只有**群聊**慢而单聊正常，看热群 seq 行锁竞争（`SELECT * FROM performance_schema.data_locks` 或 `SHOW ENGINE INNODB STATUS\G`）。
- **处置**：
  - 网关写队列堆积且集中在个别大群：临时限制群消息发送频率或拆群；确认客户端读循环未卡死。
  - Logic/DB 慢：按下方 DB 池与慢查询步骤处理；必要时横向扩容 Logic 实例（K8s `kubectl -n im scale deploy/im-logic --replicas=N`）。
  - 弱网导致的个别平台尾延迟：确认 `im_sdk_ack_timeouts_total` 与重连率未同步飙升，加强观察即可，无需重启服务。

<a id="imlogiclatencyp99high"></a>
### ImLogicLatencyP99High（warning）

- **现象判断**：Logic 内部请求 P99 > 1s 持续 5m。
- **排查**：
  - `sum by (role)(im_db_pool_in_use) / im_db_pool_max_open` 是否 > 0.9，`rate(im_db_pool_wait_seconds_total[5m])` 是否增长。
  - MySQL 当前运行线程与锁等待：`SHOW FULL PROCESSLIST`（找长时间 `Sending data`/`updating`/`Waiting for row lock` 的 SQL）；`SELECT * FROM sys.innodb_lock_waits\G`（需 sys 库）。
  - 检查是否热点群 `channels` 行锁（P13-3 压测已验证热群 seq 分配串行化）。
  - 开 `IM_PPROF_ADDR` 抓 30s CPU profile 与 goroutine dump，看 goroutine 是否大量阻塞在 `database/sql.(*DB).conn`。
- **处置**：
  - 连接池打满且 MySQL `Threads_running` 不高（连接数不够）：调大 `mysql.max_open_conns`（注意总和 ≤ MySQL `max_connections` 的 80%）并滚动重启 Logic。
  - MySQL 本身 CPU 高 / 慢查询多：优先杀掉异常大查询（`KILL <id>` 仅限明确离线/重跑任务）、开启慢日志定位 SQL；确认是否 `interpolate_params` 已开启。
  - 单热群行锁：临时在客户端/服务端侧对热群发送做限流削峰（避免硬写打挂整库事务队列）。

<a id="imlogicerrorratehigh"></a>
### ImLogicErrorRateHigh（critical，错误率 > 1%）

- **现象判断**：`im_logic_requests_total{result="error"}` 占比 > 1% 且 QPS > 10/s 持续 5m。注意业务拒绝（如无权限、被禁言等以 `biz_error_codes` 区分）与内部处理错误 `result="error"` 的口径——本指标统计的是服务端返回内部错误。
- **排查**：
  - 按 cmd 定位：`topk(5, sum by (cmd, result)(rate(im_logic_requests_total[5m])))`。`cmd=101` 是 `SEND_MSG`，`300–304` 是同步拉取类。
  - 立即检索 Logic 错误日志（近 5 分钟 `ERROR` 级别），看错误是否集中在 MySQL（连接拒绝/超时/死锁 `Deadlock found`）、Redis（`i/o timeout`）、Kafka（`broker not available`）或对象存储 S3。
  - 检查依赖容器健康：`docker ps --format '{{.Names}} {{.Status}}'`；`docker exec im-mysql mysqladmin -uroot -proot123456 ping`。
- **处置**：
  - MySQL 连接耗尽/重启：优先恢复 MySQL，确认连接池上限不超 MySQL `max_connections`；Logic 有重连机制，依赖恢复后通常无需重启 Logic（参考 P13-5 演练：MySQL 恢复后约 3s 自动恢复）。
  - Kafka 异常：fanout worker 已有 `runFanoutSupervised` 自动退避重启，不要手动重启整个 Logic pod；检查 broker 是否宕机并拉起。
  - Redis 异常：限流/路由走 fail-open，在线直推在 Redis 恢复后约 2s 自动恢复（P13-5 实测），重点恢复 Redis 进程而非重启 IM。

---

## 3. 存储、Kafka 与网关负载告警

<a id="imkafkalaggrowing"></a>
### ImKafkaLagGrowing（warning，Kafka lag 持续增长）

- **现象判断**：消费组 lag > 5000 且线性趋势预测半小时后 > 20000，持续 15m。先看是哪个 `group`：
  - `im-fanout-worker`：影响在线扇出分发（群消息广播到网关节点）。
  - `im-webhook` / `im-webhook-user`：影响消息回调。
  - `im-push` / `im-push-user`：影响离线推送及时性（会导致「离线很久才收到通知」）。
- **排查**：
  - `docker exec im-kafka /opt/kafka/bin/kafka-consumer-groups.sh --bootstrap-server localhost:9092 --describe --group <group>` 查看每分区 `CURRENT-OFFSET` / `LOG-END-OFFSET` / `LAG` 与成员数。
  - 看对应角色日志是否有持续消费报错导致退出重平衡（`rebalance`、`consumer error`、`commit failed`）。
  - 若 lag 集中在**某一个分区**，检查 key 热点（某超大群集中扇出）；若全部组都 lag 且磁盘 IO 高，查 Kafka 磁盘吞吐与保留策略。
- **处置**：
  - `im-fanout-worker` 消费慢：扩容 Logic 实例数（消费组内并行度受 topic 分区数上限约束，若实例数 ≥ 分区数则扩实例无收益，需加 topic 分区或提升单实例消费能力）。
  - 消费报错重启：先修复报错根因（如反序列化失败 poison message、下游 MySQL 超时）。**切勿在原因未明时直接重置消费组 offset 到 latest**，否则会丢在线扇出/离线推送；确需跳过脏消息时先记录起止 offset 再定点跳过。
  - 重启顺序：先恢复依赖（MySQL/Kafka），再重启积压角色的实例（一次一个，留出重平衡时间）。

<a id="imdbpoolsaturated"></a>
### ImDBPoolSaturated（warning，连接池 > 90%）

- **排查**：看 `role` 标签（`logic` 或 `push`）定位角色；对照 MySQL 全局连接：`SHOW GLOBAL STATUS LIKE 'Threads_connected'`、`SHOW VARIABLES LIKE 'max_connections'`。同时查 `rate(im_db_pool_wait_count_total[5m])` 是否持续上升。
- **处置**：确认 MySQL 端有余量后提高该角色 `mysql.max_open_conns`（全角色 `max_open_conns` 之和建议 ≤ `max_connections * 0.8`）；若连接数并未打满但等待上涨，说明事务持有时间过长，按 `ImLogicLatencyP99High` 查慢事务。

<a id="imjanitorerrors"></a>
### ImJanitorErrors（warning，janitor 报错）

- **排查**：在 janitor 日志搜 `retention` / `janitor` 关键字。常见原因：① 分布式锁 etcd 租约中断或会话超时；② 批量删除 SQL 锁等待超时；③ S3/MinIO 生命周期规则写入失败；④ 配置热更新后 `retention` 参数非法。
- **处置**：janitor 已实现断点续跑（`janitor_progress` 表保存 JSON 游标）与 5 分钟后基于断点重试，**单轮失败不丢进度、不会从头重删**。确认 MySQL/etcd 健康后，下一调度周期会自动续跑；也可手动触发一次角色重启立即重试（不影响在线消息收发）。若持续失败伴随 `etcd` 告警，检查 `im-etcd` 容器状态与磁盘空间。

<a id="imslowconsumerspike"></a>
### ImSlowConsumerSpike（warning，慢消费者断开 > 10/s）

- **现象判断**：`im_slow_consumer_total` 速率 > 10/s 持续 5m，同时客户端可能反馈「消息被踢下线后自动重连」。
- **排查**：查写队列长度 P95（`im_send_queue_length_bucket`）与单群成员规模；确认是否为个别热点超大群在突发广播，或某客户端版本在后台冻结未读 socket 导致 TCP 窗口关闭（对端零窗口）。
- **处置**：若是群广播洪峰，引导业务侧对超大群开启合并/降频推送；若是某版本客户端后台 socket 冻结，推动客户端修复并在网关侧确认 `write_timeout` 与慢消费者断开阈值配置符合预期（网关主动断开慢连接属于防雪崩保护，不应直接调大无限队列）。

<a id="imadmitrejectedhigh"></a>
### ImAdmitRejectedHigh（warning，4010 拒绝 > 100/s）

- **排查**：看 `im_handshake_total` 速率是否同步冲高，查 Nginx/入口是否有外部 IP 批量建连（安全攻击 vs 真实客户端集体重连）。若是攻击，源 IP 是否集中。
- **处置**：真实重连风暴（如机房网络抖动恢复）→ 客户端已实现 `retry_after` 退避（P13-4 验证），只要服务端 RSS 稳定、CPU 正常即可让其自然恢复，必要时临时调高 `handshake_rate` 20%–30% 加快恢复；恶意握手洪水 → 在 Nginx / 安全组 / WAF 层面对异常源 IP 限流或封禁（Nginx `limit_req` 配置示例见 `deploy/single/nginx/nginx.conf`）。

---

## 4. 离线推送告警

<a id="impushsuccessratelow"></a>
### ImPushSuccessRateLow（warning，推送成功率 < 95%）

- **现象判断**：`im_push_total{result="success"} / im_push_total` 5 分钟速率 < 95% 持续 10m（要求推送总量 > 0.2/s）。
- **排查**（务必先拆分 `result` 与 `provider`）：
  - `sum by (provider, result)(rate(im_push_total[5m]))`：
    - 若 `invalid_token` 占比高（如老版本卸载重装、token 过期）：属正常清理，410/`Unregistered` 会由服务端自动清空 `push_token`（P9-8 验证），不是通道故障。
    - 若 `failed` 集中出现在某一个 `provider`：查该厂商通道。`apns` 检查 JWT `kid/team_id` 证书是否过期（APNs 报 `ExpiredProviderToken` 会自动重签一次）、沙盒/生产环境（`production` 配置）是否与客户端包环境一致；`fcm` 检查 OAuth Service Account 私钥/项目 ID、配额 429；国内厂商检查 `app_secret`、IP 白名单、`category` IM 分类配额与频控码。
  - 看推送耗时 P95（`im_push_duration_seconds`）与 `im_push_retries_total` 是否同步上涨 → 外部厂商网关网络不通或响应慢。
  - 看 push 消费组 lag（`im_kafka_consumer_lag{group="im-push"}`）是否积压：若 lag 大而成功率正常，是消费速度问题而非厂商投递失败。
- **处置**：
  - 单厂商故障（如 APNs 网关 503 持续）：服务端已有指数退避重试（`push.max_retries`）与 `collapse-id` 折叠，避免无效重复补推造成二次轰炸；临时关闭故障通道配置并滚动重启 push 角色可将负载切走，待厂商恢复后重新开启。
  - 凭据过期：更新 `push.*` 证书/密钥配置后重启 push 角色生效（重启前注意 `Merger.Close` 会冲刷窗口内合并通知，不会丢在途合并项）。

---

## 5. 运维操作标准流程（SOP）

### 5.1 优雅下线 / 滚动重启顺序

1. **顺序原则**：扩容/重启时先保证 Logic 消费能力充足，再动 Gateway；回滚时先回滚 Gateway/接入层还是 Logic 取决于变更兼容性——proto 向后兼容变更下先回滚问题角色即可。单机多角色合一进程时按单进程处理。
2. **Gateway 优雅下线**：发送 `SIGTERM`（不要 `kill -9`）。网关 drainer 会向连接下发关闭码 `4011`（携带 `spread` 秒随机散布）并分批关闭连接，客户端 SDK / 压测客户端收到 4011 按随机退避重连，避免同一毫秒重连洪峰（P13-4 已验证）。
   - K8s：确认 `terminationGracePeriodSeconds` ≥ 服务端 `shutdown_timeout` + `role_stop_timeout`（Helm Chart 默认已对齐），`preStop` sleep 留出 Service Endpoints 摘除传播时间。
   - 单机 systemd / 脚本：`kill -TERM <pid>`，等待进程自行退出（正常几秒至十几秒），超过预算不要慌——`app.Run` 停机预算与 `main.go` 兜底 timer 只在收到停机信号后计时，不会提前自杀。
3. **Logic 优雅下线**：`SIGTERM` 后 Kafka consumer 关闭最多等待 3s，fanout worker 监督循环随 `lifeCtx` 取消退出。瞬间未消费完的请求可能由客户端 `client_msg_id` 幂等重试重发，**绝不丢消息也不会重复入库**（P13-10 滚动演练验证）。

### 5.2 扩容参考

- **Gateway**：在线连接逼近单机容量（经验参考 8C16G 约 5–10 万长连接，视消息速率与 GC 参数调整）或 RSS 超过 limit 70% 时扩副本。注意 macOS 本机文件句柄/临时端口限制不适用于 Linux 生产机。
- **Logic**：CPU 持续 > 60% 或 fanout lag 增长时扩副本；同时确认 MySQL `max_connections` 能容纳新增连接池。
- **Push**：按离线推送积压 lag 扩容，但各厂商通道受厂商侧 QPS/分类配额限制，盲目扩 push 副本只会增加 429，应先排查单通道瓶颈与本地令牌桶 `rate_per_sec` 配置。

### 5.3 回滚 SOP

1. **确认回滚目标版本**：保留上一个稳定版本二进制 / 镜像 tag（升级脚本 `upgrade.sh` 默认保留上一版本备份目录与数据库备份路径）。
2. **数据库变更检查**：确认新版本是否执行过破坏性 DDL（本项目迁移默认向后兼容；若新版本含不可逆迁移，回滚代码后需按备份恢复评估数据影响，见 `deploy/single/scripts/restore.sh`）。
3. **执行回滚**：
   - 单机：`sudo /opt/im/scripts/upgrade.sh --rollback`（或运行 `restore.sh` 恢复备份包并切回旧二进制软链，再逐个重启服务并过健康门禁）。
   - K8s / Helm：`helm rollback imserver <PREV_REVISION> -n im --wait --timeout 5m`，或 `kubectl -n im rollout undo deployment/im-gateway`（按角色分别回滚）。
4. **回滚后验证清单**（全部通过才算回滚完成）：
   - 所有 pod/进程 Ready，`/healthz` 与 `/metrics` 200，`up{job="imserver"} == 1`。
   - 用测试账号走一遍「登录鉴权 → 发单聊/群聊消息收到 ACK → 对端在线实时收到 → 断开后重连离线同步 301 拉到同一消息（无重复 seq、无空洞）」。
   - 观察 15–30 分钟 `ImServerDown`、`ImConnectionsDrop`、`ImLogicErrorRateHigh` 无触发，P99 延迟与错误率回落基线。
   - 把回滚原因、影响时间窗、关键指标截图与后续改进项记录到故障复盘文档。
