# IM 聊天全功能示例（iOS UIKit + Android + Server）

本示例基于仓库真实的 `imserver`（`logic` + `gateway` + `api`）与 Go Core 原生封装 SDK（iOS `IMKit` / Android `imcore`）搭建了一个可直接运行、实时互通的聊天 Demo，尽量覆盖 SDK 暴露的大部分接口。所有功能都连真实服务端与真实中间件，不是本地 Mock。

## 1. 目录与组成

- **Server**
  - 业务服务端：仓库根目录 `server/cmd/imserver`（角色 `--roles=logic,gateway,api`，本机编译运行）。
  - 本地中间件与对象存储：dev 的 MySQL 8.4 / Redis 8.6 / Kafka 3.9 / etcd（Docker 容器）+ 本地 MinIO S3（`127.0.0.1:9000`，用于附件上传与预签名 URL）。
  - Demo 辅助服务 `imdemo`：源码位于 `server/cmd/imdemo/main.go`，监听 `127.0.0.1:18090`，负责：
    - 预置 4 个演示用户：`demoalice`、`demobob`、`democarol`、`demodave`；
    - `GET /demo/token?uid=xxx`：读取 `users.token_version` 后用项目真实 JWT 私钥（`deploy/dev/keys`）签发 ES256 JWT，手机端**无需粘贴 Token**即可一键登录（传入任意自定义 UID 会自动建用户）；
    - `GET /demo/users`、`GET /healthz`；
    - `POST /demo/admin/send`：以业务方 HMAC 签名（`api.Sign`）转发调用 imserver 管理接口 `POST /api/v1/messages`，演示「服务端主动发客服/系统消息」；
    - 启动时自动 `EnsureBucket` 确保 MinIO bucket 存在，并幂等写入欢迎消息。
- **iOS（Swift + UIKit）**
  - 路径：`examples/chat-demo/ios/`（**纯代码 UIKit 开发，不使用 SwiftUI、不使用 Storyboard**），适配现代 iOS 的 `UIWindowSceneDelegate` Scene Lifecycle；视图组件仿 GetStream `stream-chat-swift` 视觉语言（`StreamStyle.swift`）。
  - 工程文件：`ChatDemo.xcodeproj`（仓库已包含，也可运行 `ruby generate_project.rb` 重新生成；引用本地 Swift Package `../../../sdk/ios` 的 `IMKit`）。
- **Android（Kotlin 原生 View）**
  - 路径：`sdk/android/app`（Kotlin 程序式 Android View：`RecyclerView` / `EditText` / `AlertDialog` / `FrameLayout`，无 Compose 依赖），模块名 `:app`，包名 `com.xiaofeng.imexample`；界面组件仿 GetStream `stream-chat-android` 视觉语言（`StreamUi.kt` + 自绘 `StreamAvatarView` + 矢量图标 `res/drawable/`）。

## 2. 一键启动与运行

### 2.1 启动 Server（一键脚本）

```bash
bash examples/chat-demo/scripts/start-server.sh
```

脚本会自动完成：
1. 若 Docker/OrbStack 未运行则启动 OrbStack，并拉起 `im-mysql`、`im-redis`、`im-kafka`、`im-etcd` 容器，等 MySQL healthy；
2. 生成/复用 `deploy/dev/keys` 的 ES256 JWT 密钥对；
3. 启动本地 MinIO（`127.0.0.1:9000`，账号 `minioadmin/minioadmin`）。
   - 注：MinIO 官方开源版已归档并停止分发预编译二进制与 Docker Hub 镜像（官网下载返回 410 Gone）。本机若持久目录 `~/.local/im-demo/minio` 没有二进制，脚本会自动通过 Go 模块代理源码构建（约 1 分钟），存放在 `~/.local/im-demo/` 而非 `/tmp`；
4. 执行数据库迁移 `imserver --migrate=up`，编译并重启 `imserver`（WS `8080`、REST `8081`、指标 `19090`）与 `imdemo`（`18090`）；
5. 若检测到已连接的 `adb` 设备/模拟器，自动执行 `adb reverse`（转发 `8080`、`8081`、`18090`、`9000`）。

查看健康状态与账号：

```bash
curl http://127.0.0.1:18090/healthz
curl "http://127.0.0.1:18090/demo/users"
curl "http://127.0.0.1:18090/demo/token?uid=demoalice"

# 演示服务端 HMAC 接口发一条客服消息给 demoalice（手机端在线会实时收到）
curl -X POST http://127.0.0.1:18090/demo/admin/send \
  -H 'Content-Type: application/json' \
  -d '{"from_uid":"demobob","to_uid":"demoalice","text":"来自服务端 HMAC 接口的实时消息"}'
```

停止 Demo 服务（保留 Docker 中间件与数据）：`bash examples/chat-demo/scripts/stop-server.sh`（加 `--all` 同时停止本地 MinIO）。

### 2.2 运行 iOS UIKit Demo（模拟器）

用 Xcode 打开 `examples/chat-demo/ios/ChatDemo.xcodeproj`，选择 `iPhone 17`（或任意 iPhone）模拟器直接 Run；命令行方式：

```bash
cd examples/chat-demo/ios
ruby generate_project.rb   # 可选，源码变动后重新生成工程
xcodebuild -project ChatDemo.xcodeproj -scheme ChatDemo -sdk iphonesimulator \
  -destination 'platform=iOS Simulator,name=iPhone 17' -derivedDataPath /tmp/chatdemo-dd build
xcrun simctl boot "iPhone 17" || true
xcrun simctl install booted /tmp/chatdemo-dd/Build/Products/Debug-iphonesimulator/ChatDemo.app
# 手动方式：在登录页直接点「获取 Token 并登录」
xcrun simctl launch booted com.xiaofeng.chatdemo
```

登录页预填 `127.0.0.1` 地址与 `demoalice`（有预置账号快捷按钮切换 Bob/Carol/Dave）。推荐两台 iOS 模拟器（或一台模拟器 + 一台 Android 模拟器）分别登录 `demoalice` 和 `demobob` 互发消息体验实时聊天。

**自动化验证参数**（无需手动点 UI）：

- `-demo-uid demoalice -demo-autologin`：自动从 imdemo 拉取 Token 并登录（此模式不弹系统通知权限框）；
- `-demo-uid demoalice -demo-autologin -demo-run-selftest`：登录后自动切到「SDK 工具箱」Tab 执行 SDK API 自检，自检完成后把结果 JSON 写入 App 沙盒 `Documents/selftest_result.json`；
- `-demo-open-tab 0|1|2`：启动时默认选中指定 Tab。

### 2.3 运行 Android Demo（模拟器或真机）

使用 `sdk/android` 自带的 Gradle wrapper 构建并安装（工程 `local.properties` 已指向本机 Android SDK）：

```bash
cd sdk/android
./gradlew :app:assembleDebug
adb install -r app/build/outputs/apk/debug/app-debug.apk

# 给模拟器配置端口反代（若 start-server.sh 时已连上 adb 设备会自动执行）
for p in 8080 8081 18090 9000; do adb reverse tcp:$p tcp:$p; done

# 打开 App 后在登录页点「获取 Token 并登录」即可；
# 或用 adb 一条命令自动获取 Token 登录并打开与 Bob 的聊天页：
adb shell am start -n com.xiaofeng.imexample/.LoginActivity \
  --es uid demoalice --ez auto_login true --es open_peer demobob

# 自动化跑 Android SDK API 自检：
adb shell am start -n com.xiaofeng.imexample/.LoginActivity \
  --es uid demoalice --ez auto_login true --es open_tools 1 --ez run_selftest true
adb shell run-as com.xiaofeng.imexample cat files/selftest_result.json
```

> 说明：Android 使用 `adb reverse` 让设备内 `127.0.0.1` 直接映射宿主机 `127.0.0.1`，因此 `ws://127.0.0.1:8080/ws`、REST `8081`、MinIO 预签名下载/上传 URL（`127.0.0.1:9000`）在 Android 模拟器内全部可直接访问（尤其是 S3 预签名 URL 的 Host 签名要与客户端访问地址一致，`adb reverse` 比 `10.0.2.2` 更省事）。物理真机无 `adb reverse` 时把登录页的 WS/REST/Demo Server 地址改成电脑局域网 IP（同时 MinIO 预签名 `public_endpoint` 也要配置为局域网可达地址）。

### 一键编译与单元测试检查

```bash
bash examples/chat-demo/scripts/verify-demo.sh
```

会依次执行：iOS UIKit `xcodebuild` 构建、Android `:app:assembleDebug` 与 `:imcore:testDebugUnitTest`、`server` 的 `imserver`/`imdemo` 编译。

## 3. Stream Chat 风格界面设计与实测效果

参考 [GetStream/stream-chat-swift](https://github.com/GetStream/stream-chat-swift) 与 [GetStream/stream-chat-android](https://github.com/GetStream/stream-chat-android) 的经典 UI 设计：

- **频道列表（ChatChannelList）**：30sp 大标题与在线状态指示、右上角发起会话按钮、浅灰圆角搜索框（放大镜图标，实时过滤会话，回车执行本地全文检索 FTS）、「全部 / 单聊 / 群聊」胶囊筛选条、彩色确定性首字母头像（群聊双人图标头像）与右下角在线绿点、单行截断的标题与消息摘要、右侧时间与蓝色圆角未读数徽标（`99+` 封顶）、左滑快捷操作（iOS：清空/免打扰/置顶）与右下角悬浮阴影蓝色 `+` 按钮（FAB）。点击右上角发起图标或悬浮 `+` 会打开**带头像列表的选人页**（支持单选直接单聊、多选打勾建群）。
- **聊天消息列表（MessageList）**：
  - 自定义会话导航头：头像 + 会话名 + 在线/成员数副标题 + 右侧更多菜单；
  - 品牌蓝（`#005FFF`）己方右侧气泡（白字）与浅灰（`#F2F3F5`）对方左侧气泡（深字）；
  - **气泡按发送方与时间分组**：同一发送方 5 分钟内的连续消息收紧间距、中间气泡保持圆角、组尾气泡保留**小半径尖角**（`4dp`）并只在尾气泡显示对方头像（Stream 标志性细节）；群聊组首显示发送者名字；
  - 日期分隔胶囊（`今天` / `昨天` / `yyyy年M月d日`）、气泡底部或下方的时间与小勾已读状态（`✓` / `✓✓`）；
  - 底部白色浮起输入区：浅蓝圆形 `+` 附件键 + 圆角描边胶囊输入框 + **蓝色圆形向上箭头发送键**（支持键盘回车直接发送、键盘自适应升降与自动滚到底部）；
  - 长按任意气泡弹出编辑/撤回/复制/双方删除/自己删除/标记已读/已读回执菜单（完整保留 SDK 能力，不露杂乱表单按钮）。

iOS 实测效果（iPhone 模拟器连接真实服务端）：

![iOS 频道列表](screenshots/ios-stream-list.jpg)
![iOS 聊天消息流](screenshots/ios-stream-chat.jpg)

Android 实测效果（Android 模拟器连接真实服务端，实时收到 Bob 发来的消息上屏）：

![Android 频道列表](screenshots/android-stream-list.jpg)
![Android 聊天消息流](screenshots/android-stream-chat.jpg)

### 回归验证记录（UI 重做后）

- iOS UIKit App 在模拟器上 `-demo-run-selftest` 自检结果 JSON：`okCount = 29, failCount = 0`（全部通过）；
- Android App 在模拟器上 `run_selftest` 自检结果文件：`okCount = 28, failCount = 0`（全部通过，含 MinIO 上传）；
- 脚本 `examples/chat-demo/scripts/verify-demo.sh` 三端编译与 Android SDK 单元测试全部通过。

## 4. SDK API 覆盖矩阵

SDK 的 `IMClient` 核心方法在两端已基本全部覆盖，此外覆盖了原生层协调器（`IMNetworkMonitor`、`IMLifecycleCoordinator`、`IMPushCoordinator`/`IMPushManager`）以及跨平台约定（推送点击跳转会话）。

| 分组 | SDK API | iOS UIKit 入口 | Android 入口 |
| --- | --- | --- | --- |
| 初始化与 Token | `init(config:dataDirectory)` / `IMClient(...)`、`setTokenProvider`、`setDeviceInfo` | `AppModel.login`（每个 UID 独立本地 SQLite 目录避免串号） | `AppSession.login` |
| 登录/登出/状态流 | `login(uid:)`、`logout()`、`connectionState`、`connectionStates` Flow/Stream | 登录页、「我的」页（含重新 login 演示） | 登录页、顶栏状态文字、`SdkToolsActivity` |
| 生命周期与网络 | `setAppState(foreground:)`、`setNetworkState(available:networkType:)` | 「SDK 工具箱」按钮 + 原生生命周期自动联动 | `SdkToolsActivity` 按钮 + 原生生命周期自动联动 |
| HTTPDNS 注入 | `setHTTPDNSResolver`（iOS） | 「SDK 工具箱」注入/清除按钮 | （iOS 原生桥接接口，工具箱说明） |
| 会话管理 | `getConversations`、`createConversation`、`setConversationPinned`、`setConversationMuted`、`clearHistory` | 会话列表下拉刷新/长按菜单/单聊弹窗 | 会话列表刷新/长按菜单/单聊弹窗 |
| 消息收发与分页 | `sendText`、`sendMessage`、`sendMessageWithAttachment`、`getMessagesLocal`、`getMessagesRemote`（含 `expired` 过期提示）、`clientMsgID` 幂等 | 聊天页输入框/附件菜单/「加载更早远端历史」按钮 | 聊天页输入框/附件菜单/「功能」菜单（向上翻页 direction=1） |
| 消息操作与回执 | `editMessage`、`recallMessage`、`deleteMessage(forAll:)`、`markRead`、`getReadReceipt`（群聊） | 长按消息 ActionSheet（单聊已读位置看会话 `readSeq`/`peerReadSeq`） | 长按消息菜单（同上） |
| 本地全文检索 | `searchLocal`（全局 / 指定 cid） | 会话列表顶部搜索框、聊天页功能菜单 | 会话列表顶部搜索、聊天页「功能」菜单 |
| 文件上传与进度 | `uploadFile`、`sendMessageWithAttachment`、`setUploadProgress`、`cancelUpload` | 聊天页附件菜单（生成 PNG 图/文本文件/独立上传进度条/取消上传） | 聊天页「附件」菜单（Canvas 生成 PNG/文本文件/进度显示/取消） |
| 群基础操作 | `createGroup`、`getGroup`、`getMembers`、`updateGroup`（群名/公告/inviteMode） | 会话页「建群」+ 群管理页 | 会话页「建群」+ `GroupDetailActivity` |
| 群成员与权限 | `addMembers`（含 `addedUIDs/failedUIDs`）、`removeMembers`、`setMemberRole(1/2)`、`muteMember`、`muteAll` | 群管理页添加成员框、每行成员「操作」菜单与全员禁言 Switch | `GroupDetailActivity` 对应按钮与成员弹窗 |
| 群所有权与退出解散 | `transferGroup`、`quitGroup`、`dismissGroup` | 群管理页转让按钮/底部退群与解散按钮 | `GroupDetailActivity` 底部三按钮及成员菜单「转让群主」 |
| 推送与点击跳转 | `setPushToken` / `clearPushToken`、`IMPushCoordinator`（iOS token 上报与 `extractConversationID`）/ `IMPushManager`（Android） | 工具箱上报/清除 push token；`AppDelegate` 系统通知回调转发与点击回调 | 工具箱上报/清除 push token；`AppSession.pushManager`（`AppDelegate` 等价 Android 跳转由推送 intent 进入） |
| 一键自动化自检 | 顺序调用 28–29 组 API 断言真实结果 | SDK 工具箱「一键运行 SDK API 自检」（独立 `st_bot_*` 测试账号会话，不污染好友聊天） | SDK 工具箱同名按钮（同样使用 `st_bot_*` 专用会话） |

### 自检细节说明（也是 SDK 使用的正确姿势）

- **群聊才有 `getReadReceipt`**：服务端对单聊调用 305 返回 `10002`（单聊已读位置通过 `getConversations` 返回的 `readSeq`/`peerReadSeq` 判断），Demo 菜单与自检已按此规则区分。
- **翻页方向 `direction`**：`1 = PAGE_BEFORE`（取比 `anchorSeq` 更早的消息，`anchorSeq=0` 表示拉最新一页），`2 = PAGE_AFTER`（取更晚消息）。
- **推送证书**：`setPushToken` 接口本身可真实上报到服务端 `devices` 表；但真实 APNs/厂商云端推送弹窗需要业务方配置 `push.apns` 证书与厂商开发者参数，这部分外部账号限制见 `docs/PROGRESS.md` 说明。
