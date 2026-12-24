import Foundation
import Darwin
import IMKit

/// 物理真机/无 DDI 环境下的端到端自检入口：显式传 IM_SELFTEST_RECONNECT=1 时运行并输出 SELFTEST_* 日志。
enum DeviceSelfTest {
    static func startIfRequested() {
        let env = ProcessInfo.processInfo.environment
        guard env["IM_SELFTEST_RECONNECT"] == "1" else { return }
        setvbuf(stdout, nil, _IONBF, 0)
        Task.detached {
            await run(env: env)
        }
    }

    private static func log(_ message: String) {
        print("SELFTEST \(message)")
        fflush(stdout)
    }

    private static func localTexts(_ client: IMClient, cid: String) async -> Set<String> {
        guard let page = try? await client.getMessagesLocal(cid: cid, anchorSeq: 0, direction: 1, limit: 100) else {
            return []
        }
        return Set(page.messages.compactMap { $0.text })
    }

    private static func relayCommand(host: String, port: UInt16, command: String) throws -> String {
        let fd = socket(AF_INET, SOCK_STREAM, 0)
        guard fd >= 0 else { throw NSError(domain: "relay", code: 1) }
        defer { close(fd) }
        var tv = timeval(tv_sec: 5, tv_usec: 0)
        setsockopt(fd, SOL_SOCKET, SO_RCVTIMEO, &tv, socklen_t(MemoryLayout<timeval>.size))
        setsockopt(fd, SOL_SOCKET, SO_SNDTIMEO, &tv, socklen_t(MemoryLayout<timeval>.size))
        var addr = sockaddr_in()
        addr.sin_len = UInt8(MemoryLayout<sockaddr_in>.size)
        addr.sin_family = sa_family_t(AF_INET)
        addr.sin_port = port.bigEndian
        inet_pton(AF_INET, host, &addr.sin_addr)
        let ok = withUnsafePointer(to: &addr) { ptr in
            ptr.withMemoryRebound(to: sockaddr.self, capacity: 1) { sa in
                connect(fd, sa, socklen_t(MemoryLayout<sockaddr_in>.size))
            }
        }
        guard ok == 0 else { throw NSError(domain: "relay-connect", code: Int(errno)) }
        let line = command + "\n"
        _ = line.withCString { send(fd, $0, strlen($0), 0) }
        var buf = [UInt8](repeating: 0, count: 256)
        let n = recv(fd, &buf, buf.count, 0)
        return n > 0 ? (String(bytes: buf[0..<n], encoding: .utf8) ?? "") : ""
    }

    static func run(env: [String: String]) async {
        func fail(_ msg: String) -> Never {
            log("RESULT FAIL \(msg)")
            exit(2)
        }
        guard let relayWS = env["IM_ST_RELAY_WS"], let directWS = env["IM_ST_DIRECT_WS"],
              let token = env["IM_ST_TOKEN"], let uid = env["IM_ST_UID"],
              let peer = env["IM_ST_PEER"], let peerToken = env["IM_ST_PEER_TOKEN"],
              let host = env["IM_ST_RELAY_HOST"], let portStr = env["IM_ST_RELAY_PORT"],
              let port = UInt16(portStr) else {
            fail("missing required env")
        }
        let apiURL = env["IM_ST_API"] ?? ""
        let base = NSTemporaryDirectory()
        do {
            let alice = try IMClient(config: IMClientConfig(wsURLs: [relayWS], apiURL: apiURL),
                                     dataDirectory: base + "/st-a-" + UUID().uuidString)
            let peerClient = try IMClient(config: IMClientConfig(wsURLs: [directWS], apiURL: apiURL),
                                          dataDirectory: base + "/st-p-" + UUID().uuidString)
            alice.setTokenProvider { token }
            alice.setDeviceInfo(platform: 1, deviceName: "iphone12pro-alice", appVersion: "1.0", sdkVersion: "0.1")
            peerClient.setTokenProvider { peerToken }
            peerClient.setDeviceInfo(platform: 1, deviceName: "ios-peer", appVersion: "1.0", sdkVersion: "0.1")

            log("login begin uid=\(uid)")
            try await alice.login(uid: uid)
            try await peerClient.login(uid: peer)
            let conv = try await alice.createConversation(peerUID: peer)
            let cid = conv.cid
            let ack0 = try await alice.sendText(cid: cid, text: "device-init")
            log("login ok cid=\(cid) seq0=\(ack0.seq)")

            alice.setAppState(foreground: false)
            _ = try await peerClient.sendText(cid: cid, text: "device-bg-msg")
            try await Task.sleep(nanoseconds: 800_000_000)
            alice.setAppState(foreground: true)
            try await Task.sleep(nanoseconds: 500_000_000)
            guard alice.connectionState == 4 else {
                fail("after app foreground state=\(alice.connectionState)")
            }
            log("step1-appstate PASS")

            alice.setNetworkState(available: false, networkType: 0)
            _ = try relayCommand(host: host, port: port, command: "down")
            _ = try await peerClient.sendText(cid: cid, text: "device-offline-1")
            _ = try await peerClient.sendText(cid: cid, text: "device-offline-2")
            try await Task.sleep(nanoseconds: 1_000_000_000)
            guard alice.connectionState == 6 else {
                fail("during network down state=\(alice.connectionState), expected 6")
            }
            _ = try relayCommand(host: host, port: port, command: "up")
            alice.setNetworkState(available: true, networkType: 1)
            var okNet = false
            for _ in 0..<100 {
                let texts = await localTexts(alice, cid: cid)
                if alice.connectionState == 4 && texts.contains("device-offline-1") && texts.contains("device-offline-2") {
                    okNet = true
                    break
                }
                try await Task.sleep(nanoseconds: 200_000_000)
            }
            guard okNet else { fail("network reconnect offline sync timeout state=\(alice.connectionState)") }
            let ack1 = try await alice.sendText(cid: cid, text: "device-after-net")
            guard ack1.seq > ack0.seq else { fail("send seq not advanced") }
            log("step2-network PASS")

            _ = try relayCommand(host: host, port: port, command: "down")
            _ = try await peerClient.sendText(cid: cid, text: "device-drop-1")
            try await Task.sleep(nanoseconds: 600_000_000)
            _ = try relayCommand(host: host, port: port, command: "up")
            var okDrop = false
            for _ in 0..<100 {
                let texts = await localTexts(alice, cid: cid)
                if alice.connectionState == 4 && texts.contains("device-drop-1") {
                    okDrop = true
                    break
                }
                try await Task.sleep(nanoseconds: 200_000_000)
            }
            guard okDrop else { fail("link drop reconnect timeout state=\(alice.connectionState)") }
            log("step3-drop PASS")

            try await alice.logout()
            try await peerClient.logout()
            log("RESULT PASS uid=\(uid) cid=\(cid)")
            exit(0)
        } catch {
            fail("exception \(error.localizedDescription)")
        }
    }
}
