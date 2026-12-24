#!/usr/bin/env bash
# 单机一键安装：生成 .env/密钥/证书 -> 构建或确认镜像 -> 启动中间件 -> 数据库迁移 -> 启动全部服务 -> 健康门禁。
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib.sh
. "$SCRIPT_DIR/lib.sh"

for cmd in docker openssl; do
  command -v "$cmd" >/dev/null 2>&1 || { echo "错误：缺少依赖命令 $cmd" >&2; exit 1; }
done
docker compose version >/dev/null 2>&1 || { echo "错误：缺少 docker compose 插件" >&2; exit 1; }

mkdir -p "$ROOT_DIR/backup" "$ROOT_DIR/keys" "$ROOT_DIR/nginx/certs"
chmod 0755 "$ROOT_DIR/keys" "$ROOT_DIR/nginx/certs"

if [ ! -f "$ROOT_DIR/.env" ]; then
  mysql_pw="$(rand_hex 16)"
  root_pw="$(rand_hex 16)"
  minio_pw="$(rand_hex 16)"
  api_secret="$(rand_hex 24)"
  cat > "$ROOT_DIR/.env" <<EOF
MYSQL_ROOT_PASSWORD=$root_pw
MYSQL_PASSWORD=$mysql_pw
MINIO_ROOT_USER=minioadmin
MINIO_ROOT_PASSWORD=$minio_pw
IM_API_KEYS=single-admin:$api_secret
IMSERVER_IMAGE=im/imserver:latest
EOF
  chmod 600 "$ROOT_DIR/.env"
  reload_env
  echo "已生成随机密码的 $ROOT_DIR/.env"
fi

if [ ! -s "$ROOT_DIR/keys/jwt_private.pem" ] || [ ! -s "$ROOT_DIR/keys/jwt_public.pem" ]; then
  openssl ecparam -name prime256v1 -genkey -noout -out "$ROOT_DIR/keys/jwt_private.pem"
  openssl ec -in "$ROOT_DIR/keys/jwt_private.pem" -pubout -out "$ROOT_DIR/keys/jwt_public.pem" >/dev/null 2>&1
  echo "已生成 ES256 JWT 密钥对"
fi
# 容器内 imserver 以 uid=10001 非 root 运行，需要可读挂载文件（宿主机侧请控制目录访问权限）
chmod 0644 "$ROOT_DIR/keys/jwt_private.pem" "$ROOT_DIR/keys/jwt_public.pem" "$ROOT_DIR/config.json"

if [ ! -s "$ROOT_DIR/nginx/certs/fullchain.pem" ] || [ ! -s "$ROOT_DIR/nginx/certs/privkey.pem" ]; then
  openssl req -x509 -newkey rsa:2048 -nodes \
    -keyout "$ROOT_DIR/nginx/certs/privkey.pem" \
    -out "$ROOT_DIR/nginx/certs/fullchain.pem" \
    -days 825 -subj "/CN=im.local" \
    -addext "subjectAltName=DNS:im.local,DNS:localhost,IP:127.0.0.1" >/dev/null 2>&1
  chmod 0644 "$ROOT_DIR/nginx/certs/privkey.pem"
  echo "警告：已生成自签名证书供本地/内网测试。生产公网环境请替换 nginx/certs/fullchain.pem 与 privkey.pem 为正式 CA 证书。"
fi

sync_minio_config
ensure_image "$IMSERVER_IMAGE"

echo "启动依赖中间件（MySQL / Redis / Kafka / etcd / MinIO）..."
compose up -d mysql redis kafka etcd minio
wait_service_healthy mysql 300
wait_service_healthy redis 120

echo "执行数据库迁移 --migrate=up..."
run_migrate_up

echo "启动 imserver 与 Nginx..."
compose up -d
wait_service_healthy imserver "${HEALTH_TIMEOUT_SEC:-180}"
compose restart nginx >/dev/null 2>&1 || true

compose exec -T imserver wget -qO- http://127.0.0.1:8081/healthz >/dev/null
cat <<EOF

单机 IM 安装完成。
- WSS 入口（经 Nginx）：wss://<服务器IP或域名>/ws   （当前若为自签证书需客户端信任或替换证书）
- REST 入口：https://<服务器IP或域名>/api/v1/...
- 本机健康检查：curl -k https://127.0.0.1/healthz 或 http://127.0.0.1:8081/healthz
- 指标端点（仅回环）：http://127.0.0.1:9090/metrics
- REST 管理 HMAC Key ID：single-admin（密钥见 .env 的 IM_API_KEYS）
- 附件预签名访问地址 config.json -> upload.public_endpoint 当前为 http://127.0.0.1:9000，
  若客户端在其他机器上，请改为服务器可达地址（如 http://<服务器IP>:9000）后执行 docker compose restart imserver。
- 定期备份建议：crontab 添加 0 4 * * * $ROOT_DIR/scripts/backup.sh >> $ROOT_DIR/backup/cron.log 2>&1
EOF
