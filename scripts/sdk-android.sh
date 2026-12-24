#!/usr/bin/env bash
# 构建 Android Go Core 绑定：arm64-v8a、armeabi-v7a、x86_64（P11-1）。
# 输出 sdk/android/imcore-go/IMCore.aar（Gradle 二进制包装模块 imcore-go，已被 .gitignore 忽略）。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
source "$ROOT/scripts/mobile-common.sh"
mobile_prepare_workdir "$ROOT"
trap mobile_cleanup_workdir EXIT

OUT="${IM_ANDROID_AAR_OUT:-$ROOT/sdk/android/imcore-go/IMCore.aar}"
rm -f "$OUT"
mkdir -p "$(dirname "$OUT")"

cd "$ROOT/sdk/core"
echo "==> gomobile bind Android arm64-v8a,armeabi-v7a,x86_64 (-ldflags='-s -w' -trimpath -gcflags=all=-l)"
go tool gomobile bind -a -tags=sqlite_fts5 -gcflags=all=-l -ldflags='-s -w' -trimpath \
  -target=android/arm64,android/arm,android/amd64 -o "$OUT" ./api

unzip -l "$OUT" > "$MOBILE_WORK/aar-listing.txt"
if ! grep -q 'classes\.jar' "$MOBILE_WORK/aar-listing.txt"; then
  echo "错误: AAR 内缺少 classes.jar" >&2
  exit 1
fi

for abi in arm64-v8a armeabi-v7a x86_64; do
  size="$(unzip -p "$OUT" "jni/$abi/libgojni.so" | wc -c | tr -d ' ')"
  check_mobile_size "Android $abi libgojni.so" "$size"
done

echo "已生成 $OUT"
