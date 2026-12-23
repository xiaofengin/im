#!/usr/bin/env bash
set -euo pipefail

if [[ "$#" -eq 4 && "$1" == "--sdk" && "$3" == "--find" && "$4" == "clang" ]]; then
  sdk="$2"
  ln -sf "$IM_MOBILE_CLANG_WRAPPER" "$IM_MOBILE_TOOLS_DIR/$sdk-clang"
  ln -sf "$IM_MOBILE_CLANG_WRAPPER" "$IM_MOBILE_TOOLS_DIR/$sdk-clang++"
  printf '%s\n' "$IM_MOBILE_TOOLS_DIR/$sdk-clang"
  exit 0
fi

exec /usr/bin/xcrun "$@"
