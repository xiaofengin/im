import Foundation
import XCTest
@testable import IMKit

final class IMPushTests: XCTestCase {
    func testTokenHexConversionRetryAndUpload() async {
        let lock = NSLock()
        var attempts: [(String, String)] = []
        let doneExp = expectation(description: "token reported")
        let coord = IMPushCoordinator(maxRetries: 3, uploader: { token, provider in
            lock.lock()
            attempts.append((token, provider))
            let n = attempts.count
            lock.unlock()
            if n < 3 { throw NSError(domain: "push-test", code: 1001) }
        }, sleepNanos: { _ in })
        coord.onTokenReported = { token, err in
            if err == nil && token == "0a1b2c" {
                doneExp.fulfill()
            }
        }
        let data = Data([0x0a, 0x1b, 0x2c])
        coord.didRegisterForRemoteNotifications(deviceToken: data)
        await fulfillment(of: [doneExp], timeout: 3)
        lock.lock()
        let snapshot = attempts
        lock.unlock()
        XCTAssertEqual(snapshot.count, 3, "失败 2 次后第 3 次成功")
        XCTAssertEqual(snapshot.last?.0, "0a1b2c")
        XCTAssertEqual(snapshot.last?.1, "apns")
        coord.stop()
    }

    func testConcurrentDuplicateTokenDeduplicated() async {
        let lock = NSLock()
        var calls = 0
        let coord = IMPushCoordinator(maxRetries: 0, uploader: { _, _ in
            lock.lock(); calls += 1; lock.unlock()
            try? await Task.sleep(nanoseconds: 80_000_000)
        }, sleepNanos: { _ in })
        let done2 = expectation(description: "done")
        coord.onTokenReported = { _, _ in done2.fulfill() }
        let payload = Data([1, 2, 3])
        coord.didRegisterForRemoteNotifications(deviceToken: payload)
        coord.didRegisterForRemoteNotifications(deviceToken: payload)
        await fulfillment(of: [done2], timeout: 3)
        try? await Task.sleep(nanoseconds: 50_000_000)
        lock.lock()
        let total = calls
        lock.unlock()
        XCTAssertEqual(total, 1, "并发相同 token 只上传一次")
        coord.stop()
    }

    func testNotificationTapParsesCidAndEmitsStreamAndMainCallback() async {
        let coord = IMPushCoordinator(maxRetries: 0, uploader: { _, _ in }, sleepNanos: { _ in })
        let streamExp = expectation(description: "stream tap")
        let cbExp = expectation(description: "main callback")
        let cb = Task {
            for await cid in coord.conversationTaps {
                if cid == "s:alice:bob" {
                    streamExp.fulfill()
                    break
                }
            }
        }
        coord.onOpenConversation = { cid in
            XCTAssertTrue(Thread.isMainThread, "onOpenConversation 应在主线程回调")
            if cid == "s:alice:bob" { cbExp.fulfill() }
        }

        // 直接顶层 cid
        XCTAssertEqual(coord.handleNotificationUserInfo(["cid": "s:alice:bob"]), "s:alice:bob")
        // conversation_id 键
        XCTAssertEqual(coord.handleNotificationUserInfo(["conversation_id": "g:42"]), "g:42")
        // 嵌套 JSON 字符串字段（如部分厂商透传 payload）
        XCTAssertEqual(IMPushCoordinator.extractConversationID(from: ["payload": "{\"title\":\"hi\",\"cid\":\"g:99\"}"]), "g:99")
        // data 嵌套字典
        XCTAssertEqual(IMPushCoordinator.extractConversationID(from: ["data": ["cid": "g:77"]]), "g:77")
        XCTAssertNil(coord.handleNotificationUserInfo(["foo": "bar"]))

        await fulfillment(of: [streamExp, cbExp], timeout: 3)
        cb.cancel()
        coord.stop()
    }
}
