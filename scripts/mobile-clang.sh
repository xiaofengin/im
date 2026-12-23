#!/usr/bin/env bash
set -euo pipefail

name="${0##*/}"
sdk="${name%%-clang*}"
compiler="clang"
if [[ "$name" == *"++" ]]; then
  compiler="clang++"
fi
args=()
for arg in "$@"; do
  if [[ "$arg" != "-fembed-bitcode" ]]; then
    args+=("$arg")
  fi
done
exec /usr/bin/xcrun --sdk "$sdk" "$compiler" "${args[@]}" -Os
