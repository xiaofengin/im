#!/usr/bin/env bash
# 构建 iOS Go Core 绑定：arm64 真机 + arm64/x86_64 模拟器（P11-1）。
# 输出 sdk/ios/Frameworks/IMCore.xcframework（已被 .gitignore 忽略，不提交大二进制）。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
source "$ROOT/scripts/mobile-common.sh"
mobile_prepare_workdir "$ROOT"
trap mobile_cleanup_workdir EXIT

OUT="${IM_IOS_XCFRAMEWORK_OUT:-$ROOT/sdk/ios/Frameworks/IMCore.xcframework}"
rm -rf "$OUT"
mkdir -p "$(dirname "$OUT")"

cd "$ROOT/sdk/core"
echo "==> gomobile bind iOS (-ldflags='-s -w' -trimpath -gcflags=all=-l 控包体)"
go tool gomobile bind -a -tags=sqlite_fts5 -gcflags=all=-l -ldflags='-s -w' -trimpath \
  -target=ios -o "$OUT" ./api

device_bin="$OUT/ios-arm64/IMCore.framework/IMCore"
sim_dir="$(find "$OUT" -maxdepth 1 -type d -name '*simulator' | head -n 1)"
if [[ -z "$sim_dir" || ! -f "$device_bin" || ! -f "$sim_dir/IMCore.framework/IMCore" ]]; then
  echo "错误: gomobile 产物缺少真机或模拟器 slice: $(ls -1 "$OUT")" >&2
  exit 1
fi
sim_bin="$sim_dir/IMCore.framework/IMCore"

echo "==> 优化 Go 符号与逐架构包体检查"
optimize_ios_binary "$device_bin" "ios-device" arm64
check_mobile_size "iOS device arm64" "$(wc -c < "$device_bin" | tr -d ' ')"

opt_sim_args=()
lipo_info="$(xcrun lipo -info "$sim_bin")"
for arch in arm64 x86_64; do
  if [[ "$lipo_info" == *"$arch"* ]]; then
    opt_sim_args+=("$arch")
  fi
done
if (( ${#opt_sim_args[@]} == 0 )); then
  echo "错误: 模拟器 slice 不含 arm64 或 x86_64" >&2
  exit 1
fi
optimize_ios_binary "$sim_bin" "ios-sim" "${opt_sim_args[@]}"
for arch in "${opt_sim_args[@]}"; do
  thin="$MOBILE_WORK/size/sim-$arch"
  xcrun lipo "$sim_bin" -thin "$arch" -output "$thin"
  check_mobile_size "iOS simulator $arch" "$(wc -c < "$thin" | tr -d ' ')"
done

echo "==> slice 架构确认"
xcrun lipo -info "$device_bin"
xcrun lipo -info "$sim_bin"
echo "已生成 $OUT"
