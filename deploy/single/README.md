# 单机部署

> P13-8 会补齐安装 / 升级 / 备份脚本。当前目录是可用的模板骨架。

## 组成

- `docker-compose.yml`：MySQL、Redis、Kafka、etcd、MinIO、imserver、Nginx
- `nginx/nginx.conf`：TLS 终止，`/ws` 反代长连接，`/api/` 反代 REST
- `config.json`：imserver 配置（从 `server/configs/config.example.json` 复制并修改）
- `keys/`：JWT 公私钥
- `backup/`：MySQL 备份输出目录

## 使用

```bash
# 1. 生成 JWT 密钥
FORCE=1 ../scripts/gen-dev-keys.sh ./keys

# 2. 准备配置
cp ../../server/configs/config.example.json ./config.json
# 修改 mysql.dsn 为 mysql:3306、redis.addr 为 redis:6379、kafka.brokers 为 kafka:9092、etcd.endpoints 为 etcd:2379
# 修改 jwt.private_key / public_key 为 /etc/im/keys/jwt_private.pem 等容器内路径

# 3. 准备证书
mkdir -p nginx/certs && cp <你的证书> nginx/certs/fullchain.pem && cp <私钥> nginx/certs/privkey.pem

# 4. 启动
docker compose up -d
```

## 注意

- 单机形态**没有高可用**：进程崩溃或机器故障期间服务不可用。
- 数据都在本地 Docker 卷里，需要自行配置定期备份（P13-8）。
- 依赖全部挤在一台机器上。compose 里的内存参数（MySQL buffer pool 4G、Redis 1G、Kafka 默认 1G 堆）按 8C16G 机器调的；机器更小请先调低，容量上限见 PLAN §1.3，实测数据在 P13-11 补充。
- 备份优先级：mysql-data > minio-data > 其他（Kafka/Redis/etcd 数据均可重建）。
