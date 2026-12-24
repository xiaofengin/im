import XCTest
import Darwin
@testable import IMKit

/// 平台前后台/网络回调与真实断链场景测试（通过环境变量注入真实服务与中继地址，未配置时跳过）。
final class LiveReconnectTests: XCTestCase {
    private struct Cfg {
        let relayWS: String
        let directWS: String
        let api: String
        let uid: String
        let token: String
        let peer: String
        let peerToken: String
        let relayHost: String
        let relayPort: UInt16
    }

    private func loadConfig() throws -> Cfg {
        var env = ProcessInfo.processInfo.environment
        let args = ProcessInfo.processInfo.arguments
        for key in ["IM_LIVE_WS_URL", "IM_LIVE_DIRECT_WS", "IM_LIVE_API", "IM_LIVE_UID", "IM_LIVE_TOKEN", "IM_LIVE_PEER", "IM_LIVE_PEER_TOKEN", "IM_LIVE_RELAY_HOST", "IM_LIVE_RELAY_PORT"] {
            if let idx = args.firstIndex(of: "-" + key), idx + 1 < args.count {
                env[key] = args[idx + 1]
            }
        }
        guard let relayWS = env["IM_LIVE_WS_URL"],
              let relayHost = env["IM_LIVE_RELAY_HOST"],
              let relayPortStr = env["IM_LIVE_RELAY_PORT"],
              let relayPort = UInt16(relayPortStr) else {
            throw XCTSkip("未配置 IM_LIVE_WS_URL/IM_LIVE_RELAY_HOST/IM_LIVE_RELAY_PORT，跳过平台重连实测")
        }
        guard let token = env["IM_LIVE_TOKEN"], let uid = env["IM_LIVE_UID"],
              let peer = env["IM_LIVE_PEER"], let peerToken = env["IM_LIVE_PEER_TOKEN"] else {
            throw XCTSkip("缺少用户凭证环境变量")
        }
        return Cfg(
            relayWS: relayWS,
            directWS: env["IM_LIVE_DIRECT_WS"] ?? relayWS,
            api: env["IM_LIVE_API"] ?? "",
            uid: uid, token: token, peer: peer, peerToken: peerToken,
            relayHost: relayHost, relayPort: relayPort
        )
    }

    @discardableResult
    private func relayCommand(host: String, port: UInt16, command: String) throws -> String {
        let fd = socket(AF_INET, SOCK_STREAM, 0)
        guard fd >= 0 else { throw NSError(domain: "relay", code: 1) }
        defer { close(fd) }
        var tv = timeval(tv_sec: 3, tv_usec: 0)
        setsockopt(fd, SOL_SOCKET, SO_RCVTIMEO, &tv, socklen_t(MemoryLayout<timeval>.size))
        setsockopt(fd, SOL_SOCKET, SO_SNDTIMEO, &tv, socklen_t(MemoryLayout<timeval>.size))
        var addr = sockaddr_in()
        addr.sin_len = UInt8(MemoryLayout<sockaddr_in>.size)
        addr.sin_family = sa_family_t(AF_INET)
        addr.sin_port = port.bigEndian
        inet_pton(AF_INET, host, &addr.sin_addr)
        let connected = withUnsafePointer(to: &addr) { ptr in
            ptr.withMemoryRebound(to: sockaddr.self, capacity: 1) { sa in
                connect(fd, sa, socklen_t(MemoryLayout<sockaddr_in>.size))
            }
        }
        guard connected == 0 else { throw NSError(domain: "relay-connect", code: Int(errno)) }
        let line = command + "\n"
        _ = line.withCString { send(fd, $0, strlen($0), 0) }
        var buf = [UInt8](repeating: 0, count: 256)
        let n = recv(fd, &buf, buf.count, 0)
        if n <= 0 { return "" }
        return String(bytes: buf[0..<n], encoding: .utf8) ?? ""
    }

    private func localTexts(_ client: IMClient, cid: String) async -> Set<String> {
        guard let page = try? await client.getMessagesLocal(cid: cid, anchorSeq: 0, direction: 1, limit: 100) else {
            return []
        }
        return Set(page.messages.compactMap { $0.text })
    }

    func testLivePlatformLifecycleAndNetworkReconnect() async throws {
        let cfg = try loadConfig()
        let dirA = NSTemporaryDirectory() + "im-p11-13-a-" + UUID().uuidString
        let dirP = NSTemporaryDirectory() + "im-p11-13-p-" + UUID().uuidString
        let alice = try IMClient(config: IMClientConfig(wsURLs: [cfg.relayWS], apiURL: cfg.api), dataDirectory: dirA)
        let peer = try IMClient(config: IMClientConfig(wsURLs: [cfg.directWS], apiURL: cfg.api), dataDirectory: dirP)
        alice.setTokenProvider { cfg.token }
        alice.setDeviceInfo(platform: 1, deviceName: "ios-alice", appVersion: "1.0", sdkVersion: "0.1")
        peer.setTokenProvider { cfg.peerToken }
        peer.setDeviceInfo(platform: 1, deviceName: "ios-peer", appVersion: "1.0", sdkVersion: "0.1")
        try await alice.login(uid: cfg.uid)
        try await peer.login(uid: cfg.peer)

        let conv = try await alice.createConversation(peerUID: cfg.peer)
        let cid = conv.cid
        let ack0 = try await alice.sendText(cid: cid, text: "p11-init")
        XCTAssertGreaterThan(ack0.seq, 0)

        // 场景 1：前后台切换（平台生命周期回调）后保持可收发。
        alice.setAppState(foreground: false)
        _ = try await peer.sendText(cid: cid, text: "p11-bg-peer")
        try await Task.sleep(nanoseconds: 800_000_000)
        alice.setAppState(foreground: true)
        try await Task.sleep(nanoseconds: 500_000_000)
        XCTAssertEqual(alice.connectionState, 4, "前后台切换后应保持已连接")

        // 场景 2：网络不可用回调 + 真实 TCP 断开，断网期间对端发消息，恢复网络后自动重连并补齐。
        alice.setNetworkState(available: false, networkType: 0)
        try relayCommand(host: cfg.relayHost, port: cfg.relayPort, command: "down")
        _ = try await peer.sendText(cid: cid, text: "p11-offline-1")
        _ = try await peer.sendText(cid: cid, text: "p11-offline-2")
        try await Task.sleep(nanoseconds: 1_000_000_000)
        XCTAssertEqual(alice.connectionState, 6, "无网络期间应处于 WaitingNetwork(6)")

        _ = try relayCommand(host: cfg.relayHost, port: cfg.relayPort, command: "up")
        alice.setNetworkState(available: true, networkType: 1)
        var recovered = false
        for _ in 0..<100 {
            let texts = await localTexts(alice, cid: cid)
            if alice.connectionState == 4 && texts.contains("p11-offline-1") && texts.contains("p11-offline-2") {
                recovered = true
                break
            }
            try await Task.sleep(nanoseconds: 200_000_000)
        }
        XCTAssertTrue(recovered, "恢复网络后未自动重连或离线消息未落本地库")
        let ackAfterNet = try await alice.sendText(cid: cid, text: "p11-after-net")
        XCTAssertGreaterThan(ackAfterNet.seq, ack0.seq)

        // 场景 3：未通知网络状态，纯链路短暂中断（网关重启/闪断），SDK 自行检测并恢复。
        _ = try relayCommand(host: cfg.relayHost, port: cfg.relayPort, command: "down")
        _ = try await peer.sendText(cid: cid, text: "p11-drop-1")
        try await Task.sleep(nanoseconds: 600_000_000)
        _ = try relayCommand(host: cfg.relayHost, port: cfg.relayPort, command: "up")
        var recoveredDrop = false
        for _ in 0..<100 {
            let texts = await localTexts(alice, cid: cid)
            if alice.connectionState == 4 && texts.contains("p11-drop-1") {
                recoveredDrop = true
                break
            }
            try await Task.sleep(nanoseconds: 200_000_000)
        }
        XCTAssertTrue(recoveredDrop, "纯链路闪断后未自动恢复或未同步离线消息")

        try await alice.logout()
        try await peer.logout()
    }
}
