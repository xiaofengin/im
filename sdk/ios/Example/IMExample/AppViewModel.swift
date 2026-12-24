import Foundation
import UIKit
import IMKit
import Combine
import UserNotifications

@MainActor
final class AppViewModel: ObservableObject {
    @Published var wsURL: String = "ws://127.0.0.1:8080/ws"
    @Published var apiURL: String = "http://127.0.0.1:8081"
    @Published var uid: String = "demoalice"
    @Published var token: String = ""
    @Published var isLoggedIn = false
    @Published var connectionStateText = "未连接"
    @Published var conversations: [IMConversation] = []
    @Published var statusBanner = ""
    @Published var errorText: String?

    var client: IMClient?
    private var networkMonitor: IMNetworkMonitor?
    private var lifecycle: IMLifecycleCoordinator?
    private var pushCoordinator: IMPushCoordinator?
    private var eventTask: Task<Void, Never>?
    private var stateTask: Task<Void, Never>?
    private var demoAutoLoginDone = false
    var demoOpenCID: String?

    init() {
        let args = ProcessInfo.processInfo.arguments
        demoOpenCID = argValue("-demo-open-cid", in: args)
        wsURL = argValue("-demo-ws", in: args) ?? wsURL
        apiURL = argValue("-demo-api", in: args) ?? apiURL
        uid = argValue("-demo-uid", in: args) ?? uid
        token = argValue("-demo-token", in: args) ?? token
        if args.contains("-demo-autologin") && !token.isEmpty {
            demoAutoLoginDone = true
            Task { await login() }
        }
    }

    private func argValue(_ flag: String, in args: [String]) -> String? {
        guard let idx = args.firstIndex(of: flag), idx + 1 < args.count else { return nil }
        return args[idx + 1]
    }

    private func makeTokenProvider() -> (() throws -> String) {
        { [weak self] in
            guard let self, !self.token.isEmpty else {
                throw IMError(code: 11001, message: "请在登录页填入用户 JWT")
            }
            return self.token
        }
    }

    func login() async {
        guard !wsURL.isEmpty, !uid.isEmpty else {
            errorText = "请填写服务器地址与用户 ID"
            return
        }
        do {
            let baseDir = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first!
            try? FileManager.default.createDirectory(at: baseDir, withIntermediateDirectories: true)
            let client = try IMClient(config: IMClientConfig(wsURLs: [wsURL], apiURL: apiURL), dataDirectory: baseDir.path)
            client.setTokenProvider(makeTokenProvider())
            client.setDeviceInfo(platform: 1, deviceName: "IMExample", appVersion: "0.1.0", sdkVersion: "0.1.0")
            self.client = client

            eventTask?.cancel()
            eventTask = Task { [weak self] in
                guard let stream = self?.client?.events else { return }
                for await ev in stream {
                    self?.handleEvent(ev)
                }
            }
            stateTask?.cancel()
            stateTask = Task { [weak self] in
                guard let stream = self?.client?.connectionStates else { return }
                for await st in stream {
                    self?.connectionStateText = "连接状态 \(st.state)（reason \(st.reason)）"
                }
            }

            let monitor = IMNetworkMonitor()
            monitor.start(client: client)
            networkMonitor = monitor
            let life = IMLifecycleCoordinator(client: client)
            life.start()
            lifecycle = life

            try await client.login(uid: uid)
            isLoggedIn = true
            connectionStateText = "已登录（uid=\(uid)）"
            let pc = IMPushCoordinator(client: client)
            pc.onOpenConversation = { [weak self] cid in
                Task { @MainActor [weak self] in
                    guard let self else { return }
                    await self.refreshConversations()
                    self.demoOpenCID = cid
                }
            }
            pushCoordinator = pc
            AppDelegate.deviceTokenHandler = { [weak pc] data in pc?.didRegisterForRemoteNotifications(deviceToken: data) }
            AppDelegate.notificationTapHandler = { [weak pc] info in pc?.handleNotificationUserInfo(info) }
            Task { @MainActor in
                _ = try? await UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .badge, .sound])
                UIApplication.shared.registerForRemoteNotifications()
            }
            await refreshConversations()
        } catch let err as IMError {
            errorText = "登录失败（\(err.code)）：\(err.message)"
        } catch {
            errorText = "登录失败：\(error.localizedDescription)"
        }
    }

    func logout() async {
        guard let client else { return }
        try? await client.logout()
        networkMonitor?.stop()
        lifecycle?.stop()
        AppDelegate.deviceTokenHandler = nil
        AppDelegate.notificationTapHandler = nil
        pushCoordinator?.stop()
        pushCoordinator = nil
        eventTask?.cancel()
        stateTask?.cancel()
        self.client = nil
        isLoggedIn = false
        conversations = []
        connectionStateText = "已退出登录"
    }

    func refreshConversations() async {
        guard let client else { return }
        do {
            let page = try await client.getConversations(limit: 100)
            conversations = page.conversations
        } catch let err as IMError {
            statusBanner = "拉取会话失败：\(err.message)"
        } catch {}
    }

    func createSingleConversation(peerUID: String) async -> IMConversation? {
        guard let client, !peerUID.trimmingCharacters(in: .whitespaces).isEmpty else { return nil }
        do {
            let conv = try await client.createConversation(peerUID: peerUID.trimmingCharacters(in: .whitespaces))
            await refreshConversations()
            return conv
        } catch let err as IMError {
            errorText = "创建单聊失败（\(err.code)）：\(err.message)"
            return nil
        } catch {
            errorText = "创建单聊失败：\(error.localizedDescription)"
            return nil
        }
    }

    func createGroup(name: String, membersText: String) async -> IMConversation? {
        guard let client, !name.trimmingCharacters(in: .whitespaces).isEmpty else { return nil }
        let uids = membersText.split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
        do {
            let conv = try await client.createGroup(name: name.trimmingCharacters(in: .whitespaces), memberUIDs: uids)
            await refreshConversations()
            return conv
        } catch let err as IMError {
            errorText = "建群失败（\(err.code)）：\(err.message)"
            return nil
        } catch {
            errorText = "建群失败：\(error.localizedDescription)"
            return nil
        }
    }

    func searchMessages(keyword: String) async -> [IMMessage] {
        guard let client, !keyword.isEmpty else { return [] }
        do {
            return try await client.searchLocal(keyword: keyword, limit: 50)
        } catch {
            return []
        }
    }

    private func handleEvent(_ event: IMEvent) {
        if event.type == 101 || event.type == 110 || event.type == 111 || event.type == 121 || event.type == 120 || event.type == 201 || event.type == 202 {
            Task { await refreshConversations() }
        }
        if let text = event.message?.text, event.type == 101 {
            statusBanner = "新消息：\(text)"
        }
    }

    func clearError() { errorText = nil }
}
