import Foundation
import UserNotifications

/// iOS 推送协调器：APNs/FCM token 去重重试上报、通知点击解析会话 cid 并分发跳转事件。
public final class IMPushCoordinator: @unchecked Sendable {
    public var onTokenReported: ((String, Error?) -> Void)?
    public var onOpenConversation: ((String) -> Void)?

    public let conversationTaps: AsyncStream<String>
    private let tapContinuation: AsyncStream<String>.Continuation

    private let lock = NSLock()
    private var inFlight = Set<String>()
    private var tasks: [UUID: Task<Void, Never>] = [:]
    private let uploader: (String, String) async throws -> Void
    private let sleepNanos: (UInt64) async throws -> Void
    private let maxRetries: Int

    public convenience init(client: IMClient, maxRetries: Int = 2) {
        self.init(maxRetries: maxRetries, uploader: { token, provider in
            try await client.setPushToken(token: token, provider: provider)
        }, sleepNanos: { ns in
            try await Task.sleep(nanoseconds: ns)
        })
    }

    /// 可注入上传器与 sleep 的构造（便于无网络单测验证重试、去重与事件流）。
    init(maxRetries: Int = 2,
         uploader: @escaping (String, String) async throws -> Void,
         sleepNanos: @escaping (UInt64) async throws -> Void) {
        self.maxRetries = max(0, maxRetries)
        self.uploader = uploader
        self.sleepNanos = sleepNanos
        let (stream, cont) = AsyncStream<String>.makeStream()
        self.conversationTaps = stream
        self.tapContinuation = cont
    }

    /// 系统回调 `application(_:didRegisterForRemoteNotificationsWithDeviceToken:)` 的入口。
    public func didRegisterForRemoteNotifications(deviceToken data: Data) {
        let hex = data.map { String(format: "%02x", $0) }.joined()
        handleToken(hex, provider: "apns")
    }

    /// 上报任意通道 token（APNs hex、FCM 或厂商 token），并发相同 provider+token 去重，失败自动退避重试。
    public func handleToken(_ token: String, provider: String) {
        let cleanToken = token.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanProvider = provider.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !cleanToken.isEmpty, !cleanProvider.isEmpty else { return }
        let key = cleanProvider + "|" + cleanToken
        lock.lock()
        guard !inFlight.contains(key) else { lock.unlock(); return }
        inFlight.insert(key)
        let id = UUID()
        let task = Task { [weak self] in
            guard let self else { return }
            defer {
                self.lock.lock()
                self.inFlight.remove(key)
                self.tasks.removeValue(forKey: id)
                self.lock.unlock()
            }
            var lastErr: Error? = nil
            for attempt in 0...self.maxRetries {
                if Task.isCancelled { return }
                do {
                    try await self.uploader(cleanToken, cleanProvider)
                    lastErr = nil
                    break
                } catch {
                    lastErr = error
                    if attempt < self.maxRetries {
                        let delayNS = UInt64(500_000_000) * UInt64(attempt + 1)
                        try? await self.sleepNanos(delayNS)
                    }
                }
            }
            self.onTokenReported?(cleanToken, lastErr)
        }
        tasks[id] = task
        lock.unlock()
    }

    public func stop() {
        lock.lock()
        let running = Array(tasks.values)
        tasks.removeAll()
        inFlight.removeAll()
        lock.unlock()
        for t in running { t.cancel() }
    }

    deinit {
        tapContinuation.finish()
    }

    /// 从通知 userInfo 提取目标会话 cid：支持顶层 cid / conversation_id、嵌套 data 字典及 JSON 字符串字段。
    public static func extractConversationID(from userInfo: [AnyHashable: Any]) -> String? {
        for key in ["cid", "conversation_id"] {
            if let s = userInfo[key] as? String, !s.isEmpty { return s }
        }
        if let nested = userInfo["data"] as? [String: Any], let cid = extractConversationID(from: nested) {
            return cid
        }
        for (_, raw) in userInfo {
            if let s = raw as? String, s.contains("cid") {
                if let cid = extractCIDFromJSONText(s) { return cid }
            }
        }
        return nil
    }

    private static func extractCIDFromJSONText(_ text: String) -> String? {
        for field in ["cid", "conversation_id"] {
            guard let range = text.range(of: "\"\(field)\"") else { continue }
            let tail = text[range.upperBound...]
            guard let colon = tail.firstIndex(of: ":") else { continue }
            let afterColon = tail[tail.index(after: colon)...]
            guard let firstQuote = afterColon.firstIndex(of: "\"") else { continue }
            let valueStart = afterColon.index(after: firstQuote)
            guard valueStart < afterColon.endIndex,
                  let closingQuote = afterColon[valueStart...].firstIndex(of: "\"") else { continue }
            let value = String(afterColon[valueStart..<closingQuote])
            if !value.isEmpty { return value }
        }
        return nil
    }

    /// 处理通知点击（UNNotificationResponse.userInfo），返回解析出的 cid 并发出流事件与主线程跳转回调。
    @discardableResult
    public func handleNotificationUserInfo(_ userInfo: [AnyHashable: Any]) -> String? {
        guard let cid = Self.extractConversationID(from: userInfo), !cid.isEmpty else { return nil }
        tapContinuation.yield(cid)
        DispatchQueue.main.async { [weak self] in
            self?.onOpenConversation?(cid)
        }
        return cid
    }
}
