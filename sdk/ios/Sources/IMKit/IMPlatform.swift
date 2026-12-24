import Foundation
import IMCore
import Network
import UIKit

// MARK: - HTTPDNS 桥接

final class IMHTTPDNSBox: NSObject, ApiHTTPDNSResolverProtocol {
    let body: ([String]) throws -> [String]

    init(_ body: @escaping ([String]) throws -> [String]) {
        self.body = body
    }

    func resolve(_ seedsJSON: String?, error nsError: NSErrorPointer) -> String {
        do {
            let seedsData = (seedsJSON ?? "[]").data(using: .utf8) ?? Data()
            let seeds = (try? JSONDecoder().decode([String].self, from: seedsData)) ?? []
            let resolved = try body(seeds)
            let outData = try JSONEncoder().encode(resolved)
            return String(decoding: outData, as: UTF8.self)
        } catch {
            let caught = error as NSError
            nsError?.pointee = caught
            return "[]"
        }
    }
}

extension IMClient {
    private static var httpDNSBoxKey: UInt8 = 0

    /// 注入原生 HTTPDNS（如阿里云/腾讯云 HTTPDNS SDK 或自有 DoH 接口）。
    /// 输入为种子 WebSocket URL 列表，返回解析后的可用 URL 列表；返回 nil/空列表或抛错时
    /// Go EndpointSource 自动回退到缓存或原始种子地址。传 nil 清除自定义解析器。
    public func setHTTPDNSResolver(_ resolver: (([String]) throws -> [String])?) {
        if let resolver {
            let box = IMHTTPDNSBox(resolver)
            objc_setAssociatedObject(self, &IMClient.httpDNSBoxKey, box, .OBJC_ASSOCIATION_RETAIN_NONATOMIC)
            rawClient.setHTTPDNS(box)
        } else {
            objc_setAssociatedObject(self, &IMClient.httpDNSBoxKey, nil, .OBJC_ASSOCIATION_RETAIN_NONATOMIC)
            rawClient.setHTTPDNS(nil)
        }
    }

    /// 上报推送 token（`provider`: apns / fcm / huawei / honor / xiaomi / oppo / vivo / meizu）。
    /// token 传空字符串表示清除当前设备推送绑定。
    public func setPushToken(token: String, provider: String) async throws {
        var w = ProtoWriter()
        if !token.isEmpty { w.putString(1, token) }
        w.putString(2, provider)
        try await invokeVoidPublic { raw, cb in raw.setPushToken(w.data, cb: cb) }
    }

    /// 将系统回调的 APNs `Data` deviceToken 转十六进制字符串并上报（provider="apns"）。
    public func reportAPNSDeviceToken(_ deviceTokenData: Data) async throws -> String {
        let hex = deviceTokenData.map { String(format: "%02x", $0) }.joined()
        try await setPushToken(token: hex, provider: "apns")
        return hex
    }

    public func clearPushToken(provider: String = "apns") async throws {
        try await setPushToken(token: "", provider: provider)
    }
}

// MARK: - 网络监听（NWPathMonitor）

public final class IMNetworkMonitor {
    private let monitor: NWPathMonitor
    private let queue = DispatchQueue(label: "im.network.monitor")
    private weak var client: IMClient?
    private var started = false

    /// 最近一次网络状态（供诊断与测试读取）：available + networkType（1=WiFi 2=蜂窝 3=有线 0=其他）。
    public private(set) var lastAvailable: Bool = true
    public private(set) var lastNetworkType: Int = 0

    public init() {
        self.monitor = NWPathMonitor()
    }

    public func start(client: IMClient) {
        queue.sync {
            guard !started else { return }
            started = true
            self.client = client
            monitor.pathUpdateHandler = { [weak self, weak client] path in
                guard let self else { return }
                let available = path.status == .satisfied
                let netType: Int
                if path.usesInterfaceType(.wifi) {
                    netType = 1
                } else if path.usesInterfaceType(.cellular) {
                    netType = 2
                } else if path.usesInterfaceType(.wiredEthernet) {
                    netType = 3
                } else {
                    netType = 0
                }
                self.lastAvailable = available
                self.lastNetworkType = netType
                client?.setNetworkState(available: available, networkType: netType)
            }
            monitor.start(queue: queue)
        }
    }

    public func stop() {
        queue.sync {
            guard started else { return }
            started = false
            monitor.pathUpdateHandler = nil
            monitor.cancel()
        }
    }

    deinit { stop() }
}

// MARK: - 前后台与后台任务（UIApplication + beginBackgroundTask）

public final class IMLifecycleCoordinator {
    private weak var client: IMClient?
    private let notificationCenter: NotificationCenter
    private let backgroundTaskProvider: () -> UIBackgroundTaskIdentifier
    private let backgroundTaskEnder: (UIBackgroundTaskIdentifier) -> Void
    private var observers: [NSObjectProtocol] = []
    private var backgroundTaskID: UIBackgroundTaskIdentifier = .invalid

    public init(client: IMClient, notificationCenter: NotificationCenter = .default) {
        self.client = client
        self.notificationCenter = notificationCenter
        self.backgroundTaskProvider = {
            UIApplication.shared.beginBackgroundTask(withName: "IMGoCoreKeepAlive")
        }
        self.backgroundTaskEnder = { id in
            UIApplication.shared.endBackgroundTask(id)
        }
    }

    /// 可注入测试替身构造，验证前后台切换确实申请与释放 background task。
    init(client: IMClient, notificationCenter: NotificationCenter,
         beginTask: @escaping () -> UIBackgroundTaskIdentifier,
         endTask: @escaping (UIBackgroundTaskIdentifier) -> Void) {
        self.client = client
        self.notificationCenter = notificationCenter
        self.backgroundTaskProvider = beginTask
        self.backgroundTaskEnder = endTask
    }

    public private(set) var isObserving = false

    public func start() {
        guard !isObserving else { return }
        isObserving = true
        let center = notificationCenter
        observers.append(center.addObserver(forName: UIApplication.didBecomeActiveNotification, object: nil, queue: .main) { [weak self] _ in
            self?.handleForeground()
        })
        observers.append(center.addObserver(forName: UIApplication.willEnterForegroundNotification, object: nil, queue: .main) { [weak self] _ in
            self?.endKeepAliveTask()
        })
        observers.append(center.addObserver(forName: UIApplication.didEnterBackgroundNotification, object: nil, queue: .main) { [weak self] _ in
            self?.handleBackground()
        })
    }

    public func stop() {
        for token in observers {
            notificationCenter.removeObserver(token)
        }
        observers.removeAll()
        isObserving = false
        endKeepAliveTask()
    }

    func handleForeground() {
        endKeepAliveTask()
        client?.setAppState(foreground: true)
    }

    func handleBackground() {
        client?.setAppState(foreground: false)
        endKeepAliveTask()
        backgroundTaskID = backgroundTaskProvider()
    }

    private func endKeepAliveTask() {
        guard backgroundTaskID != .invalid else { return }
        let id = backgroundTaskID
        backgroundTaskID = .invalid
        backgroundTaskEnder(id)
    }

    deinit { stop() }
}

extension IMClient {
    var rawClient: ApiClient { raw }
}
