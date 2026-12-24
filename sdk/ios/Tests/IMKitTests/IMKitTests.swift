import XCTest
@testable import IMKit

final class IMKitTests: XCTestCase {
    private func data(_ b64: String) -> Data {
        guard let d = Data(base64Encoded: b64) else { fatalError("invalid base64") }
        return d
    }

    private func hexData(_ hex: String) -> Data {
        var result = Data()
        var idx = hex.startIndex
        while idx < hex.endIndex {
            let next = hex.index(idx, offsetBy: 2)
            result.append(UInt8(hex[idx..<next], radix: 16)!)
            idx = next
        }
        return result
    }

    func testMessageGoldenVector() {
        let msg = IMMessage(data: data(GoldenVectors.msg))
        XCTAssertEqual(msg.cid, "g:123")
        XCTAssertEqual(msg.seq, 100)
        XCTAssertEqual(msg.msgID, 900_000_000_000_000_001)
        XCTAssertEqual(msg.clientMsgID, "cm-uuid-1")
        XCTAssertEqual(msg.senderUID, "u100")
        XCTAssertEqual(msg.type, 1)
        XCTAssertEqual(msg.status, 1)
        XCTAssertEqual(msg.version, 2)
        XCTAssertEqual(msg.editedAt, 1_700_000_123_456)
        XCTAssertEqual(msg.msgIndex, 100)
        XCTAssertEqual(msg.createdAt, 1_700_000_000_123)
        XCTAssertEqual(msg.text, "你好 IM 🚀")
    }

    func testConversationAndGroupGoldens() {
        let conv = IMConversation(data: data(GoldenVectors.conv))
        XCTAssertEqual(conv.cid, "g:123")
        XCTAssertEqual(conv.type, 2)
        XCTAssertEqual(conv.name, "研发群")
        XCTAssertEqual(conv.avatar, "https://cdn.example.com/a.png")
        XCTAssertEqual(conv.ownerUID, "u100")
        XCTAssertEqual(conv.memberCount, 12)
        XCTAssertTrue(conv.muteAll)
        XCTAssertEqual(conv.inviteMode, 2)
        XCTAssertEqual(conv.notice, "公告测试")
        XCTAssertEqual(conv.myRole, 2)
        XCTAssertEqual(conv.myMutedUntil, 1_700_000_999_000)
        XCTAssertEqual(conv.maxSeq, 987_654_321_012_345)
        XCTAssertEqual(conv.startSeq, 50)
        XCTAssertEqual(conv.unreadCount, 5)
        XCTAssertEqual(conv.clearSeq, 10)
        XCTAssertTrue(conv.pinned)
        XCTAssertTrue(conv.muted)
        XCTAssertEqual(conv.lastMsg?.text, "你好 IM 🚀")
        XCTAssertEqual(conv.displayName, "研发群")

        let gi = IMGroupInfo(data: data(GoldenVectors.gi))
        XCTAssertEqual(gi.cid, "g:123")
        XCTAssertEqual(gi.maxMembers, 500)
        XCTAssertEqual(gi.memberVersion, 44)
        XCTAssertEqual(gi.extra, Data([9]))

        let gm = IMGroupMember(data: data(GoldenVectors.gm))
        XCTAssertEqual(gm.uid, "u100")
        XCTAssertEqual(gm.role, 3)
        XCTAssertEqual(gm.mutedUntil, 1_700_001_111_000)
        XCTAssertEqual(gm.inviterUID, "u99")
    }

    func testEventAndPageGoldens() {
        let event = IMEvent(data: data(GoldenVectors.event))
        XCTAssertEqual(event.type, 101)
        XCTAssertEqual(event.typeName, "message.new")
        XCTAssertEqual(event.cid, "g:123")
        XCTAssertEqual(event.channelSeq, 100)
        XCTAssertEqual(event.operatorUID, "u100")
        XCTAssertEqual(event.message?.msgID, 900_000_000_000_000_001)

        let page = IMConversationPage(data: data(GoldenVectors.convList))
        XCTAssertEqual(page.conversations.count, 1)
        XCTAssertEqual(page.nextCursor, "cur:2")
        XCTAssertEqual(page.syncTs, 1_700_000_999_999)

        let mp = IMMessagePage(data: data(GoldenVectors.msgPage))
        XCTAssertEqual(mp.messages.count, 1)
        XCTAssertTrue(mp.hasMore)
        XCTAssertEqual(mp.startSeq, 50)

        let members = IMMembersPage(data: data(GoldenVectors.membersPage))
        XCTAssertEqual(members.members.count, 1)
        XCTAssertEqual(members.members.first?.uid, "u100")
        XCTAssertEqual(members.nextCursor, "next-3")
        XCTAssertEqual(members.memberVersion, 44)

        let ack = IMSendResult(data: data(GoldenVectors.sendAck))
        XCTAssertEqual(ack.cid, "g:123")
        XCTAssertEqual(ack.seq, 100)
        XCTAssertEqual(ack.msgID, 900_000_000_000_000_001)
        XCTAssertEqual(ack.clientMsgID, "cm-uuid-1")
    }

    func testWriterMatchesGoProtobufBytes() {
        var w = ProtoWriter()
        w.putString(1, "s:a:b")
        w.putVarint(2, 1)
        w.putBytes(3, Data([10, 5, 104, 101, 108, 108, 111]))
        w.putString(4, "cm1")
        XCTAssertEqual(w.data, hexData(GoldenVectors.sendReqHex))

        let cfg = IMClientConfig(wsURLs: ["wss://gw1.example.com/ws", "wss://gw2.example.com/ws"], apiURL: "https://api.example.com", heartbeatSec: 25, logLevel: 2)
        XCTAssertEqual(cfg.protoData(), hexData(GoldenVectors.sdkCfgHex))

        var packed = ProtoWriter()
        packed.putString(1, "a")
        packed.putPackedUInt64(2, [1, 2, 3])
        packed.putVarint(3, 2)
        XCTAssertEqual(packed.data, hexData("0a016112030102031802"))
    }

    func testTruncatedPayloadDoesNotCrash() {
        let m = IMMessage(data: Data([0x0a, 0xff, 0x01, 0x10]))
        XCTAssertEqual(m.cid, "")
        XCTAssertEqual(m.seq, 0)
    }

    func testRealGoCoreClientAndMainThreadDispatch() async throws {
        let dir = NSTemporaryDirectory() + "imkit-test-" + UUID().uuidString
        try FileManager.default.createDirectory(atPath: dir, withIntermediateDirectories: true)
        let cfg = IMClientConfig(wsURLs: ["ws://127.0.0.1:1/ws"])
        let client = try IMClient(config: cfg, dataDirectory: dir)
        client.setTokenProvider { throw IMError(code: 11001, message: "no token") }

        do {
            try await client.login(uid: "alice")
            XCTFail("无 token 登录不应成功")
        } catch let err as IMError {
            XCTAssertTrue(err.isAuthError, "期望鉴权错误，实际 \(err)")
        }

        let exp = expectation(description: "main-thread callback")
        let box = IMListenerBox()
        box.onState = { state, _ in
            XCTAssertTrue(Thread.isMainThread)
            if state == 42 { exp.fulfill() }
        }
        DispatchQueue.global(qos: .userInitiated).async {
            box.onConnectionState(42, reason: 0)
        }
        await fulfillment(of: [exp], timeout: 3.0)
    }
}
