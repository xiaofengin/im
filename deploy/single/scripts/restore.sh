#!/usr/bin/env bash
# 从备份目录恢复单机数据：先校验 SHA256 -> 自动做恢复前安全备份 -> 停 imserver -> 恢复 MySQL（及可选 MinIO/config）-> 重启并过健康门禁。
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib.sh
. "$SCRIPT_DIR/lib.sh"

FROM=""
YES=0
SKIP_MINIO=0
while [ $# -gt 0 ]; do
  case "$1" in
    --from) FROM="${2:?--from 需要备份目录}"; shift 2 ;;
    --yes) YES=1; shift ;;
    --skip-minio) SKIP_MINIO=1; shift ;;
    -h|--help) echo "用法: restore.sh --from <备份目录> [--yes] [--skip-minio]"; exit 0 ;;
    *) echo "未知参数: $1" >&2; exit 2 ;;
  esac
done

if [ -z "$FROM" ] || [ ! -d "$FROM" ] || [ ! -f "$FROM/mysql-im.sql.gz" ]; then
  echo "错误：--from 必须指向包含 mysql-im.sql.gz 的有效备份目录" >&2
  exit 2
fi
FROM="$(cd "$FROM" && pwd)"

if [ -f "$FROM/SHA256SUMS" ]; then
  sha256_check "$FROM" >/dev/null || { echo "错误：备份文件 SHA256 校验失败，拒绝恢复" >&2; exit 1; }
  echo "SHA256 校验通过"
fi

if [ "$YES" -ne 1 ] && [ "${IM_RESTORE_YES:-0}" != "1" ]; then
  printf '警告：恢复将清空并覆盖当前单机 MySQL im 库（执行前会自动另存一份安全备份）。确认继续请输入 yes: '
  read -r ans
  [ "$ans" = "yes" ] || { echo "已取消"; exit 1; }
fi

echo "准备中间件..."
compose up -d mysql redis
wait_service_healthy mysql 300
wait_service_healthy redis 120

echo "生成恢复前安全备份（防止误恢复不可回退）..."
PRE_SAFETY="$ROOT_DIR/backup/pre-restore-$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -p "$PRE_SAFETY"
compose exec -T mysql mysqldump -uroot -p"$MYSQL_ROOT_PASSWORD" --single-transaction --no-tablespaces --databases im 2>/dev/null | gzip -c > "$PRE_SAFETY/mysql-im.sql.gz" || true
[ -f "$ROOT_DIR/.env" ] && cp "$ROOT_DIR/.env" "$PRE_SAFETY/.env.prev"
[ -f "$ROOT_DIR/config.json" ] && cp "$ROOT_DIR/config.json" "$PRE_SAFETY/config.json.prev"

echo "停止 imserver 并恢复 MySQL..."
compose stop imserver >/dev/null
compose exec -T mysql mysql -uroot -p"$MYSQL_ROOT_PASSWORD" -e \
  "DROP DATABASE IF EXISTS im; CREATE DATABASE im CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;"
gunzip -c "$FROM/mysql-im.sql.gz" | compose exec -T mysql mysql -uroot -p"$MYSQL_ROOT_PASSWORD"

if [ -f "$FROM/config-bundle.tar.gz" ]; then
  TMP_EX="$(mktemp -d)"
  tar xzf "$FROM/config-bundle.tar.gz" -C "$TMP_EX"
  [ -f "$TMP_EX/config.json" ] && cp "$TMP_EX/config.json" "$ROOT_DIR/config.json"
  if [ -d "$TMP_EX/keys" ]; then
    mkdir -p "$ROOT_DIR/keys"
    cp "$TMP_EX/keys"/jwt_*.pem "$ROOT_DIR/keys/" 2>/dev/null || true
    chmod 0644 "$ROOT_DIR/keys"/jwt_*.pem 2>/dev/null || true
  fi
  rm -rf "$TMP_EX"
  chmod 0644 "$ROOT_DIR/config.json"
fi

if [ "$SKIP_MINIO" -eq 0 ] && [ -f "$FROM/minio-data.tar.gz" ]; then
  echo "恢复 MinIO 附件数据卷..."
  compose up -d minio
  wait_service_healthy minio 90 || true
  compose stop minio >/dev/null
  MINIO_CID="$(compose ps -aq minio | head -n 1)"
  VOL_NAME="$(docker inspect -f '{{ range .Mounts }}{{ if eq .Destination "/data" }}{{ .Name }}{{ end }}{{ end }}' "$MINIO_CID")"
  HELPER_IMG="$IMSERVER_IMAGE"
  if ! docker image inspect "$HELPER_IMG" >/dev/null 2>&1; then
    HELPER_IMG="nginx:1.27-alpine"
  fi
  docker run --rm --entrypoint sh \
    -v "$VOL_NAME:/data:rw" -v "$FROM:/backup:ro" \
    "$HELPER_IMG" -c "rm -rf /data/* && tar xzf /backup/minio-data.tar.gz -C /data"
  compose up -d minio >/dev/null
fi

echo "重启 imserver 并执行健康门禁..."
compose up -d --force-recreate imserver
wait_service_healthy imserver "${HEALTH_TIMEOUT_SEC:-180}"
compose restart nginx >/dev/null 2>&1 || true
compose exec -T imserver wget -qO- http://127.0.0.1:8081/healthz >/dev/null

echo "恢复后行数核对："
compose exec -T mysql mysql -uroot -p"$MYSQL_ROOT_PASSWORD" -N -B im -e \
  "SELECT 'users', COUNT(*) FROM users UNION ALL SELECT 'channels', COUNT(*) FROM channels UNION ALL SELECT 'messages', COUNT(*) FROM messages;"
echo "恢复完成。恢复前数据安全备份位于：$PRE_SAFETY"
