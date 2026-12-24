#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT="$ROOT/sdk/bin"
MAX_SIZE=$((12 * 1024 * 1024))
CHECK_DIR="$OUT/.mobile-size-check"
TOOLS_DIR="$OUT/.mobile-build-tools"

rm -rf "$CHECK_DIR" "$TOOLS_DIR"
mkdir -p "$CHECK_DIR" "$TOOLS_DIR"
trap 'rm -rf "$CHECK_DIR" "$TOOLS_DIR"' EXIT
ln -s "$ROOT/scripts/mobile-xcrun.sh" "$TOOLS_DIR/xcrun"
export IM_MOBILE_TOOLS_DIR="$TOOLS_DIR"
export IM_MOBILE_CLANG_WRAPPER="$ROOT/scripts/mobile-clang.sh"

cd "$ROOT/sdk/core"
# -gcflags=all=-l 关闭编译器内联以控制 iOS 包体在 12MiB 内（P11-1 实测 12.23MiB -> 11.35MiB）
export GOTOOLCHAIN="${GOTOOLCHAIN:-local}"
export GOPROXY="${IM_MOBILE_GOPROXY:-https://goproxy.cn,direct}"
export GOSUMDB=off
PATH="$TOOLS_DIR:$PATH" go tool gomobile bind -a -tags=sqlite_fts5 -gcflags=all=-l -ldflags='-s -w' -trimpath \
  -target=ios -o "$OUT/IMCore.xcframework" ./api
go tool gomobile bind -tags=sqlite_fts5 -gcflags=all=-l -ldflags='-s -w' -trimpath \
  -target=android -o "$OUT/IMCore.aar" ./api

optimize_ios_slice() {
  local slice="$1"
  shift
  local binary="$OUT/IMCore.xcframework/$slice/IMCore.framework/IMCore"
  local optimized=()
  for arch in "$@"; do
    local work="$CHECK_DIR/$slice-$arch"
    mkdir -p "$work"
    xcrun lipo "$binary" -thin "$arch" -output "$work/original.a"
    (
      cd "$work"
      xcrun ar -x original.a
    )
    local objects=("$work"/*.o)
    local public_objects=()
    for object in "${objects[@]}"; do
      if [[ "${object##*/}" != "go.o" ]]; then
        public_objects+=("$object")
      fi
    done
    xcrun nm -gUj "${public_objects[@]}" > "$work/interface.symbols"
    xcrun ld -r -arch "$arch" -S -exported_symbols_list "$work/interface.symbols" \
      -o "$work/combined.o" "${objects[@]}"
    xcrun strip -x -S -s "$work/interface.symbols" -u -i \
      -o "$work/stripped.o" "$work/combined.o"
    xcrun libtool -static -o "$work/optimized.a" "$work/stripped.o"
    optimized+=("$work/optimized.a")
  done
  xcrun lipo -create "${optimized[@]}" -output "$CHECK_DIR/$slice-IMCore"
  cp "$CHECK_DIR/$slice-IMCore" "$binary"
}

optimize_ios_slice ios-arm64 arm64
optimize_ios_slice ios-arm64_x86_64-simulator arm64 x86_64

check_size() {
  local label="$1"
  local size="$2"
  local whole=$((size / 1048576))
  local fraction=$(((size % 1048576) * 100 / 1048576))
  printf '%-36s %10d bytes (%d.%02d MiB)\n' "$label" "$size" "$whole" "$fraction"
  if ((size > MAX_SIZE)); then
    printf '%s exceeds the 12 MiB limit\n' "$label" >&2
    return 1
  fi
}

for abi in armeabi-v7a arm64-v8a x86 x86_64; do
  size="$(unzip -p "$OUT/IMCore.aar" "jni/$abi/libgojni.so" | wc -c)"
  check_size "Android $abi" "$size"
done

for arch in arm64 x86_64; do
  binary="$OUT/IMCore.xcframework/ios-arm64_x86_64-simulator/IMCore.framework/IMCore"
  xcrun lipo "$binary" -thin "$arch" -output "$CHECK_DIR/simulator-$arch"
  size="$(wc -c < "$CHECK_DIR/simulator-$arch")"
  check_size "iOS simulator $arch" "$size"
done

binary="$OUT/IMCore.xcframework/ios-arm64/IMCore.framework/IMCore"
xcrun lipo "$binary" -thin arm64 -output "$CHECK_DIR/device-arm64"
size="$(wc -c < "$CHECK_DIR/device-arm64")"
check_size "iOS device arm64" "$size"

simulator="$OUT/IMCore.xcframework/ios-arm64_x86_64-simulator/IMCore.framework"
xcrun --sdk iphonesimulator clang -arch x86_64 -fobjc-arc -fmodules \
  -mios-simulator-version-min=13.0 \
  -isysroot "$(xcrun --sdk iphonesimulator --show-sdk-path)" \
  -I "$simulator/Headers" "$ROOT/scripts/mobile_smoke.m" "$simulator/IMCore" \
  -framework Foundation -framework Security -lresolv -o "$CHECK_DIR/mobile_smoke"
printf 'iOS Objective-C consumer link check passed\n'
