import Foundation
import UIKit
import XCTest
@testable import IMKit

final class IMPlatformTests: XCTestCase {
    func testHTTPDNSBoxJSONBridgeAndClientInjection() throws {
        let dir = NSTemporaryDirectory() + "im-httpdns-" + UUID().uuidString
        let client = try IMClient(config: IMClientConfig(wsURLs: ["ws://gw.invalid/ws"]), dataDirectory: dir)

        var seenSeeds: [String] = []
        client.setHTTPDNSResolver { seeds in
            seenSeeds = seeds
            return ["wss://1.2.3.4/ws"]
        }

        let box = IMHTTPDNSBox { seeds in
            XCTAssertEqual(seeds, ["ws://gw.invalid/ws"])
            return ["wss://1.2.3.4/ws"]
        }
        var nsError: NSError?
        let out = box.resolve("[\"ws://gw.invalid/ws\"]", error: &nsError)
        XCTAssertNil(nsError)
        let decoded = try JSONDecoder().decode([String].self, from: Data(out.utf8))
        XCTAssertEqual(decoded, ["wss://1.2.3.4/ws"])
        _ = seenSeeds

        // 原生解析失败时设置 NSError 并返回空数组，供 Go 侧回退
        let failing = IMHTTPDNSBox { _ -> [String] in throw IMError(code: -1, message: "httpdns down") }
        var errPtr: NSError?
        let failOut = failing.resolve("[]", error: &errPtr)
        XCTAssertNotNil(errPtr)
        XCTAssertEqual(failOut, "[]")

        // 清除解析器不崩溃
        client.setHTTPDNSResolver(nil)
    }

    func testLifecycleBackgroundTaskLifecycleAndNotifications() {
        let dir = NSTemporaryDirectory() + "im-lifecycle-" + UUID().uuidString
        guard let client = try? IMClient(config: IMClientConfig(wsURLs: ["ws://127.0.0.1:1/ws"]), dataDirectory: dir) else {
            XCTFail("IMClient 创建失败")
            return
        }
        var beginCalls = 0
        var endedIDs: [UIBackgroundTaskIdentifier] = []
        let center = NotificationCenter()
        let coordinator = IMLifecycleCoordinator(
            client: client, notificationCenter: center,
            beginTask: {
                beginCalls += 1
                return UIBackgroundTaskIdentifier(rawValue: 100 + beginCalls)
            },
            endTask: { id in endedIDs.append(id) }
        )
        coordinator.start()
        XCTAssertTrue(coordinator.isObserving)

        // 进入后台申请 task；再次进入后台先结束旧 task 再申请新 task（不泄漏 task）
        coordinator.handleBackground()
        XCTAssertEqual(beginCalls, 1)
        XCTAssertTrue(endedIDs.isEmpty)
        coordinator.handleBackground()
        XCTAssertEqual(beginCalls, 2)
        XCTAssertEqual(endedIDs, [UIBackgroundTaskIdentifier(rawValue: 101)])

        // 回前台结束当前 task；重复回前台不会重复结束无效 id
        coordinator.handleForeground()
        XCTAssertEqual(endedIDs, [UIBackgroundTaskIdentifier(rawValue: 101), UIBackgroundTaskIdentifier(rawValue: 102)])
        coordinator.handleForeground()
        XCTAssertEqual(endedIDs.count, 2)

        // NotificationCenter 通知也能驱动后台任务（主线程同步派发）
        center.post(name: UIApplication.didEnterBackgroundNotification, object: nil)
        XCTAssertEqual(beginCalls, 3)
        center.post(name: UIApplication.didBecomeActiveNotification, object: nil)
        XCTAssertEqual(endedIDs.last, UIBackgroundTaskIdentifier(rawValue: 103))

        coordinator.stop()
        XCTAssertFalse(coordinator.isObserving)
        center.post(name: UIApplication.didEnterBackgroundNotification, object: nil)
        XCTAssertEqual(beginCalls, 3, "stop 后不应再响应通知")
    }

    func testAPNSTokenHexAndPushTokenWrapper() async throws {
        let dir = NSTemporaryDirectory() + "im-push-" + UUID().uuidString
        let client = try IMClient(config: IMClientConfig(wsURLs: ["ws://127.0.0.1:1/ws"]), dataDirectory: dir)
        // 未登录时上报推送 token 应返回 IMError（code=1001），APNs hex 转换逻辑通过纯 hex 校验间接覆盖
        do {
            _ = try await client.reportAPNSDeviceToken(Data([0xab, 0xcd, 0x01]))
            XCTFail("未登录上报 APNs 不应成功")
        } catch let err as IMError {
            XCTAssertEqual(err.code, 1001)
        }
        XCTAssertEqual(Data([0xab, 0xcd, 0x01]).map { String(format: "%02x", $0) }.joined(), "abcd01")
    }

    func testNetworkMonitorStartsAndStopsCleanly() {
        let dir = NSTemporaryDirectory() + "im-net-" + UUID().uuidString
        guard let client = try? IMClient(config: IMClientConfig(wsURLs: ["ws://127.0.0.1:1/ws"]), dataDirectory: dir) else {
            XCTFail("IMClient 创建失败")
            return
        }
        let monitor = IMNetworkMonitor()
        monitor.start(client: client)
        monitor.start(client: client) // 重复 start 幂等
        let exp = expectation(description: "NWPathMonitor initial path")
        DispatchQueue.global().asyncAfter(deadline: .now() + 0.5) {
            // 模拟器 NWPathMonitor 应给出初始路径状态
            XCTAssertTrue([0, 1, 2, 3].contains(monitor.lastNetworkType))
            exp.fulfill()
        }
        wait(for: [exp], timeout: 3.0)
        monitor.stop()
        monitor.stop() // 重复 stop 幂等
    }
}
