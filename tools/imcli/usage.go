package main

import (
	"fmt"
	"io"
)

const usageText = `imcli - IM 命令行调试客户端（临时版，直接使用协议；P4 后切换到 Go Core SDK）

用法:
  imcli [全局选项] <命令> [命令选项] [参数]

命令:
  send           发送一条文本消息并等待 ACK
  listen         监听事件流（可选启动前增量同步、收到消息自动已读）
  chat           交互式聊天：读 stdin 发送，同时接收并自动已读
  sync           执行一次恢复同步（300 用户事件 → 302 会话增量 → 301 会话事件）
  mark-read      上报已读位置（MARK_READ, cmd 205）
  conv-settings  设置会话置顶/免打扰（SET_CONV_SETTINGS, cmd 500）
  conv-create    创建单聊会话（CREATE_CONVERSATION, cmd 501）
  ping           发送 PING 并打印 RTT
  token          输出本地签发的 JWT（或回显 --token）

全局选项（放在命令之前；也可用环境变量）:
  --url string           网关 WebSocket 地址（env IM_URL，默认 ws://127.0.0.1:8080/ws）
  --token string         JWT token（env IM_TOKEN）；为空时用 --uid + 本地私钥签发
  --uid string           用户 uid（env IM_UID），用于本地签发 token
  --jwt-issuer string    token iss（默认 im）
  --jwt-private string   签名私钥路径（默认 deploy/dev/keys/jwt_private.pem）
  --jwt-public string    对应公钥路径（默认 deploy/dev/keys/jwt_public.pem）
  --token-ttl duration   本地签发 token 有效期（默认 1h）
  --device-id string     设备 ID（env IM_DEVICE_ID；默认 imcli-<host>-<rand>）
  --device-name string   设备名（默认 hostname）
  --platform string      linux/android/ios/ipados/windows/macos/web（默认当前系统）
  --app-version string   默认 imcli-dev
  --sdk-version string   默认 imcli-temp/P3-14
  --timeout duration     单次请求超时（默认 10s）
  --state string         本地同步状态文件（env IMCLI_STATE；推荐 listen/chat/sync 使用）
  --full                 sync/listen/chat 忽略本地游标全量重同步
  --limit uint           分页 limit（0 使用服务端默认值）
  --json                 输出 protojson/json 行（机器可读）
  --debug                输出调试日志到 stderr
  -h, --help             打印帮助

示例:
  imcli --uid alice --device-id dev-a --cid s:alice:bob listen --auto-read --state /tmp/alice.json
  imcli --uid alice --device-id dev-b --cid s:alice:bob send --text "hello"
  imcli --uid alice --device-id dev-b --cid s:alice:bob send "hello world"
  imcli --uid alice --device-id dev-a --state /tmp/alice.json sync --cid s:alice:bob
`

func printUsage(w io.Writer) {
	fmt.Fprint(w, usageText)
}
