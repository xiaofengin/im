#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
COMPOSE_FILE="$ROOT/deploy/dev/docker-compose.yml"
PROXY_NAME="im-m1"
API="http://127.0.0.1:8474"

command -v docker >/dev/null
command -v curl >/dev/null

cd "$ROOT"
make dev-weak-up

if [[ -z "${TOXIPROXY_BIN:-}" ]]; then
  if command -v toxiproxy >/dev/null 2>&1; then
    TOXIPROXY_BIN="$(command -v toxiproxy)"
  else
    TOXIPROXY_BIN="$(go env GOPATH)/bin/cmd"
  fi
fi

if [[ -x "$TOXIPROXY_BIN" ]]; then
  "$TOXIPROXY_BIN" -host 127.0.0.1 -port 8474 >/dev/null 2>&1 &
  TOXIPROXY_PID=$!
  UPSTREAM="127.0.0.1:18081"
else
  docker compose -f "$COMPOSE_FILE" up -d --wait toxiproxy
  UPSTREAM="host.docker.internal:18081"
fi

cleanup() {
  curl -fsS -X DELETE "$API/proxies/$PROXY_NAME" >/dev/null 2>&1 || true
  if [[ -n "${TOXIPROXY_PID:-}" ]]; then
    kill "$TOXIPROXY_PID" 2>/dev/null || true
    wait "$TOXIPROXY_PID" 2>/dev/null || true
  fi
}
trap cleanup EXIT

for _ in {1..50}; do
  if curl -fsS "$API/version" >/dev/null 2>&1; then
    break
  fi
  sleep 0.2
done
curl -fsS "$API/version" >/dev/null

curl -fsS -X DELETE "$API/proxies/$PROXY_NAME" >/dev/null 2>&1 || true
curl -fsS -X POST "$API/proxies" \
  -H 'Content-Type: application/json' \
  -d "{\"name\":\"im-m1\",\"listen\":\"0.0.0.0:18080\",\"upstream\":\"$UPSTREAM\",\"enabled\":true}" >/dev/null
LATENCY_TOXIC="$(curl -fsS -X POST "$API/proxies/$PROXY_NAME/toxics" \
  -H 'Content-Type: application/json' \
  -d '{"type":"latency","attributes":{"latency":150,"jitter":50},"stream":"downstream"}')"
BANDWIDTH_TOXIC="$(curl -fsS -X POST "$API/proxies/$PROXY_NAME/toxics" \
  -H 'Content-Type: application/json' \
  -d '{"type":"bandwidth","attributes":{"rate":512},"stream":"downstream"}')"
[[ "$LATENCY_TOXIC" == *'"latency":150'* && "$LATENCY_TOXIC" == *'"jitter":50'* ]]
[[ "$BANDWIDTH_TOXIC" == *'"rate":512'* ]]

printf 'Toxiproxy: 150ms latency + 50ms jitter + 512KB/s downstream\n'
IM_M1_WS_PORT=18081 IM_M1_WS_URL=ws://127.0.0.1:18080/ws make test-integration
