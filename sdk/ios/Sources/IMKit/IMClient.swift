import Foundation
import IMCore

/// SDK 配置（对应 Go `framev1.SDKConfig`）。
public struct IMClientConfig {
    public var wsURLs: [String]
    public var apiURL: String
    public var heartbeatSec: UInt32
    public var logLevel: Int32

    public init(wsURLs: [String], apiURL: String = "", heartbeatSec: UInt32 = 30, logLevel: Int32 = 1) {
        self.wsURLs = wsURLs
        self.apiURL = apiURL
        self.heartbeatSec = heartbeatSec
        self.logLevel = logLevel
    }

    func protoData() -> Data {
        var w = ProtoWriter()
        for u in wsURLs { w.putString(1, u) }
        if heartbeatSec != 0 { w.putVarint(2, UInt64(heartbeatSec)) }
        w.putVarint(3, UInt64(UInt32(bitPattern: logLevel)))
        if !apiURL.isEmpty { w.putString(4, apiURL) }
        return w.data
    }
}

final class IMCallbackBox: NSObject, ApiCallbackProtocol, @unchecked Sendable {
    private let lock = NSLock()
    private var continuation: CheckedContinuation<Data, IMError>?

    init(continuation: CheckedContinuation<Data, IMError>) {
        self.continuation = continuation
    }

    func onSuccess(_ data: Data?) {
        finish(.success(data ?? Data()))
    }

    func onError(_ code: Int, msg: String?) {
        finish(.failure(IMError(code: Int(code), message: msg ?? "")))
    }

    private func finish(_ result: Result<Data, IMError>) {
        lock.lock()
        guard let cont = continuation else {
            lock.unlock()
            return
        }
        continuation = nil
        lock.unlock()
        // 所有完成回调统一切回主线程恢复 continuation
        DispatchQueue.main.async {
            switch result {
            case .success(let data): cont.resume(returning: data)
            case .failure(let err): cont.resume(throwing: err)
            }
        }
    }
}

final class IMListenerBox: NSObject, ApiListenerProtocol {
    var onState: ((Int, Int) -> Void)?
    var onEvent: ((String, Data) -> Void)?

    func onConnectionState(_ state: Int, reason: Int) {
        let handler = onState
        DispatchQueue.main.async { handler?(Int(state), Int(reason)) }
    }

    func onEvent(_ eventType: String?, payload: Data?) {
        let handler = onEvent
        let type = eventType ?? ""
        let data = payload ?? Data()
        DispatchQueue.main.async { handler?(type, data) }
    }
}

final class IMTokenBox: NSObject, ApiTokenProviderProtocol {
    private let body: () throws -> String

    init(_ body: @escaping () throws -> String) { self.body = body }

    func fetchToken(_ nsError: NSErrorPointer) -> String {
        do {
            return try body()
        } catch {
            nsError?.pointee = error as NSError
            return ""
        }
    }
}

final class IMUploadProgressBox: NSObject, ApiUploadProgressProtocol {
    var onProgress: ((String, Int64, Int64) -> Void)?

    func onUploadProgress(_ taskID: String?, sentBytes: Int64, totalBytes: Int64) {
        let cb = onProgress
        let tid = taskID ?? ""
        DispatchQueue.main.async { cb?(tid, sentBytes, totalBytes) }
    }
}

/// 面向 iOS 开发者的 Swift 封装层：async/await + AsyncStream + 主线程回调分发。
/// 底层通过 gomobile 生成的 `ApiClient` 调用 Go Core，模型为纯值类型 `struct`。
public final class IMClient {
    let raw: ApiClient
    private let listenerBox = IMListenerBox()
    private var tokenBox: IMTokenBox?
    private var uploadProgressBox: IMUploadProgressBox?
    private let stateContinuation: AsyncStream<IMConnectionState>.Continuation
    private let eventContinuation: AsyncStream<IMEvent>.Continuation

    /// 连接状态变化流（事件在主线程 yield）。
    public let connectionStates: AsyncStream<IMConnectionState>
    /// 消息/会话/群事件流（payload 解码后的 `IMEvent`，主线程 yield）。
    public let events: AsyncStream<IMEvent>

    /// 额外的状态回调（同样在 DispatchQueue.main 执行）。
    public var onConnectionState: ((IMConnectionState) -> Void)?
    public var onEvent: ((IMEvent) -> Void)?

    public init(config: IMClientConfig, dataDirectory: String) throws {
        guard let client = ApiClient(config.protoData(), dataDir: dataDirectory) else {
            throw IMError(code: 1007, message: "IMClient 初始化失败：config 非法")
        }
        self.raw = client
        let (stateStream, stateCont) = AsyncStream<IMConnectionState>.makeStream()
        let (eventStream, eventCont) = AsyncStream<IMEvent>.makeStream()
        self.connectionStates = stateStream
        self.events = eventStream
        self.stateContinuation = stateCont
        self.eventContinuation = eventCont

        listenerBox.onState = { [weak self] state, reason in
            guard let self else { return }
            let value = IMConnectionState(state: state, reason: reason)
            self.stateContinuation.yield(value)
            self.onConnectionState?(value)
        }
        listenerBox.onEvent = { [weak self] _, payload in
            guard let self else { return }
            let event = IMEvent(data: payload)
            self.eventContinuation.yield(event)
            self.onEvent?(event)
        }
        raw.setListener(listenerBox)
    }

    deinit {
        raw.setListener(nil)
        stateContinuation.finish()
        eventContinuation.finish()
    }

    private func invoke(_ body: @escaping (ApiCallbackProtocol) -> Void) async throws -> Data {
        let data: Data = try await withCheckedThrowingContinuation { (cont: CheckedContinuation<Data, IMError>) in
            let cb = IMCallbackBox(continuation: cont)
            body(cb)
        }
        return data
    }

    func invokeVoidPublic(_ body: @escaping (ApiClient, ApiCallbackProtocol) -> Void) async throws {
        let raw = self.raw
        try await invokeVoid { cb in body(raw, cb) }
    }

    private func invokeVoid(_ body: @escaping (ApiCallbackProtocol) -> Void) async throws {
        _ = try await invoke(body)
    }

    // MARK: - 生命周期与设置

    public func setTokenProvider(_ fetch: @escaping () throws -> String) {
        let box = IMTokenBox(fetch)
        tokenBox = box
        raw.setTokenProvider(box)
    }

    public func setDeviceInfo(platform: Int, deviceName: String, appVersion: String, sdkVersion: String) {
        raw.setDeviceInfo(Int(platform), deviceName: deviceName, appVersion: appVersion, sdkVersion: sdkVersion)
    }

    public func setAppState(foreground: Bool) {
        raw.setAppState(foreground)
    }

    public func setNetworkState(available: Bool, networkType: Int = 0) {
        raw.setNetworkState(available, networkType: Int(networkType))
    }

    public var connectionState: Int { Int(raw.getConnectionState()) }

    public func login(uid: String) async throws {
        try await invokeVoid { [raw] cb in raw.login(uid, cb: cb) }
    }

    public func logout() async throws {
        try await invokeVoid { [raw] cb in raw.logout(cb) }
    }

    // MARK: - 会话

    public func createConversation(peerUID: String) async throws -> IMConversation {
        var w = ProtoWriter()
        w.putString(1, peerUID)
        let data = try await invoke { [raw] cb in raw.createConversation(w.data, cb: cb) }
        return IMConversation(data: data)
    }

    public func getConversations(sinceTs: Int64 = 0, cursor: String = "", limit: UInt32 = 200) async throws -> IMConversationPage {
        var w = ProtoWriter()
        if sinceTs != 0 { w.putInt64(1, sinceTs) }
        if !cursor.isEmpty { w.putString(2, cursor) }
        if limit != 0 { w.putVarint(3, UInt64(limit)) }
        let data = try await invoke { [raw] cb in raw.getConversations(w.data, cb: cb) }
        return IMConversationPage(data: data)
    }

    public func setConversationPinned(cid: String, pinned: Bool) async throws {
        var w = ProtoWriter()
        w.putString(1, cid)
        w.putBool(2, pinned)
        try await invokeVoid { [raw] cb in raw.setConversationPinned(w.data, cb: cb) }
    }

    public func setConversationMuted(cid: String, muted: Bool) async throws {
        var w = ProtoWriter()
        w.putString(1, cid)
        w.putBool(3, muted)
        try await invokeVoid { [raw] cb in raw.setConversationMuted(w.data, cb: cb) }
    }

    // MARK: - 消息

    public func getMessagesLocal(cid: String, anchorSeq: UInt64 = 0, direction: Int = 1, limit: UInt32 = 50) async throws -> IMMessagePage {
        var w = ProtoWriter()
        w.putString(1, cid)
        w.putVarint(2, anchorSeq)
        w.putVarint(3, UInt64(direction))
        w.putVarint(4, UInt64(limit))
        let data = try await invoke { [raw] cb in raw.getMessagesLocal(w.data, cb: cb) }
        return IMMessagePage(data: data)
    }

    public func getMessagesRemote(cid: String, anchorSeq: UInt64 = 0, direction: Int = 1, limit: UInt32 = 50) async throws -> IMMessagePage {
        var w = ProtoWriter()
        w.putString(1, cid)
        w.putVarint(2, anchorSeq)
        w.putVarint(3, UInt64(direction))
        w.putVarint(4, UInt64(limit))
        let data = try await invoke { [raw] cb in raw.getMessagesRemote(w.data, cb: cb) }
        return IMMessagePage(data: data)
    }

    @discardableResult
    public func sendText(cid: String, text: String, clientMsgID: String = "") async throws -> IMSendResult {
        var c = ProtoWriter()
        c.putString(1, text)
        return try await sendMessage(cid: cid, type: 1, content: c.data, clientMsgID: clientMsgID)
    }

    @discardableResult
    public func sendMessage(cid: String, type: Int, content: Data, clientMsgID: String = "") async throws -> IMSendResult {
        var w = ProtoWriter()
        w.putString(1, cid)
        w.putVarint(2, UInt64(type))
        w.putBytes(3, content)
        if !clientMsgID.isEmpty { w.putString(4, clientMsgID) }
        let data = try await invoke { [raw] cb in _ = raw.sendMessage(w.data, cb: cb) }
        return IMSendResult(data: data)
    }

    @discardableResult
    public func sendMessageWithAttachment(cid: String, messageType: Int, filePath: String = "", data: Data = Data(), fileName: String = "", mimeType: String, durationMs: UInt64 = 0, clientMsgID: String = "") async throws -> IMSendResult {
        var w = ProtoWriter()
        w.putString(1, cid)
        w.putVarint(2, UInt64(messageType))
        if !filePath.isEmpty { w.putString(3, filePath) }
        if !data.isEmpty { w.putBytes(4, data) }
        if !fileName.isEmpty { w.putString(5, fileName) }
        w.putString(6, mimeType)
        if durationMs > 0 { w.putVarint(7, durationMs) }
        if !clientMsgID.isEmpty { w.putString(10, clientMsgID) }
        let out = try await invoke { [raw] cb in _ = raw.sendMessage(withAttachment: w.data, cb: cb) }
        return IMSendResult(data: out)
    }

    public func uploadFile(fileName: String, mimeType: String, data: Data = Data(), filePath: String = "", messageType: Int = 5) async throws -> IMUploadResult {
        var w = ProtoWriter()
        w.putString(1, fileName)
        var fileSize = data.count
        if !filePath.isEmpty {
            let attrs = try? FileManager.default.attributesOfItem(atPath: filePath)
            fileSize = (attrs?[.size] as? NSNumber)?.intValue ?? 0
        }
        w.putVarint(2, UInt64(max(0, fileSize)))
        w.putString(3, mimeType)
        w.putVarint(4, UInt64(messageType))
        if !data.isEmpty { w.putBytes(5, data) }
        if !filePath.isEmpty { w.putString(6, filePath) }
        w.putVarint(7, UInt64(0))
        let out = try await invoke { [raw] cb in _ = raw.uploadFile(w.data, cb: cb) }
        return IMUploadResult(data: out)
    }

    public func cancelUpload(taskID: String) {
        raw.cancelUpload(taskID)
    }

    public func setUploadProgress(_ handler: @escaping (String, Int64, Int64) -> Void) {
        let box = IMUploadProgressBox()
        box.onProgress = handler
        uploadProgressBox = box
        raw.setUploadProgress(box)
    }

    public func editMessage(cid: String, seq: UInt64, content: Data) async throws {
        var w = ProtoWriter()
        w.putString(1, cid)
        w.putVarint(2, seq)
        w.putBytes(3, content)
        try await invokeVoid { [raw] cb in raw.editMessage(w.data, cb: cb) }
    }

    public func recallMessage(cid: String, seq: UInt64) async throws {
        var w = ProtoWriter()
        w.putString(1, cid)
        w.putVarint(2, seq)
        try await invokeVoid { [raw] cb in raw.recallMessage(w.data, cb: cb) }
    }

    public func deleteMessage(cid: String, seqs: [UInt64], forAll: Bool = false) async throws {
        var w = ProtoWriter()
        w.putString(1, cid)
        w.putPackedUInt64(2, seqs)
        w.putVarint(3, forAll ? 2 : 1)
        try await invokeVoid { [raw] cb in raw.deleteMessage(w.data, cb: cb) }
    }

    public func clearHistory(cid: String) async throws {
        var w = ProtoWriter()
        w.putString(1, cid)
        try await invokeVoid { [raw] cb in raw.clearHistory(w.data, cb: cb) }
    }

    public func markRead(cid: String, seq: UInt64) async throws -> UInt64 {
        var w = ProtoWriter()
        w.putString(1, cid)
        w.putVarint(2, seq)
        let data = try await invoke { [raw] cb in raw.markRead(w.data, cb: cb) }
        var r = ProtoReader(data: data)
        var readSeq: UInt64 = 0
        while let f = try? r.next() {
            if f.number == 2 && f.wireType == 0 { readSeq = f.varint }
            if r.isAtEnd { break }
        }
        return readSeq
    }

    public func searchLocal(keyword: String, cid: String = "", limit: UInt32 = 50) async throws -> [IMMessage] {
        var w = ProtoWriter()
        w.putString(1, keyword)
        if !cid.isEmpty { w.putString(2, cid) }
        if limit > 0 { w.putVarint(7, UInt64(limit)) }
        let data = try await invoke { [raw] cb in raw.searchLocal(w.data, cb: cb) }
        return IMMessagePage(data: data).messages
    }

    public func getReadReceipt(cid: String, seq: UInt64) async throws -> IMReadReceipt {
        var w = ProtoWriter()
        w.putString(1, cid)
        w.putVarint(2, seq)
        let data = try await invoke { [raw] cb in raw.getReadReceipt(w.data, cb: cb) }
        return IMReadReceipt(data: data)
    }

    // MARK: - 群组管理

    public func createGroup(name: String, memberUIDs: [String], avatar: String = "", notice: String = "", createReqID: String = "") async throws -> IMConversation {
        var w = ProtoWriter()
        w.putString(1, name)
        if !avatar.isEmpty { w.putString(2, avatar) }
        if !notice.isEmpty { w.putString(3, notice) }
        for uid in memberUIDs { w.putString(4, uid) }
        if !createReqID.isEmpty { w.putString(5, createReqID) }
        let data = try await invoke { [raw] cb in raw.createGroup(w.data, cb: cb) }
        return IMConversation(data: data)
    }

    public func updateGroup(cid: String, name: String = "", avatar: String = "", notice: String = "", inviteMode: UInt32 = 0) async throws -> IMConversation {
        var w = ProtoWriter()
        w.putString(1, cid)
        if !name.isEmpty { w.putString(2, name) }
        if !avatar.isEmpty { w.putString(3, avatar) }
        if !notice.isEmpty { w.putString(4, notice) }
        if inviteMode > 0 { w.putVarint(5, UInt64(inviteMode)) }
        let data = try await invoke { [raw] cb in raw.updateGroup(w.data, cb: cb) }
        return IMConversation(data: data)
    }

    public func dismissGroup(cid: String) async throws {
        var w = ProtoWriter(); w.putString(1, cid)
        try await invokeVoid { [raw] cb in raw.dismissGroup(w.data, cb: cb) }
    }

    public func transferGroup(cid: String, newOwnerUID: String) async throws {
        var w = ProtoWriter()
        w.putString(1, cid)
        w.putString(2, newOwnerUID)
        try await invokeVoid { [raw] cb in raw.transferGroup(w.data, cb: cb) }
    }

    public func addMembers(cid: String, uids: [String]) async throws -> IMAddMembersResult {
        var w = ProtoWriter()
        w.putString(1, cid)
        for u in uids { w.putString(2, u) }
        let data = try await invoke { [raw] cb in raw.addMembers(w.data, cb: cb) }
        return IMAddMembersResult(data: data)
    }

    public func removeMembers(cid: String, uids: [String]) async throws {
        var w = ProtoWriter()
        w.putString(1, cid)
        for u in uids { w.putString(2, u) }
        try await invokeVoid { [raw] cb in raw.removeMembers(w.data, cb: cb) }
    }

    public func quitGroup(cid: String) async throws {
        var w = ProtoWriter(); w.putString(1, cid)
        try await invokeVoid { [raw] cb in raw.quitGroup(w.data, cb: cb) }
    }

    public func setMemberRole(cid: String, uid: String, role: Int) async throws {
        var w = ProtoWriter()
        w.putString(1, cid)
        w.putString(2, uid)
        w.putVarint(3, UInt64(role))
        try await invokeVoid { [raw] cb in raw.setMemberRole(w.data, cb: cb) }
    }

    public func muteMember(cid: String, uid: String, durationSec: Int64) async throws {
        var w = ProtoWriter()
        w.putString(1, cid)
        w.putString(2, uid)
        w.putInt64(3, durationSec)
        try await invokeVoid { [raw] cb in raw.muteMember(w.data, cb: cb) }
    }

    public func muteAll(cid: String, muteAll: Bool) async throws {
        var w = ProtoWriter()
        w.putString(1, cid)
        w.putBool(2, muteAll)
        try await invokeVoid { [raw] cb in raw.muteAll(w.data, cb: cb) }
    }

    public func getGroup(cid: String) async throws -> IMGroupInfo {
        var w = ProtoWriter(); w.putString(1, cid)
        let data = try await invoke { [raw] cb in raw.getGroup(w.data, cb: cb) }
        return IMGroupInfo(data: data)
    }

    public func getMembers(cid: String, cursor: String = "", limit: UInt32 = 200) async throws -> IMMembersPage {
        var w = ProtoWriter()
        w.putString(1, cid)
        if !cursor.isEmpty { w.putString(2, cursor) }
        if limit > 0 { w.putVarint(3, UInt64(limit)) }
        let data = try await invoke { [raw] cb in raw.getMembers(w.data, cb: cb) }
        return IMMembersPage(data: data)
    }
}
