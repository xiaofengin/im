module github.com/xiaofeng/im/sdk/core

go 1.26.0

require (
	github.com/coder/websocket v1.8.16
	github.com/xiaofeng/im/server v0.0.0
	google.golang.org/protobuf v1.36.12
)

replace github.com/xiaofeng/im/server => ../../server
