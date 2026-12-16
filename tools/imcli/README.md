# imcli（临时命令行客户端）

P3-14 的命令行调试客户端：**直接使用 WebSocket 协议**（`api/proto` + `docs/design/protocol.md`），
不依赖 Go Core SDK。P4 完成 Go Core 后按 P4-17 切换实现，本临时版届时删除。

## 构建与帮助

```bash
make build-imcli                 # 生成 bin/imcli
bin/imcli help
# 或
cd tools/imcli && go run . help
```

## 鉴权

网关要求 AUTH 帧携带 ES256 JWT。`imcli` 支持两种方式：

- `--token <jwt>`（或环境变量 `IM_TOKEN`）：直接使用已有 token；
- `--uid <uid>`：使用本地 JWT 私钥签发一个 token（仅用于本地联调）。
  默认私钥/公钥路径为仓库内的 `deploy/dev/keys/jwt_private.pem` / `jwt_public.pem`，
  找不到时会从当前目录向上查找；也可用 `--jwt-private` / `--jwt-public` / `--jwt-issuer` 指定。
  `imcli --uid alice token` 可直接输出签发的 token。

## 常用命令

全局选项放在命令之前，例如 `--url`、`--token`/`--uid`、`--device-id`、`--state`、`--json`、`--debug`。

```bash
# 发送文本消息并等待 ACK（不指定 --client-msg-id 时自动生成 UUID v7）
bin/imcli --uid alice --device-id dev-a send --cid s:alice:bob --text "hello"
bin/imcli --uid alice --device-id dev-a send --cid s:alice:bob "hello world"

# 监听事件（启动前按协议顺序做一次恢复同步：300 → 302 → 301）
# --auto-read: 收到 --cid 的 message.new 后自动上报 MARK_READ
bin/imcli --uid alice --device-id dev-a --state /tmp/alice.json \
  listen --cid s:alice:bob --auto-read

# 交互式聊天：从 stdin 读行发送，同时接收事件并自动已读
bin/imcli --uid alice --device-id dev-a --state /tmp/alice.json \
  chat --cid s:alice:bob

# 只做一次离线恢复同步（可用 --full 忽略本地游标），输出事件与会话摘要
bin/imcli --uid alice --device-id dev-a --state /tmp/alice.json \
  sync --cid s:alice:bob

# 上报已读 / 会话设置（置顶、免打扰为目标状态）
bin/imcli --uid alice --device-id dev-a mark-read --cid s:alice:bob --seq 10
bin/imcli --uid alice --device-id dev-a conv-settings --cid s:alice:bob --pinned --muted

# 创建单聊（服务端 P7-2 前返回 10005）、PING、token
bin/imcli --uid alice --device-id dev-a conv-create --peer bob
bin/imcli --uid alice --device-id dev-a ping
bin/imcli --uid alice token
```

## 本地状态与离线恢复

`--state <file>` 保存临时版的本地同步状态（JSON）：`user_seq`、`conv_sync_ts` 以及
每个会话的 `synced_seq`、已读/未读/最后消息摘要等：

- 启动时先按协议恢复顺序同步：`SYNC_USER_EVENTS (300)` → `SYNC_CONVERSATIONS (302)`
  → 指定会话的 `SYNC_CHANNEL_EVENTS (301)`；
- 按 `channel_seq` / `user_seq` 去重，实时推送与同步结果重复到达不会重复输出；
- 检测到 seq 空洞时自动用 301/300 补齐；
- `--full` 忽略本地游标全量重同步；`--no-sync`（listen/chat）跳过启动同步。

两个 `imcli` 分别使用不同的 `--device-id` 和 `--state` 文件即可模拟多端/断线重连：

```bash
# A 断开期间 B 发送 100 条；A 重新启动后用同一 state 自动补拉，按序输出、无重复
bin/imcli --uid alice --device-id dev-a --state /tmp/alice.json listen --cid s:alice:bob --auto-read
bin/imcli --uid bob --device-id dev-b send --cid s:alice:bob --text "msg 1"
```

## 说明

- 协议恢复同步要求服务端已存在会话（单聊由 `CREATE_CONVERSATION`/REST/业务预创建；
  服务端 `CREATE_CONVERSATION` 处理器在 P7-2 完成，P3 集成测试会先准备会话记录）。
- `--json` 输出 protojson / JSON 行，便于脚本解析；`--debug` 把调试日志打到 stderr。
- 临时版不做完整重连状态机（P4 Go Core SDK 负责）；连接异常断开时命令以非零状态退出，
  重新运行并使用同一 `--state` 即可恢复。
