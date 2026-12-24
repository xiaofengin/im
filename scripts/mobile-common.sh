#!/usr/bin/env bash
# 移动端 gomobile 构建公共函数（供 sdk-ios.sh / sdk-android.sh 使用）。
# 封装 iOS clang 参数与 xcrun 查找（剥离 gomobile 默认注入的 -fembed-bitcode），
# 并执行 12MiB 逐架构包体上限检查。

MOBILE_MAX_BYTES="${MOBILE_MAX_BYTES:-12582912}" # 12 MiB

mobile_prepare_workdir() {
  MOBILE_WORK="$(mktemp -d "${TMPDIR:-/tmp}/im-mobile-build.XXXXXX")"
  mkdir -p "$MOBILE_WORK/tools" "$MOBILE_WORK/size"
  local root="$1"
  ln -sf "$root/scripts/mobile-xcrun.sh" "$MOBILE_WORK/tools/xcrun"
  export IM_MOBILE_TOOLS_DIR="$MOBILE_WORK/tools"
  export IM_MOBILE_CLANG_WRAPPER="$root/scripts/mobile-clang.sh"
  export PATH="$MOBILE_WORK/tools:$PATH"
  # gomobile 内部会在临时目录执行 go mod tidy，显式使用本地可达的模块代理避免 sum.golang.org 超时
  export GOTOOLCHAIN="${GOTOOLCHAIN:-local}"
  export GOPROXY="${IM_MOBILE_GOPROXY:-https://goproxy.cn,direct}"
  export GOSUMDB=off
}

mobile_cleanup_workdir() {
  if [[ -n "${MOBILE_WORK:-}" && -d "$MOBILE_WORK" ]]; then
    rm -rf "$MOBILE_WORK"
  fi
}

check_mobile_size() {
  local label="$1"
  local size="$2"
  local whole=$((size / 1048576))
  local fraction=$(((size % 1048576) * 100 / 1048576))
  printf '%-40s %10d bytes (%d.%02d MiB)\n' "$label" "$size" "$whole" "$fraction"
  if (( size > MOBILE_MAX_BYTES )); then
    printf '错误: %s 超过 12 MiB 包体上限\n' "$label" >&2
    return 1
  fi
  if (( size == 0 )); then
    printf '错误: %s 二进制为空\n' "$label" >&2
    return 1
  fi
}

# optimize_ios_binary <framework-binary-path> <slice-label> <arch1> [arch2...]
# 与 build-mobile.sh 一致：只导出 Objective-C 接口符号并重打包静态库，去除 Go runtime 私有符号。
optimize_ios_binary() {
  local binary="$1"
  local label="$2"
  shift 2
  local archs=("$@")
  local optimized=()
  for arch in "${archs[@]}"; do
    local work="$MOBILE_WORK/size/${label}-${arch}"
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
  xcrun lipo -create "${optimized[@]}" -output "$MOBILE_WORK/size/$label-combined"
  cp "$MOBILE_WORK/size/$label-combined" "$binary"
}
