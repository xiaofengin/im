# IM 系统编程计划（Go 服务端 + 多端 SDK）

> 版本：v0.5（移除好友逻辑，改为 Stream 式「先创建会话再聊天」）
> 日期：2026-12-07
> 状态：草案。§0 决策已确认；请重点审核 §9 开发阶段计划、§14 排期和 §16 AI 协作开发方式

### 修订记录

| 版本 | 修改内容 |
|---|---|
| v0.5 | 好友逻辑全部移除（含首次发消息回调、好友删除拦截、friend_deleted 字段、40012/40013 错误码、single_chat 配置）：改为参考 Stream Chat 的「聊天前必须先创建会话」（cmd 501 / REST POST /conversations），会话不存在发送返回 30001；详见 design/conversation.md，原 friend.md 删除 |
| v0.4 | 移除好友系统与拉黑（改为业务服务器管理，IM 只做首次发消息回调与删除好友拦截）；移除发件箱（断线发送立即失败）；修正 seq 截断判定、隐藏消息过滤破坏 seq 连续性、`create_req_id` 唯一键冲突、新成员已读初始化等设计缺陷；统一 cid 格式、事件码与章节编号 |
| v0.3 | 协议、数据库、客户端 API、好友方案、离线恢复五份详细设计定稿 |
| v0.2 | D1 改为单机 / 云托管 K8s 两种部署形态，服务端改为单二进制按角色启动（新增 §2.4）；D5 取消云端搜索（删除 ES 和 indexer，原 P10 改为数据保留）；D8 改为按端类型（移动 / PC / Web）配置同时在线数量；D9 改为可配置保留期，默认 1 年（新增 §6.4）；D14 改为 1 人 + AI 编写代码，重排 §9、§14，新增 §16；去掉多租户（删除 `app_id` 预留字段） |
| v0.1 | 初稿 |

---

## 目录

- [0. 决策记录](#0-决策记录)
- [1. 目标与范围](#1-目标与范围)
- [2. 技术选型](#2-技术选型)
- [3. 仓库结构](#3-仓库结构)
- [4. 全局约定](#4-全局约定)
- [5. 协议定义清单](#5-协议定义清单)
- [6. 数据存储设计](#6-数据存储设计)
- [7. 服务端模块设计](#7-服务端模块设计)
- [8. 客户端 SDK 设计](#8-客户端-sdk-设计)
- [9. 开发阶段计划](#9-开发阶段计划)
- [10. 测试策略](#10-测试策略)
- [11. CI/CD 与发布](#11-cicd-与发布)
- [12. 可观测性](#12-可观测性)
- [13. 风险与应对](#13-风险与应对)
- [14. 排期汇总](#14-排期汇总)
- [15. 编码规范](#15-编码规范)
- [16. AI 协作开发方式](#16-ai-协作开发方式)

---

## 0. 决策记录

第一轮审核已确认全部决策（v0.2）。

| # | 决策项 | 结论 | 状态 |
|---|---|---|---|
| D1 | 部署形态 | **两种都支持**：① 单机部署（Docker Compose，一个 `imserver` 进程运行全部角色）；② 云厂商托管 K8s（按角色拆分部署）。见 §2.3、§2.4 | ✅ 已修改 |
| D2 | 主数据库 | MySQL 8（前期单库，表结构按分片键设计） | ✅ 默认 |
| D3 | 消息队列 | Kafka（单机形态用单节点 KRaft） | ✅ 默认 |
| D4 | 对象存储 | 云 OSS / S3；单机形态和开发环境用 MinIO | ✅ 默认 |
| D5 | 搜索 | **不做云端搜索**，只做本地全文搜索（SQLite FTS5） | ✅ 已修改 |
| D6 | SDK 本地数据库 | 桌面与测试默认 `modernc.org/sqlite`（纯 Go）；移动端为控制包体使用 `github.com/mattn/go-sqlite3`（CGO），均启用 SQLite FTS5 | ✅ 已修改 |
| D7 | 客户端最低版本 | iOS 13 / Android 7.0（API 24）/ Flutter 3.22 | ✅ 默认 |
| D8 | 多端登录策略 | **按端类型配置同时在线数量**：mobile（手机、Pad）/ pc / web，默认 mobile=1、pc=1、web=3；超出时踢掉该类中最早登录的设备（可配置为拒绝新登录）；配置可热更新 | ✅ 已修改 |
| D9 | 消息保存期限 | **可配置，默认 1 年**；可按频道类型单独设置；过期数据由定时任务清理。见 §6.4 | ✅ 已修改 |
| D10 | 单网关连接目标 | 第一期 20 万（coder/websocket）；网关内部抽象 `Conn` 接口，后期可换 gobwas/ws | ✅ 默认 |
| D11 | 管理后台 | 本期只做 Admin API，不做前端 | ✅ 默认 |
| D12 | 端到端加密 | 不做 | ✅ 默认 |
| D13 | CI 平台 | GitHub Actions | ✅ 默认 |
| D14 | 开发方式 | **1 人 + AI 编写代码**：AI 负责编码、测试和文档；你负责决策、审核、联调、真机测试、第三方账号和部署。各阶段按顺序执行，排期见 §14，协作方式见 §16 | ✅ 已修改 |
| D15 | 推送通道 | APNs + FCM（海外）+ 华为、荣耀、小米、OPPO、vivo、魅族 | ✅ 默认 |

> D8 补充：Pad 默认归入 mobile。端类型和「平台 → 端类型」的映射都写在配置里，代码不写死类别。如果以后希望手机和 Pad 能同时在线，在配置中增加 `tablet` 类别即可，不用改代码。

---

## 1. 目标与范围

### 1.1 功能范围（本期）

| 模块 | 功能 |
|---|---|
| 会话类型 | 单聊（messaging）、群聊（group）、系统通知（system） |
| 消息 | 文本、图片、语音、视频、文件、命令消息、自定义消息、系统消息 |
| 消息操作 | 发送、编辑、撤回、删除（所有人 / 仅自己）、清空历史 |
| 状态 | 已读回执（单聊 / 群聊）、未读数 |
| 会话 | 会话列表、置顶、免打扰 |
| 群组 | 建群、解散、邀请 / 移除、角色（群主 / 管理员 / 成员）、禁言（个人 / 全员）、公告、转让 |
| 多端 | 按端类型（移动 / PC / Web）配置同时在线数量、消息与状态同步、超出时踢下线 |
| 搜索 | 本地全文搜索（SQLite FTS5），只能搜索已同步到本机的消息 |
| 安全审核 | 预留接口，本期不实现 |
| 会话创建 | **聊天前必须先创建会话**（参考 Stream Chat 的 channel.create）：客户端 `CREATE_CONVERSATION`（cmd 501）或业务服务器 REST `POST /conversations`；未创建的会话发送返回 30001。好友、拉黑等业务约束由业务侧通过控制创建权实现，IM 不感知 |
| 权限 | user / admin 两级，群内有群主 / 管理员 / 成员三种角色 |
| 推送 | APNs、FCM、国内厂商通道、角标 |
| 开放能力 | 服务端 REST API、Webhook、文件上传签名 |
| SDK | Go Core → iOS (.xcframework)、Android (.aar)、Flutter Plugin |
| 数据保留 | 可配置保留期（时间 + 条数上限），默认 1 年 |
| 部署 | 单机部署、云厂商托管 K8s 两种形态 |

### 1.2 不在本期范围

- 音视频通话（只预留 9xx 自定义信令通道）
- 端到端加密（见 D12）
- 管理后台前端（见 D11）
- Web SDK（协议兼容，后续用 TypeScript 单独实现）
- 多租户：不做，也不预留（系统只服务一个应用；多个应用需要隔离时，分别部署多套）
- 云端消息搜索（见 D5）
- 单机形态的高可用（需要高可用时使用 K8s 形态）
- 冷数据归档（超过保留期的数据直接清理，见 D9）
- 聊天室（用户确认裁剪，后续单独立项）
- 好友系统（好友关系、好友申请、黑名单）：IM 不实现，由业务服务器管理；通过「谁有权创建会话」控制谁能聊天（见 design/conversation.md）
- 合并转发、引用回复、表情回应、置顶消息、@ 提醒、输入中、在线状态、草稿、隐藏会话

### 1.3 非功能指标（验收标准）

| 指标 | 目标 |
|---|---|
| 消息到达率 | ≥ 99.99%（seq 同步兜底） |
| 消息重复率 | 0 |
| 会话内乱序 | 0 |
| 在线消息端到端延迟 | P99 < 300ms（同地域） |
| 重连恢复耗时（断开到同步完成） | P99 < 3s（网络正常时） |
| 单网关连接数 | ≥ 20 万（8C16G，K8s 形态） |
| 单机形态容量 | 8C16G 单机（含全部依赖）≥ 3 万在线（P13-11 已在 8 vCPU / 16 GiB Linux VM 实测 30,000/30,000 在线零失败达成，保留为正式验收指标） |
| 消息吞吐 | 集群 ≥ 5 万条/秒（上行） |
| 服务可用性 | 99.95% |
| 网关发版 | 客户端无感知，消息零丢失 |
| SDK 包体增量 | 每个架构 ≤ 12MB |

---

## 2. 技术选型

### 2.1 服务端

| 类别 | 选型 | 说明 |
|---|---|---|
| 语言 | Go 1.26 | 本机已安装 go1.26.2 |
| WebSocket | `github.com/coder/websocket` | 网关内部通过 `Conn` 接口抽象，后期可替换为 gobwas/ws |
| 序列化 | Protobuf（`google.golang.org/protobuf`） | 用 `buf` 管理：lint、breaking change 检查、代码生成 |
| 服务间通信 | gRPC（`google.golang.org/grpc`） | 网关 ↔ Logic 双向流 |
| Redis | `github.com/redis/go-redis/v9`（UniversalClient） | 单机形态用单实例，K8s 形态用 Redis Cluster，代码不区分 |
| MySQL 访问 | `sqlc`（SQL 生成类型安全代码） + `database/sql` | 不用 ORM，SQL 显式可审查 |
| 数据库迁移 | `golang-migrate/migrate` | |
| Kafka | `github.com/twmb/franz-go` | |
| 服务发现 | etcd（网关注册，两种形态都使用）；K8s 形态下无状态角色用 K8s Service | |
| 配置 | `github.com/knadh/koanf` | 文件 + 环境变量，支持热加载 |
| 日志 | 标准库 `log/slog`（JSON 输出） | |
| 指标 | `prometheus/client_golang` | |
| 链路追踪 | OpenTelemetry | |
| JWT | `github.com/golang-jwt/jwt/v5` | |
| ID | 自研 Snowflake（节点号从 etcd 租约分配） | |
| 熔断限流 | `golang.org/x/time/rate` + `sony/gobreaker` | |
| 内容审核 | 本期不实现，只预留接口 | 见 §7.4 `ModerationCheck` |
| 测试 | 标准库 testing + `testify` + `testcontainers-go` | |

### 2.2 客户端

| 类别 | 选型 |
|---|---|
| Go Core | Go 1.26 + `golang.org/x/mobile`（gomobile bind） |
| WebSocket | `github.com/coder/websocket` |
| 本地数据库 | 桌面/测试：`modernc.org/sqlite`；移动端：`github.com/mattn/go-sqlite3`（见 D6） |
| iOS 封装 | Swift 5.9+，分发：Swift Package Manager（binaryTarget）+ CocoaPods |
| Android 封装 | Kotlin 1.9+，协程 + Flow，分发：Maven（私有仓库） |
| Flutter 插件 | Dart 3，平台通道用 `pigeon` 生成类型安全代码 |

### 2.3 基础设施

| 类别 | 选型 |
|---|---|
| 本地开发环境 | Docker Compose（MySQL、Redis、Kafka、etcd、MinIO、Prometheus、Grafana、Jaeger） |
| 部署形态一：单机 | Docker Compose：一个 `imserver` 进程运行全部角色，依赖都是单实例；Nginx 做 TLS 终止和转发（`stream` 模块四层转发 WS，`http` 模块转发 REST）。适合开发测试、私有化和小规模场景，没有高可用 |
| 部署形态二：云托管 K8s | Helm：`imserver` 按角色拆分为多个 Deployment；依赖使用云托管服务（RDS、Redis、Kafka）；四层 NLB（长连接）+ 七层 Ingress（REST） |
| 监控 | Prometheus + Grafana + Alertmanager（两种形态都包含） |
| 日志 | Loki（或云日志服务） |
| 追踪 | Jaeger / Tempo |

### 2.4 单二进制、按角色启动（支撑 D1 两种部署形态）

服务端只编译一个可执行文件 `imserver`，用参数决定运行哪些角色：

```
imserver --config=config.yaml --roles=all              # 单机：全部角色在一个进程里
imserver --config=config.yaml --roles=gateway          # K8s：网关
imserver --config=config.yaml --roles=logic            # K8s：Logic
imserver --config=config.yaml --roles=push,webhook     # K8s：多个角色可以合并部署
```

角色清单：`gateway`、`logic`、`push`、`webhook`、`api`、`janitor`（定时任务：数据过期清理等）。

- 角色之间**始终通过 gRPC 通信**，单机时连接 127.0.0.1。两种形态走同一套代码路径，避免出现「单机能跑、集群出错」。
- 两种形态的差异全部放在配置文件里（依赖地址、实例数、限额），代码中不出现 `if 单机 {...}` 这类分支。
- `janitor` 通过 etcd 分布式锁保证同一时刻只有一个实例在执行。

---

## 3. 仓库结构

单仓库（monorepo），一个 Go module 管服务端，SDK Core 独立 module（控制依赖，减小包体）。

```
im/
├── docs/                          # 设计文档、本计划、ADR（架构决策记录）
│   ├── PLAN.md
│   ├── PROGRESS.md                # 任务进度（AI 协作时逐项更新，见 §16）
│   ├── adr/
│   └── design/                    # 详细设计文档
│       ├── protocol.md            # 通信协议
│       ├── database.md            # 数据库表结构
│       ├── client-api.md          # 客户端 API
│       ├── conversation.md        # 会话创建方案（参考 Stream）
│       └── offline-recovery.md    # 离线消息恢复逻辑
├── api/
│   └── proto/
│       ├── buf.yaml
│       ├── buf.gen.yaml
│       └── im/
│           ├── common/v1/         # 通用类型、错误码、关闭码
│           ├── frame/v1/          # 帧、命令字
│           ├── message/v1/        # 消息、消息内容
│           ├── channel/v1/        # 频道、成员、已读状态
│           ├── event/v1/          # 事件定义
│           ├── sync/v1/           # 同步请求 / 响应
│           ├── user/v1/           # 用户
│           └── internal/v1/       # 服务间 gRPC（网关 ↔ Logic 等），不对外
├── server/                        # Go module: im/server
│   ├── go.mod
│   ├── cmd/
│   │   └── imserver/              # 唯一入口，用 --roles 选择角色（见 §2.4）
│   ├── internal/
│   │   ├── app/                   # 各角色的组装与启动：gateway、logic、push、
│   │   │                          #   webhook、api、janitor
│   │   ├── gateway/               # 连接管理、心跳、路由、准入控制
│   │   ├── logic/
│   │   │   ├── channel/           # 频道、成员
│   │   │   ├── message/           # 发送、编辑、撤回、删除
│   │   │   ├── sync/              # 同步
│   │   │   ├── read/              # 已读
│   │   │   ├── fanout/            # 扩散投递
│   │   │   └── channeltype/       # 频道类型配置
│   │   ├── conversation/          # 会话创建（cmd 501、REST）
│   │   ├── permission/            # 权限（user / admin / 群主 / 群管理员）
│   │   ├── push/                  # 各推送通道适配器
│   │   ├── retention/             # 数据保留与过期清理
│   │   ├── webhook/
│   │   ├── store/                 # 数据访问：mysql(sqlc)、redis、kafka
│   │   └── auth/
│   ├── pkg/                       # 可复用基础库
│   │   ├── snowflake/  seqgen/  ac/  timewheel/  shardmap/
│   │   ├── errs/  logx/  metrics/  tracing/  config/  ratelimit/
│   ├── migrations/                # SQL 迁移脚本
│   ├── sqlc/                      # sqlc 查询定义
│   └── test/
│       ├── integration/
│       └── e2e/
├── sdk/
│   ├── core/                      # Go module: im/sdk/core
│   │   ├── go.mod
│   │   ├── api/                   # gomobile 导出层（只放导出类型）
│   │   ├── client/                # ChatClient 组装
│   │   ├── conn/                  # 状态机、重连、心跳、竞速建连
│   │   ├── transport/
│   │   ├── protocol/
│   │   ├── syncer/
│   │   ├── store/                 # SQLite、迁移、FTS
│   │   ├── event/
│   │   └── logx/
│   ├── ios/                       # Swift Package + 示例 App
│   ├── android/                   # Gradle 工程 + 示例 App
│   └── flutter/                   # Flutter plugin + example
├── tools/
│   ├── stress/                    # 压测客户端（Go）
│   ├── imcli/                     # 命令行调试客户端（基于 Go Core）
│   └── chaos/                     # 故障注入脚本
├── deploy/
│   ├── dev/                       # 本地开发环境（docker-compose）
│   ├── single/                    # 单机部署：docker-compose、Nginx 配置、示例 config.yaml、安装 / 升级 / 备份脚本
│   ├── helm/                      # 云托管 K8s 部署
│   └── grafana/                   # 监控大盘 JSON
├── scripts/                       # 构建、打包、发布脚本
├── .github/workflows/
└── Makefile
```

### Makefile 主要目标

```
make dev-up / dev-down     启动 / 停止本地依赖环境
make proto                 buf lint + breaking 检查 + 生成代码
make sqlc                  生成数据访问代码
make migrate-up            执行数据库迁移
make build                 编译 imserver
make test                  单元测试
make test-integration      集成测试（testcontainers）
make lint                  golangci-lint
make sdk-ios               gomobile → .xcframework
make sdk-android           gomobile → .aar
make sdk-flutter           生成 pigeon 代码 + 打包插件
make stress                启动压测
make deploy-single         单机部署（构建镜像 + docker compose up）
make helm-package          打包 Helm Chart
```

---

## 4. 全局约定

### 4.1 标识符

| 名称 | 格式 | 生成方 |
|---|---|---|
| `uid` | string（业务方用户 ID，≤ 64 字符） | 业务方 |
| `device_id` | string（客户端首次安装时生成 UUID，持久化） | SDK |
| `conn_id` | Snowflake | 网关 |
| `cid` | 见下三行 | 服务端 / SDK |
| 单聊 cid | `s:{较小 uid}:{较大 uid}`（按字节序比较），如 `s:u1001:u1002` | 双方计算结果一致 |
| 群聊 cid | `g:{Snowflake}`，如 `g:1866203519774720` | 服务端 |
| 系统通知 cid | `n:{uid}`，如 `n:u1001` | 服务端 |
| `client_msg_id` | UUID v7 | SDK |
| `server_msg_id` | Snowflake | Logic |
| `channel_seq` | 每个频道单调递增 uint64，从 1 开始 | Logic |
| `user_seq` | 每个用户单调递增 uint64，从 1 开始 | Logic |

### 4.2 命令字（cmd）

| 范围 | 用途 |
|---|---|
| 100–199 | 连接：AUTH、PING、KICK、LOGOUT、REFRESH_TOKEN |
| 200–299 | 消息：SEND、EDIT、RECALL、DELETE、CLEAR_HISTORY、MARK_READ |
| 300–399 | 同步：SYNC_USER_EVENTS、SYNC_CHANNEL_EVENTS、SYNC_CONVERSATIONS、GET_MESSAGES |
| 400–499 | 服务端下行事件：EVENT_PUSH（统一事件帧） |
| 500–599 | 会话 / 群组管理 |
| 600–699 | 预留（原好友关系命令，已废弃不复用） |
| 700–799 | 用户、设置、文件上传 |
| 800–899 | 管理（admin） |
| 900–999 | 自定义信令透传 |

### 4.3 WebSocket 关闭码

| 码 | 含义 | 客户端行为 |
|---|---|---|
| 1000 / 1001 | 正常关闭 | 退避重连 |
| 1006 | 异常断开 | 退避重连 |
| 4001 | token 过期 | 刷新 token 后立即重连 |
| 4002 | 被同类端的新设备踢下线（超过 D8 配置的同时在线数量） | 不重连 |
| 4003 | 账号封禁 | 不重连 |
| 4004 | SDK 版本过低 | 不重连，提示升级 |
| 4005 | 同设备新连接替换 | 不重连 |
| 4006 | 鉴权超时（5 秒内未鉴权） | 退避重连 |
| 4010 | 服务端过载 | 按 `retry_after` 等待 |
| 4011 | 服务端迁移（发版） | `spread` 窗口内随机延迟后重连 |

### 4.4 错误码

格式 `模块(2 位) + 序号(3 位)`，例如：

| 范围 | 模块 |
|---|---|
| 10xxx | 通用（参数错误、频率限制、内部错误） |
| 11xxx | 鉴权 |
| 20xxx | 消息（不存在、超过撤回时限、内容过长） |
| 30xxx | 频道 / 群组（不是成员、已解散、人数已满、被禁言） |
| 40xxx | 预留（原好友关系错误码，已废弃） |
| 50xxx | 内容审核（预留，本期不返回） |
| 60xxx | 权限 |

错误码定义只在 `api/proto/im/common/v1/errors.proto` 中维护一份，服务端和 SDK 共用生成代码。

### 4.5 事件名称（参考 Stream）

| 类别 | 事件 | seq |
|---|---|---|
| 频道事件 | `message.new` `message.edited` `message.recalled` `message.deleted` `member.added` `member.removed` `member.updated` `channel.created` `channel.updated` `channel.owner_transferred` `channel.dismissed` | `channel_seq` |
| 用户事件 | `conversation.read` `conversation.settings` `conversation.cleared` `conversation.left` `message.hidden` `user.profile_updated` | `user_seq` |
| 瞬时事件 | `peer.read` `custom.signal` `connection.recovered`（SDK 本地产生） | 无 |

---

## 5. 协议定义清单

| 文件 | 主要内容 |
|---|---|
| `common/v1/errors.proto` | 错误码枚举 |
| `common/v1/close_codes.proto` | 关闭码枚举 |
| `common/v1/types.proto` | 分页、时间、扩展字段（`map<string, bytes> extra`） |
| `frame/v1/frame.proto` | `Frame { cmd, req_id, flags, code, msg, body, trace_id }`、`Cmd` 枚举 |
| `frame/v1/auth.proto` | `AuthReq { token, device_id, platform, device_name, app_version, sdk_version, proto_version }`、`AuthResp { uid, server_time, heartbeat_sec, user_seq, config }`；`device_class` 由服务端按 platform 映射，不由客户端上传 |
| `message/v1/message.proto` | `Message`、各内容类型（Text、Image、Voice、Video、File、Command、Custom、System）、`Attachment` |
| `message/v1/ops.proto` | `SendMsgReq/Resp`、`EditMsgReq`、`RecallMsgReq`、`DeleteMsgReq { scope: self / all }`、`ClearHistoryReq`、`MarkReadReq` |
| `channel/v1/channel.proto` | `Channel`、`Conversation`、`GroupInfo`、`GroupMember` |
| `channel/v1/ops.proto` | 建群、改资料、加减成员、角色、禁言、转让、解散、`SyncConversationsReq`、`GetMessagesReq` |
| `event/v1/event.proto` | `Event { type, cid, channel_seq, user_seq, msg_index, operator_uid, created_at, oneof payload }` |
| `sync/v1/sync.proto` | `SyncUserEventsReq { since_seq, limit }`、`SyncChannelEventsReq { cid, after_seq, limit }`、`SyncConversationsReq { since_ts, cursor, limit }`、`GetMessagesReq { cid, anchor_seq, direction, limit }` |
| `user/v1/user.proto` | `User` |
| `internal/v1/gateway.proto` | `Gateway ↔ Logic`：`Uplink`（双向流）、`Push { targets[], frame }`、`Kick`、`Broadcast` |

**规则**
- 所有对外 proto 都通过 `buf breaking` 检查，禁止删除或修改字段编号。
- 新增消息类型和事件只追加，老 SDK 遇到未知类型时降级展示。

---

## 6. 数据存储设计

### 6.1 MySQL 表

> 所有表包含 `created_at`、`updated_at`。下面只列关键字段。

| 表 | 关键字段 | 主键 / 索引 | 分片键 |
|---|---|---|---|
| `users` | uid, nickname, avatar, extra, status, token_version | PK(uid) | uid |
| `devices` | uid, device_id, platform, device_class, push_provider, push_token, logged_out, last_login_at | PK(uid, device_id) | uid |
| `user_seqs` | uid, max_seq, min_seq | PK(uid) | uid |
| `user_events` | uid, seq, type, payload, created_at | PK(uid, seq) | uid |
| `channels` | cid, type, name, avatar, notice, extra, owner_uid, member_count, max_members, mute_all, invite_mode, status, max_seq, min_seq, msg_count, last_msg_seq, last_msg_at, create_req_id | PK(cid) | cid |
| `channel_members` | cid, uid, role, muted_until, inviter_uid, joined_seq, joined_at | PK(cid, uid)；IDX(uid) | cid |
| `user_conversations` | uid, cid, conv_type, peer_uid, joined_seq, left_seq, clear_seq, read_seq, read_msg_index, pinned, pinned_at, muted, created_at, updated_at | PK(uid, cid)；IDX(uid, updated_at) | uid |
| `channel_events` | cid, seq, type, operator_uid, payload, created_at | PK(cid, seq)；IDX(created_at) | cid |
| `messages` | cid, seq, msg_id, client_msg_id, sender_uid, type, content, status, version, msg_index, edited_at, created_at, updated_at | PK(cid, seq)；UK(msg_id)；UK(cid, sender_uid, client_msg_id)；IDX(created_at) | cid |
| `user_hidden_messages` | uid, cid, seq, created_at | PK(uid, cid, seq) | uid |
| `janitor_progress` | task, cursor_val, run_id, updated_at | PK(task) | 不分片 |

**说明**
- `channel_events` 是事实来源（所有带 channel_seq 的事件），`messages` 是消息的物化视图，方便按消息查询、编辑和搜索。两张表在同一个事务中写入（同一 cid 落在同一个分片）。
- 前期单库，表结构按分片键设计，后期按 cid / uid 哈希拆分到多库，不需要改业务代码。
- 数据保留：按 D9 定期清理过期数据（见 §6.4），本期不做冷数据归档。

### 6.2 Redis Key 规划

| Key | 类型 | 内容 | TTL |
|---|---|---|---|
| `route:{uid}` | Hash | `device_id → {gateway_id, conn_id, device_class, login_at}`（JSON） | 180s，心跳续期 |
| `cache:user:{uid}` | Hash | 用户资料、status、token_version | 10min |
| `cache:ch:{cid}` | Hash | 频道信息缓存 | 10min |
| `cache:members:{cid}` | Hash | 群成员缓存 | 10min |
| `rl:{scope}:{key}:{window}` | String | 限流计数 | 窗口长度 |
| `read:pending:{uid}` | Hash | `cid → read_seq` 已读合并写缓冲 | 无 |

> seq 分配方式已改为 MySQL 事务内分配（见 database.md §1.2），不使用 Redis，因此不存在 Redis 故障导致 seq 回退或跳号的问题。

### 6.3 Kafka Topic

| Topic | 生产者 | 消费者 | 分区键 |
|---|---|---|---|
| `im.channel.events` | Logic | push、webhook、analytics | cid |
| `im.user.events` | Logic | push（角标）、webhook | uid |
| `im.push.tasks` | Logic / push | push 发送 worker | uid |
| `im.webhook.retry` | webhook | webhook | webhook_id |

### 6.4 数据保留（D9）

| 项 | 规则 |
|---|---|
| 保留期配置 | 全局默认 365 天，可按会话类型覆盖（单聊 / 群聊 / 系统通知分别配置）；同时支持按条数上限清理；0 表示不限制（详见 database.md §5） |
| 清理范围 | `channel_events`、`messages`、`user_events`、`user_hidden_messages` 中超过保留期的数据；附件通过对象存储的生命周期规则同步过期 |
| 清理方式 | `janitor` 角色每天在低峰期执行；按主键范围小批量删除（每批不超过 5000 行，批与批之间暂停），避免长事务和主从延迟；支持断点续跑 |
| 一致性 | 清理后更新 `channels.min_seq`。同步判定条件为 `min_seq > since_seq + 1`（不能写成 `起点 < min_seq`，否则新用户会被误判为截断），命中时返回 `truncated=true` 和 `min_seq`，客户端不再把这一段当作空洞 |
| 客户端本地 | 本地数据默认不随服务端清理，已同步到本机的消息继续保留；本地保留策略由 App 配置 |
| 不清理 | 频道本身、成员关系、已读状态、封禁记录 |

---

## 7. 服务端模块设计

### 7.1 Gateway（WebSocket 网关）

**职责**：只管连接。不包含业务逻辑。

| 组件 | 说明 |
|---|---|
| `Conn` 接口 | 抽象 Read/Write/Close，第一期用 coder/websocket 实现 |
| `ConnManager` | 256 分片 map：`conn_id → *Conn`、`uid → map[device_id]*Conn` |
| 读循环 | 每连接一个 goroutine；`SetReadLimit(64KB)`；单连接令牌桶限流 |
| 写循环 | 每连接一个 goroutine + 缓冲 channel(256)；写超时 10s；channel 满就断开（慢消费者） |
| 心跳 | 时间轮（1s 刻度），90s 无任何帧就关闭 |
| 鉴权 | 首帧必须是 AUTH，5s 超时（4006）；本地验证 JWT |
| 路由 | 鉴权成功后注册路由；断开时用 Lua 比对删除；同一设备的旧连接被替换（4005）；同类端超出 D8 配置的数量时，踢掉最早登录的设备（4002），或按配置拒绝新登录 |
| 准入控制 | 每秒新握手数上限（令牌桶），超出返回 4010 + 随机 `retry_after` |
| 上行转发 | 业务帧通过 gRPC 双向流转发给 Logic（按 uid 一致性哈希选择 Logic 实例，保证同一用户的请求有序） |
| 下行接收 | 实现 `internal.Gateway` gRPC 服务：Push / Kick / Broadcast |
| 优雅下线 | SIGTERM → 从 etcd 摘除 → 分批发送 4011 → 等待连接迁移 → 退出 |
| 注册 | etcd 租约注册 `gateway_id → grpc 地址` |

### 7.2 Logic（消息主逻辑）

**发送消息主链路（同步部分）**

```
1. 参数校验（长度、类型）
2. 幂等检查：uk_client (cid, sender_uid, client_msg_id) 唯一索引，冲突时查出已有记录直接返回
3. 发送前校验链：ChannelCheck（会话存在，不存在返回 30001）→ DisabledCheck → MutedCheck → RateLimitCheck
4. MySQL 事务内分配 channel_seq（UPDATE channels SET max_seq = LAST_INSERT_ID(max_seq + 1)）
5. 同事务写入 channel_events + messages + user_conversations（发送者已读推进）
6. 返回 SEND_MSG 响应（seq, msg_id）
7. 投递（异步，不阻塞响应）：
   - 查询在线路由，按网关聚合 → 批量 gRPC 推送 EVENT_PUSH（message.new）
   - 写 Kafka im.channel.events → push / webhook / analytics
```

**模块清单**

| 模块 | 说明 |
|---|---|
| `channeltype` | 频道类型配置（messaging / group / system）的加载、缓存、热更新 |
| `channel` | 频道和成员的增删改查、群组管理 |
| `message` | 发送、编辑、撤回、删除 |
| `read` | 已读上报（合并写）、未读计算 |
| `sync` | 用户事件同步、频道事件同步、会话增量同步 |
| `fanout` | 在线投递：查路由 → 按网关聚合 → 批量 gRPC 推送 |
| `seqgen` | seq 分配（MySQL 事务内分配，保证连续不回退） |

### 7.3 其他角色

| 角色 | 职责 |
|---|---|
| `push` | 消费事件 → 判断是否需要推送（离线、免打扰）→ 计算角标 → 调用 APNs / FCM / 厂商通道；令牌失效时清理 |
| `webhook` | 消费事件 → HMAC-SHA256 签名 → 投递；失败按指数退避重试，最多 N 次 |
| `api` | REST：服务端 API（代发消息、建群、批量导入用户、签发 token）、文件上传预签名 |
| `janitor` | 定时任务：过期数据清理（§6.4）、失效推送 token 清理 |

### 7.4 发送前校验（本期实现）

发送消息前的校验链，按顺序执行，任何一步失败即返回错误：

```go
type Check interface {
    Name() string
    Check(ctx context.Context, req *SendContext) error // 返回 nil 或业务错误码
}

// 默认检查链：
// 1. ChannelCheck    会话存在（不存在返回 30001，必须先创建，见 conversation.md）、
//                    状态正常、我是成员（或单聊双方之一）
// 2. DisabledCheck   users.status == 1（未被禁用）
// 3. MutedCheck      channel_members.muted_until 未到期、mute_all == 0
// 4. RateLimitCheck  频率限制
// 5. ModerationCheck 预留：本期返回 nil，不执行任何操作
```

- 「谁能和谁聊天」由会话创建权决定：客户端入口只创建自己参与的会话，业务服务器可用 REST 任意创建。好友等业务约束完全在业务侧。

审核接口（`ModerationCheck`）已预留，后续接入屏蔽词或第三方审核时只需实现 `Check` 接口并注册，不影响发送主链路。

---

## 8. 客户端 SDK 设计

### 8.1 Go Core 分层

| 包 | 职责 |
|---|---|
| `transport` | WebSocket 拨号、读写、关闭码解析 |
| `conn` | 状态机、退避、多地址竞速、心跳、快速探测、网络 / 前后台信号 |
| `protocol` | Frame 编解码、压缩、请求-响应匹配（按连接隔离） |
| `store` | SQLite（每个 uid 一个文件）、迁移、FTS5 |
| `sender` | 同会话串行发送、无连接立即失败、超时与结果未知判定 |
| `syncer` | user_seq 同步、channel_seq 同步、空洞检测、按优先级懒加载 |
| `event` | 事件总线（按 `(cid, seq)` 幂等写入后再分发） |
| `client` | 组装以上各模块，管理登录 / 登出生命周期 |
| `api` | gomobile 导出层 |

### 8.2 gomobile 导出 API（草案）

```go
// 只使用 gomobile 支持的类型：string、int64、bool、[]byte、导出的 struct 和 interface
type Listener interface {
    OnConnectionState(state int, reason int)
    OnEvent(eventType string, payload []byte) // payload 为 protobuf 编码的 Event
}

type TokenProvider interface {
    FetchToken() (string, error) // 原生层调用业务服务器获取 token
}

type Callback interface {
    OnSuccess(data []byte)
    OnError(code int, msg string)
}

func NewClient(configPB []byte, dataDir string) (*Client, error)
func (c *Client) SetListener(l Listener)
func (c *Client) SetTokenProvider(p TokenProvider)
func (c *Client) Login(uid string, cb Callback)
func (c *Client) Logout(cb Callback)
func (c *Client) SetAppState(foreground bool)
func (c *Client) SetNetworkState(available bool, netType int)

func (c *Client) GetConversations(reqPB []byte, cb Callback)    // 会话列表
func (c *Client) GetConversation(reqPB []byte, cb Callback)      // 单个会话
func (c *Client) GetMessagesLocal(reqPB []byte, cb Callback)     // 本地消息查询
func (c *Client) GetMessagesRemote(reqPB []byte, cb Callback)    // 服务端消息拉取
func (c *Client) SendMessage(reqPB []byte, cb Callback) string   // 返回 client_msg_id
func (c *Client) EditMessage(reqPB []byte, cb Callback)
func (c *Client) RecallMessage(reqPB []byte, cb Callback)
func (c *Client) DeleteMessage(reqPB []byte, cb Callback)
func (c *Client) ClearHistory(reqPB []byte, cb Callback)
func (c *Client) MarkRead(reqPB []byte, cb Callback)
func (c *Client) SetConversationPinned(reqPB []byte, cb Callback)
func (c *Client) SetConversationMuted(reqPB []byte, cb Callback)
func (c *Client) SearchLocal(reqPB []byte, cb Callback)
// 群组管理接口略，同样使用 reqPB + Callback 模式
```

### 8.3 原生封装层职责

| 职责 | iOS | Android |
|---|---|---|
| 模型转换 | protobuf bytes → Swift struct | protobuf bytes → Kotlin data class |
| 线程 | 回调切回主线程（`DispatchQueue.main`） | 回调切到主线程（`Dispatchers.Main`） |
| 网络监听 | `NWPathMonitor` | `ConnectivityManager.NetworkCallback` |
| 前后台 | `UIApplication` 通知 + `beginBackgroundTask` | `ProcessLifecycleOwner` |
| 异步风格 | `async/await` + `AsyncStream` | 挂起函数 + `Flow` |
| 推送 token | APNs token 上报 | 各厂商 token 上报 |

### 8.4 Flutter 插件

- 用 `pigeon` 定义 Dart ↔ 原生接口，生成类型安全的代码
- 方法调用：Dart → MethodChannel → 原生封装层 → Go Core
- 事件：Go Core → 原生封装层 → EventChannel → Dart `Stream`
- 数据跨通道时传 protobuf bytes，Dart 端用生成的 protobuf 类解码，不要逐字段转换

---

## 9. 开发阶段计划

> 每个任务有编号，方便审核和跟踪。「估时」列单位为人天（pd），按常规人工开发估算，**只作为相对工作量的参考**；1 人 + AI 的实际周期以下表和 §14 为准。
> 「依赖」列为前置任务编号。
> 只有一个人，所以各阶段**按顺序执行**，不并行。执行顺序和阶段编号不完全一致：P12 提前到 P7 之前。

### 阶段总览（按执行顺序）

| 顺序 | 阶段 | 名称 | 周次 | 时长 |
|---|---|---|---|---|
| 1 | P0 | 工程基建 | 第 1 周 | 0.5 周 |
| 2 | P1 | 协议与公共库 | 第 1–2 周 | 1 周 |
| 3 | P2 | 网关 | 第 2–4 周 | 2 周 |
| 4 | P3 | Logic 消息主链路 | 第 4–6 周 | 2.5 周 |
| 5 | P4 | Go Core SDK | 第 7–9 周 | 3 周 |
| 6 | P5 | 消息操作 | 第 10–11 周 | 1.5 周 |
| 7 | P6 | 群聊 | 第 11–13 周 | 2 周 |
| 8 | P12 | REST API、Webhook、文件上传 | 第 13–14 周 | 1.5 周 |
| 9 | P7 | 发送前校验、权限 | 第 15–17 周 | 2.5 周 |
| 10 | P11 | iOS / Android / Flutter SDK | 第 18–22 周 | 5 周 |
| 11 | P9 | 离线推送 | 第 23–25 周 | 3 周 |
| 12 | P10 | 数据保留与清理 | 第 26 周 | 0.5 周 |
| 13 | P13 | 稳定性：压测、故障演练、监控、部署 | 第 27–30 周 | 4 周 |
| 14 | P14 | 灰度上线 | 第 31 周起 | 1 周以上 |

**里程碑**

| 里程碑 | 时间 | 标志 |
|---|---|---|
| M1 | 第 6 周末 | 临时 imcli 能单聊收发，断线后按 seq 同步，不丢不重（P3 验收） |
| M2 | 第 9 周末 | Go Core SDK 完成，重连方案的必测场景在 imcli 上通过 |
| M3 | 第 17 周末 | 服务端核心功能完成：消息操作、群聊、REST API、文件上传、发送前校验、权限 |
| M4 | 第 22 周末 | iOS / Android / Flutter SDK 和示例 App 可用，**可以开始内部试用** |
| M5 | 第 26 周末 | 推送、数据保留完成，功能冻结 |
| M6 | 第 30 周末 | 压测和故障演练达标，两种部署形态都验证通过 |
| M7 | 第 31 周起 | 灰度上线 |

---

### P0 工程基建（第 1 周）

| 编号 | 任务 | 估时 | 依赖 | 交付物 |
|---|---|---|---|---|
| P0-1 | 初始化 monorepo：目录结构、go.mod（server、sdk/core）、.gitignore、README | 0.5 | — | 仓库骨架 |
| P0-2 | Makefile 与脚本 | 0.5 | P0-1 | §3 的全部 make 目标（先用占位实现） |
| P0-3 | docker-compose 本地环境：MySQL、Redis（单实例，另提供 3 主 Cluster 配置用于验证 K8s 形态）、Kafka（KRaft）、etcd、MinIO、Prometheus、Grafana、Jaeger | 1.5 | P0-1 | `make dev-up` 一键启动 |
| P0-4 | golangci-lint 配置、buf 配置、pre-commit | 0.5 | P0-1 | lint 规则 |
| P0-5 | CI 流水线：lint → 单元测试 → 构建 → proto breaking 检查 | 1 | P0-2 | PR 自动检查 |
| P0-6 | 编写 ADR 模板，记录 §0 的决策结果；创建 docs/PROGRESS.md | 0.5 | — | docs/adr/、PROGRESS.md |
| P0-7 | `imserver` 单二进制骨架：`--roles` 参数、角色注册、生命周期管理、优雅退出（§2.4） | 1 | P0-1 | `imserver --roles=all` 能启动和退出 |

**验收**：新成员 clone 仓库后，30 分钟内能跑起本地环境并通过 CI。

---

### P1 协议与公共库（第 1–2 周）

| 编号 | 任务 | 估时 | 依赖 | 交付物 |
|---|---|---|---|---|
| P1-1 | 编写 §5 全部 proto 文件，含详细注释 | 3 | P0-4 | api/proto |
| P1-2 | 代码生成：Go（服务端、SDK）、Swift、Kotlin、Dart | 1 | P1-1 | 生成代码 + make proto |
| P1-3 | `pkg/errs`：错误码、错误包装、gRPC status 转换 | 0.5 | P1-1 | |
| P1-4 | `pkg/snowflake`：节点号从 etcd 租约获取，带时钟回拨保护 | 1 | P0-3 | 单测覆盖时钟回拨 |
| P1-5 | `pkg/logx`、`pkg/metrics`、`pkg/tracing`、`pkg/config`（热加载） | 1.5 | P0-1 | |
| P1-6 | `pkg/timewheel`、`pkg/shardmap`、`pkg/ratelimit` | 1.5 | P0-1 | 单测 + benchmark |
| P1-7 | `internal/auth`：JWT 签发与校验（ES256），密钥轮换支持 | 1 | P1-3 | |
| P1-8 | 数据库迁移脚本：§6.1 全部表；sqlc 查询基础定义 | 2 | P0-3 | migrations/、sqlc/ |
| P1-9 | 协议文档 docs/design/protocol.md | 1 | P1-1 | |

**验收**：proto 通过 buf lint；所有基础库单测覆盖率 ≥ 80%；迁移脚本可正向、反向执行。

---

### P2 网关（第 2–4 周）

| 编号 | 任务 | 估时 | 依赖 | 交付物 / 说明 |
|---|---|---|---|---|
| P2-1 | `Conn` 接口与 coder/websocket 实现；读循环、写循环、缓冲区复用（sync.Pool） | 2 | P1-2 | |
| P2-2 | `ConnManager`：分片 map，按 conn_id / uid / device_id 查找 | 1 | P1-6 | |
| P2-3 | 鉴权流程：首帧 AUTH、5s 超时、JWT 校验、版本检查（4004） | 1 | P1-7 | |
| P2-4 | 心跳：时间轮驱动、90s 空闲超时、任意帧刷新 | 1 | P1-6 | |
| P2-5 | 路由注册：Redis Hash、TTL 续期、**Lua 比对删除**、同一设备旧连接替换（4005）；多端策略（D8）：按配置把平台映射到端类型并计数，超出数量时踢掉最早登录的设备（4002）或拒绝新登录；配置热更新 | 2.5 | P2-2 | 竞态单测、多端数量单测 |
| P2-6 | 准入控制：握手令牌桶、4010 + 随机 retry_after | 1 | P1-6 | |
| P2-7 | 单连接限流、帧大小限制、慢消费者断开 | 1 | P2-1 | |
| P2-8 | 上行：gRPC 双向流到 Logic，按 uid 一致性哈希；Logic 实例变化时平滑迁移 | 2 | P1-2 | |
| P2-9 | 下行：实现 `internal.Gateway` gRPC 服务（Push、Kick、Broadcast，支持批量） | 1.5 | P2-2 | |
| P2-10 | etcd 注册与发现 | 1 | P0-3 | |
| P2-11 | 优雅下线：摘除 → 分批 4011 → 等待 → 退出 | 1.5 | P2-10 | |
| P2-12 | 指标：连接数、握手速率、各关闭码计数、写队列长度、帧收发量 | 1 | P1-5 | |
| P2-13 | 单元测试 + 集成测试（模拟客户端） | 2 | 以上 | |

**验收**
- 单网关 5 万连接下内存稳定、无 goroutine 泄漏（压测前的初步验证）
- 路由竞态测试：快速重连 1000 次，路由始终指向最新连接
- 优雅下线：下线过程中没有连接收到 1006

---

### P3 Logic 消息主链路（第 4–6 周）

| 编号 | 任务 | 估时 | 依赖 | 交付物 / 说明 |
|---|---|---|---|---|
| P3-1 | gRPC 服务骨架，接收网关上行帧，按 cmd 分发到处理器 | 1 | P1-2 | |
| P3-2 | `channeltype`：配置模型、内置 messaging / group / system 三种类型、热加载 | 1.5 | P1-8 | |
| P3-3 | `seqgen`：MySQL 事务内分配（详见 [database.md](design/database.md) §1.2） | 1.5 | P1-8 | 连续性单测 |
| P3-4 | 单聊频道：按 cid 规则自动创建，成员为双方 | 1 | P3-2 | |
| P3-5 | 发送消息：幂等 → 校验 → seq → 事务落库 → ACK | 3 | P3-3 | |
| P3-6 | `fanout`：查路由 → 按网关聚合 → 批量推送完整事件 | 2 | P2-9 | |
| P3-7 | 同步接口：`SYNC_USER_EVENTS`、`SYNC_CHANNEL_EVENTS`（按 seq 区间分页）、`SYNC_CONVERSATIONS` | 3 | P3-5 | |
| P3-9 | 已读：`MARK_READ` 合并写（1s 窗口）、`peer.read` 推给单聊对方、`conversation.read` 推给自己其他端、未读计算 | 2 | P3-5 | |
| P3-11 | 会话列表：`SYNC_CONVERSATIONS`（置顶 → 最后消息时间排序、分页） | 2 | P3-5 | |
| P3-12 | 会话设置：置顶、免打扰 → 写用户事件 | 1 | P3-7 | |
| P3-13 | Kafka 生产：`im.channel.events`、`im.user.events` | 1 | P0-3 | |
| P3-14 | `tools/imcli` 命令行客户端（临时版，直接用协议，P4 完成后切换到 Go Core） | 1.5 | P2、P3-5 | |
| P3-15 | 集成测试：收发、多端、离线同步 | 2 | 以上 | |

**验收（M1）**
- 两个 imcli 单聊收发，ACK、已读、未读数正确
- 一方断网期间对方发 100 条，恢复后按顺序全部收到，无重复
- 同一账号两台设备在线，消息和已读状态双向同步

---

### P4 Go Core SDK（第 7–9 周）

| 编号 | 任务 | 估时 | 依赖 | 交付物 / 说明 |
|---|---|---|---|---|
| P4-1 | `transport`：拨号、分段超时（TCP 5s / TLS 5s / 鉴权 5s）、关闭码解析 | 1.5 | P1-2 | |
| P4-2 | `protocol`：帧编解码、请求-响应表（按连接隔离）、单请求超时 | 1.5 | P4-1 | |
| P4-3 | `conn` 状态机：全部状态与转换（见重连方案） | 2 | P4-2 | 状态转换表单测 |
| P4-4 | 退避算法：首次立即、指数 + 抖动、稳定 60s 后清零、信号打断等待 | 1 | P4-3 | |
| P4-5 | 关闭码分类处理：4001 刷新 token、Fatal 类停止、4010 / 4011 按服务端时间等待 | 1 | P4-3 | |
| P4-6 | 心跳与快速探测（请求超时、回到前台、网络切换） | 1 | P4-3 | |
| P4-7 | 多地址竞速建连、地址列表缓存、最优地址记忆、HTTPDNS 接口（由原生层注入实现） | 2 | P4-1 | |
| P4-8 | `store`：SQLite 表结构（§六 SDK 存储）、迁移机制、每个 uid 独立文件、批量事务写入 | 3 | — | |
| P4-9 | FTS5 本地全文索引（trigram 分词） | 1.5 | P4-8 | |
| P4-10 | 发送失败处理：无连接时立即失败（本地码 1001）、同会话串行、请求超时判定、重试由调用方用同一 `client_msg_id` 触发（服务端幂等） | 1.5 | P4-8 | |
| P4-11 | `syncer`：user_seq 同步、channel_seq 同步、空洞检测（seq 严格连续，直接检测跳号）、大空洞只拉最新页 + 标记、按优先级懒加载 | 3 | P4-8 | |
| P4-12 | 事件幂等写入 + 事件总线 | 1.5 | P4-8 | |
| P4-13 | 恢复流程：鉴权 → 用户事件同步 → 会话增量同步 → 频道事件同步 → `connection.recovered` | 1.5 | P4-10、P4-11 | |
| P4-14 | 业务接口：会话列表、历史消息（本地 + 远程分开）、发送、已读、会话设置、本地搜索 | 3.5 | P4-13 | |
| P4-15 | `api` gomobile 导出层（§8.2） | 2 | P4-14 | |
| P4-16 | SDK 日志：本地滚动文件、级别控制、日志上传接口 | 1 | — | |
| P4-17 | imcli 切换为基于 Go Core 实现 | 1 | P4-14 | |
| P4-18 | 测试：单元测试 + 对接本地环境的集成测试 + 弱网测试（toxiproxy） | 3 | 以上 | |

**验收（M2）**
- 重连方案 §七 中所有「必测场景」在 imcli 上通过（平台相关场景除外）
- `gomobile bind` 在 iOS 和 Android 上编译通过，包体每个架构 ≤ 12MB

---

### P5 消息操作（第 10–11 周）

| 编号 | 任务 | 估时 | 依赖 | 说明 |
|---|---|---|---|---|
| P5-1 | 全部消息内容类型的服务端校验 | 1 | P3-5 | |
| P5-2 | 编辑：`message.updated`，带版本号和 `edited_at`，可配置时限 | 1.5 | P3-5 | |
| P5-3 | 撤回：`message.deleted(recall)`，本人 2 分钟内（可配置），管理员不限 | 1 | P3-5 | |
| P5-4 | 删除（所有人）：管理员 / 系统，软删除 | 0.5 | P5-3 | |
| P5-5 | 删除（仅自己）：`user_hidden_messages` + 用户事件 | 1 | P3-7 | |
| P5-6 | 清空历史：`clear_seq` + 用户事件；同步、查询、搜索都要遵守 | 1 | P3-7 | |
| P5-11 | SDK 对应实现与本地状态更新（编辑、撤回、删除在 UI 层的展示规则） | 3 | P4-14 | |
| P5-12 | 测试：离线期间发生的编辑 / 撤回，上线后状态正确 | 1.5 | 以上 | |

---

### P6 群聊（第 11–13 周）

| 编号 | 任务 | 估时 | 依赖 | 说明 |
|---|---|---|---|---|
| P6-1 | 建群、改资料、公告、解散、转让群主 | 2 | P3 | 每个操作生成频道事件 |
| P6-2 | 邀请、移除、主动退群；新成员 `joined_seq`（看不到入群前的消息） | 1.5 | P6-1 | |
| P6-3 | 角色与禁言：成员禁言（带时长）、全员禁言 | 1 | P6-1 | |
| P6-4 | 群写扩散：500 人以下同步扩散；以上走 Kafka 异步扩散 worker | 2 | P3-6 | |
| P6-5 | 大群读扩散模式：只维护频道时间线；在线推送按「频道有更新」合并通知（200ms 窗口） | 2.5 | P6-4 | |
| P6-6 | 群已读：按 `read_seq ≥ msg_seq` 统计；小群返回列表，大群只返回数量 | 1.5 | P3-9 | |
| P6-7 | 成员列表版本号 + 增量同步 | 1.5 | P6-2 | |
| P6-8 | SDK：群管理接口、成员缓存、群事件处理 | 3 | P4 | |
| P6-9 | 测试：2000 人群压测（发送延迟、扩散耗时） | 1.5 | 以上 | |

---

### P7 发送前校验、权限（第 15–17 周）

> 内容审核（屏蔽词、异步审核、举报）本期不做，接口已在协议层预留（错误码 50xxx）。
> 「谁能和谁聊天」由会话创建权控制（参考 Stream Chat），IM 不感知好友关系。详见 [conversation.md](design/conversation.md)。

| 编号 | 任务 | 估时 | 依赖 | 说明 |
|---|---|---|---|---|
| P7-2 | 会话创建：`CREATE_CONVERSATION`（cmd 501，cid 按 uid 排序生成、幂等）+ REST `POST /conversations`；创建事件 110；重新创建（left_seq>0）的恢复逻辑 | 2 | P3-2、P3-5 | 必须逐行审核 |
| P7-3 | 权限：user / admin 两级 + 群主 / 群管理员 / 成员；默认策略；缓存 | 2.5 | P3-2 | |
| P7-5 | 禁用账号检查（users.status）、禁言检查（channel_members.muted_until、mute_all） | 1.5 | P7-3 | |
| P7-6 | 频率限制 | 1 | P7-3 | |
| P7-12 | SDK：`CreateConversation` 接口、30001 错误处理（引导先创建会话） | 1 | P4 | |
| P7-13 | 测试 | 2 | 以上 | |

---

### P9 离线推送（第 23–25 周）

| 编号 | 任务 | 估时 | 依赖 | 说明 |
|---|---|---|---|---|
| P9-1 | 设备与推送 token 注册接口；token 失效清理 | 1 | P1-8 | |
| P9-2 | 推送决策：离线判断（含 iOS 后台）、免打扰、隐私模式（不显示正文） | 2 | P3-13 | |
| P9-3 | 角标计算（排除免打扰），随推送下发 | 1 | P3-9 | |
| P9-4 | APNs 适配器（HTTP/2，token 认证） | 1.5 | P9-2 | |
| P9-5 | FCM 适配器 | 1 | P9-2 | |
| P9-6 | 华为、荣耀、小米、OPPO、vivo、魅族适配器（各自鉴权、消息分类、频控） | 6 | P9-2 | 需要你在第 1 周就开始申请各厂商账号和 IM 消息分类 |
| P9-7 | 推送合并：同一会话短时间内多条只推一次（显示「N 条新消息」） | 1 | P9-2 | |
| P9-8 | 推送失败重试、各通道发送成功率指标 | 1 | P9-4 | |
| P9-9 | SDK / 原生层：token 获取与上报、点击推送跳转会话 | 2 | P11-2、P11-6 | |
| P9-10 | 测试：各品牌真机 | 2 | 以上 | |

---

### P10 数据保留与清理（第 27 周）

> D5 取消云端搜索后，P10 改为 D9 数据保留。本地搜索已经包含在 P4-9 和 P4-14 中。

| 编号 | 任务 | 估时 | 依赖 | 说明 |
|---|---|---|---|---|
| P10-1 | 保留期配置：全局默认 365 天 + 按频道类型覆盖，支持热更新 | 0.5 | P3-2 | |
| P10-2 | janitor 清理任务：etcd 锁、小批量删除、限速、断点续跑、指标 | 2 | P0-7 | |
| P10-3 | 清理后更新 `channels.min_seq`；同步接口返回 `truncated` 和 `min_seq` | 1 | P3-7 | 字段在 P1-1 中预先定义 |
| P10-4 | SDK：处理 `truncated`（不当作空洞、不重复拉取）；历史消息加载到 `min_seq` 时提示「更早的消息已过期」 | 1 | P4-11 | |
| P10-5 | 对象存储附件的生命周期规则（与保留期一致） | 0.5 | P12-4 | |
| P10-6 | 测试：清理过程中并发收发不受影响；离线时间超过保留期的客户端上线后同步正确 | 1 | 以上 | |

---

### P11 iOS / Android / Flutter SDK（第 18–22 周）

| 编号 | 任务 | 估时 | 依赖 | 说明 |
|---|---|---|---|---|
| P11-1 | gomobile 构建脚本：iOS（arm64 真机 + arm64/x86_64 模拟器）、Android（arm64-v8a、armeabi-v7a、x86_64）；`-ldflags="-s -w" -trimpath` | 2 | P4-15 | |
| P11-2 | iOS：Swift 封装（模型、async/await、AsyncStream、主线程分发） | 5 | P11-1 | |
| P11-3 | iOS：网络监听、前后台（beginBackgroundTask）、APNs token、HTTPDNS 注入 | 2 | P11-2 | |
| P11-4 | iOS：SPM + CocoaPods 分发 | 1 | P11-2 | |
| P11-5 | iOS 示例 App：登录、会话列表、聊天页、群管理、搜索 | 5 | P11-2 | |
| P11-6 | Android：Kotlin 封装（模型、协程、Flow、主线程分发） | 5 | P11-1 | |
| P11-7 | Android：网络监听、前后台、各厂商推送 SDK 集成 | 3 | P11-6 | |
| P11-8 | Android：Maven 发布、ProGuard 规则 | 1 | P11-6 | |
| P11-9 | Android 示例 App | 5 | P11-6 | |
| P11-10 | Flutter：pigeon 接口定义、iOS / Android 两端实现 | 4 | P11-2、P11-6 | |
| P11-11 | Flutter：Dart API（Stream 事件、protobuf 解码）、示例 App | 4 | P11-10 | |
| P11-12 | 三端 API 一致性检查清单与文档 | 1.5 | 以上 | |
| P11-13 | 真机测试：重连方案 §七 中的平台相关场景 | 3 | 以上 | |

---

### P12 REST API、Webhook、文件上传（第 13–14 周）

| 编号 | 任务 | 估时 | 依赖 | 说明 |
|---|---|---|---|---|
| P12-1 | API 服务骨架：服务端鉴权（API Key + 签名）、限流、OpenAPI 文档 | 1.5 | P1 | |
| P12-2 | 服务端 API：签发用户 token、导入 / 更新用户、代发消息、建群、管理成员、查询消息、查询会话 | 3 | P12-1 | 复用 Logic 的同一套处理器（gRPC 调用）；会话创建处理器与 cmd 501 共用（P7-2） |
| P12-3 | Webhook 服务：订阅配置、HMAC 签名、指数退避重试、死信记录 | 2 | P3-13 | |
| P12-4 | 文件上传：预签名 URL（分片上传、断点续传）、文件类型和大小限制、缩略图生成（图片） | 2 | D4 | |
| P12-5 | SDK：上传接口（进度回调、取消、失败重试），消息发送前自动上传附件 | 2.5 | P4 | |

---

### P13 稳定性（第 28–30 周）

| 编号 | 任务 | 估时 | 依赖 | 说明 |
|---|---|---|---|---|
| P13-1 | 压测工具 `tools/stress`：模拟 N 万连接、可配置收发比例、单聊 / 群聊混合场景、延迟统计 | 3 | P4 | |
| P13-2 | 单网关连接数压测与调优（内核参数、内存、GC） | 3 | P13-1 | 达到 D10 目标 |
| P13-3 | 消息吞吐压测与调优（数据库、Redis、Kafka 瓶颈） | 4 | P13-1 | |
| P13-4 | 重连风暴演练：10 万连接同时断开重连 | 2 | P13-1 | 准入控制生效、服务无雪崩 |
| P13-5 | 故障演练：杀网关、杀 Logic、Redis 主从切换、Kafka 节点宕机、MySQL 主从切换、网络分区 | 4 | — | 每项写出演练报告 |
| P13-6 | Grafana 大盘：网关、Logic、推送、存储、SDK 上报指标 | 2 | P1-5 | |
| P13-7 | 告警规则 + 值班手册（runbook） | 2 | P13-6 | |
| P13-8 | 部署：Helm Chart（按角色拆分、HPA、PDB、优雅下线时长）+ 单机部署包（docker-compose、Nginx 配置、一键安装 / 升级 / 备份脚本） | 3 | P0-7 | |
| P13-9 | 安全检查：依赖漏洞扫描（govulncheck）、接口鉴权审查、限流覆盖 | 2 | — | |
| P13-10 | 网关滚动发布演练：全程消息零丢失 | 1 | P13-8 | |
| P13-11 | 单机形态验证：8C16G 容量压测、进程重启和机器重启后的恢复、数据备份与恢复演练 | 2 | P13-8 | |

---

### P14 灰度上线（第 31 周起）

| 编号 | 任务 | 估时 | 说明 |
|---|---|---|---|
| P14-1 | 生产环境部署、配置核对 | 2 | |
| P14-2 | 内部员工灰度 | 2 | 观察关键指标 |
| P14-3 | 1% → 10% → 50% → 100% 放量 | 持续 | 每一级停留至少 24 小时 |
| P14-4 | 回滚预案演练 | 1 | |

---

## 10. 测试策略

| 层级 | 范围 | 工具 | 要求 |
|---|---|---|---|
| 单元测试 | 所有 pkg、处理器、SDK 模块 | testing + testify | 核心模块覆盖率 ≥ 80% |
| 集成测试 | 服务 + 真实依赖 | testcontainers-go | 每个 PR 运行 |
| 端到端测试 | 多个 imcli 客户端模拟真实场景 | 自研脚本 | 每天运行 |
| 弱网测试 | SDK 重连、同步 | toxiproxy、tc netem、Network Link Conditioner | 每个 SDK 版本 |
| 压测 | 连接数、吞吐、延迟 | tools/stress | 每个里程碑 |
| 故障演练 | 依赖故障、节点故障 | tools/chaos | 上线前全部通过 |
| 兼容性测试 | 老 SDK 连新服务端 | 保留上一版本的 SDK 二进制 | 每次发版 |
| 真机测试 | iOS / Android 主流机型、各厂商推送 | 测试人员 | 每个 SDK 版本 |

**必须有自动化用例的核心场景**
1. 发送幂等（同一个 client_msg_id 重发 10 次只存一条）
2. 断线期间收发、重连后不丢不重、顺序正确
3. 路由替换竞态
4. seq 跳号（Redis 故障恢复后）客户端不误判空洞
5. 离线期间的编辑、撤回、删除、清空历史，上线后状态正确
6. 多端已读同步
7. 退群后收不到新消息
8. 封禁、禁言的拦截
9. 多端数量限制：同类端超出配置数量时，踢掉最早登录的设备
10. 数据过期清理后，同步时不把已清理的区间误判为空洞

---

## 11. CI/CD 与发布

| 流水线 | 触发 | 步骤 |
|---|---|---|
| PR 检查 | 每个 PR | buf lint + breaking → golangci-lint → 单元测试 → 集成测试 → 构建 |
| 主干构建 | 合并到 main | 以上 + 构建镜像 → 推送到镜像仓库 → 部署测试环境 → 端到端测试 |
| SDK 构建 | 打 tag `sdk/vX.Y.Z` | gomobile 构建 → iOS / Android / Flutter 打包 → 发布到私有仓库 |
| 服务发布 | 打 tag `server/vX.Y.Z` | 构建 imserver 镜像 + 单机部署包 + Helm Chart → 预发环境 → 人工审批 → 生产灰度 |

**版本规则**
- 服务端与 SDK 独立版本，使用语义化版本号
- 服务端至少兼容最近 N 个 SDK 次版本（N 待定，建议 6 个月内的所有版本）
- 协议版本号 `proto_version` 只在不兼容变更时递增（原则上不做不兼容变更）

---

## 12. 可观测性

| 类别 | 指标 / 内容 |
|---|---|
| 网关 | 在线连接数、握手速率、准入拒绝数、各关闭码计数、写队列长度、慢消费者断开数、goroutine 数 |
| Logic | 各 cmd 的 QPS 与延迟、发送前各校验步耗时与拦截数、seq 分配延迟、扩散耗时、数据库与 Redis 延迟 |
| 消息 | 端到端延迟（发送方 ACK 时间 → 接收方收到时间，由 SDK 上报）、ACK 超时率、重发率 |
| 推送 | 各通道发送量、成功率、token 失效率 |
| 存储 | 慢查询、连接池、Kafka 消费延迟（lag） |
| SDK 上报 | 连接成功率、首次连接耗时、重连次数与耗时、恢复耗时、同步耗时、崩溃 |
| 链路追踪 | trace_id 从 SDK 贯穿网关、Logic、存储、Kafka 消费者 |
| 告警 | 连接数骤降 > 10%、消息延迟 P99 > 1s、Kafka lag 持续增长、错误率 > 1%、推送成功率 < 95% |

---

## 13. 风险与应对

| 风险 | 可能性 | 影响 | 应对 |
|---|---|---|---|
| gomobile 类型限制导致 API 别扭 | 高 | 中 | 统一用 protobuf bytes + Callback 模式（已在 §8.2 设计） |
| gomobile 包体过大 | 中 | 中 | 裁剪依赖、strip 符号；如超标评估改用 c-shared + 手写 C 头文件 |
| 国内厂商推送接入周期长 | 高 | 中 | **第 1 周就启动**各厂商开发者账号和 IM 消息分类申请（只能由你本人办理）；P9 排在第 23 周，申请时间足够 |
| 大群扩散性能不足 | 中 | 高 | 读扩散模式（P6-5）+ 合并通知；压测提前到 P6-9 |
| seq 分配成为热点 | 低 | 高 | MySQL 行锁按 cid 串行分配；单会话写入上限约 1000~2000 条/秒，对单聊群聊足够 |
| SQLite 在低端安卓机上慢 | 中 | 中 | 批量事务写入、WAL 模式、索引审查 |
| 第三方审核接口延迟或不可用 | 中 | 中 | 本期不接入审核，接口已预留 |
| 需求变更 | 中 | 中 | 频道类型配置化 + 自定义消息类型，减少需要改代码的情况 |
| 一人开发，审核和测试成为瓶颈 | 高 | 高 | AI 产出代码的速度远超一个人的审核速度：按 §16.3 划定必审清单，其余代码靠自动化测试把关；严格按任务粒度提交 |
| AI 生成的代码存在隐蔽的并发或一致性缺陷 | 中 | 高 | 核心路径强制 `-race` 测试和竞态用例；§16.3 清单中的模块逐行审核 |
| 单机形态没有高可用 | 确定 | 中 | 文档写明适用场景；提供备份和恢复脚本（P13-8）；需要高可用时切换到 K8s 形态 |
| 单机形态资源紧张（Kafka、MySQL 等全部依赖在同一台机器上） | 中 | 中 | 单机配置文件调低各组件内存；P13-11 实测容量；必要时把 D3 改为 NATS，降低资源占用 |
| 进度延后 | 中 | 中 | 可以按这个顺序裁剪：P9 国内厂商通道（先只做 APNs + FCM）→ P10 数据保留 → P13 部分演练项 |

---

## 14. 排期汇总

基于 D14：1 人 + AI 编写代码。

### 14.1 按月排期

| 月份 | 周次 | 内容 | 里程碑 |
|---|---|---|---|
| 第 1 月 | 1–4 | P0 工程基建、P1 协议与公共库、P2 网关 | |
| 第 2 月 | 5–9 | P3 Logic 主链路、P4 Go Core SDK | M1（第 6 周）、M2（第 9 周） |
| 第 3–4 月 | 10–17 | P5 消息操作、P6 群聊、P12 API 与上传、P7 发送前校验与权限 | M3（第 17 周） |
| 第 5 月 | 18–22 | P11 iOS / Android / Flutter SDK | M4（第 22 周）：可以开始内部试用 |
| 第 6 月 | 23–26 | P9 推送、P10 数据保留 | M5（第 26 周）：功能冻结 |
| 第 7–8 月 | 27–31 起 | P13 稳定性、P14 灰度 | M6（第 30 周）、M7 |

### 14.2 分工

| 角色 | 负责 |
|---|---|
| 你 | 决策与审核、联调、真机测试、第三方账号与证书、服务器与部署、压测环境 |
| AI | 编码、单元测试与集成测试、脚本、文档、问题排查、辅助代码审查 |

### 14.3 关于估时

- §9 各任务的人天合计约 260 pd，按常规人工开发大约需要一年。1 人 + AI 排为约 31 周，前提是编码由 AI 完成，而你每天有足够时间审核和测试。
- 主要不确定性有三点：① 你的审核和测试时间（最大瓶颈）；② 真机和国内厂商推送联调；③ 压测调优。建议在 M2（第 9 周）后根据实际速度重新校准一次排期。
- 如果需要更早用起来：M4（第 22 周）之后，可以先以「单聊 + 群聊 + 三端 SDK」内部试用，同时继续后续阶段。

---

## 15. 编码规范

1. **错误处理**：不吞错误；跨服务边界统一转换为错误码；日志里带上 trace_id、uid、cid。
2. **context**：所有 I/O 函数第一个参数是 `context.Context`，必须设置超时。
3. **goroutine**：每个 goroutine 都要有明确的退出路径；禁止裸 `go func()`，统一使用带 recover 和日志的封装。
4. **并发安全**：共享状态优先用 channel 或分片锁；PR 中涉及并发的代码必须带 `-race` 测试。
5. **配置**：禁止硬编码超时、限额、阈值，全部放入配置。
6. **SQL**：通过 sqlc 编写；所有查询必须走索引（CI 中做 EXPLAIN 检查，二期）。
7. **proto**：只追加字段，不删除、不修改编号；必须有注释。
8. **日志级别**：生产环境默认 info；连接级别的高频日志使用采样。
9. **代码评审**：至少一人审核；涉及协议、存储结构、网关的改动需要两人审核。
10. **提交信息**：`<任务编号> <模块>: <说明>`，例如 `P2-5 gateway: 路由注销改为比对删除`。

---

## 16. AI 协作开发方式

### 16.1 工作流程

每个任务（例如 P2-5）按以下步骤完成：

1. 你指定任务编号，也可以一次指定一组相关任务。
2. AI 阅读本计划、相关代码和已有 ADR，先简述实现思路。属于 §16.3 必审清单的任务，等你确认思路后再写代码。
3. AI 编写实现和测试，运行 `make lint`、`make test`（需要时加 `make test-integration`），全部通过后交给你审核。
4. 你审核 diff，提出修改意见或通过。
5. 提交（一个任务一个提交，提交信息带任务编号），并更新 docs/PROGRESS.md。

### 16.2 任务粒度

- 一次提交的改动控制在 500 行左右（不含生成代码），超出就拆分。
- 每个任务都要带测试，没有测试的代码不算完成。
- 每个阶段结束时运行该阶段的验收用例，结果记录到 PROGRESS.md。

### 16.3 必须由你逐行审核的代码

这些地方出错会导致丢消息、串消息或数据损坏，而且测试不一定能发现：

| 模块 | 任务 |
|---|---|
| 协议字段定义（发布后不能修改编号） | P1-1 |
| 鉴权与 token | P1-7、P2-3 |
| 路由注册、比对删除、多端踢人 | P2-5 |
| seq 分配（连续、不回退） | P3-3 |
| 发送幂等与事务落库 | P3-5 |
| 同步与空洞判断 | P3-7、P4-11、P10-3 |
| 重连状态机与恢复流程 | P4-3 ~ P4-6、P4-13 |
| 发送串行与失败处理（无发件箱） | P4-10 |
| 权限与发送前校验 | P7-3、P7-5 |
| 会话创建与幂等（cmd 501、REST） | P7-2 |
| 数据清理（删除操作） | P10-2 |

其余代码以自动化测试为主，你抽查即可。

### 16.4 只能由你完成的事项

| 事项 | 最晚时间 |
|---|---|
| 各厂商推送开发者账号、IM 消息分类申请 | 第 1 周启动 |
| 测试服务器或云账号、域名、TLS 证书 | 第 13 周（测试环境）；第 28 周（生产） |
| Apple 开发者账号、APNs 密钥；Android 签名 | 第 18 周 |
| iOS / Android 真机测试（覆盖主流品牌） | P11、P9 阶段 |
| 生产环境凭据管理与部署 | P14 |

### 16.5 进度跟踪

- docs/PROGRESS.md 记录每个任务的状态（未开始 / 进行中 / 待审核 / 完成）、对应提交和备注。
- 计划有变更时直接修改本文档，并在修订记录里写明；架构层面的变更另外写 ADR。
- 每个里程碑之后回顾一次：实际进度、是否需要调整范围和排期。
