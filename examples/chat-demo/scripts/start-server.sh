#!/usr/bin/env bash
# 一键启动聊天 Demo 的服务端（Docker 中间件 + 本地 MinIO + imserver 与 imdemo 辅助服务）。
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "${SCRIPT_DIR}/../../.." && pwd)"
DEMO_DIR="${HOME}/.local/im-demo"
mkdir -p "${DEMO_DIR}/bin" "${DEMO_DIR}/minio-data"

for cmd in docker curl; do
  command -v "${cmd}" >/dev/null 2>&1 || { echo "缺少依赖命令: ${cmd}" >&2; exit 1; }
done

# 1. 确保 OrbStack/Docker 与 dev 中间件运行
if ! docker info >/dev/null 2>&1; then
  echo "Docker 未运行，正在启动 OrbStack..."
  orbctl start || open -a OrbStack
  for i in $(seq 1 60); do docker info >/dev/null 2>&1 && break; sleep 1; done
fi
for c in im-mysql im-redis im-kafka im-etcd; do
  if ! docker ps --format '{{.Names}}' | grep -q "^${c}$"; then
    docker start "${c}" >/dev/null 2>&1 || true
  fi
done
echo "等待 MySQL 健康..."
for i in $(seq 1 60); do
  st="$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' im-mysql 2>/dev/null || echo missing)"
  [ "${st}" = "healthy" ] && break
  sleep 2
done

# 2. 确保 JWT 密钥存在
mkdir -p "${ROOT}/deploy/dev/keys"
if [ ! -s "${ROOT}/deploy/dev/keys/jwt_private.pem" ] || [ ! -s "${ROOT}/deploy/dev/keys/jwt_public.pem" ]; then
  openssl ecparam -name prime256v1 -genkey -noout -out "${ROOT}/deploy/dev/keys/jwt_private.pem"
  openssl ec -in "${ROOT}/deploy/dev/keys/jwt_private.pem" -pubout -out "${ROOT}/deploy/dev/keys/jwt_public.pem" >/dev/null 2>&1
fi

# 3. 确保 MinIO 运行（官方已停止分发预编译包，优先用持久目录已有二进制；否则用 Go 模块代理源码构建）
if ! curl -fsS --max-time 2 http://127.0.0.1:9000/minio/health/live >/dev/null 2>&1; then
  if [ ! -x "${DEMO_DIR}/minio" ]; then
    echo "本机无 MinIO 二进制，使用 Go 模块代理源码构建（约 1 分钟）..."
    GOBIN="${DEMO_DIR}" GOPROXY=https://goproxy.cn,https://proxy.golang.org,direct go install github.com/minio/minio@v0.0.0-20260212201848-7aac2a2c5b7c
  fi
  echo "启动本地 MinIO（127.0.0.1:9000）..."
  nohup "${DEMO_DIR}/minio" server "${DEMO_DIR}/minio-data" --address 127.0.0.1:9000 --console-address 127.0.0.1:9001 > "${DEMO_DIR}/minio.log" 2>&1 &
  echo $! > "${DEMO_DIR}/minio.pid"
  for i in $(seq 1 20); do curl -fsS http://127.0.0.1:9000/minio/health/live >/dev/null 2>&1 && break; sleep 1; done
fi

# 4. 生成 imserver 配置（附件预签名 URL 用 127.0.0.1:9000，配合 iOS 模拟器回环与 Android adb reverse 两端通用）
cat > "${DEMO_DIR}/imserver-config.json" <<'JSON'
{
  "server": { "name": "im-chat-demo", "shutdown_timeout": "20s", "role_stop_timeout": "8s" },
  "log": { "level": "info", "format": "text" },
  "mysql": {
    "dsn": "im:im123456@tcp(127.0.0.1:3306)/im?parseTime=true&charset=utf8mb4&loc=Local&interpolateParams=true",
    "max_open_conns": 100, "max_idle_conns": 20, "interpolate_params": true
  },
  "redis": { "addr": "127.0.0.1:6379" },
  "kafka": { "brokers": ["127.0.0.1:9092"] },
  "etcd": { "endpoints": ["127.0.0.1:2379"] },
  "jwt": {
    "issuer": "im",
    "private_key": "/etc/im-keys/jwt_private.pem",
    "public_key": "/etc/im-keys/jwt_public.pem",
    "access_ttl": "24h"
  },
  "snowflake": { "node_id": -1 },
  "gateway": {
    "listen": { "ws": ":8080", "grpc": ":19091", "advertise": "127.0.0.1:19091" },
    "admit": { "handshake_rate": 5000, "handshake_burst": 5000 }
  },
  "logic": { "listen": ":19092", "advertise": "127.0.0.1:19092", "fanout_group": "im-fanout-chat-demo" },
  "api": {
    "listen": ":8081",
    "keys": { "dev-business": "dev-hmac-secret-change-in-production" }
  },
  "upload": {
    "endpoint": "http://127.0.0.1:9000",
    "public_endpoint": "http://127.0.0.1:9000",
    "access_key": "minioadmin",
    "secret_key": "minioadmin",
    "bucket": "im-attachments",
    "region": "us-east-1"
  },
  "observability": { "metrics": { "enabled": true, "addr": ":19090" } }
}
JSON

echo "编译 imserver 与 imdemo..."
(cd "${ROOT}/server" && go build -o "${DEMO_DIR}/bin/imserver" ./cmd/imserver && go build -o "${DEMO_DIR}/bin/imdemo" ./cmd/imdemo)

# 配置文件里写容器内路径仅用于脚本迁移时挂载；本地裸进程直接用本地路径配置
python3 - "$DEMO_DIR" "${ROOT}" <<'PY'
import json, sys
d, root = sys.argv[1], sys.argv[2]
p = f"{d}/imserver-config.json"
c = json.load(open(p))
c['jwt']['private_key'] = f"{root}/deploy/dev/keys/jwt_private.pem"
c['jwt']['public_key'] = f"{root}/deploy/dev/keys/jwt_public.pem"
json.dump(c, open(p, 'w'), indent=2)
PY

"${DEMO_DIR}/bin/imserver" --config="${DEMO_DIR}/imserver-config.json" --migrate=up

stop_by_pidfile() {
  local pf="$1"
  if [ -f "${pf}" ]; then
    local pid
    pid="$(cat "${pf}" 2>/dev/null || true)"
    if [ -n "${pid}" ] && ps -p "${pid}" -o command= 2>/dev/null | grep -q "${DEMO_DIR}/bin/"; then
      kill -TERM "${pid}" 2>/dev/null || true
      sleep 2
      kill -9 "${pid}" 2>/dev/null || true
    fi
    rm -f "${pf}"
  fi
}

stop_by_pidfile "${DEMO_DIR}/imserver.pid"
stop_by_pidfile "${DEMO_DIR}/imdemo.pid"

nohup "${DEMO_DIR}/bin/imserver" --config="${DEMO_DIR}/imserver-config.json" --roles=logic,gateway,api > "${DEMO_DIR}/imserver.log" 2>&1 &
echo $! > "${DEMO_DIR}/imserver.pid"

nohup "${DEMO_DIR}/bin/imdemo" \
  --listen=127.0.0.1:18090 \
  --mysql-dsn='im:im123456@tcp(127.0.0.1:3306)/im?parseTime=true&charset=utf8mb4&loc=Local&interpolateParams=true' \
  --jwt-private="${ROOT}/deploy/dev/keys/jwt_private.pem" \
  --jwt-public="${ROOT}/deploy/dev/keys/jwt_public.pem" \
  --api-url=http://127.0.0.1:8081 > "${DEMO_DIR}/imdemo.log" 2>&1 &
echo $! > "${DEMO_DIR}/imdemo.pid"

echo "等待服务健康检查..."
for i in $(seq 1 40); do
  if curl -fsS http://127.0.0.1:8080/healthz >/dev/null 2>&1 \
     && curl -fsS http://127.0.0.1:8081/healthz >/dev/null 2>&1 \
     && curl -fsS http://127.0.0.1:18090/healthz >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

# Android 模拟器端口反向转发（有 adb 设备时自动执行）
ADB_BIN="$(command -v adb || echo "${HOME}/Library/Android/sdk/platform-tools/adb")"
if [ -x "${ADB_BIN}" ] && "${ADB_BIN}" devices 2>/dev/null | grep -q 'device$'; then
  for p in 8080 8081 18090 9000; do "${ADB_BIN}" reverse tcp:${p} tcp:${p} >/dev/null 2>&1 || true; done
  echo "已为 Android 设备配置 adb reverse（8080/8081/18090/9000）"
fi

sleep 2
curl -fsS http://127.0.0.1:18090/healthz; echo
cat <<EOF2

聊天 Demo 服务端已就绪！
- WebSocket:  ws://127.0.0.1:8080/ws
- REST API:   http://127.0.0.1:8081
- 指标端点:   http://127.0.0.1:19090/metrics
- MinIO S3:   http://127.0.0.1:9000 (minioadmin / minioadmin)
- imdemo:     http://127.0.0.1:18090 （JWT 签发: /demo/token?uid=demoalice，用户列表: /demo/users）
- 预置账号:   demoalice / demobob / democarol / demodave （也可自定义任意 UID 自动建号）
- 日志目录:   ${DEMO_DIR}/（停止服务运行: ${SCRIPT_DIR}/stop-server.sh）
EOF2
