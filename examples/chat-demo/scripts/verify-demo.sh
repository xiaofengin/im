#!/usr/bin/env bash
# 一键编译验证 Server / iOS UIKit Demo / Android Demo，并可选择在模拟器上自动跑 SDK 自检。
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "${SCRIPT_DIR}/../../.." && pwd)"
IOS_DIR="${ROOT}/examples/chat-demo/ios"
ANDROID_DIR="${ROOT}/sdk/android"

echo "[1/3] 编译 iOS UIKit Demo（IMKit + ChatDemo）..."
(cd "${IOS_DIR}" && ruby generate_project.rb)
xcodebuild -project "${IOS_DIR}/ChatDemo.xcodeproj" -scheme ChatDemo -sdk iphonesimulator \
  -destination 'generic/platform=iOS Simulator' -configuration Debug \
  -derivedDataPath /tmp/chatdemo-verify build | grep -E "BUILD |error:"

echo "[2/3] 编译 Android Demo 与 SDK 单元测试..."
(cd "${ANDROID_DIR}" && ./gradlew :app:assembleDebug :imcore:testDebugUnitTest)

echo "[3/3] 检查 imdemo 与服务端编译..."
(cd "${ROOT}/server" && go build ./cmd/imserver ./cmd/imdemo)
echo "全部编译验证完成。"
