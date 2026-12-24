#!/usr/bin/env bash
# 打包 iOS SDK 发布产物（P11-4）：
#   1. 构建/复用 IMCore.xcframework，打成 SPM binaryTarget 所需的 zip（保持 .xcframework 顶层目录）；
#   2. 计算 SPM checksum（swift package compute-checksum）；
#   3. 校验 zip 完整性并输出 checksum 供 Package.swift 的 binaryTarget(url:checksum:) 使用。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
XCF="${1:-$ROOT/sdk/ios/Frameworks/IMCore.xcframework}"
DIST_DIR="${IM_IOS_DIST_DIR:-$ROOT/dist/ios}"

if [[ ! -d "$XCF" ]]; then
  echo "找不到 $XCF，先执行 make sdk-ios" >&2
  exit 1
fi

mkdir -p "$DIST_DIR"
ZIP="$DIST_DIR/IMCore.xcframework.zip"
rm -f "$ZIP"

ditto -c -k --sequesterRsrc --keepParent "$XCF" "$ZIP"
unzip -t "$ZIP" >/dev/null

CHECKSUM="$(swift package compute-checksum "$ZIP")"
SIZE="$(wc -c < "$ZIP" | tr -d ' ')"
echo "已生成 SPM 二进制归档: $ZIP ($SIZE bytes)"
echo "SPM binaryTarget checksum: $CHECKSUM"
echo "CocoaPods podspec: $ROOT/sdk/ios/IMKit.podspec"

if [[ -n "${IM_SPM_RELEASE_BASE_URL:-}" ]]; then
  URL="${IM_SPM_RELEASE_BASE_URL%/}/IMCore.xcframework.zip"
  cat > "$DIST_DIR/Package.release.swift" <<EOF
// swift-tools-version: 5.9
// 由 scripts/ios-release.sh 自动生成的远程分发清单（复制为 Package.swift 发布）。
import PackageDescription

let package = Package(
    name: "IMKit",
    platforms: [.iOS(.v13)],
    products: [.library(name: "IMKit", targets: ["IMKit"])],
    targets: [
        .binaryTarget(name: "IMCore", url: "$URL", checksum: "$CHECKSUM"),
        .target(name: "IMKit", dependencies: ["IMCore"]),
    ]
)
EOF
  echo "已生成远程清单: $DIST_DIR/Package.release.swift"
fi
