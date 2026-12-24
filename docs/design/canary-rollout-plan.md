# P14 灰度上线方案、生产配置核对与回滚预案演练报告

编写日期：2026-12-24。适用版本：当前 `main`（`server/vX.Y.Z` 语义化 tag 发布线）。

## 0. 执行边界与真实完成度声明（绝不伪造通过）

P14 的四项任务本质上要求**生产环境、真实用户/内部员工以及真实日历时间窗口**。本机为开发工作站（macOS，OrbStack 本地容器与本地 K8s），不具备以下外部条件：

1. **P14-1 生产环境部署**：无生产云账号/生产服务器集群、生产域名备案与正式 CA 证书、生产数据库/Kafka/Redis/etcd 集群与 Secret 管理系统。因此**未在生产环境执行部署**；本机完成了生产 values 基线、配置核对清单、Helm 渲染与真实服务端配置加载校验，以及本地预发容器部署核对。
2. **P14-2 内部员工灰度**：本机无内部员工组织通讯录、无真实员工种子用户群、无已上架/可公网分发的内部测试 App 包与生产接入域名，且各品牌真机推送受外部开发者账号与物理真机限制（P9-10/P11-13 已记录）。因此**未执行真实员工灰度**；本机给出了灰度对象圈定、指标门禁与日常值守流程，并用自动化端到端集成测试覆盖了核心业务场景回归。
3. **P14-3 1% → 10% → 50% → 100% 放量（每级至少 24h）**：没有真实生产外部用户流量可切分，单轮完整阶梯需要 **≥96 小时连续真实日历时间**，不可能也不允许在开发会话中伪造。因此**未执行真实生产百分比放量与 24h 停留**；本机在本地真实 Kubernetes 集群上实测了灰度 `canary.weight=1 → 10 → 50` 的 Helm 下发、资源切换与最终清理，并给出每级硬门禁与回滚触发线。
4. **P14-4 回滚预案演练**：回滚预案已编写，并在**本地真实 Kubernetes 集群上完成了真实 Helm 坏版本滚动超时保护 + `helm rollback` 实测**以及单机 `upgrade.sh` 自动/手动回滚实测；**生产环境上的正式回滚演练**因 P14-1 未具备而未执行（如实标注）。

---

## 1. 发布流水线与版本规则（对应 PLAN §11）

| 步骤 | 命令 / 产物 | 质量门禁 |
| --- | --- | --- |
| 1. 打 tag | `server/vX.Y.Z`（语义化版本，服务端与 SDK 独立） | tag 只指向 `main` 已通过 CI 的提交 |
| 2. CI 构建 | 镜像 `registry.example.com/im/imserver:X.Y.Z`（**不可变 tag，禁用 latest**，对应 `server/Dockerfile` golang:1.27.5-alpine 多阶段构建）；单机包 `make deploy-single-tar`；Helm 包 `make helm-package`（`dist/imserver-<chartVer>.tgz`） | buf lint/breaking、golangci-lint、单测/集成测试；Go 1.27.5 构建；govulncheck 基线保持代码可达漏洞为 0 |
| 3. 预发部署 | 预发 K8s 命名空间用 Helm `values-pre.yaml` 部署并跑 `--migrate=up` hook | 所有 Deployment Ready、迁移 Job Completed、冒烟测试通过 |
| 4. 人工审批 | 发布负责人核对预发验证单与配置 diff（本文 §2 清单） | 审批记录归档（工单/PR 审批链接） |
| 5. 生产灰度 | 本文 §4 阶梯放量 | 每级满 24h 且 §5 门禁全绿才晋升 |
| 6. 归档 | 记录最终 Helm `REVISION`、镜像 digest、数据库 `goose` 版本 | 写入发布台账 |

兼容性约束：服务端至少兼容最近 6 个月内的 SDK 版本；`proto_version` 只在不兼容协议变更时递增。数据库变更必须先保证向后兼容（新代码能跑在迁移后 schema 上，旧代码回滚后也能跑在同一 schema 上），破坏性 DDL 禁止与灰度同批上线。

---

## 2. P14-1 生产配置核对（本地可交付部分已验证）

### 2.1 生产基线 values

新增 `deploy/helm/imserver/values-prod.example.yaml`（与 Chart `0.1.0` 配套）：

- `jwt.existingSecret`（默认 `im-jwt-prod`）引用预先创建的 Secret，禁止内联私钥进 values 文件；
- 敏感配置经 `extraEnv` + `secretKeyRef` 注入：`IM_MYSQL_DSN`、`IM_REDIS_PASSWORD`、`IM_API_KEYS`（进程 `applyEnv` 优先级高于配置文件）；
- `config.mysql.interpolate_params: true`、`max_open_conns: 200`（已验证 P13-3 吞吐 +40%），`jwt.access_ttl: 2h`（生产缩短 access token 寿命），`observability.log.output: stdout`（由日志采集器收集，不写易丢的容器本地文件）；
- `etcd.prefix: "/im-prod"`（与 dev/预发隔离，防跨环境服务发现串线）、Kafka/Redis/etcd 多节点内网地址占位、OTLP 链路追踪 `ratio: 0.05`（灰度排查期可临时调 1.0）；
- HPA：gateway `min=3/max=30`、logic `min=3/max=20`、api 默认开启；PDB：gateway `minAvailable: 2`（`pdb.yaml` 已优化为显式给出 `minAvailable` 时优先，否则用 `maxUnavailable`）；网关 `terminationGracePeriodSeconds: 180`、`preStopSleepSeconds: 10`、`maxSurge: 1 / maxUnavailable: 0`；
- 迁移 hook `migration.enabled: true`（`pre-install,pre-upgrade` 在滚动前跑 `--migrate=up`）。

### 2.2 上线前配置核对清单（逐项打勾）

| 检查项 | 正确标准 | 常见反例（禁止上线） |
| --- | --- | --- |
| 镜像版本 | 不可变语义化 tag 或 digest，`helm get values` 与发布单一致 | `latest` 或同名 tag 覆盖推送 |
| JWT 密钥 | 生产专用 ES256 密钥对（非 `deploy/dev/keys`），`jwt.existingSecret` 存在且含两个 key | 使用 dev 私钥或提交在 git 里的测试密钥 |
| REST HMAC | `IM_API_KEYS` 来自生产 Secret，强随机 secret（≥32 字节），keyID 按业务方分配 | `dev-hmac-secret` 或单机模板示例 secret |
| MySQL | 强密码、生产内网地址、DSN 含 `parseTime=true&charset=utf8mb4`；所有角色/副本 `max_open_conns` 总和 ≤ MySQL `max_connections` 的 80%（建议留足余量） | 连接池总和超 MySQL 上限导致 `Too many connections` |
| Redis | 生产实例开启密码、持久化（AOF）与 **`maxmemory-policy noeviction`**（防路由 key 被驱逐） | `allkeys-lru`/`volatile-lru` 驱逐在线路由 |
| Kafka | 生产集群 RF ≥ 3（`min.insync.replicas=2`）；消费者组名各环境隔离（`im-fanout-worker` 等不与 dev 共享 broker 组） | 共享 dev Kafka 消费组互抢消息（本项目测试已多次实证互抢假失败） |
| etcd | 独立生产前缀 `/im-prod`；`gateway.id` 留空自动取 hostname（Pod 名）保证唯一 | 多 Pod 写死同一个 `gateway.id` 或 `snowflake.node_id >= 0` 造成节点号冲突（生产应保持 `node_id: -1` 走 etcd 租约） |
| 网关准入与限流 | `handshake_rate`/`burst` 与容量压测值匹配（默认 2000/s），Logic `send_per_second`、API `rate_per_second` 非 0 合理值 | 误写 `0` 导致无限流或过限流 |
| 超时与排干 | `terminationGracePeriodSeconds (180s) > shutdown_timeout (120s) + role_stop_timeout (30s)`，Ingress `proxy-read-timeout`（300s）大于客户端 `idle_timeout`（90s） | K8s 在 drainer 排完前强杀 Pod，或 Ingress 90s 掐断长连接 |
| 网络暴露 | 公网仅暴露 Ingress 443；`metrics` 端口 9090 与 pod 内 pprof（默认关闭）不挂公网 Ingress | `/metrics` 或 `/debug/pprof` 公网可匿名访问 |
| 监控与告警 | Prometheus 抓取 pod 注解 `:9090/metrics` 成功；Grafana 导入 `deploy/grafana/im-overview.json`；加载 `im-alerts.yml` 11 条规则并接入值班通知渠道（企微/飞书/钉钉/PagerDuty） | 大盘有图但无告警通知人或 webhook 未验证 |

### 2.3 本地预发核对验证记录（已执行通过）

- `helm lint deploy/helm/imserver -f values-prod.example.yaml`：通过（0 failed）。
- `helm template`（含叠加 `canary.enabled=true`）渲染的 ConfigMap `config.json` 提取后用真实编译二进制执行 `imserver --config <file> --print-config`：配置加载与 `Validate()` **通过**（修正了早期 `multi_device.mode` 枚举误写，当前为合法值 `kick`）。
- 本地预发容器级部署核对已在 P13-8（隔离单机 compose 栈完整 `install.sh` 迁移到 goose version 2、`--roles=all` 启动与健康门禁）与 P13-11（Linux VM `--roles=all` 六角色容器化运行、`--migrate=up` 校验、Prometheus `/metrics` 输出）真实跑通。
- 新增自动化测试 `server/internal/deploytest` `TestHelmCanaryAndProdExampleRender` 固化校验生产示例 values 与 canary 资源渲染（CI 无 helm 时自动跳过渲染部分、静态 values 校验仍跑）。

---

## 3. P14-2 内部员工灰度方案（外部条件未具备，未执行真实员工灰度）

### 3.1 灰度对象与分发方式

- **人群圈定**：内部技术/产品/运营志愿者 50–200 人，以内部测试租户/邀请码或服务端白名单 uid 段圈定（客户端不暴露普通用户切换入口）。覆盖 iOS（TestFlight 内测包）、Android（内部 APK / 应用商店内部测试轨道）、Flutter 三端；版本号统一指向灰度网关域名（通过客户端构建配置或内网 DNS 指向 K8s `gateway` Service 的灰度 Ingress）。
- **前置依赖**：推送通道真机验收需业务方先拿到 APNs Key 与国内厂商开发者账号/IM 分类审批（P9-6/P9-10 外部阻塞项）；未拿到厂商账号前内部灰度仅验证 APNs 沙盒/生产（有 Team 权限后）与在线主链路，并在日报中单独标注推送覆盖范围。
- **场景覆盖矩阵**（对照 PLAN §10 场景清单）：冷启动登录、前后台切换、WiFi↔蜂窝切换与弱网丢包、多端同登与超限踢最早设备、单聊/群聊文本与图片文件（MinIO/S3 预签名上传下载）、撤回/编辑/删除/清空、退群收不到新消息、封禁禁言拦截、长时间离线后同步（含 `truncated` 过期边界提示）、离线推送（免打扰与合并角标、点击通知跳转会话）。

### 3.2 内部灰度关键指标门禁（数据源：P13-6 指标 + Grafana 大盘 `im-overview`）

| 指标 | PromQL / 面板 | 员工灰度目标门禁 | 说明 |
| --- | --- | --- | --- |
| 客户端崩溃 | `sum(increase(im_sdk_crashes_total[1h]))` | **0**（每 24h） | 任一非测试脚本触发的崩溃即建 P0/P1 单，阻断晋升 |
| SDK 连接成功率 | `sum(rate(im_sdk_connect_total{result="ok"}[5m])) / clamp_min(sum(rate(im_sdk_connect_total[5m])),0.001)` | **≥ 99.5%** | 按 `platform` 下钻排除单一端构建故障 |
| 消息端到端延迟 P99 | `histogram_quantile(0.99, sum by (le)(rate(im_sdk_e2e_latency_seconds_bucket[5m])))` | **< 300ms**（PLAN §1.3 同地域标准） | 对照 PLAN 非功能指标 |
| 重连恢复 P95/P99 | `histogram_quantile(0.95, sum by (le)(rate(im_sdk_recovery_duration_seconds_bucket[5m])))` | P99 **< 3s**（PLAN §1.3） | 含 4002/4003 不重连逻辑正确性（P11-13） |
| ACK 超时率 | `sum(rate(im_sdk_ack_timeouts_total[5m])) / clamp_min(sum(rate(im_send_msg_total{result="ok"}[5m])), 0.001)` | **< 0.1%** | 辅助观察重发率 `im_sdk_send_retries_total` |
| Logic 内部错误率 | `sum(rate(im_logic_requests_total{result="error"}[5m])) / clamp_min(sum(rate(im_logic_requests_total[5m])),0.001)` | **< 0.5%**（低于告警线 1%） | 内部灰度流量低，判门禁同时看绝对错误日志量 |
| 离线推送成功率 | `im_push_total{result="success"}` 占比 | **≥ 95%** | 排除 `invalid_token` 清理干扰看单通道 `failed` |

日常机制：每日固定时段值班同学检查大盘并导出 24h 报表；员工反馈按 P0（消息丢失/串号/崩溃/数据错误，立即停灰并回滚）/P1（核心功能不可用或大面积推送不到，24h 内修复重发灰度包）/P2（体验问题，下一迭代）分级，工单闭环后才允许进入放量阶段。

---

## 4. P14-3 灰度放量方案与本地 K8s 权重切换实测

### 4.1 分流架构（K8s 形态；单机形态不支持真灰度）

- 单机 `deploy/single` 只有一个进程，**不支持无中断按百分比灰度**，单机升级只能走短暂重启切换（`upgrade.sh`，秒级停机窗口 + 客户端自动重连）。真灰度必须用 `deploy/helm/imserver` 多副本形态。
- Helm Chart 新增 `templates/canary.yaml`（`values.yaml` `canary:` 配置段，默认 `enabled: false`）：
  - 独立 Deployment `<fullname>-gateway-canary`（标签 `component: gateway-canary`，与稳定版 `component: gateway` **隔离**），灰度镜像 tag 由 `canary.imageTag` 指定（留空沿用主 `image.tag`），复用同一 ConfigMap 与 JWT Secret（也支持 `canary.extraEnv` 注入灰度实验配置），同样非 root uid 10001、`/healthz` 探针、`preStop` sleep、180s 优雅期与 `maxUnavailable: 0`。
  - 独立 Service `<fullname>-gateway-canary`（只选中 `gateway-canary` Pod，稳定版 Service 绝不混入灰度 Pod）。
  - 独立 Ingress `<fullname>-gateway-canary`（路径 `/ws`）：合并 `.Values.ingress.annotations` 并强制写入 `nginx.ingress.kubernetes.io/canary: "true"` 与 `nginx.ingress.kubernetes.io/canary-weight: "<weight>"`。
  - 客户端连接的是同一套后端 Logic/MySQL/Kafka（网关无状态转发），所以在握手时按 `canary-weight` 分到灰度或稳定网关后**固定整条 WS 长连接**，不会出现同一连接内频繁漂移。Ingress-NGINX 的 `canary-weight` 为 0–100 整数百分比（1%→10%→50% 精确映射 1/10/50；100% 阶段直接晋升主版本并删除 canary，避免 99/1 残留）。若入口不是 Nginx Ingress（如云 ALB/Envoy Gateway），按对应 CRD 的 `canary-weight` 权重注解映射即可。

### 4.2 放量阶梯与门禁（每级 ≥ 24h 硬时间窗）

| 阶段 | Helm 操作（核心 `--set` 参数，其余沿用生产 `-f values-prod.yaml`） | 最短停留 | 晋升门禁（GATE-OUT，全部满足） |
| --- | --- | --- | --- |
| 0. 预发 | 预发 namespace 全量部署 `image.tag=X.Y.Z` | 冒烟 + 回归 ≥2h | 全量自动化冒烟/回归通过、迁移 hook 成功、§2 配置清单全过 |
| 1. 内部员工 | 生产白名单或内部入口指向灰度（可用 canary 小权重或直接白名单 Service） | ≥48h 覆盖至少 2 个工作日高低峰 | §3.2 门禁全绿，P0/P1 工单为 0 且 P2 已排期 |
| 2. 1% 外部用户 | `--set canary.enabled=true --set canary.imageTag=X.Y.Z --set canary.weight=1` | **≥24h**（必须包含完整晚高峰） | 触发告警数不高于基线对照组；连接成功率、P99 延迟、错误率、推送成功率达标；无新增客户端崩溃；Kafka lag 无持续增长 |
| 3. 10% 外部用户 | 同上 `--set canary.weight=10`（建议带上完整 values 文件或谨慎使用 `--reuse-values` 防意外覆盖） | **≥24h** | 同上；且灰度组与稳定组对比无显著指标劣化（相对差 <5%） |
| 4. 50% 外部用户 | `--set canary.weight=50` | **≥24h** | 同上；HPA 扩缩容平稳、MySQL `Threads_running` 与慢查询无异常抬升 |
| 5. 100% 全量 | 将主镜像正式升级到 `X.Y.Z`：`--set image.tag=X.Y.Z --set canary.enabled=false`（Helm upgrade 自动清理 canary Deployment/Service/Ingress），必要时可再次滚动 | 持续观察 ≥72h 后关闭灰度观察专报 | 全部 SLO 达标，回滚预案窗口保留（旧镜像 tag 与 Chart 历史版本不清理） |

**红线熔断条件（任一级一旦命中立即停止晋升并在 15 分钟内执行回滚）**：
1. 出现消息丢失、串号（A 收到发给 B 的消息）、`client_msg_id` 重复落库或 `seq` 空洞的确认证据；
2. `ImServerDown` 告警触发，或灰度网关在线连接数骤降 >10%（`ImConnectionsDrop`）且非主动滚动导致；
3. 客户端崩溃上报 >0（且确认来自新版本而非测试注入）；
4. Logic 错误率 >1% 持续 5m、E2E P99 >1s 持续 5m（或 >300ms 持续 30m）、推送成功率 <95% 持续 10m；
5. Kafka `im-fanout-worker` lag 持续增长 15m（`ImKafkaLagGrowing`）或 Redis/MySQL 接近饱和（`ImDBPoolSaturated` >90% 持续 5m）。

### 4.3 本地真实 K8s 权重切换演练（已执行通过）

环境：启用 OrbStack 本地 Kubernetes（节点 `orbstack`，版本 **`v1.36.5+orb1`**，`kubectl get nodes` `Ready`）。本演练只针对网关角色（关闭其余角色 Deployment 以独立观察网关发布链路），`migration.enabled=false`，真实编译了 Linux arm64 `im/imserver:p14-good` 运行镜像（非空壳假 Pod）。

实测过程（完整原始输出留存在本地演练记录，关键行如下）：

1. `helm install imdeploy`（revision 1，`canary.enabled=false`）：2 个 `p14-good` 网关 Pod 全部 `1/1 Running`。
2. 依次执行三轮 `helm upgrade ... --set canary.enabled=true --set canary.weight=$W --set canary.imageTag=p14-good --wait --timeout 90s`（`W=1, 10, 50`）：
   - `W=1`：集群 `Ingress/imdeploy-imserver-gateway-canary` 的 `nginx.ingress.kubernetes.io/canary-weight` 实际读回 **`1`**，灰度 Deployment 下 Ready 灰度 Pod 数 **`1`**；
   - `W=10`：集群注解实际读回 **`10`**，Ready 灰度 Pod 数 **`1`**；
   - `W=50`：集群注解实际读回 **`50`**，Ready 灰度 Pod 数 **`1`**；
   - 对应生成 Helm revision 4、5、6。
3. `helm upgrade ... --set canary.enabled=false`（revision 7，`deployed`）：查询命名空间内 `deploy,svc,ing`，名称含 `canary` 的资源剩余数 **`0`**（灰度 Deployment、Service、Ingress 被 Helm 全部干净回收），主网关 Pod 保持 Ready。

**如实说明**：本地 OrbStack K8s 未安装 ingress-nginx 控制器，因此本次实测验证了 **K8s 集群中灰度 Deployment/Service/Ingress 对象与权重注解的真实下发、Ready 门禁与 Helm 生命周期回收**，未验证 Nginx 控制器实际按 1/10/50 转发流量的比例；也未做每级 ≥24h 的真实时间停留。

---

## 5. P14-4 回滚预案与本地演练实测报告

### 5.1 回滚决策与时限目标

- **决策 SLA**：红线条件命中后值班同学 **10 分钟内确认执行回滚**，无需逐级上升审批（事先获授权的应急操作）；若证据明确由自动门禁脚本判定，直接自动执行。
- **RTO 目标**：K8s Helm 回滚 **< 2 分钟**（本次本地实测 `helm rollback --wait` **2 秒**完成命令返回，加上旧 Pod 清理收敛秒级完成，远小于 2 分钟目标）；单机形态 `upgrade.sh` 自动回滚实测在数十秒内完成（P13-8 实测），涉及数据库备份恢复的数据回滚视数据量单独评估（如 P13-11 79MB 压缩备份恢复实测在分钟级完成）。
- **数据库铁律**：
  - 回滚代码前先确认本次升级是否执行了**破坏性数据库迁移**（删表/删列/改窄字段/不可逆数据改写）。本项目当前 `0001_init.sql`、`0002_webhook_dlq.sql` 及常规增量均为向后兼容设计，**代码回滚通常不需要回滚 schema**。
  - 若新版本已执行不兼容迁移，**不要只回滚镜像**——先用 `backup/last-upgrade.env` 指向的升级前自动备份（单机）或生产 PITR（binlog/云快照，K8s）制定数据恢复方案后执行 `restore.sh` / PITR，避免旧代码读写不兼容的新表结构。
  - 检查 Redis/Kafka 新 key 格式或新消费组 offset：纯加字段 protobuf 消息向后兼容可安全回放；消费组重置 offset 必须谨慎（参考 runbook 禁忌）。

### 5.2 K8s（Helm）回滚 SOP

1. **灰度期回滚（推荐先切流量再清理）**：若还在 `1%/10%/50%` 阶段，最快止血是先把灰度 Ingress 权重归零或直接禁用灰度：
   ```bash
   helm upgrade im deploy/helm/imserver -n im-prod -f values-prod.yaml --set canary.enabled=false --wait
   ```
   该操作只把 `/ws` 的 canary Ingress 删除，存量流量回到稳定版 Service，客户端 WS 重连自动连回稳定网关（P13-10 已验证客户端断连幂等重试零丢失）。若灰度与稳定共用旧 `image.tag` 直接原地改主版本镜像（如预发/全量阶段），走第 2 步。
2. **主版本 Helm 回滚**：
   ```bash
   helm history im -n im-prod
   # 指定明确的上一稳定 revision（也可用 helm rollback im -n im-prod 回到最近一版）
   helm rollback im <PREV_REVISION> -n im-prod --wait --timeout 5m
   kubectl -n im-prod get pods -l app.kubernetes.io/name=imserver --watch
   ```
   若预升级迁移 hook Job 在 `pre-upgrade` 阶段失败导致 `helm upgrade` 中止：此时工作负载尚未更新或旧 ReplicaSet 仍在，先 `helm status` / `kubectl get pods` 确认；如已产生失败 hook 状态，执行 `helm rollback` 到上一稳定 revision 并先修复迁移脚本兼容性后重新发布（`before-hook-creation` 会自动清理上次失败残留 Job）。
3. **回滚后 30 分钟观察清单**：
   - `helm status` 为 `deployed`，`helm history` 新增一条 `Rollback to <REV>` 记录；
   - Deployment 所有 Pod 镜像 tag 均为旧稳定版、无残留坏版本 Pod、Ready 副本数 = spec 期望；
   - 服务 ClusterIP/Ingress `/healthz` 返回 200，WS 握手 AUTH 成功；
   - 用测试账号完成「发消息 ACK → 对端在线收到 → 断线重连 301 离线同步无重复/无空洞」；
   - 观察 15–30m `ImServerDown`、`ImConnectionsDrop`、`ImLogicErrorRateHigh`、`ImMessageLatencyP99High` 无告警，指标回到回滚前稳定组基线；
   - 48h 内出具故障复盘（根因、触发与回滚时间线、为什么预发/门禁未拦截、改进项）。

### 5.3 单机（compose + 脚本）回滚 SOP

```bash
# 首选：回滚到上一次 upgrade.sh 记录的升级前镜像（自动恢复上次 config.json 快照）
sudo /opt/im-single/scripts/upgrade.sh --rollback
# 或显式指定镜像 tag：
sudo /opt/im-single/scripts/upgrade.sh --rollback --to-image im/imserver:<稳定tag>
# 若升级带不兼容数据变更（极端情况），再执行数据恢复（恢复脚本会先自动做一份当前数据安全备份）：
sudo /opt/im-single/scripts/restore.sh --from backup/pre-upgrade-<时间戳> --yes
```
回滚后脚本内部已执行 `wait_service_healthy imserver`（默认 180s，可用 `HEALTH_TIMEOUT_SEC` 调整）+ `/healthz` 检查 + Nginx 重启刷新上游 DNS。

### 5.4 本地真实 K8s 回滚演练记录（已执行通过）

环境：本地真实 K8s（`v1.36.5+orb1`），独立命名空间 `im-p14-drill2`，Helm release `imdeploy`，`replicaCount=2` 网关，`maxSurge=1 / maxUnavailable=0`，探针使用生产同款 `/healthz` 与 metrics `startupProbe`。

镜像准备（真实 `docker build` Linux arm64 镜像，OrbStack K8s 直接复用本机 Docker 镜像存储）：
- `im/imserver:p14-good`：正常 `imserver` 二进制；
- `im/imserver:p14-broken1`：把容器内 `/app/imserver` 文件替换为 `#!/bin/sh\nexec sleep 3600` 脚本——因此进程虽然 `Running` 但**永不监听 WS 8080 与 metrics 9090**，启动/就绪探针必然失败（专门用于验证滚动健康门禁；首次测试用 Dockerfile ENTRYPOINT 覆盖失败是因为 Helm 模板显式指定了 `command: ["/app/imserver"]` 覆盖了镜像 ENTRYPOINT，改替换二进制文件后生效）。

演练时间线与实测数值（原始日志留存于本地 `/tmp/p14-k8s-drill2.log`，演练结束后集群资源已卸载清理）：

| 步骤 | 命令 / 动作 | 实测结果与断言 |
| --- | --- | --- |
| 0. 干净基线安装 | `helm install imdeploy`（`image.tag=p14-good`） | **revision 1** `STATUS: deployed`，2 个 Pod 均 `1/1 Running` Ready，镜像均为 `im/imserver:p14-good` |
| 1. 发布坏版本（带健康门禁） | `helm upgrade imdeploy --set image.tag=p14-broken1 --wait --timeout 20s` | **exit code = 1**，精确在 **20s** 触发 `context deadline exceeded` 健康门禁超时；生成 revision 2（`helm history` 状态 **`failed`**） |
| 2. 坏滚动期间业务连续性检查 | 检查 Pod 就绪分布与 ClusterIP Service | 就绪的 `p14-good` Pod = **2**（`maxUnavailable=0` 保证老副本一个没少），就绪的 `p14-broken1` Pod = **0**（唯一激增的坏 Pod `0/1 Running` 被 readiness/startup 探针挡在 Service Endpoints 之外）；从集群内通过 `imdeploy-imserver-gateway:8080/healthz` 连续请求 5 次，返回 **`ok` 5/5**——**坏版本发布期间对外服务零中断** |
| 3. 执行正式 Helm 回滚 | `helm rollback imdeploy 1 -n im-p14-drill2 --wait --timeout 120s` | 输出 `Rollback was a success!`，**exit code = 0，命令耗时 2 秒**，生成 revision 3（`Rollback to 1`） |
| 4. 回滚后状态收敛核对 | 最多轮询 30s 等待旧失败 RS 清理后检查 | 存活非删除 Pod 数 = **2**、Ready `p14-good` Pod = **2**、残留坏镜像 Pod = **0**（3 个 Pod 里那个 `Terminating` 坏 Pod 也已退出清理），集群内 ClusterIP `/healthz` 返回 **`ok`** |
| 5. 清理演练环境 | `helm uninstall` + `kubectl delete namespace` + 关闭 OrbStack K8s 还原 `cpu=10` | Release 成功卸载；演练命名空间进入删除；OrbStack VM 重启后 `CPUs=10`、4 个 dev 中间件容器全部 `healthy` |

结合 P13-8 在单机隔离环境实测的「坏镜像升级健康门禁失败自动回滚」（`upgrade.sh` 升级到 `/bin/false` 镜像自动切回 v2 恢复 healthy）与「手动 `--rollback` 回滚」、P13-10 的「滚动切换期间客户端消息零丢失」，回滚预案在 **K8s Helm 层**与**单机脚本层**均通过了真实本地演练。

**未执行部分（外部生产条件阻塞）**：在生产环境（含生产域名、生产 Ingress 控制器、真实内部员工流量与真实数据库）执行正式回滚预案演练未执行，需在 P14-1 生产环境具备后于「内部员工灰度（P14-2）阶段」内安排一次生产演练（演练时用 1 个内部白名单账号验证回滚，不影响外部用户）。

---

## 6. 里程碑 M6 / M7 状态汇总

- **M6（压测和故障演练达标，两种部署形态都验证通过）**：P13 各项压测、重连风暴、六类故障演练、Grafana/告警、Helm 与单机部署包、滚动零丢失演练、8C16G 单机验证均已在本地可执行范围内完成并独立提交。需说明的硬件/拓扑限制：本机 macOS 单宿主 D10 20 万连接受 `kern.maxfiles` 限制（P13-2 实测峰值 114,843），Redis/MySQL 主从切换与 Kafka 多副本切换受本地单节点容器拓扑限制以实例中断替代（P13-5）。K8s Helm Chart 与单机 docker-compose 两种部署形态均已部署验证（P13-8、本次 P14 本地 K8s Helm install/upgrade/rollback 演练）。
- **M7（灰度上线）**：本地可交付的工程物（生产 values 与配置核对、canary 灰度 Chart 资源、灰度与回滚预案文档、真实本地 K8s 回滚与权重切换演练）已全部完成；**生产部署、内部员工灰度、真实 1%→10%→50%→100% 每级 ≥24h 放量与生产环境回滚演练均需业务方外部生产环境与真实日历时间执行，未在本机伪造通过**。业务方接手执行入口：本文 §2 配置核对清单 → §4.2 阶梯门禁表 → §5 回滚 SOP。
