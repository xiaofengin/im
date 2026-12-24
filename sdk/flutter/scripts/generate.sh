#!/usr/bin/env bash
# 生成 Flutter 插件所需的 protobuf Dart 类与 Pigeon 桥接代码（P11-10 / P11-11）。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
export PATH="$HOME/flutter/bin:$HOME/.pub-cache/bin:$PATH"

cd "$ROOT/sdk/flutter"
echo "==> buf generate Dart protobuf -> sdk/flutter/lib/src/proto"
buf generate "$ROOT/api/proto" --template "$ROOT/sdk/flutter/scripts/buf.gen.yaml"
# 客户端只使用消息/枚举，删除服务端 rpc 模板生成的 pbserver 文件（避免依赖 grpc 包）
find "$ROOT/sdk/flutter/lib/src/proto" -name '*.pbserver.dart' -delete

echo "==> flutter pub get"
flutter pub get
echo "==> dart run pigeon"
dart run pigeon --input pigeon/im_api.dart
echo "生成完成：lib/src/proto、lib/src/im_api.g.dart、android .../ImApi.g.kt、ios/Classes/ImApi.g.swift"
