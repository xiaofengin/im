#!/usr/bin/env bash
# 单机升级与回滚：
#   upgrade.sh --image im/imserver:1.2.0        拉取/使用指定镜像升级
#   upgrade.sh --binary /path/to/imserver       用新二进制构建镜像后升级
#   upgrade.sh --rollback                       回滚到上一次升级前的镜像（可用 --to-image 显式指定）
# 升级前自动全量备份（--no-backup 可关），升级后若健康门禁超时自动切回旧镜像。
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib.sh
. "$SCRIPT_DIR/lib.sh"

IMAGE=""
BINARY=""
TO_IMAGE=""
ROLLBACK=0
NO_BACKUP=0
SKIP_MIGRATE=0
while [ $# -gt 0 ]; do
  case "$1" in
    --image) IMAGE="${2:?--image 需要镜像名}"; shift 2 ;;
    --binary) BINARY="${2:?--binary 需要二进制路径}"; shift 2 ;;
    --to-image) TO_IMAGE="${2:?--to-image 需要镜像名}"; shift 2 ;;
    --rollback) ROLLBACK=1; shift ;;
    --no-backup) NO_BACKUP=1; shift ;;
    --skip-migrate) SKIP_MIGRATE=1; shift ;;
    -h|--help) echo "用法: upgrade.sh [--image IMG | --binary PATH | --rollback [--to-image IMG]] [--no-backup] [--skip-migrate]"; exit 0 ;;
    *) echo "未知参数: $1" >&2; exit 2 ;;
  esac
done

STATE_FILE="$ROOT_DIR/backup/last-upgrade.env"
CID="$(compose ps -q imserver 2>/dev/null | head -n 1 || true)"
PREV_IMAGE=""
if [ -n "$CID" ]; then
  PREV_IMAGE="$(docker inspect -f '{{.Config.Image}}' "$CID" 2>/dev/null || true)"
fi
if [ -z "$PREV_IMAGE" ]; then
  PREV_IMAGE="$IMSERVER_IMAGE"
fi

if [ "$ROLLBACK" -eq 1 ]; then
  TARGET_IMAGE="$TO_IMAGE"
  if [ -z "$TARGET_IMAGE" ] && [ -f "$STATE_FILE" ]; then
    # shellcheck disable=SC1090
    . "$STATE_FILE"
    TARGET_IMAGE="${LAST_PREV_IMAGE:-}"
  fi
  [ -n "$TARGET_IMAGE" ] || { echo "错误：未找到可回滚的目标镜像（无 ${STATE_FILE}，可用 --to-image 指定）" >&2; exit 1; }
  if [ -f "$STATE_FILE" ] && [ -f "$ROOT_DIR/backup/last-upgrade/config.json.prev" ]; then
    cp "$ROOT_DIR/backup/last-upgrade/config.json.prev" "$ROOT_DIR/config.json"
    chmod 0644 "$ROOT_DIR/config.json"
  fi
  echo "执行回滚：$PREV_IMAGE -> $TARGET_IMAGE"
  env_set IMSERVER_IMAGE "$TARGET_IMAGE"
  compose up -d --force-recreate imserver
  if ! wait_service_healthy imserver "${HEALTH_TIMEOUT_SEC:-180}"; then
    echo "错误：回滚后健康检查仍未通过，请人工排查（备份位于 backup/）" >&2
    exit 1
  fi
  compose restart nginx >/dev/null 2>&1 || true
  compose exec -T imserver wget -qO- http://127.0.0.1:8081/healthz >/dev/null
  echo "回滚完成，当前镜像：$TARGET_IMAGE"
  exit 0
fi

TARGET_IMAGE="$IMAGE"
if [ -n "$BINARY" ]; then
  [ -f "$BINARY" ] || { echo "错误：二进制不存在 $BINARY" >&2; exit 2; }
  [ -f "$ROOT_DIR/Dockerfile.runtime" ] || { echo "错误：缺少 Dockerfile.runtime" >&2; exit 1; }
  repo_base="${IMSERVER_IMAGE%:*}"
  TARGET_IMAGE="${repo_base}:$(date -u +%Y%m%d%H%M%S)"
  BLD="$(mktemp -d)"
  cp "$BINARY" "$BLD/imserver"
  cp "$ROOT_DIR/Dockerfile.runtime" "$BLD/Dockerfile.runtime"
  chmod 0755 "$BLD/imserver"
  docker build -f "$BLD/Dockerfile.runtime" -t "$TARGET_IMAGE" "$BLD"
  rm -rf "$BLD"
elif [ -n "$TARGET_IMAGE" ]; then
  if ! docker image inspect "$TARGET_IMAGE" >/dev/null 2>&1; then
    docker pull "$TARGET_IMAGE"
  fi
else
  # 未指定新镜像时按当前镜像升级（重新构建或拉取）
  if [ -f "$ROOT_DIR/imserver" ] || [ -f "$ROOT_DIR/../../server/Dockerfile" ]; then
    ensure_image "$IMSERVER_IMAGE"
  else
    docker pull "$IMSERVER_IMAGE" || true
  fi
  TARGET_IMAGE="$IMSERVER_IMAGE"
fi

echo "升级前镜像：$PREV_IMAGE -> 目标镜像：$TARGET_IMAGE"
BACKUP_DIR=""
if [ "$NO_BACKUP" -eq 0 ] && [ -n "$CID" ]; then
  BACKUP_DIR="$ROOT_DIR/backup/pre-upgrade-$(date -u +%Y%m%dT%H%M%SZ)"
  "$ROOT_DIR/scripts/backup.sh" --out "$BACKUP_DIR" --skip-minio
fi

mkdir -p "$ROOT_DIR/backup/last-upgrade"
cp "$ROOT_DIR/config.json" "$ROOT_DIR/backup/last-upgrade/config.json.prev"
cat > "$STATE_FILE" <<EOF
LAST_PREV_IMAGE=$PREV_IMAGE
LAST_TARGET_IMAGE=$TARGET_IMAGE
LAST_BACKUP_DIR=$BACKUP_DIR
EOF

env_set IMSERVER_IMAGE "$TARGET_IMAGE"
compose up -d mysql redis
compose up -d kafka etcd || true
compose up -d minio || echo "警告：minio 启动失败（附件上传暂不可用，消息主链路不受影响）" >&2

if [ "$SKIP_MIGRATE" -eq 0 ]; then
  echo "执行数据库迁移..."
  run_migrate_up
fi

echo "重建 imserver 容器并等待健康门禁..."
compose up -d --force-recreate imserver
if ! wait_service_healthy imserver "${HEALTH_TIMEOUT_SEC:-180}"; then
  echo "健康门禁未通过，自动回滚到旧镜像 $PREV_IMAGE ..."
  env_set IMSERVER_IMAGE "$PREV_IMAGE"
  compose up -d --force-recreate imserver
  wait_service_healthy imserver 120 || true
  compose restart nginx >/dev/null 2>&1 || true
  echo "已自动回滚到旧版本（注意：若新版本已执行不兼容的数据库迁移，请用 restore.sh 配合备份 $BACKUP_DIR 恢复数据）。" >&2
  exit 1
fi

compose restart nginx >/dev/null 2>&1 || true
compose exec -T imserver wget -qO- http://127.0.0.1:8081/healthz >/dev/null
echo "升级完成并通过健康门禁：当前镜像 ${TARGET_IMAGE}（回滚命令：$ROOT_DIR/scripts/upgrade.sh --rollback）"
