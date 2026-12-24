import XCTest
@testable import IMKit

/// 连接本地真实 IM 服务的端到端测试（未设置 IM_LIVE_WS_URL 时跳过，CI/本机验收时注入）。
final class LiveServerTests: XCTestCase {
    func testLiveLoginConversationMessageGroupAndSearch() async throws {
        struct LiveCfg: Decodable {
            let ws_url: String
            let token: String
            let uid: String
            let peer: String
            let api: String
        }
        let cfgPath = ProcessInfo.processInfo.environment["IM_LIVE_CONFIG"] ?? "/tmp/im-live-test.json"
        guard let raw = try? Data(contentsOf: URL(fileURLWithPath: cfgPath)),
              let cfg = try? JSONDecoder().decode(LiveCfg.self, from: raw) else {
            throw XCTSkip("未找到 \(cfgPath)，跳过真实服务测试")
        }
        let wsURL = cfg.ws_url, token = cfg.token, uid = cfg.uid, peer = cfg.peer
        let dir = NSTemporaryDirectory() + "im-live-" + UUID().uuidString
        let client = try IMClient(config: IMClientConfig(wsURLs: [wsURL], apiURL: cfg.api), dataDirectory: dir)
        client.setTokenProvider { token }
        client.setDeviceInfo(platform: 1, deviceName: "XCTest", appVersion: "1.0", sdkVersion: "0.1")

        try await client.login(uid: uid)

        // 会话列表含预置会话
        let page = try await client.getConversations(limit: 100)
        XCTAssertFalse(page.conversations.isEmpty, "会话列表不应为空")

        // 单聊创建幂等 + 发送消息 + 远端/本地拉取 + 本地 FTS 搜索
        let conv = try await client.createConversation(peerUID: peer)
        XCTAssertEqual(conv.type, 1)
        let marker = "Live Swift \(Int(Date().timeIntervalSince1970))"
        let ack = try await client.sendText(cid: conv.cid, text: marker)
        XCTAssertGreaterThan(ack.seq, 0)

        let remote = try await client.getMessagesRemote(cid: conv.cid, direction: 1, limit: 50)
        XCTAssertTrue(remote.messages.contains(where: { $0.text == marker }))

        let found = try await client.searchLocal(keyword: "Swift", cid: conv.cid, limit: 10)
        XCTAssertTrue(found.contains(where: { $0.text == marker }), "FTS 本地搜索应命中刚落库的消息")

        // 群管理全链路
        let group = try await client.createGroup(name: "LiveTestGroup", memberUIDs: [peer])
        XCTAssertEqual(group.type, 2)
        let groupInfo = try await client.getGroup(cid: group.cid)
        XCTAssertEqual(groupInfo.name, "LiveTestGroup")

        _ = try await client.updateGroup(cid: group.cid, notice: "live notice")
        let updated = try await client.getGroup(cid: group.cid)
        XCTAssertEqual(updated.notice, "live notice")

        try await client.muteMember(cid: group.cid, uid: peer, durationSec: 60)
        let members = try await client.getMembers(cid: group.cid)
        XCTAssertTrue(members.members.contains(where: { $0.uid == peer }))
        try await client.muteMember(cid: group.cid, uid: peer, durationSec: 0)

        try await client.muteAll(cid: group.cid, muteAll: true)
        let afterMuteAll = try await client.getGroup(cid: group.cid)
        XCTAssertTrue(afterMuteAll.muteAll)
        try await client.muteAll(cid: group.cid, muteAll: false)

        try await client.dismissGroup(cid: group.cid)
        try await client.logout()
    }
}
