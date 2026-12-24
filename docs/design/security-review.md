# P13-9 安全检查报告（govulncheck、接口鉴权审查、限流覆盖）

检查日期：2026-12-24。范围：`server`、`sdk/core`、`tools/imcli`、`tools/stress` 四个 Go module，REST API 鉴权/限流/路径处理，WebSocket 网关准入与命令分发，推送 token 绑定。

## 1. govulncheck 扫描与修复（真实漏洞库、基于函数调用图可达性分析）

工具：`govulncheck` v1.11.0（`golang.org/x/vuln`），在线拉取官方 `vuln.go.dev` 漏洞库，逐模块以 `govulncheck -format text ./...` 执行。

### 1.1 修复前真实扫描结果（未修饰原始输出摘要）

| 模块 | 代码可达（affected）漏洞 | 明细 |
| --- | --- | --- |
| `server` | **7 项** | `golang.org/x/net@v0.63.0` 与标准库 HTTP/2 同源问题 `GO-2026-7052`、`GO-2026-7051`；标准库 `net/http` 代理 HTTP/2 连接池 `GO-2026-7049`；`mime/multipart` `GO-2026-7039`（API `FormValue`/`ReadForm` 路径可达）；`encoding/json` 过度内存分配 `GO-2026-7038`；`net/http` media type 解析分配 `GO-2026-7037`；`github.com/redis/go-redis/v9@v9.7.0` `GO-2025-3540`（CLIENT SETINFO 超时乱序响应，`route.Registry.LookupMany` → `redis.Pipeline.Exec` 路径确认可达）。另有 1 个模块级未调用告警。 |
| `sdk/core` | 4 项 | 均为 `go1.27.4` 标准库（HTTP/2 7052/7051、代理 7049、`encoding/json` 7038）。 |
| `tools/imcli` | 4 项 | 同上 4 项标准库漏洞。 |
| `tools/stress` | 4 项（另含 x/net 同源调用路径） | `golang.org/x/net@v0.63.0`（`GO-2026-7052`/`7051`）+ 标准库 HTTP/2、代理、`encoding/json`。 |

### 1.2 修复措施与版本变更

- `github.com/redis/go-redis/v9`：`v9.7.0` → **`v9.7.3`**（修复 `GO-2025-3540`），应用于 `server`（`tools/imcli` 依赖同步至 v9.7.3）。
- `golang.org/x/net`：`v0.63.0` → **`v0.64.0`**（修复 `GO-2026-7051`/`7052`），应用于 `server`、`tools/stress`、`tools/imcli`。
- Go 工具链：在四个模块 `go.mod` 增加 **`toolchain go1.27.5`**，把构建标准库切到修复后的 **`go1.27.5`**（消除 6 项标准库 HTTP/2、代理、multipart、json、media type 漏洞），不改动最低 `go 1.26.0` 语言兼容声明。
- `server/Dockerfile` 构建基础镜像改为 `golang:1.27.5-alpine`（保证容器生产构建也使用修复后的标准库，而非旧缓存基础镜像）。
- `.github/workflows/ci.yml` `GO_VERSION` 由 `1.26` 更新为 `1.27.5`（与 toolchain 一致，减少 CI 每次动态下载工具链开销）。

### 1.3 修复后重扫结果（同样调用 `govulncheck -format text ./...` 实测）

| 模块 | 修复后输出结论 |
| --- | --- |
| `sdk/core` | **`No vulnerabilities found.`**（0 可达、0 模块级残留） |
| `tools/imcli` | **`No vulnerabilities found.`** |
| `server` | **`Your code is affected by 0 vulnerabilities.`**（导入包代码可达 0） |
| `tools/stress` | **`Your code is affected by 0 vulnerabilities.`** |

**后续补充（已完成清零）**：随后已将 `go.etcd.io/etcd/{api,client/pkg,client}/v3` 从 `v3.5.17` 升级至 **`v3.5.33`**（同步 `server` 与 `tools/imcli`，`go mod tidy -diff` 干净），并在全新独立 MySQL 库 + 真实 etcd 上跑通 `TestM1JanitorRealEtcdLockMySQLDeleteAndMinSeq`（0.42s，etcd 锁互斥与删除均通过），重跑四模块 govulncheck：**`server`、`sdk/core`、`tools/imcli`、`tools/stress` 四个模块全部输出 `No vulnerabilities found.`（代码可达与模块级均为 0）**。原初轮扫描记录保留如下供追溯：原剩余 1 项非代码可达模块级记录为 `go.etcd.io/etcd/client/pkg/v3@v3.5.17` 的 `GO-2026-6107`（Unbounded TLS handshake goroutines in `client/pkg/v3`，官方修复版本 `v3.5.33`）。govulncheck `-show verbose` 与文本调用图分析均给出 **0 Example traces / 代码未调用受影响函数**（项目当前通过内网明文 gRPC 连接 etcd，未启用 etcd TLS 客户端握手路径），因此结论为 **0 代码可达漏洞**。未强行跨 16 个小版本升级 etcd 客户端（避免引入与本地 v3.5.16 broker 及 grpc/genproto 矩阵联动风险）；后续升级 etcd 3.5.33+ 客户端时可直接消除该模块级提示。修复后 `server` 全量 `go test ./...`（含 `test/e2e`）、`sdk/core` 全量 `go test -race ./...`（11 个包全过）、`tools/stress` 测试全部通过。

## 2. 接口鉴权审查

### 2.1 REST 管理接口 vs 用户 JWT 隔离

中间件链：`recoveryMiddleware` → `/healthz`、`/openapi.json` 公开白名单（精确相等）→ `hmacAuth` → `keyLimiter` → `timeoutMiddleware` → `http.ServeMux`。

- 管理接口（`management.go`：`/api/v1/tokens` 签发 JWT、`/api/v1/users*` 导入/改状态/封禁/吊销 token、`/api/v1/messages` 发消息、`/api/v1/groups*` 等，以及会话管理 `POST /api/v1/conversations`）**只接受业务方 `X-API-Key` + HMAC-SHA256**，使用 `subtle.ConstantTimeCompare` 比对摘要。
- 用户 `Authorization: Bearer <JWT>` **仅允许** 6 个精确路径（原先是 `strings.HasPrefix("/api/v1/files/")` 前缀匹配，本次已收紧为精确 map）：
  `/api/v1/files/uploads`、`/api/v1/files/parts`、`/api/v1/files/complete`、`/api/v1/files/abort`、`/api/v1/files/download`、`/api/v1/metrics/sdk`。
- **本次修复（前缀白名单收敛 + 路径归一化绕过防护）**：原先 `HasPrefix` 会让未来新增的 `/api/v1/files/...` 管理子路由自动对用户 JWT 开放，且 `/api/v1/files/../users` 这类路径在 mux 301 清洗前通过了 JWT 分支鉴权。现改为精确路径 map（`auth.go` `userJWTPaths`），非精确匹配的路径携带 Bearer 时直接进入 HMAC 分支拒绝。
- 新增测试 `TestJWTExactWhitelistRejectsTraversalAndSubpaths` 验证：6 个合法路径 JWT 放行；`/api/v1/files/../users`、`/api/v1/files/%2e%2e/users`、`/api/v1/files/uploads/../download`、双斜杠、尾部 `/`、`/api/v1/users`、`/api/v1/tokens` 等携带合法 JWT 均返回 **401 且 handler 不被调用**。`bearer_test.go` 原有测试亦覆盖管理路由拒绝用户 JWT。

### 2.2 本次修复的另外 3 个 DoS / 防重放健壮性问题

1. **JWT 分支缺失 `MaxBodyBytes` 上限**：原 `auth.go` 只在 HMAC 分支包 `http.MaxBytesReader`；用户 JWT 分支直达 `files.go` 的 `json.NewDecoder(r.Body)`（无自带限长），可上传超限 JSON body。现 JWT 分支同样包裹 `http.MaxBytesReader(w, r.Body, maxBody)`（测试 `TestJWTRouteBodySizeLimitedByMaxBodyBytes` 验证 4KB body 被 1KB 上限截断拒绝）。
2. **未认证请求先读后验签**：原先先 `io.ReadAll` 整个 body（最大 4MB）再检查 `X-API-Key` 等头是否存在。现先校验 HMAC 必需头齐全与 `nonce` 长度（≤128 字节）再读 body，无认证头的洪峰零 body 读取即 401（测试 `TestUnauthenticatedRequestRejectedBeforeReadingBody` 用 `trackingBody` 证明 `readCalled == false`）。
3. **nonce 防重放表 O(N²) 全表清扫**：原 `checkNonce` 每次请求都 `for` 遍历整个 `nonces` map 清理过期项（5 分钟窗口 × 高 QPS 下可达数十万键，CPU 退化为平方级）。现改为按 `sweepInterval`（`window/2`，上限 1 分钟）摊销全扫，同时命中判断显式核对 `exp`（`exists && now.Before(exp)`），保证未被清扫的过期键绝不误拒绝新请求（测试 `TestNonceReplayLengthBoundAndAmortizedSweep` 覆盖重放拒绝、超长 nonce 拒绝、摊销间隔内不扫、过期键不误拒、到期后清扫与 `-race` 并发）。

### 2.3 HMAC 签名机制参数核对

- Canonical string：`method\nrequestURI\ntimestamp\nnonce\nsha256hex(body)`，HMAC-SHA256 hex。
- 时间窗口：`api.signature_window` 默认 `5m`（时间戳单位为 Unix 秒，`time.Unix(ts, 0)` 与当前时间偏差超窗口返回 `TOKEN_EXPIRED`）；时间戳格式非数字返回 401。
- **已知设计取舍（如实记录）**：`X-Nonce` 在现有接口契约中为**可选**（`server_test.go`、`management_test.go`、`files_test.go` 多个既有用例使用空 nonce 并期望 200，故未做破坏性强制必填）。攻击者若在网络层截获了**未带 nonce** 的合法业务方请求（业务方与服务端应走 HTTPS 防窃听），可在时间窗口内重放。已在代码层面对非空 nonce 做窗口内唯一性防重放与 128 字节长度上限；建议所有业务方调用方始终生成唯一 `X-Nonce`（UUID）以获得完整窗口内防重放保护，长期可在下一版 API 契约中将 nonce 改为必填并同步更新客户端。

### 2.4 文件上传/下载 key 与文件名安全

- 下载跳转 `downloadRedirect`：`key` 必须以 `uploads/` 或 `thumbs/` 开头且**不包含 `..`**，否则 `INVALID_PARAM`；仅返回 `PresignGet` 15 分钟临时 URL 并带 `Cache-Control: private, no-cache`。
- 文件名 `validateFilename`：1–255 字符、`filepath.Base(name) == name` 防目录分隔、拒绝反斜杠 `\`、拒绝 `..`、拒绝 `<0x20` 与 `0x7f` 控制字符；扩展名白名单正则 `^\.[a-z0-9]{1,8}$`；MIME 白名单（支持 `image/*` 通配）与 `max_file_bytes` 大小限制由 `initUpload` 校验。

### 2.5 WebSocket 管理命令（800–803）与推送 token（704）审查

- **800–803**（`CMD_ADMIN_DISABLE_USER=800`、`CMD_ADMIN_ENABLE_USER=801`、`CMD_ADMIN_KICK_USER=802`、`CMD_ADMIN_SEND_NOTICE=803`）：proto 中预留了命令号并在 `internal/protocol/contract_test.go` 固定契约，但服务端 `logic` 当前**未注册任何 800–803 handler**（全局 grep 确认），因此任何客户端（包括普通用户）发送这些命令都由 `internal/logic/dispatch.go` 统一返回 `10005`（不支持的命令），**不存在普通用户调用未鉴权管理逻辑的路径**。系统管理动作由 HMAC 保护的 REST `management.go` 承担。后续若实现 800–803 WS handler，必须校验会话 `auth.RoleAdmin` 角色，不能仅凭 uid 信任。
- **704 `CMD_SET_PUSH_TOKEN`**（`internal/push/token.go`）：
  - 目标用户取 `req.UID`（来自 Logic `Request`，而 `Request.UID` 在网关侧取自经过验证的 JWT `claims.UID`（`authflow.go`），**不是客户端请求体中的 uid 字段**，客户端无法给别的用户绑定推送 token）。
  - `device_id` 必填且 ≤64 字节，`token` ≤512 字节，`provider` 限定 8 个已知厂商，空 token 表示清除。
  - SQL 层面 `devices` 表 `PRIMARY KEY (uid, device_id)`，`SetPushToken`/`ClearPushToken` 均带 `WHERE uid = ? AND device_id = ?`；`ClearOtherPushTokens` 清理同一 push token 在其他账号/设备上的残留（处理同手机换账号场景），在事务内提交，防止多账号共用同一通知 token 串推。

## 3. 限流覆盖核对

| 层级 | 限流机制与默认值 | 热更新 / 标签 / 超限行为 | 现有测试 |
| --- | --- | --- | --- |
| 网关握手准入 | `gateway.admit.handshake_rate`（默认 2000/s）、`handshake_burst`（默认 2000）令牌桶 | 支持热更新；超限关闭码 **4010** 并携带 `retry_after` 随机秒区间 | `gateway/admit/admit_test.go`（burst 耗尽拒绝、retry_after 区间、热更新、Check WS）；P13-4 十万风暴实测 4010 与退避生效 |
| 单连接入站帧 | `gateway.limits.frame_rate`（默认 50 帧/s，`FrameBurst` 默认等于 FrameRate），作用于全部入站帧（含 PING/AUTH） | 单连接独立令牌桶（`frameGate`）；另有单帧大小上限、慢消费者写队列满断开保护 | `wsconn_test.go`（`TestOversizeFrameRejected`、`TestSlowConsumer` 等）与 `conn` frameGate 测试 |
| REST API | `api.rate_per_second`（默认 50/s）、`rate_burst`（默认 100）；`keyLimiter` 在 `hmacAuth` 之后执行，key 为 `X-API-Key`，JWT 请求取上下文 `principal`（`jwt:<uid>`），因此按业务 key 或按用户 uid 维度限流 | 支持热更新（`kb.rate != conf.RatePerSecond` 调 `SetRate`）；buckets map 超 4096 时清理 10 分钟未活跃 key；超限返回 **429 `CODE_RATE_LIMITED`** 与 `Retry-After: 1` | `server_test.go` `TestRateLimitPerKeyAndHotReload` |
| Logic 消息发送 | `logic.rate_limit.send_per_second`（默认 20/s）与 `send_burst`（默认 20），按 `senderUID` 令牌桶 | 支持热更新；超限返回 `ErrRateLimited`（10003）；全局 admin 角色跳过发送限流（`IsAdmin`） | `message/ratelimit_test.go` `TestRateLimitCheckTokenBucketAndHotReload` |
| 单点 Nginx（单机包） | `im_ws_handshake`（100r/s/IP）+ `limit_conn im_conn_per_ip 200`；`im_api_limit`（50r/s/IP，burst 100） | 部署在反代层，超限返回 503/429 | P13-8 `nginx.conf` 配置与隔离容器实测 |

### 结论

- 主要资源入口（WS 握手、单连接帧速率、REST 按 key/JWT 用户限流、消息发送按用户限流、附件大小/类型校验、请求体 4MB 上限）均有有效限流或限额保护。
- 未认证 REST 洪峰现已在读取 body 前被拒绝（常数时间固定开销 + HMAC 校验失败），配合 Nginx 层源 IP 限流可缓解连接/带宽洪峰；进程内 `keyLimiter` 设计定位是已认证主体配额，未认证请求共享/不进入 `keyLimiter` 是合理分层。

## 4. 本轮执行的验证命令与结果

- `govulncheck` 对 4 个模块扫描（修复前 7/4/4/4 可达漏洞 → 修复后 `sdk/core` 与 `imcli` 全 0，`server` 与 `stress` 代码可达 0）。
- `cd server && go test -count=1 ./...`：全量通过（含 `internal/api`、gateway、logic、push、`test/e2e`）。
- `go test -race` 专项：`internal/api`（含 4 个新安全测试）、`internal/auth`、`internal/perm`、`internal/gateway/...`、`internal/logic/...`、`internal/push`、`pkg/...` 全过。
- `cd sdk/core && go test -race ./...`：11 个包全过；`tools/stress`、`tools/imcli` 构建与依赖编译通过。
