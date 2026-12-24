# 三端 SDK API 一致性检查清单与约定（P11-12）

> 本文以仓库当前真实实现为准（Swift 封装 `IMKit`、Kotlin 封装 `com.xiaofeng.imkit`、Flutter `ImSdkClient`），
> 并对照 Go Core 导出层 `sdk/core/api.Client`。所有封装最终都调用同一个 Go Core，因此网络协议、本地 SQLite/FTS、
> 幂等与重连恢复语义完全一致；差异只在宿主语言类型与异步表达。

## 1. 命名与类型总约定

| 维度 | iOS / Swift（`IMKit`） | Android / Kotlin（`imkit`） | Flutter / Dart（`im_flutter_sdk`） | Go Core |
|---|---|---|---|---|
| 客户端类 | `IMClient` | `IMClient` | `ImSdkClient` | `api.Client` |
| 初始化 | `IMClient(config:dataDirectory:) throws` | `IMClient(config:dataDir:)` | `client.configure(wsUrls, apiUrl:)` | `api.NewClient(configPB, dataDir)` |
| 异步风格 | `async/await`（`async throws`） | 协程 `suspend` | `Future<T>` | 回调 `Callback` |
| 连接状态流 | `connectionStates: AsyncStream<IMConnectionState>` | `connectionStates: Flow<IMConnectionState>` | `connectionStates: Stream<ImConnectionStateData>` | `Listener.OnConnectionState` |
| 事件流 | `events: AsyncStream<IMEvent>` | `events: Flow<IMEvent>` | `events: Stream<eventv1.Event>` | `Listener.OnEvent(type, payload)` |
| 主线程保证 | `DispatchQueue.main` 恢复回调与投递流 | `Handler(Looper.getMainLooper())` 投递流，默认 `Dispatchers.Main` 执行调用 | Dart isolate 主事件循环（UI 可直接 setState） | Go 后台线程触发回调 |
| bytes 类型 | `Data` | `ByteArray` | `Uint8List` | `[]byte` |
| uint64 字段 | `UInt64` | `Long`（普通 seq/msg_id 为正且 < Long.MAX，够用） | `Int64`（`fixnum`） | `uint64` |
| 模型承载 | Swift `struct`（纯自研 wire 解析） | Kotlin `data class`（纯自研 wire 解析） | `protoc-gen-dart` 生成 protobuf 类（`.fromBuffer`） | 官方 `proto` 生成结构 |
| 错误类型 | `IMError(code: Int, message:)` | `IMException(code: Int, message)` | `PlatformException`（`code` 为 **String**，如 `'30001'`） | `*protocol.RPCError` / 本地码 |

> **Flutter 特别约定**：Pigeon 传递的业务错误经 `PlatformException` 抛出，`code` 是字符串（例如 `e.code == '30001'`）。
> iOS 与 Android 抛 `code: Int` 的 `IMError`/`IMException`（例如 `err.code == 30001`）。

## 2. 业务 API 对照表

| 能力 | Swift `IMClient` | Kotlin `IMClient` | Dart `ImSdkClient` | 一致性 |
|---|---|---|---|---|
| TokenProvider | `setTokenProvider { throws -> String }` | `setTokenProvider(() -> String)` | `login(uid, token)` + `setToken(token)` 注入原生 TokenProvider | 一致（Flutter 通过 Pigeon 字符串注入） |
| 登录 / 退出 | `login(uid:)` / `logout()` | `login(uid:)` / `logout()` | `login(uid, token)` / `logout()` | 一致（均先同步后回调完成） |
| 前后台信号 | `setAppState(foreground:)` | `setAppState(foreground:)` | `setAppState(foreground:)` | 一致 |
| 网络信号 | `setNetworkState(available:networkType:)` | `setNetworkState(available:networkType:)` | `setNetworkState(available, networkType)` | networkType 约定：1=WiFi 2=蜂窝 3=有线 0=其他 |
| HTTPDNS 注入 | `setHTTPDNSResolver(([String]) throws -> [String])` | `setHTTPDNS`（Go `SetHTTPDNS` 同桥） | 未在 Flutter HostApi 暴露（原生 SDK 可用） | 已知差异：P11-13 前记录，按需补 Flutter HostApi 透传 |
| 创单聊会话 | `createConversation(peerUID:) -> IMConversation` | `createConversation(peerUID) -> IMConversation` | `createConversation(peerUid) -> Conversation` | 一致（cmd 501，幂等，写本地库） |
| 会话列表 | `getConversations(sinceTs:cursor:limit:)` | `getConversations(sinceTs:cursor:limit:)` | `getConversations(...)` | 一致（返回页对象） |
| 置顶 / 免打扰 | `setConversationPinned` / `setConversationMuted` | 同名 | 同名 | 一致（无返回值） |
| 本地 / 远端历史 | `getMessagesLocal` / `getMessagesRemote` -> `IMMessagePage` | 同名 -> `IMMessagePage` | 同名 -> `GetMessagesResp` | 字段等价（`messages/hasMore/startSeq`） |
| 发送文本/消息 | `sendText` / `sendMessage` -> `IMSendResult` | 同名 -> `IMSendResult` | `sendText` / `sendMessage` -> `SendMsgResp` | 字段等价（`cid/seq/msgID/createdAt/clientMsgID`） |
| 自动上传并发送附件 | `sendMessageWithAttachment` | 同名 | 同名接口未加（可 `uploadFile` 后 `sendMessage`） | 已知差异：Flutter 可分两步调用 |
| 上传 / 取消 / 进度 | `uploadFile` / `cancelUpload` / `setUploadProgress` | 同名 / 同名 / `setUploadProgress` | `uploadFile` / `cancelUpload` / `uploadProgress` Stream | 一致 |
| 编辑 / 撤回 / 删除 / 清空 / 已读 | `editMessage` / `recallMessage` / `deleteMessage` / `clearHistory` / `markRead` | 同名 | 同名（返回各自 protobuf Resp 或 void） | 一致 |
| 本地全文搜索 | `searchLocal` -> `[IMMessage]` | `searchLocal` -> `List<IMMessage>` | `searchLocal` -> `GetMessagesResp` | 均查询本地 SQLite FTS5 |
| 已读回执 | `getReadReceipt` -> `IMReadReceipt` | `getReadReceipt` -> `IMReadReceipt` | 未单独封装（可用 HostApi/事件） | 小差异：Dart 层可按需补一行包装 |
| 建群 | `createGroup(name:memberUIDs:...)` -> `IMConversation` | 同名 -> `IMConversation` | 同名 -> `Conversation` | 一致 |
| 改群资料 / 解散 / 转让 | `updateGroup` / `dismissGroup` / `transferGroup`（均 Void） | 同名（均 Unit） | 同名（均 `Future<void>`） | **已统一为无返回**（服务端返回空 body；旧版 iOS/Android 解码空 `IMConversation` 已修正） |
| 加人 / 踢人 / 退群 | `addMembers`（结果） / `removeMembers` / `quitGroup` | 同名 | 同名 | 一致 |
| 设角色 / 禁言 / 全员禁言 | `setMemberRole` / `muteMember` / `muteAll` | 同名 | 同名 | 一致（均 Void） |
| 群详情 / 成员列表 | `getGroup` / `getMembers` | 同名 | 同名 | 字段一致（含 `memberVersion`） |
| 推送 token | `setPushToken` / `reportAPNSDeviceToken` / `clearPushToken`（provider=`apns`） | `setPushToken` / `IMPushManager`（provider=`fcm`/国内 6 家） | `setPushToken(token, provider)` | 走同一 WS 704 与服务端 `EnsureDevicePush`/`ClearOtherPushTokens` |
| 推送点击跳转与协调 | `IMPushCoordinator`（`handleNotificationUserInfo` 解析 `cid` → `conversationTaps` AsyncStream 与主线程 `onOpenConversation`；token 并发去重与退避重试） | `IMPushManager.handleNotificationIntent` / `handleNotificationExtras`（`onOpenConversation` 回调与 `buildConversationIntent`） | 原生事件流透传 | 与服务端 P9 下发的 `cid`/`seq`/`badge` 字段对应 |

## 3. 连接状态整数与关闭码语义（三端一致）

| `state` 值 | 常量名（`conn.State`） | UI 建议与自动行为 |
|---|---|---|
| 0 | `StateIdle` | 初始态 |
| 1 | `StateConnecting` | 建连中，短暂展示「连接中…」 |
| 2 | `StateAuthenticating` | AUTH 鉴权中 |
| 3 | `StateSyncing` | 拉取用户事件/会话/频道事件同步中 |
| 4 | `StateConnected` | 正常连接；同步完成本地产生 `connection.recovered`（Go `api` 以事件名 `connection.recovered` 回调） |
| 5 | `StateReconnecting` | 重连中；由连接/心跳失败进入 |
| 6 | `StateWaitingNetwork` | 网络不可用（`setNetworkState(false, ...)`） |
| 7 | `StateKicked` | 4002 被同类新设备踢下线，**不自动重连**，提示账号他处登录 |
| 8 | `StateBanned` | 4003 账号封禁，**不自动重连** |
| 9 | `StateTokenExpired` | 4001 且 token 刷新失败，引导重新登录 |
| 10 | `StateFatal` | 4004/4005 等致命关闭，不自动重连 |
| 11 | `StateClosed` | 主动退出/关闭 |

关闭码分类（PLAN §4.3）：
- 自动退避重连：`1000/1001/1006/4006/4007`、服务端过载 `4010`（按 `retry_after`）、发版迁移 `4011`（在 `spread` 窗口随机延迟，防重连风暴）。
- token 刷新：`4001` 先经 `TokenProvider` 取新 token 再重连，失败进入 `StateTokenExpired`。
- 停止不重连：`4002`、`4003`、`4004`、`4005`。

## 4. 业务错误码一致性

三端将以下服务端错误码原样透传给上层（Go `api` 已统一通过 `failRPC` 对非 SEND 接口透传 `RPCError` 原码，不再压成 1001）：

| 错误码 | 含义 | 三端推荐处理 |
|---|---|---|
| 30001 | 会话不存在 | iOS `IMError.isConversationNotFound` / Android `IMException.isConversationNotFound` / Flutter `code=='30001'`；引导调用 `createConversation` 后用**同一 `clientMsgId`** 重发（服务端幂等） |
| 30005 / 30006 | 个人被禁言 / 全员禁言 | 展示禁言提示，不重试 |
| 11003 | 账号已被禁用 | 提示账号受限并引导登出（配合关闭码 4003） |
| 10003 | 请求过于频繁 | 稍后重试（发送限流默认 20 条/s） |
| 30002 / 30007 | 非成员 / 无群管理权限 | 提示权限不足并刷新群信息 |
| 11001 / 11002 | token 无效 / 过期 | 原生层刷新 token 更新 TokenProvider 后重试登录 |

## 5. 平台能力差异清单（非 API 语义差异，属平台本身约束）

- **推送通道**：iOS 只用 APNs；Android 海外用 FCM（已接入真实 `firebase-messaging` SDK 与 `IMFCMService`），国内走厂商通道桥（小米/华为/荣耀反射桥 + 自定义桥接口）。厂商闭源 SDK 由宿主 App 按渠道打包，SDK 不强行捆绑。
- **后台保活**：iOS 用 `NWPathMonitor` + `beginBackgroundTask`；Android 用 `ConnectivityManager.NetworkCallback` + `ProcessLifecycleOwner`。两端都调同一个 `setNetworkState`/`setAppState` 快速探测接口。
- **通知点击跳会话**：iOS/Android 原生推送点击都通过读取 `cid`（兼容 `conversation_id` / JSON extra）路由到 `ChatPage/ChatActivity`。
- **最低系统版本**：PLAN D7 目标 iOS 13 / Android API 24。当前 Android 严格满足 `minSdk 24`；iOS 因本机 Xcode 27.3 支持的最低部署目标已收紧至 15.0，包与测试目标设为 iOS 15（代码本身未使用 iOS 15 专属 API）。

## 6. 验证清单（本机可重复执行）

| 平台 | 命令 | 覆盖内容 |
|---|---|---|
| Go Core | `cd sdk/core && go test -race ./...` | 发送、错误码透传、上传、HTTPDNS/推送桥 |
| iOS | `cd sdk/ios && make sdk-ios && xcodebuild -scheme IMKit -destination 'platform=iOS Simulator,name=iPhone 17' test` | Swift 模型黄金向量、wire 编码对齐、主线程回调、原生能力、真实服务联调（可选 `/tmp/im-live-test.json`） |
| Android | `cd sdk/android && ./gradlew :imcore:testDebugUnitTest :imcore:assembleDebug :app:assembleRelease` | Kotlin 黄金向量、协程与 Flow 主线程、重试/反射/生命周期单测、R8 混淆构建 |
| Flutter | `cd sdk/flutter && bash scripts/generate.sh && flutter test && dart analyze` | Pigeon 通道真实 codec 往返、错误 envelope、入站事件 Stream protobuf 解码；双模拟器端到端已在 P11-11 验证 |
