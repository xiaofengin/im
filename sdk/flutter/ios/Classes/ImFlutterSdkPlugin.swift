import Flutter
import Foundation
import IMCore

private final class ImFlutterTokenBox: NSObject, ApiTokenProviderProtocol {
    var token = ""
    func fetchToken(_ nsError: NSErrorPointer) -> String { token }
}

private final class ImFlutterCallbackBox: NSObject, ApiCallbackProtocol, @unchecked Sendable {
    private let lock = NSLock()
    private var cont: CheckedContinuation<Data, PigeonError>?

    init(_ cont: CheckedContinuation<Data, PigeonError>) { self.cont = cont }

    func onSuccess(_ data: Data?) {
        lock.lock(); let c = cont; cont = nil; lock.unlock()
        c?.resume(returning: data ?? Data())
    }

    func onError(_ code: Int, msg: String?) {
        lock.lock(); let c = cont; cont = nil; lock.unlock()
        c?.resume(throwing: PigeonError(code: String(code), message: msg ?? "", details: nil))
    }
}

private final class ImFlutterListenerBox: NSObject, ApiListenerProtocol {
    var onState: ((Int, Int) -> Void)?
    var onEv: ((String, Data) -> Void)?

    func onConnectionState(_ state: Int, reason: Int) {
        onState?(state, reason)
    }

    func onEvent(_ eventType: String?, payload: Data?) {
        onEv?(eventType ?? "", payload ?? Data())
    }
}

private struct ImWire {
    private(set) var data = Data()

    mutating func varint(_ value: UInt64) {
        var v = value
        while v >= 0x80 {
            data.append(UInt8((v & 0x7F) | 0x80))
            v >>= 7
        }
        data.append(UInt8(v & 0xFF))
    }

    mutating func num(_ field: Int, _ value: Int64) {
        varint(UInt64(field << 3 | 0))
        varint(UInt64(bitPattern: value))
    }

    mutating func boolean(_ field: Int, _ value: Bool) { num(field, value ? 1 : 0) }

    mutating func bytes(_ field: Int, _ b: Data) {
        varint(UInt64(field << 3 | 2))
        varint(UInt64(b.count))
        data.append(b)
    }

    mutating func string(_ field: Int, _ s: String) {
        guard !s.isEmpty else { return }
        bytes(field, Data(s.utf8))
    }
}

public final class ImFlutterSdkPlugin: NSObject, FlutterPlugin, ImSdkHostApi {
    private let messenger: FlutterBinaryMessenger
    private var flutterApi: ImSdkFlutterApi?
    private var raw: ApiClient?
    private let tokenBox = ImFlutterTokenBox()
    private let listenerBox = ImFlutterListenerBox()

    private init(messenger: FlutterBinaryMessenger) {
        self.messenger = messenger
        super.init()
        self.flutterApi = ImSdkFlutterApi(binaryMessenger: messenger)
        listenerBox.onState = { [weak self] s, r in
            guard let self, let api = self.flutterApi else { return }
            Task { @MainActor in
                try? await api.onConnectionState(state: ImConnectionStateData(state: Int64(s), reason: Int64(r)))
            }
        }
        listenerBox.onEv = { [weak self] type, payload in
            guard let self, let api = self.flutterApi else { return }
            Task { @MainActor in
                try? await api.onEvent(eventType: type, eventProtoBytes: FlutterStandardTypedData(bytes: payload))
            }
        }
    }

    public static func register(with registrar: FlutterPluginRegistrar) {
        let instance = ImFlutterSdkPlugin(messenger: registrar.messenger())
        ImSdkHostApiSetup.setUp(binaryMessenger: instance.messenger, api: instance)
    }

    public func configure(wsUrls: [String], apiUrl: String) throws {
        var w = ImWire()
        for u in wsUrls { w.string(1, u) }
        w.num(2, 30)
        w.num(3, 1)
        w.string(4, apiUrl)
        let dir = NSSearchPathForDirectoriesInDomains(.applicationSupportDirectory, .userDomainMask, true).first ?? NSTemporaryDirectory()
        let coreDir = (dir as NSString).appendingPathComponent("im-flutter-core-\(Int(Date().timeIntervalSince1970))")
        try? FileManager.default.createDirectory(atPath: coreDir, withIntermediateDirectories: true)
        guard let client = ApiClient(w.data, dataDir: coreDir) else {
            throw PigeonError(code: "1007", message: "init ApiClient failed", details: nil)
        }
        client.setTokenProvider(tokenBox)
        client.setListener(listenerBox)
        raw = client
    }

    private func client() throws -> ApiClient {
        guard let r = raw else { throw PigeonError(code: "not-configured", message: "call configure() first", details: nil) }
        return r
    }

    private func callData(_ body: @escaping (ApiCallbackProtocol) -> Void) async throws -> FlutterStandardTypedData {
        let data: Data = try await withCheckedThrowingContinuation { (cont: CheckedContinuation<Data, PigeonError>) in
            body(ImFlutterCallbackBox(cont))
        }
        return FlutterStandardTypedData(bytes: data)
    }

    private func getMessagesReq(_ cid: String, _ anchor: Int64, _ direction: Int64, _ limit: Int64) -> Data {
        var w = ImWire()
        w.string(1, cid); w.num(2, anchor); w.num(3, direction); w.num(4, limit)
        return w.data
    }

    func login(uid: String, token: String) async throws -> FlutterStandardTypedData {
        tokenBox.token = token
        let c = try client()
        return try await callData { cb in c.login(uid, cb: cb) }
    }

    func logout() async throws -> FlutterStandardTypedData {
        let c = try client()
        return try await callData { cb in c.logout(cb) }
    }

    func setToken(token: String) throws { tokenBox.token = token }

    func setNetworkState(available: Bool, networkType: Int64) throws {
        try client().setNetworkState(available, networkType: Int(networkType))
    }

    func setAppState(foreground: Bool) throws { try client().setAppState(foreground) }

    func getConnectionState() throws -> Int64 { Int64(try client().getConnectionState()) }

    func createConversation(peerUid: String) async throws -> FlutterStandardTypedData {
        var w = ImWire(); w.string(1, peerUid)
        let c = try client()
        return try await callData { cb in c.createConversation(w.data, cb: cb) }
    }

    func getConversations(sinceTs: Int64, cursor: String, limit: Int64) async throws -> FlutterStandardTypedData {
        var w = ImWire()
        if sinceTs != 0 { w.num(1, sinceTs) }
        w.string(2, cursor)
        if limit != 0 { w.num(3, limit) }
        let c = try client()
        return try await callData { cb in c.getConversations(w.data, cb: cb) }
    }

    func setConversationPinned(cid: String, pinned: Bool) async throws -> FlutterStandardTypedData {
        var w = ImWire(); w.string(1, cid); w.boolean(2, pinned)
        let c = try client()
        return try await callData { cb in c.setConversationPinned(w.data, cb: cb) }
    }

    func setConversationMuted(cid: String, muted: Bool) async throws -> FlutterStandardTypedData {
        var w = ImWire(); w.string(1, cid); w.boolean(3, muted)
        let c = try client()
        return try await callData { cb in c.setConversationMuted(w.data, cb: cb) }
    }

    func getMessagesLocal(cid: String, anchorSeq: Int64, direction: Int64, limit: Int64) async throws -> FlutterStandardTypedData {
        let c = try client()
        let req = getMessagesReq(cid, anchorSeq, direction, limit)
        return try await callData { cb in c.getMessagesLocal(req, cb: cb) }
    }

    func getMessagesRemote(cid: String, anchorSeq: Int64, direction: Int64, limit: Int64) async throws -> FlutterStandardTypedData {
        let c = try client()
        let req = getMessagesReq(cid, anchorSeq, direction, limit)
        return try await callData { cb in c.getMessagesRemote(req, cb: cb) }
    }

    func sendMessage(cid: String, type: Int64, content: FlutterStandardTypedData, clientMsgId: String) async throws -> FlutterStandardTypedData {
        var w = ImWire(); w.string(1, cid); w.num(2, type); w.bytes(3, content.data); w.string(4, clientMsgId)
        let c = try client()
        return try await callData { cb in _ = c.sendMessage(w.data, cb: cb) }
    }

    func editMessage(cid: String, seq: Int64, content: FlutterStandardTypedData) async throws -> FlutterStandardTypedData {
        var w = ImWire(); w.string(1, cid); w.num(2, seq); w.bytes(3, content.data)
        let c = try client()
        return try await callData { cb in c.editMessage(w.data, cb: cb) }
    }

    func recallMessage(cid: String, seq: Int64) async throws -> FlutterStandardTypedData {
        var w = ImWire(); w.string(1, cid); w.num(2, seq)
        let c = try client()
        return try await callData { cb in c.recallMessage(w.data, cb: cb) }
    }

    func deleteMessage(cid: String, seqs: [Int64], forAll: Bool) async throws -> FlutterStandardTypedData {
        var w = ImWire(); w.string(1, cid)
        if !seqs.isEmpty {
            var sub = ImWire()
            for s in seqs { sub.varint(UInt64(bitPattern: s)) }
            w.bytes(2, sub.data)
        }
        w.num(3, forAll ? 2 : 1)
        let c = try client()
        return try await callData { cb in c.deleteMessage(w.data, cb: cb) }
    }

    func clearHistory(cid: String) async throws -> FlutterStandardTypedData {
        var w = ImWire(); w.string(1, cid)
        let c = try client()
        return try await callData { cb in c.clearHistory(w.data, cb: cb) }
    }

    func markRead(cid: String, seq: Int64) async throws -> FlutterStandardTypedData {
        var w = ImWire(); w.string(1, cid); w.num(2, seq)
        let c = try client()
        return try await callData { cb in c.markRead(w.data, cb: cb) }
    }

    func searchLocal(keyword: String, cid: String, limit: Int64) async throws -> FlutterStandardTypedData {
        var w = ImWire(); w.string(1, keyword); w.string(2, cid)
        if limit > 0 { w.num(7, limit) }
        let c = try client()
        return try await callData { cb in c.searchLocal(w.data, cb: cb) }
    }

    func createGroup(name: String, memberUids: [String], avatar: String, notice: String) async throws -> FlutterStandardTypedData {
        var w = ImWire()
        w.string(1, name); w.string(2, avatar); w.string(3, notice)
        for u in memberUids { w.string(4, u) }
        let c = try client()
        return try await callData { cb in c.createGroup(w.data, cb: cb) }
    }

    func updateGroup(cid: String, name: String, avatar: String, notice: String, inviteMode: Int64) async throws -> FlutterStandardTypedData {
        var w = ImWire()
        w.string(1, cid); w.string(2, name); w.string(3, avatar); w.string(4, notice)
        if inviteMode != 0 { w.num(5, inviteMode) }
        let c = try client()
        return try await callData { cb in c.updateGroup(w.data, cb: cb) }
    }

    func dismissGroup(cid: String) async throws -> FlutterStandardTypedData {
        var w = ImWire(); w.string(1, cid)
        let c = try client()
        return try await callData { cb in c.dismissGroup(w.data, cb: cb) }
    }

    func transferGroup(cid: String, newOwnerUid: String) async throws -> FlutterStandardTypedData {
        var w = ImWire(); w.string(1, cid); w.string(2, newOwnerUid)
        let c = try client()
        return try await callData { cb in c.transferGroup(w.data, cb: cb) }
    }

    func addMembers(cid: String, uids: [String]) async throws -> FlutterStandardTypedData {
        var w = ImWire(); w.string(1, cid)
        for u in uids { w.string(2, u) }
        let c = try client()
        return try await callData { cb in c.addMembers(w.data, cb: cb) }
    }

    func removeMembers(cid: String, uids: [String]) async throws -> FlutterStandardTypedData {
        var w = ImWire(); w.string(1, cid)
        for u in uids { w.string(2, u) }
        let c = try client()
        return try await callData { cb in c.removeMembers(w.data, cb: cb) }
    }

    func quitGroup(cid: String) async throws -> FlutterStandardTypedData {
        var w = ImWire(); w.string(1, cid)
        let c = try client()
        return try await callData { cb in c.quitGroup(w.data, cb: cb) }
    }

    func setMemberRole(cid: String, uid: String, role: Int64) async throws -> FlutterStandardTypedData {
        var w = ImWire(); w.string(1, cid); w.string(2, uid); w.num(3, role)
        let c = try client()
        return try await callData { cb in c.setMemberRole(w.data, cb: cb) }
    }

    func muteMember(cid: String, uid: String, durationSec: Int64) async throws -> FlutterStandardTypedData {
        var w = ImWire(); w.string(1, cid); w.string(2, uid); w.num(3, durationSec)
        let c = try client()
        return try await callData { cb in c.muteMember(w.data, cb: cb) }
    }

    func muteAll(cid: String, muteAll: Bool) async throws -> FlutterStandardTypedData {
        var w = ImWire(); w.string(1, cid); w.boolean(2, muteAll)
        let c = try client()
        return try await callData { cb in c.muteAll(w.data, cb: cb) }
    }

    func getGroup(cid: String) async throws -> FlutterStandardTypedData {
        var w = ImWire(); w.string(1, cid)
        let c = try client()
        return try await callData { cb in c.getGroup(w.data, cb: cb) }
    }

    func getMembers(cid: String, cursor: String, limit: Int64) async throws -> FlutterStandardTypedData {
        var w = ImWire(); w.string(1, cid); w.string(2, cursor)
        if limit > 0 { w.num(3, limit) }
        let c = try client()
        return try await callData { cb in c.getMembers(w.data, cb: cb) }
    }

    func uploadFile(fileName: String, mimeType: String, filePath: String, data: FlutterStandardTypedData, messageType: Int64) async throws -> FlutterStandardTypedData {
        let bytes = data.data
        var size = UInt64(bytes.count)
        if !filePath.isEmpty {
            let attrs = try? FileManager.default.attributesOfItem(atPath: filePath)
            size = (attrs?[.size] as? NSNumber)?.uint64Value ?? size
        }
        var w = ImWire()
        w.string(1, fileName); w.num(2, Int64(size)); w.string(3, mimeType); w.num(4, messageType)
        w.bytes(5, bytes); w.string(6, filePath)
        let c = try client()
        return try await callData { cb in _ = c.uploadFile(w.data, cb: cb) }
    }

    func cancelUpload(taskId: String) throws { try client().cancelUpload(taskId) }

    func setPushToken(token: String, provider: String) async throws -> FlutterStandardTypedData {
        var w = ImWire(); w.string(1, token); w.string(2, provider)
        let c = try client()
        return try await callData { cb in c.setPushToken(w.data, cb: cb) }
    }
}
