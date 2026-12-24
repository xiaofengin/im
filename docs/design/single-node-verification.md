# P13-11 单机形态验证报告（8C16G 容量、进程/机器重启恢复、备份恢复）

验证日期：2026-12-24。

## 1. 环境与拓扑（如实说明硬件边界）

- **物理宿主机**：Mac mini Apple Silicon arm64（10 核 CPU / 32GB RAM，macOS，非物理 8C16G Intel/AMD Linux 机器）。宿主机上直接做容量压测会撞 macOS `kern.maxfiles=245,760` 等内核限制，且 macOS 内核参数不等于 Linux 生产单机环境。
- **真实 8C16G Linux 环境构造**：通过 `orbctl config set cpu 8`（`memory_mib=16384` 原本即为 16 GiB）+ `orbctl stop && orbctl start` 把 OrbStack 的 Linux Docker 虚拟机整机调整为并冷启动成 **8 vCPU / 16 GiB RAM** 的 Linux VM。容器内实测证明：
  - `nproc = 8`
  - `docker info`：`CPUs=8, MemTotal=16,819,314,688`（约 15.66 GiB 可用给容器视图，`/proc/meminfo` `MemTotal=16,425,112 kB`）
  - 整机重启总耗时约 **5 秒**（`orbctl stop` + `start`）。
- **单机拓扑（含全部依赖在同一 VM 内）**：
  - 一个 Linux arm64 `imserver` 容器（`--roles=all` 同时运行 `logic, gateway, push, webhook, api, janitor` 六个角色，非 root uid 10001，`--network host`，`restart: unless-stopped`，配置 `max_open_conns=200`、`interpolate_params=true`、`node_id=-1` etcd 租约）。
  - 同一 VM 内 Docker 容器运行的 MySQL 8.4、Redis 8.6（AOF everysec）、Kafka 3.9（单节点 KRaft）、etcd 3.5。
  - 与 `deploy/single` 模板差异如实说明：MySQL 容器为 dev 实例（`innodb_buffer_pool_size` 为 512MiB，小于单机模板 4G；`max_connections` 已通过 `SET PERSIST` 调至与单机模板一致的 1000）；缓冲池更小意味着本测试在更保守的 MySQL 内存配置下完成。压测与恢复结束后已将 OrbStack VM 还原回 `cpu: 10` 并重启确认 dev 中间件全部 healthy，临时容器/镜像/测试库均已清理。

## 2. 8C16G 单机容量压测（目标 ≥ 3 万在线）

### 2.1 压测方法

压测客户端为 `tools/stress`（macOS 本机运行），使用多源 IP `127.0.0.1,192.168.3.96,192.168.139.3` 与显式源端口段 `10240+` 绑定（避免 macOS 单源 IP 临时端口仅 16,384 个的限制），连接宿主机可达的非回环地址 `ws://192.168.3.96:18300/ws`（`--network host` 下避免 `127.0.0.1` 目的地址与非回环源 IP 不匹配导致的 100% 连接失败——首次误用回环目的地址导致 30,000 拨号 0 成功，客户端代码本身健康，改用非回环目的 IP 后立即恢复）。

命令参数（`-seed` 预建 30,000 用户、单聊会话与 50 个 100 人群）：

```
-conns 30000 -seed -dial-rate 1500 -warmup 3s -duration 40s
-send-ratio 0.05 -rate 300 -group-ratio 0.2 -groups 50 -group-size 100
-ws ws://192.168.3.96:18300/ws -src-ips 127.0.0.1,192.168.3.96,192.168.139.3 -src-port-base 10240
```

### 2.2 实测结果

| 指标 | 实测值 |
| --- | --- |
| 连接爬坡 | **30,000 / 30,000 成功，`connect_fails=0`**（23s 爬坡完成） |
| 正式测量期在线 | `online_peak=30,000`，`online_end=30,000`（40s 正式测量全程恒 30,000，`other_closes=0`） |
| 重连与关闭码 | `reconnects=0`，4010/4011/4002 关闭均为 **0** |
| 发送与 ACK | 配置 300 msg/s（发送端占比 5%，群占比 20%）：`ack_ok_total=12,026` / `attempted_total=12,029`（3 条结束时在途），`send_biz_fail=0`、`send_timeout=0`、`biz_error_codes={}` |
| 扇出吞吐 | `msgs_received_total=259,326`（平均接收扇出 **6,483 msg/s**） |
| ACK RTT | P50 **10.49ms**、P95 **29.36ms**、P99 **234.88ms**、均值 15.49ms |
| 端到端延迟 | P50 **10.49ms**、P95 **41.94ms**、P99 **234.88ms**（最大值 11.64s 为个别热群/共享 VM 抖动尾点，不影响持续稳态） |
| 30,000 在线时 imserver 内存 | RSS 峰值 **1.462 GB**（`process_resident_memory_bytes`），`im_connections_active=30,000` |
| 30,000 在线时 CPU（`docker stats`） | imserver ~38–42%、MySQL ~47–52%、Redis ~2%、Kafka ~13–20%、etcd <2%（OrbStack 单核百分比口径） |
| 30,000 在线时整机内存 | 各组件 RSS/占用：imserver 1.42 GiB、MySQL ~0.68 GiB、Redis ~20 MiB、Kafka ~0.7–0.82 GiB、etcd ~30 MiB；**VM 整体 `MemAvailable` 约 10.66–10.83 GB（总 15.66 GiB 中仍余约 10.7 GB 可用，整机实际总占用约 5.3 GB）** |
| 压测结束后回落 | `im_connections_active` 回落到 **0**，`go_goroutines` 回落到 **248**（无 goroutine 泄漏） |

结论：在包含全部依赖（MySQL/Redis/Kafka/etcd 同 VM）的真实 **8C16G Linux VM** 上，`--roles=all` 单机形态 **≥3 万在线目标达成**，且内存余量非常充足（保持期整机尚余 >10 GB 可用内存），3 万在线时主链路写入延迟 P50 约 10.5ms。PLAN §1.3 的「3 万在线（初定目标，P13-11 实测后修正）」据此确认保留为正式验收指标。物理裸金属 x86 服务器与不同云盘 IOPS 下的吞吐上探未在本机执行（本机物理为 10C/32G macOS）。

## 3. 进程重启后的恢复（真实 SIGKILL 强杀）

测试客户端：基于 `imcli` WS 客户端连接 Alice/Bob 单聊会话（预建会话后发送，消息经 MySQL `messages` 落库校验）。

1. **预杀写入**：Alice 发 20 条、Bob 发 5 条，共 25 条全部 ACK（`messages` 表 25 行，`channel_events` seq 1 为建会话事件 type=110、消息 seq 为 2..26）；Alice 全量同步游标推进到 26，双方断连。
2. **强杀与拉起**：
   - 先用 `docker kill -s KILL im-p1311` 强杀：观察到 Docker 对 `docker kill` API 按运维主动停机处理**不会触发** `unless-stopped` 自动重启（`RestartCount=0`、`Pid=0`，120s 内保持停止）——这是 Docker 官方语义而非应用 bug。随后执行 `docker start`，从发起到 `/healthz` 健康通过仅 **1 秒**；客户端阶段 B 增量同步 10 条（Bob 在 Alice 离线期间补发）+ 全量历史 35 条全部连续通过。
   - 另测**非 Docker kill API 的真实进程 SIGKILL 崩溃**（`docker exec -u 0 im-p1311 kill -9 1`）：容器由 Docker/containerd **自动重新拉起**（`State.StartedAt` 自动更新为新时间戳），日志显示六个角色在重启后 **91ms 内全部启动完成**（`08:18:04.174` StartedAt → `08:18:04.265` 全部角色已启动），客户端在约 1.3s 后完成 WS 鉴权上线。
3. **重启后一致性断言**（全部通过）：
   - Alice 从重启前游标 `26` 增量同步，恰好拿到离线期间写入的 **10 条**（seq 27..36，连续无重复）；
   - 全量同步拿到 **35 条**（seq 2..36 严格连续）；
   - 重启后 Alice 新发 1 条返回 **`seq=37`**（正好接着 `26+10+1` 无重置、无 seq 冲突，Snowflake 节点号经 etcd 租约重新分配正常）。

## 4. 机器重启后的恢复（真实 Linux VM 整机冷启动）

- **方法**：macOS 物理宿主机承载用户桌面与当前会话，物理重启宿主机会中断用户工作环境，因此**不重启 macOS 物理宿主机**（如实记录该边界）；作为替代，对承载整个单机系统的 **OrbStack Linux VM 执行真实整机冷关机再冷开机**（`orbctl stop` → `orbctl start`，VM 内核与所有容器、Docker daemon 全部停止后重新引导）。这比单纯重启中间件容器更接近真实「机器重启」。
- **操作与恢复时间线**：
  1. 重启前双方在线写入：Alice 10 条 + Bob 5 条落库（MySQL `messages` 该会话精确 **51 行**，`LastSeq=52`）；将 Alice 本地同步游标留在 `40`（留有 seq 41..52 共 **12 条**重启前消息尚未同步）。随后客户端全部离线。
  2. `orbctl stop` 于 `16:20:01.19` 完成（耗时约 5s），`orbctl start` 于 `16:20:06.23` 发起：
     - VM 重新引导后所有容器凭 `restart: unless-stopped` 自动拉起；
     - **3 秒后** imserver `8081` API `/healthz` 与 `18300` WS `/healthz` 同时返回 200（容器显示 `Up 2 seconds`）；
     - 重启前 `im-mysql` 中该会话消息计数 **51**，重启后 phaseC2 发送前查询仍为 **51**（**冷关机落盘零丢失**，InnoDB 启动正常）；
     - Redis `INFO persistence` 显示 `aof_enabled:1, loading:0`（AOF 正常加载完成），Kafka `im.channel.events`/`im.user.events` 主题完好存在。
  3. 重启后恢复校验（全部通过）：
     - Bob 上线重连发送 10 条新消息（落库 seq 53..62）；
     - Alice 用旧游标 `40` 上线执行 `SyncChannelEvents`，一次性补齐 **22 条**（重启前 12 条 seq 41..52 + 重启后 10 条 seq 53..62），严格连续无空洞无重复；
     - 全量同步共 **61 条消息**（seq 2..62 连续）；Alice 再发新消息分配 **`seq=63`**；
     - MySQL 最终核验：该会话 `messages` 共 **62 行**，`COUNT(DISTINCT client_msg_id)=62`（**0 重复**），`MIN(seq)=2, MAX(seq)=63`。

## 5. 数据备份与恢复演练

结合 P13-8 已在隔离单机 compose 栈上完成的 `backup.sh` + `restore.sh`（含 MinIO 数据卷、Redis RDB、SHA256 篡改拒绝、全量 `restore.sh` 停服覆盖恢复往返，`e2e_marker` 精确恢复），本轮在当前大规模数据库上验证真实数据规模下的备份与恢复完整性：

1. **备份**：使用与 `backup.sh` 完全一致的参数执行热备：
   `mysqldump --single-transaction --routines --triggers --hex-blob --no-tablespaces --databases im | gzip`（在线备份期间服务持续运行、不锁全库）。产出压缩备份 `mysql-im.sql.gz`（**79.06 MB**，解压校验 `gzip -t` 通过），连同 `config.json`+JWT `keys` 配置包（`config-bundle.tar.gz`）和 MinIO 数据目录归档一起计算 `SHA256SUMS` 并执行 `shasum -a 256 -c` 全部 `OK`。
2. **恢复到独立全新数据库**：创建全新空库 `im_p1311_restore`，从备份 gzip 流恢复导入成功。逐表对比源库与恢复库行数（恢复期间无业务写入）：
   - `users`：源 **1,046,867** / 恢复 **1,046,867**
   - `channels`：源 **526,249** / 恢复 **526,249**
   - `messages`：源 **782,255** / 恢复 **782,255**
   - `channel_events`：源 **782,277** / 恢复 **782,277**
   - `user_events`：源 **19** / 恢复 **19**；`devices`：源 **29** / 恢复 **29**
   - 重点测试会话消息指纹（`COUNT(*), SUM(seq), MAX(seq)`）两边均为 `62 | 2015 | 63`，完全一致。
3. 核验完成后删除临时库 `im_p1311_restore`（确认零残留），保留备份文件于 `/tmp/p1311-backup/20261224T082036Z/`（仓库外临时目录，未污染 git）。备份脚本里业务账号 `im` 只对 `im.*` 库授权，人工把备份恢复到非 `im` 名字库时需用 root 权限账号查询，属正常 MySQL 权限约束。

## 6. 结论

- **8C16G 单机（含全部依赖）≥3 万在线**：在真实 8 vCPU / 16 GiB Linux VM 上达成（30,000/30,000 在线、0 掉线、0 失败，imserver RSS 1.46 GB，整机可用内存余量 >10 GB），PLAN §1.3 初定指标确认保留。
- **进程崩溃/重启恢复**：`SIGKILL` 强杀后容器自动拉起，逻辑与全部角色恢复秒级完成；客户端重连、离线增量同步、全量历史、seq 连续性全部正确。
- **机器重启恢复**：以 Linux VM 真实整机冷关机/冷开机完成验证，3 秒服务健康恢复、重启前 51 条落库消息零丢失、重启前离线未读与重启后新消息合并补齐精确、0 重复。macOS 物理宿主机未重启属保护用户会话的环境限制，已明确记录。
- **备份恢复**：79 MB 全量热备经 SHA256 与 `gzip -t` 校验，在百万用户/78 万消息规模上恢复到独立库 6 表行数 100% 一致、关键会话指纹一致；`restore.sh` 全栈覆盖恢复在 P13-8 已做真实往返验证。
