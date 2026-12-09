# IM 系统

Go 服务端 + 多端 SDK（iOS / Android / Flutter）的即时通信系统。

设计文档在 [docs/](docs/)：

| 文档 | 内容 |
|---|---|
| [docs/PLAN.md](docs/PLAN.md) | 编程计划、排期、任务编号 |
| [docs/design/protocol.md](docs/design/protocol.md) | 通信协议（帧、命令、事件、错误码、REST） |
| [docs/design/database.md](docs/design/database.md) | 数据库表结构、Redis、客户端 SQLite |
| [docs/design/client-api.md](docs/design/client-api.md) | 客户端 SDK API |
| [docs/design/offline-recovery.md](docs/design/offline-recovery.md) | 离线消息恢复逻辑 |
| [docs/design/conversation.md](docs/design/conversation.md) | 会话创建方案（参考 Stream，聊天前必须先创建会话） |

## 目录

```
api/proto/     协议定义（buf 管理）
server/        服务端（单二进制 imserver，按 --roles 启动角色）
sdk/core/      Go Core SDK（gomobile 编译到 iOS / Android）
sdk/ios|android|flutter  原生封装与示例
tools/         压测、命令行客户端、故障注入
deploy/        单机 docker-compose、Helm、Grafana 大盘
docs/          设计文档、ADR、进度
```

## 环境要求

| 工具 | 版本 | 用途 |
|---|---|---|
| Go | 1.26+ | 服务端与 SDK Core |
| Docker + Compose | 24+ | 本地依赖（MySQL / Redis / Kafka 等） |
| buf | 1.40+ | proto 管理与代码生成 |
| golangci-lint | 2.x | 静态检查 |
| gomobile | 最新 | 编译 SDK（P11 才需要） |

## 快速开始

```bash
# 1. 启动本地依赖（MySQL、Redis、Kafka、etcd、MinIO）
make dev-up
# 需要监控时加 Prometheus / Grafana / Jaeger：
make dev-up-obs

# 2. 编译服务端
make build

# 3. 执行数据库迁移（首次启动或升级后执行）
make migrate-up

# 4. 单机形态运行（全部角色在一个进程）
./bin/imserver --config=server/configs/config.example.json --roles=all

# 5. 停止依赖
make dev-down
```

## 常用命令

```bash
make help              # 列出全部目标
make lint              # golangci-lint
make test              # 单元测试
make test-integration  # 集成测试（需要 dev-up）
make proto             # buf lint + 生成代码
make sqlc              # 从 server/queries 生成数据访问代码
make migrate-up        # 执行表结构迁移
make migrate-status    # 查看迁移状态
make build             # 编译 imserver
```

## 部署形态

- **单机**：一个 `imserver` 进程运行全部角色，依赖单实例，Nginx 终止 TLS。适合开发、私有化、小规模。无高可用。
- **K8s**：`imserver --roles=<角色>` 按角色拆分为多个 Deployment，依赖用云托管服务。支持水平扩展与滚动发布。

两种形态是同一套代码，差异只在配置文件。
