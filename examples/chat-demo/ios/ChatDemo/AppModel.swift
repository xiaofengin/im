import Foundation
import UIKit
import UserNotifications
import IMKit

@MainActor
final class AppModel {
    static let newEventNotification = Notification.Name("ChatDemoNewEvent")
    static let conversationsChangedNotification = Notification.Name("ChatDemoConversationsChanged")
    static let connectionStateNotification = Notification.Name("ChatDemoConnectionState")

    var wsURL = "ws://127.0.0.1:8080/ws"
    var apiURL = "http://127.0.0.1:8081"
    var demoServerURL = "http://127.0.0.1:18090"
    var uid = "demoalice"
    var token = ""
    var isLoggedIn = false
    var connectionText = "未连接"

    var client: IMClient?
    private var networkMonitor: IMNetworkMonitor?
    private var lifecycle: IMLifecycleCoordinator?
    private var pushCoordinator: IMPushCoordinator?
    private var eventTask: Task<Void, Never>?
    private var stateTask: Task<Void, Never>?
    private var lastConvRefreshAt = Date.distantPast

    func fetchTokenAsync(for user: String) async throws -> String {
        let base = demoServerURL.hasSuffix("/") ? String(demoServerURL.dropLast()) : demoServerURL
        let encodedUID = user.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) ?? user
        guard let url = URL(string: "\(base)/demo/token?uid=\(encodedUID)") else {
            throw NSError(domain: "imdemo", code: -1, userInfo: [NSLocalizedDescriptionKey: "Demo Server 地址无效"])
        }
        let (data, response) = try await URLSession.shared.data(from: url)
        guard (response as? HTTPURLResponse)?.statusCode == 200,
              let obj = try JSONSerialization.jsonObject(with: data) as? [String: Any],
              let tok = obj["token"] as? String, !tok.isEmpty else {
            let body = String(data: data, encoding: .utf8) ?? ""
            throw NSError(domain: "imdemo", code: -2, userInfo: [NSLocalizedDescriptionKey: "获取 Token 失败：\(body)"])
        }
        return tok
    }

    func login(user: String, autoFetchToken: Bool) async throws {
        let u = user.trimmingCharacters(in: .whitespaces)
        guard !u.isEmpty else { throw NSError(domain: "login", code: 1, userInfo: [NSLocalizedDescriptionKey: "UID 不能为空"]) }
        if autoFetchToken || token.isEmpty {
            token = try await fetchTokenAsync(for: u)
        }
        uid = u

        let baseDir = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first!
        let dir = baseDir.appendingPathComponent("im-chatdemo-\(u)").path
        try FileManager.default.createDirectory(atPath: dir, withIntermediateDirectories: true)

        let client = try IMClient(config: IMClientConfig(wsURLs: [wsURL], apiURL: apiURL, heartbeatSec: 30, logLevel: 1), dataDirectory: dir)
        client.setTokenProvider { [weak self] in
            guard let tok = self?.token, !tok.isEmpty else { throw IMError(code: 11001, message: "Token 为空") }
            return tok
        }
        client.setDeviceInfo(platform: 1, deviceName: "iPhone UIKit Demo", appVersion: "1.0.0", sdkVersion: "demo-ui-kit")
        self.client = client

        eventTask?.cancel()
        eventTask = Task { [weak self] in
            for await ev in client.events {
                await self?.handleEvent(ev)
            }
        }
        stateTask?.cancel()
        stateTask = Task { [weak self] in
            for await st in client.connectionStates {
                await self?.updateConnectionState("state=\(st.state) reason=\(st.reason)（IMClient.connectionState=\(client.connectionState)）")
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
        await updateConnectionState("已登录 uid=\(uid) state=\(client.connectionState)")

        let pc = IMPushCoordinator(client: client)
        pc.onOpenConversation = { [weak self] cid in
            Task { @MainActor [weak self] in
                guard let self else { return }
                await self.refreshConversations()
                NotificationCenter.default.post(name: AppModel.newEventNotification, object: cid, userInfo: ["pushOpen": true])
            }
        }
        pushCoordinator = pc
        AppDelegate.deviceTokenHandler = { [weak pc] data in pc?.didRegisterForRemoteNotifications(deviceToken: data) }
        AppDelegate.notificationTapHandler = { [weak pc] info in pc?.handleNotificationUserInfo(info) }
        if !ProcessInfo.processInfo.arguments.contains("-demo-autologin") {
            requestPushPermission()
        }

        NotificationCenter.default.post(name: AppModel.conversationsChangedNotification, object: nil)
    }

    func requestPushPermission() {
        UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .badge, .sound]) { granted, _ in
            if granted {
                DispatchQueue.main.async { UIApplication.shared.registerForRemoteNotifications() }
            }
        }
    }

    func logout() async {
        eventTask?.cancel()
        stateTask?.cancel()
        eventTask = nil
        stateTask = nil
        networkMonitor?.stop()
        networkMonitor = nil
        lifecycle?.stop()
        lifecycle = nil
        pushCoordinator?.stop()
        pushCoordinator = nil
        AppDelegate.deviceTokenHandler = nil
        AppDelegate.notificationTapHandler = nil
        if let client { try? await client.logout() }
        client = nil
        isLoggedIn = false
        await updateConnectionState("已退出登录")
    }

    func refreshConversations(limit: UInt32 = 100) async {
        guard let client else { return }
        do {
            _ = try await client.getConversations(limit: limit)
            NotificationCenter.default.post(name: AppModel.conversationsChangedNotification, object: nil)
        } catch {
            // 网络抖动期间保持旧列表
        }
    }

    private func handleEvent(_ event: IMEvent) {
        NotificationCenter.default.post(name: AppModel.newEventNotification, object: event.cid, userInfo: ["type": event.type])
        if event.type != 101 || !event.cid.isEmpty {
            let now = Date()
            if now.timeIntervalSince(lastConvRefreshAt) > 0.4 {
                lastConvRefreshAt = now
                Task { await self.refreshConversations() }
            }
        }
    }

    private func updateConnectionState(_ text: String) async {
        connectionText = text
        NotificationCenter.default.post(name: AppModel.connectionStateNotification, object: text)
    }
}
