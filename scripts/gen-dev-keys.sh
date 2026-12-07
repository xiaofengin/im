#!/usr/bin/env bash
# 生成开发环境用的 JWT 密钥对（ES256）。
# 生产环境请使用独立的密钥管理方式，不要把私钥提交到仓库。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT_DIR="${1:-$ROOT/deploy/dev/keys}"

mkdir -p "$OUT_DIR"
PRIV="$OUT_DIR/jwt_private.pem"
PUB="$OUT_DIR/jwt_public.pem"

if [[ -f "$PRIV" && -f "$PUB" && "${FORCE:-0}" != "1" ]]; then
  echo "密钥已存在：$PRIV"
  echo "如需重新生成，执行：FORCE=1 make keys-dev"
  exit 0
fi

openssl ecparam -name prime256v1 -genkey -noout -out "$PRIV"
openssl ec -in "$PRIV" -pubout -out "$PUB" 2>/dev/null

chmod 600 "$PRIV"
chmod 644 "$PUB"

echo "已生成："
echo "  私钥 $PRIV"
echo "  公钥 $PUB"
