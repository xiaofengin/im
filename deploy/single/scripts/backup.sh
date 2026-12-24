#!/usr/bin/env bash
# 单机一致性优先备份：MySQL 逻辑全量（--single-transaction）+ Redis RDB + MinIO 卷归档 + 配置/密钥打包 + SHA256 校验和。
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib.sh
. "$SCRIPT_DIR/lib.sh"

OUT=""
SKIP_MINIO=0
while [ $# -gt 0 ]; do
  case "$1" in
    --out) OUT="${2:?--out 需要目录参数}"; shift 2 ;;
    --skip-minio) SKIP_MINIO=1; shift ;;
    -h|--help) echo "用法: backup.sh [--out <目录>] [--skip-minio]"; exit 0 ;;
    *) echo "未知参数: $1" >&2; exit 2 ;;
  esac
done

if [ -z "$OUT" ]; then
  OUT="$ROOT_DIR/backup/$(date -u +%Y%m%dT%H%M%SZ)"
fi
mkdir -p "$OUT"
OUT="$(cd "$OUT" && pwd)"
chmod 0700 "$OUT"

echo "1/5 备份 MySQL 数据库 im（--single-transaction）..."
compose exec -T mysql mysqldump -uroot -p"$MYSQL_ROOT_PASSWORD" \
  --single-transaction --routines --triggers --hex-blob --no-tablespaces \
  --databases im 2>"$OUT/mysqldump.stderr.log" | gzip -c > "$OUT/mysql-im.sql.gz"
gzip -t "$OUT/mysql-im.sql.gz"
[ -s "$OUT/mysql-im.sql.gz" ] || { echo "错误：MySQL 备份为空" >&2; exit 1; }

# 记录信息性行数（与单事务快照可能存在极少量并发差，恢复脚本以表结构完整与查询可执行作为主校验）
compose exec -T mysql mysql -uroot -p"$MYSQL_ROOT_PASSWORD" -N -B im -e \
  "SELECT 'users', COUNT(*) FROM users UNION ALL SELECT 'channels', COUNT(*) FROM channels UNION ALL SELECT 'messages', COUNT(*) FROM messages;" \
  > "$OUT/row-counts.txt" 2>/dev/null || true

echo "2/5 备份 Redis RDB 快照（缓存/路由，可重建但便于快速恢复）..."
REDIS_CID="$(compose ps -q redis | head -n 1)"
if [ -n "$REDIS_CID" ]; then
  compose exec -T redis redis-cli --rdb /tmp/im-backup-dump.rdb >/dev/null 2>&1 || true
  if docker inspect "$REDIS_CID" >/dev/null 2>&1 && docker cp "$REDIS_CID:/tmp/im-backup-dump.rdb" "$OUT/redis.rdb" 2>/dev/null; then
    compose exec -T redis rm -f /tmp/im-backup-dump.rdb >/dev/null 2>&1 || true
  else
    echo "提示：跳过 Redis RDB 导出（Redis 为非事实来源，可从 MySQL/客户端重连重建）。"
  fi
fi

if [ "$SKIP_MINIO" -eq 0 ]; then
  echo "3/5 归档 MinIO 附件数据卷..."
  MINIO_CID="$(compose ps -q minio | head -n 1)"
  VOL_NAME=""
  if [ -n "$MINIO_CID" ]; then
    VOL_NAME="$(docker inspect -f '{{ range .Mounts }}{{ if eq .Destination "/data" }}{{ .Name }}{{ end }}{{ end }}' "$MINIO_CID")"
  fi
  if [ -n "$VOL_NAME" ]; then
    HELPER_IMG="$IMSERVER_IMAGE"
    if ! docker image inspect "$HELPER_IMG" >/dev/null 2>&1; then
      HELPER_IMG="nginx:1.27-alpine"
    fi
    docker run --rm --entrypoint tar \
      -v "$VOL_NAME:/data:ro" -v "$OUT:/out:rw" \
      "$HELPER_IMG" czf /out/minio-data.tar.gz -C /data .
  else
    echo "提示：未找到运行中的 minio 数据卷，跳过 MinIO 归档（首次安装未启动 minio 时正常）。"
  fi
else
  echo "3/5 已按参数跳过 MinIO 归档"
fi

echo "4/5 打包配置文件与 JWT 密钥（.env 仅作参考归档，restore 默认不覆盖当前 .env）..."
tar czf "$OUT/config-bundle.tar.gz" config.json .env keys nginx/nginx.conf

echo "5/5 生成 manifest 与 SHA256 校验和..."
cat > "$OUT/manifest.env" <<EOF
CREATED_AT=$(date -u +%Y-%m-%dT%H:%M:%SZ)
MYSQL_DATABASE=im
IMSERVER_IMAGE=$IMSERVER_IMAGE
HAS_MINIO=$([ "$SKIP_MINIO" -eq 0 ] && [ -f "$OUT/minio-data.tar.gz" ] && echo 1 || echo 0)
EOF
chmod 0600 "$OUT/config-bundle.tar.gz"
write_sha256s "$OUT"
sha256_check "$OUT" >/dev/null

echo "备份完成：$OUT"
