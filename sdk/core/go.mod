module github.com/xiaofeng/im/sdk/core

go 1.26.0

toolchain go1.27.5

tool golang.org/x/mobile/cmd/gobind

tool golang.org/x/mobile/cmd/gomobile

require (
	github.com/coder/websocket v1.8.16
	github.com/google/uuid v1.6.0
	github.com/mattn/go-sqlite3 v1.14.55
	github.com/xiaofeng/im/server v0.0.0
	google.golang.org/protobuf v1.36.12
	modernc.org/sqlite v1.64.0
)

require (
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	golang.org/x/mobile v0.0.0-20261210021432-8278c22f72ca // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/tools v0.54.0 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
)

replace github.com/xiaofeng/im/server => ../../server
