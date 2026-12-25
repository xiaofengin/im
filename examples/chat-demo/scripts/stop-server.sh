#!/usr/bin/env bash
# 停止 Demo 的 imserver 与 imdemo（--all 同时停止本地 MinIO，保留 Docker 中间件与数据卷）。
set -euo pipefail
DEMO_DIR="${HOME}/.local/im-demo"
stop_pid() {
  local pf="$1" label="$2"
  [ -f "${pf}" ] || return 0
  local pid
  pid="$(cat "${pf}" 2>/dev/null || true)"
  if [ -n "${pid}" ] && kill -0 "${pid}" 2>/dev/null; then
    kill -TERM "${pid}" 2>/dev/null || true
    sleep 2
    kill -9 "${pid}" 2>/dev/null || true
    echo "已停止 ${label} (pid=${pid})"
  fi
  rm -f "${pf}"
}
stop_pid "${DEMO_DIR}/imserver.pid" "imserver"
stop_pid "${DEMO_DIR}/imdemo.pid" "imdemo"
if [ "${1:-}" = "--all" ]; then
  stop_pid "${DEMO_DIR}/minio.pid" "MinIO"
fi
