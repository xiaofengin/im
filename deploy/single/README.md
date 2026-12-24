# 单机部署包（8C16G 单机形态）

适用于单机自托管 / 私有化小规模部署：一台机器运行 `imserver --roles=all`（gateway、logic、push、webhook、api、janitor 全部角色合一），外加 MySQL 8.4、Redis 8.6、Kafka 3.9（单节点 KRaft）、etcd 3.5、MinIO 与 Nginx。

> **适用边界**：单机形态**没有高可用**。进程崩溃由 Docker `restart: unless-stopped` 自动拉起；整机故障期间服务不可用，恢复依赖数据卷、定时备份与客户端自动重连 + 离线同步。需要高可用请使用 K8s + `deploy/helm/imserver`。
> 单机 8C16G 目标 ≥ 3 万在线（内存参数已按此规格预置：MySQL buffer pool 4G、redo log 1G、Redis 1G `noeviction`、Kafka 默认堆）。机器内存更小时先下调这些参数。

## 1. 包内容与获取

通过仓库根目录 Makefile 生成发布包（交叉编译 Linux 静态二进制并打包脚本、配置与 Nginx）：

```bash
make deploy-single-tar          # 生成 dist/im-single-deploy-<version>.tar.gz 与 dist/single/ 目录
make helm-package               # helm lint + helm package 到 dist/（需安装 helm）
```

解压后目录结构：

- `docker-compose.yml`：全部容器编排（含健康检查、优雅停机 `stop_grace_period: 180s`、仅回环暴露 8080/8081/9090 调试端口）
- `Dockerfile.runtime` + `imserver`：用预编译 Linux 二进制构建运行镜像（镜像内非 root uid=10001 运行，含 CA 证书与 `/bin/sh`）
- `config.json`：单机默认配置（已填好内部容器网络地址 `mysql:3306`、`redis:6379`、`kafka:9092`、`etcd:2379`、`minio:9000`、JWT 路径 `/etc/im/keys/*`）
- `.env.example`：环境变量模板（MySQL/MinIO 密码、`IM_API_KEYS` HMAC 密钥、`IMSERVER_IMAGE` 镜像名）
- `nginx/nginx.conf`：TLS 终止、`/ws` WebSocket Upgrade（读写超时 360s > 心跳 30s/空闲 90s）、`/api/` 限流、握手 `limit_req` 与连接数限制
- `scripts/`：`install.sh`、`upgrade.sh`、`backup.sh`、`restore.sh`、`lib.sh`

## 2. 一键安装

前置条件：Docker Engine / OrbStack（含 `docker compose` v2）、`openssl`。

```bash
tar xzf im-single-deploy-<version>.tar.gz
cd single
# 若有私服/离线镜像或指定 tag：
# export IMSERVER_IMAGE=my-registry/imserver:1.0.0   （或提前 docker load -i imserver-image.tar）
bash scripts/install.sh
```

`install.sh` 自动完成：

1. 生成 `.env`（不存在时）：使用 `openssl rand -hex` 生成随机 MySQL root/业务密码、MinIO 密码和 REST HMAC secret（权限 `0600`）。已存在 `.env` 时原样保留（幂等）。
2. 生成 ES256 JWT 密钥对 `keys/jwt_private.pem` 与 `jwt_public.pem`（不存在时）。
3. 生成 `nginx/certs/` 自签证书（不存在时，仅用于本地/内网测试；**公网生产必须替换为正式 CA 证书**后执行 `docker compose restart nginx`）。
4. 同步 `config.json` 中 MinIO `access_key`/`secret_key` 与 `.env` 一致。
5. 确保 `IMSERVER_IMAGE` 存在：本地已有则复用；没有时优先用目录内预编译 `imserver` 经 `Dockerfile.runtime` 构建，源码仓库内则用 `server/Dockerfile` 多阶段构建。
6. 启动 MySQL/Redis/Kafka/etcd/MinIO，等 MySQL/Redis healthy 后执行 `imserver --migrate=up`（迁移 SQL 已内嵌二进制），再启动 `imserver` 与 Nginx，等 `/healthz` 健康门禁通过后输出访问说明。

验证安装：

```bash
curl http://127.0.0.1:8081/healthz          # ok
curl http://127.0.0.1:9090/metrics | head   # Prometheus 指标（默认 metrics.addr=:9090）
curl -k https://127.0.0.1/healthz           # 经 Nginx 80/443 转发
```

### 域名、HTTPS 与附件下载地址

- 客户端入口建议走 `wss://<域名>/ws` 与 `https://<域名>/api/v1/...`。客户端 WS 路径固定 `/ws`，子协议 `im.v1`。
- `config.json` 中 `upload.public_endpoint` 默认是 `http://127.0.0.1:9000`：**这是客户端用来直连 MinIO 上传/下载附件的地址**。若客户端不在服务器本机，必须改为客户端可达的地址（如 `http://<服务器IP>:9000` 或对象存储公网域名），然后执行 `docker compose restart imserver`。生产建议为 MinIO 单独配置公网 HTTPS 入口并开放防火墙。
- 更改 `config.json` 后执行 `docker compose restart imserver`（`config.Store` 也支持部分字段热更新，端口/DSN 等连接类变更仍需重启进程）。

### MinIO 镜像说明

compose 默认使用 `${MINIO_IMAGE:-minio/minio:latest}`。如果运行环境拉不到 Docker Hub 的 MinIO 镜像（网络策略或官方分发策略变化），可在 `.env` 设置 `MINIO_IMAGE=<你们私有仓库或离线镜像源>/minio:<tag>`，或提前在有网络的机器 `docker pull` 后 `docker save` 再 `docker load` 导入，再重跑 `install.sh`。

## 3. 备份

```bash
bash scripts/backup.sh                       # 输出到 backup/<UTC时间戳>/
bash scripts/backup.sh --out /mnt/nas/im-bk-20261224
bash scripts/backup.sh --skip-minio          # 跳过较大的附件卷归档（MySQL 始终全量）
```

备份内容（写入目录 `SHA256SUMS` 并立即自校验，备份目录权限 `0700`）：

- `mysql-im.sql.gz`：`mysqldump --single-transaction --routines --triggers --hex-blob --no-tablespaces --databases im`（一致性快照，不锁全库阻塞收发）+ `gzip -t` 完整性检查。
- `redis.rdb`：Redis RDB 快照（非事实来源，仅加速恢复，失败只记提示不中止）。
- `minio-data.tar.gz`：附件数据卷归档（未启动 minio 时自动跳过并提示）。
- `config-bundle.tar.gz`：`config.json`、`.env`（参考用）、`keys/`、`nginx/nginx.conf`。
- `manifest.env` / `row-counts.txt`：备份时间、镜像版本与 users/channels/messages 信息性行数。

建议 crontab 每日备份并异地同步 `backup/`（MySQL 已开启 binlog 保留 7 天，可结合 binlog 做时间点恢复）：

```cron
0 4 * * * /opt/im-single/scripts/backup.sh >> /opt/im-single/backup/cron.log 2>&1
```

## 4. 恢复

```bash
bash scripts/restore.sh --from backup/20261224T040000Z --yes
```

流程：先校验备份目录 `SHA256SUMS`（篡改或不完整直接拒绝执行）→ 确认交互（`--yes` 跳过）→ 检查/拉起 MySQL/Redis → **自动另存一份恢复前安全备份**到 `backup/pre-restore-<ts>/` → 停止 `imserver` 防止写入干扰 → 重建 `im` 库并导入 `mysql-im.sql.gz` → 恢复备份中的 `config.json` 与 `keys/`（**默认不覆盖当前 `.env` 密码**，因为只导入了 `im` 业务库而未改 MySQL 系统账号表）→ 若备份含 `minio-data.tar.gz` 则归档恢复附件卷 → 重启 `imserver` 并过 `/healthz` 门禁、打印恢复后行数。

若是恢复到**全新空机器**：先放回原机器的 `.env`（或把备份 `config-bundle.tar.gz` 中 `.env` 里的密码写进新 `.env`），再运行 `install.sh` 初始化账号与密码，最后运行 `restore.sh` 即可保证 `.env` 密码与 MySQL 卷内账号一致。

## 5. 升级与回滚

### 升级到新镜像或新二进制

```bash
# 方式 A：指定镜像（本地没有会先 docker pull）
sudo bash scripts/upgrade.sh --image im/imserver:1.1.0

# 方式 B：直接用新编译的 Linux 二进制构建本地新镜像（自动打时间戳 tag）
make -C ../.. deploy-single   # 或直接 go build GOOS=linux
sudo bash scripts/upgrade.sh --binary /path/to/imserver

# 可选参数：--no-backup 跳过升级前自动备份；--skip-migrate 跳过迁移（仅限纯配置/热修复已知兼容场景）
```

升级顺序：

1. 记录当前运行镜像为 `PREV_IMAGE`，把 `config.json` 快照与 `backup/last-upgrade.env` 写入回滚状态；若当前有运行中的 imserver 且未加 `--no-backup`，自动调用 `backup.sh` 生成升级前全量备份。
2. 把 `.env` 中 `IMSERVER_IMAGE` 切到目标镜像，拉起依赖并运行 `--migrate=up`。
3. `docker compose up -d --force-recreate imserver` 重建单个核心容器，**等待 `/healthz` 健康门禁**（默认 180s，可用 `HEALTH_TIMEOUT_SEC` 调整）。
4. 门禁失败 → **自动把 `IMSERVER_IMAGE` 切回 `PREV_IMAGE` 并重建容器**，尝试恢复健康后退出码 1（脚本不会把坏版本留在生产流量上）。
5. 门禁通过后重启一次 Nginx（刷新 Docker DNS 缓存的上游 IP），输出升级成功与回滚命令。

### 一键回滚

```bash
sudo bash scripts/upgrade.sh --rollback                    # 回到 backup/last-upgrade.env 记录的上次升级前镜像
sudo bash scripts/upgrade.sh --rollback --to-image im/imserver:1.0.0
```

注意：回滚只回退应用镜像与上次升级前的 `config.json`，**不会自动回滚数据库数据**。本项目迁移保持向后兼容，正常回滚无需动库；若新版本引入了破坏性数据变更，需结合升级前自动备份目录使用 `restore.sh` 恢复数据。

## 6. 数据卷与可靠性说明

| 卷 | 重要性 | 说明 |
| --- | --- | --- |
| `mysql-data` | **最高（事实来源）** | 用户、会话、消息、事件、设备 token；必须定期备份 |
| `minio-data` | **高** | 附件原件；纳入 `backup.sh` 归档 |
| `redis-data` | 低（可重建） | 在线路由、限流、缓存（已开 AOF everysec，`noeviction`）；丢失后客户端重连重建路由 |
| `kafka-data` | 低（可重建） | 异步事件总线（push/webhook/fanout）；主链路消息落 MySQL 后 ACK，不靠 Kafka 做持久存储 |
| `etcd-data` | 低（可重建） | 网关注册、janitor 分布式锁、Snowflake 节点号租约 |
