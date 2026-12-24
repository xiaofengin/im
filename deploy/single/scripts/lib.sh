#!/usr/bin/env bash
# 单机部署脚本公共函数。由 install.sh / upgrade.sh / backup.sh / restore.sh source。
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

reload_env() {
  if [ -f "$ROOT_DIR/.env" ]; then
    set -a
    # shellcheck disable=SC1091
    . "$ROOT_DIR/.env"
    set +a
  fi
  export MYSQL_ROOT_PASSWORD="${MYSQL_ROOT_PASSWORD:-root123456}"
  export MYSQL_PASSWORD="${MYSQL_PASSWORD:-im123456}"
  export MINIO_ROOT_USER="${MINIO_ROOT_USER:-minioadmin}"
  export MINIO_ROOT_PASSWORD="${MINIO_ROOT_PASSWORD:-minioadmin}"
  export IMSERVER_IMAGE="${IMSERVER_IMAGE:-im/imserver:latest}"
  export IM_API_KEYS="${IM_API_KEYS:-single-admin:single-admin-secret-change-me}"
}

reload_env

compose() {
  local files=(-f "$ROOT_DIR/docker-compose.yml") f
  if [ -n "${EXTRA_COMPOSE_FILES:-}" ]; then
    for f in $EXTRA_COMPOSE_FILES; do files+=(-f "$f"); done
  fi
  if [ -f "$ROOT_DIR/.env" ]; then
    docker compose "${files[@]}" --env-file "$ROOT_DIR/.env" "$@"
  else
    docker compose "${files[@]}" "$@"
  fi
}

sha256_check() {
  local dir="$1"
  if command -v sha256sum >/dev/null 2>&1; then
    (cd "$dir" && sha256sum -c SHA256SUMS)
  else
    (cd "$dir" && shasum -a 256 -c SHA256SUMS)
  fi
}

write_sha256s() {
  local dir="$1"
  (cd "$dir" && rm -f SHA256SUMS && for f in *; do
    [ -f "$f" ] || continue
    [ "$f" = "SHA256SUMS" ] && continue
    if command -v sha256sum >/dev/null 2>&1; then sha256sum "$f" >> SHA256SUMS; else shasum -a 256 "$f" >> SHA256SUMS; fi
  done)
}

rand_hex() {
  local bytes="${1:-16}"
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex "$bytes"
  else
    od -An -N"$bytes" -tx1 /dev/urandom | tr -d ' \n'
  fi
}

json_safe() {
  local s="$1"
  s="${s//\\/\\\\}"
  s="${s//\"/\\\"}"
  printf '%s' "$s"
}

env_set() {
  local k="$1" v="$2" file="$ROOT_DIR/.env" tmp
  touch "$file"
  tmp="$(mktemp)"
  if grep -q "^${k}=" "$file"; then
    awk -v k="$k" -v v="$v" 'BEGIN{FS="="} $1==k {print k "=" v; next} {print}' "$file" > "$tmp"
  else
    cat "$file" > "$tmp"
    printf '%s=%s\n' "$k" "$v" >> "$tmp"
  fi
  cat "$tmp" > "$file"
  rm -f "$tmp"
  chmod 600 "$file"
  reload_env
}

sync_minio_config() {
  local ak sk tmp
  ak="$(json_safe "$MINIO_ROOT_USER")"
  sk="$(json_safe "$MINIO_ROOT_PASSWORD")"
  tmp="$(mktemp)"
  sed -E "s/(\"access_key\":[[:space:]]*\")[^\"]*(\")/\1${ak}\2/; s/(\"secret_key\":[[:space:]]*\")[^\"]*(\")/\1${sk}\2/" "$ROOT_DIR/config.json" > "$tmp"
  cat "$tmp" > "$ROOT_DIR/config.json"
  rm -f "$tmp"
  chmod 0644 "$ROOT_DIR/config.json"
}

wait_service_healthy() {
  local svc="$1" timeout="${2:-180}" cid status elapsed=0
  cid="$(compose ps -q "$svc" 2>/dev/null | head -n 1)"
  if [ -z "$cid" ]; then
    echo "错误：服务 $svc 容器不存在" >&2
    return 1
  fi
  while [ "$elapsed" -lt "$timeout" ]; do
    status="$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$cid" 2>/dev/null || echo missing)"
    if [ "$status" = "healthy" ]; then
      return 0
    fi
    if [ "$svc" != "imserver" ] && [ "$status" = "running" ]; then
      return 0
    fi
    sleep 3
    elapsed=$((elapsed + 3))
  done
  echo "错误：等待 $svc 健康超时（${timeout}s）" >&2
  compose logs --tail 60 "$svc" >&2 || true
  return 1
}

ensure_image() {
  local img="${1:-$IMSERVER_IMAGE}"
  if docker image inspect "$img" >/dev/null 2>&1; then
    return 0
  fi
  if [ -f "$ROOT_DIR/imserver" ] && [ -f "$ROOT_DIR/Dockerfile.runtime" ]; then
    echo "本地无镜像 ${img}，使用目录内预编译二进制构建..."
    docker build -f "$ROOT_DIR/Dockerfile.runtime" -t "$img" "$ROOT_DIR"
  elif [ -f "$ROOT_DIR/../../server/Dockerfile" ]; then
    echo "本地无镜像 ${img}，使用仓库源码构建..."
    docker build -f "$ROOT_DIR/../../server/Dockerfile" -t "$img" "$ROOT_DIR/../../server"
  else
    echo "错误：本地不存在镜像 ${img}，且未找到 imserver 二进制或 server/Dockerfile。请先 docker load 导入镜像或放置二进制后重试。" >&2
    return 1
  fi
}

run_migrate_up() {
  compose run --rm --no-deps -T imserver --config=/etc/im/config/config.json --migrate=up
}
