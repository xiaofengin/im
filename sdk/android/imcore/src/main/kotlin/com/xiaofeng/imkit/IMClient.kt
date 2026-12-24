package com.xiaofeng.imkit

import android.os.Handler
import android.os.Looper
import api.Callback
import api.Listener
import api.TokenProvider
import api.UploadProgress
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

data class IMClientConfig(
    val wsUrls: List<String>,
    val apiUrl: String = "",
    val heartbeatSec: Long = 30,
    val logLevel: Int = 1,
) {
    fun toProto(): ByteArray {
        val w = ProtoWriter()
        wsUrls.forEach { w.putString(1, it) }
        if (heartbeatSec > 0) w.putVarint(2, heartbeatSec)
        w.putVarint(3, logLevel.toLong())
        if (apiUrl.isNotEmpty()) w.putString(4, apiUrl)
        return w.toByteArray()
    }
}

fun interface MainPoster {
    fun post(action: () -> Unit)
}

private object AndroidMainPoster : MainPoster {
    private val handler by lazy { Handler(Looper.getMainLooper()) }
    override fun post(action: () -> Unit) {
        handler.post(action)
    }
}

/**
 * Android Kotlin 封装层：协程 suspend + Flow + 主线程分发。
 * 默认 Dispatchers.Main 恢复挂起调用、Listener/事件经 Handler(Looper.getMainLooper()) 投递；
 * 测试可注入自定义 mainPoster 与 mainDispatcher。
 */
class IMClient internal constructor(
    private val bridge: CoreBridge,
    private val mainPoster: MainPoster,
    private val mainDispatcher: CoroutineDispatcher,
) {
    constructor(config: IMClientConfig, dataDir: String) : this(
        DefaultCoreBridge(api.Client(config.toProto(), dataDir)),
        AndroidMainPoster,
        Dispatchers.Main,
    )

    private val _connectionStates = MutableSharedFlow<IMConnectionState>(replay = 1, extraBufferCapacity = 64)
    private val _events = MutableSharedFlow<IMEvent>(replay = 0, extraBufferCapacity = 256)

    val connectionStates: Flow<IMConnectionState> = _connectionStates
    val events: Flow<IMEvent> = _events

    private val listener = object : Listener {
        override fun onConnectionState(state: Long, reason: Long) {
            val item = IMConnectionState(state.toInt(), reason.toInt())
            mainPoster.post { _connectionStates.tryEmit(item) }
        }

        override fun onEvent(eventType: String?, payload: ByteArray?) {
            val ev = IMEvent.fromBytes(payload ?: ByteArray(0))
            mainPoster.post { _events.tryEmit(ev) }
        }
    }

    private var tokenProvider: TokenProvider? = null
    private var uploadProgress: UploadProgress? = null

    init {
        bridge.setListener(listener)
    }

    private suspend fun invoke(op: (Callback) -> Unit): ByteArray {
        val raw: ByteArray = suspendCancellableCoroutine { cont ->
            op(object : Callback {
                override fun onSuccess(data: ByteArray?) {
                    if (cont.isActive) cont.resume(data ?: ByteArray(0))
                }
                override fun onError(code: Long, msg: String?) {
                    if (cont.isActive) cont.resumeWithException(IMException(code.toInt(), msg ?: ""))
                }
            })
        }
        return raw
    }

    internal suspend fun runOnMain(op: (Callback) -> Unit): ByteArray =
        withContext(mainDispatcher) { invoke(op) }

    fun setTokenProvider(provider: (() -> String)?) {
        val tp = provider?.let { p -> TokenProvider { p() } }
        tokenProvider = tp
        bridge.setTokenProvider(tp)
    }

    fun setUploadProgress(onProgress: ((taskID: String, sent: Long, total: Long) -> Unit)?) {
        val cb = onProgress?.let { fn ->
            UploadProgress { tid, sent, total ->
                mainPoster.post { fn(tid ?: "", sent, total) }
            }
        }
        uploadProgress = cb
        bridge.setUploadProgress(cb)
    }

    fun setDeviceInfo(platform: Int, deviceName: String, appVersion: String, sdkVersion: String) =
        bridge.setDeviceInfo(platform.toLong(), deviceName, appVersion, sdkVersion)

    fun setAppState(foreground: Boolean) = bridge.setAppState(foreground)
    fun setNetworkState(available: Boolean, networkType: Int = 0) = bridge.setNetworkState(available, networkType.toLong())
    val connectionState: Int get() = bridge.getConnectionState().toInt()

    suspend fun setPushToken(token: String, provider: String) {
        val w = ProtoWriter().apply {
            if (token.isNotEmpty()) putString(1, token)
            putString(2, provider)
        }
        runOnMain { cb -> bridge.setPushToken(w.toByteArray(), cb) }
    }

    suspend fun login(uid: String) {
        runOnMain { cb -> bridge.login(uid, cb) }
    }

    suspend fun logout() {
        runOnMain { cb -> bridge.logout(cb) }
    }

    suspend fun createConversation(peerUID: String): IMConversation {
        val w = ProtoWriter().apply { putString(1, peerUID) }
        return IMConversation.fromBytes(runOnMain { cb -> bridge.createConversation(w.toByteArray(), cb) })
    }

    suspend fun getConversations(sinceTs: Long = 0, cursor: String = "", limit: Int = 200): IMConversationPage {
        val w = ProtoWriter()
        if (sinceTs != 0L) w.putVarint(1, sinceTs)
        if (cursor.isNotEmpty()) w.putString(2, cursor)
        if (limit > 0) w.putVarint(3, limit.toLong())
        return IMConversationPage.fromBytes(runOnMain { cb -> bridge.getConversations(w.toByteArray(), cb) })
    }

    suspend fun setConversationPinned(cid: String, pinned: Boolean) {
        val w = ProtoWriter().apply { putString(1, cid); putBool(2, pinned) }
        runOnMain { cb -> bridge.setConversationPinned(w.toByteArray(), cb) }
    }

    suspend fun setConversationMuted(cid: String, muted: Boolean) {
        val w = ProtoWriter().apply { putString(1, cid); putBool(3, muted) }
        runOnMain { cb -> bridge.setConversationMuted(w.toByteArray(), cb) }
    }

    suspend fun getMessagesLocal(cid: String, anchorSeq: Long = 0, direction: Int = 1, limit: Int = 50): IMMessagePage =
        IMMessagePage.fromBytes(runOnMain { cb ->
            val w = getMessagesWriter(cid, anchorSeq, direction, limit)
            bridge.getMessagesLocal(w.toByteArray(), cb)
        })

    suspend fun getMessagesRemote(cid: String, anchorSeq: Long = 0, direction: Int = 1, limit: Int = 50): IMMessagePage =
        IMMessagePage.fromBytes(runOnMain { cb ->
            val w = getMessagesWriter(cid, anchorSeq, direction, limit)
            bridge.getMessagesRemote(w.toByteArray(), cb)
        })

    private fun getMessagesWriter(cid: String, anchorSeq: Long, direction: Int, limit: Int) =
        ProtoWriter().apply {
            putString(1, cid); putVarint(2, anchorSeq); putVarint(3, direction.toLong()); putVarint(4, limit.toLong())
        }

    suspend fun sendText(cid: String, text: String, clientMsgID: String = ""): IMSendResult {
        val content = ProtoWriter().apply { putString(1, text) }.toByteArray()
        return sendMessage(cid, 1, content, clientMsgID)
    }

    suspend fun sendMessage(cid: String, type: Int, content: ByteArray, clientMsgID: String = ""): IMSendResult {
        val w = ProtoWriter().apply {
            putString(1, cid); putVarint(2, type.toLong()); putBytes(3, content)
            if (clientMsgID.isNotEmpty()) putString(4, clientMsgID)
        }
        return IMSendResult.fromBytes(runOnMain { cb -> bridge.sendMessage(w.toByteArray(), cb) })
    }

    suspend fun sendMessageWithAttachment(
        cid: String, messageType: Int, filePath: String = "", data: ByteArray = ByteArray(0),
        fileName: String = "", mimeType: String, durationMs: Long = 0,
    ): IMSendResult {
        val w = ProtoWriter().apply {
            putString(1, cid); putVarint(2, messageType.toLong())
            if (filePath.isNotEmpty()) putString(3, filePath)
            if (data.isNotEmpty()) putBytes(4, data)
            if (fileName.isNotEmpty()) putString(5, fileName)
            putString(6, mimeType)
            if (durationMs > 0) putVarint(7, durationMs)
        }
        return IMSendResult.fromBytes(runOnMain { cb -> bridge.sendMessageWithAttachment(w.toByteArray(), cb) })
    }

    suspend fun uploadFile(fileName: String, mimeType: String, data: ByteArray = ByteArray(0), filePath: String = "", messageType: Int = 5): IMUploadResult {
        val w = ProtoWriter().apply {
            putString(1, fileName)
            putVarint(2, (if (filePath.isEmpty()) data.size else java.io.File(filePath).length()).toLong())
            putString(3, mimeType)
            putVarint(4, messageType.toLong())
            if (data.isNotEmpty()) putBytes(5, data)
            if (filePath.isNotEmpty()) putString(6, filePath)
        }
        return IMUploadResult.fromBytes(runOnMain { cb -> bridge.uploadFile(w.toByteArray(), cb) })
    }

    fun cancelUpload(taskID: String) = bridge.cancelUpload(taskID)

    suspend fun editMessage(cid: String, seq: Long, content: ByteArray) {
        val w = ProtoWriter().apply { putString(1, cid); putVarint(2, seq); putBytes(3, content) }
        runOnMain { cb -> bridge.editMessage(w.toByteArray(), cb) }
    }

    suspend fun recallMessage(cid: String, seq: Long) {
        val w = ProtoWriter().apply { putString(1, cid); putVarint(2, seq) }
        runOnMain { cb -> bridge.recallMessage(w.toByteArray(), cb) }
    }

    suspend fun deleteMessage(cid: String, seqs: List<Long>, forAll: Boolean = false) {
        val w = ProtoWriter().apply { putString(1, cid); putPackedUInt64(2, seqs); putVarint(3, if (forAll) 2L else 1L) }
        runOnMain { cb -> bridge.deleteMessage(w.toByteArray(), cb) }
    }

    suspend fun clearHistory(cid: String) {
        val w = ProtoWriter().apply { putString(1, cid) }
        runOnMain { cb -> bridge.clearHistory(w.toByteArray(), cb) }
    }

    suspend fun markRead(cid: String, seq: Long): Long {
        val w = ProtoWriter().apply { putString(1, cid); putVarint(2, seq) }
        val data = runOnMain { cb -> bridge.markRead(w.toByteArray(), cb) }
        val r = ProtoReader(data)
        var readSeq = 0L
        while (true) {
            val f = r.nextOrNull() ?: break
            if (f.number == 2) readSeq = f.varint
        }
        return readSeq
    }

    suspend fun searchLocal(keyword: String, cid: String = "", limit: Int = 50): List<IMMessage> {
        val w = ProtoWriter().apply {
            putString(1, keyword)
            if (cid.isNotEmpty()) putString(2, cid)
            if (limit > 0) putVarint(7, limit.toLong())
        }
        return IMMessagePage.fromBytes(runOnMain { cb -> bridge.searchLocal(w.toByteArray(), cb) }).messages
    }

    suspend fun getReadReceipt(cid: String, seq: Long): IMReadReceipt {
        val w = ProtoWriter().apply { putString(1, cid); putVarint(2, seq) }
        return IMReadReceipt.fromBytes(runOnMain { cb -> bridge.getReadReceipt(w.toByteArray(), cb) })
    }

    suspend fun createGroup(name: String, memberUIDs: List<String>, avatar: String = "", notice: String = "", createReqID: String = ""): IMConversation {
        val w = ProtoWriter().apply {
            putString(1, name)
            if (avatar.isNotEmpty()) putString(2, avatar)
            if (notice.isNotEmpty()) putString(3, notice)
            memberUIDs.forEach { putString(4, it) }
            if (createReqID.isNotEmpty()) putString(5, createReqID)
        }
        return IMConversation.fromBytes(runOnMain { cb -> bridge.createGroup(w.toByteArray(), cb) })
    }

    suspend fun updateGroup(cid: String, name: String = "", avatar: String = "", notice: String = "", inviteMode: Int = 0): IMConversation {
        val w = ProtoWriter().apply {
            putString(1, cid)
            if (name.isNotEmpty()) putString(2, name)
            if (avatar.isNotEmpty()) putString(3, avatar)
            if (notice.isNotEmpty()) putString(4, notice)
            if (inviteMode > 0) putVarint(5, inviteMode.toLong())
        }
        return IMConversation.fromBytes(runOnMain { cb -> bridge.updateGroup(w.toByteArray(), cb) })
    }

    suspend fun dismissGroup(cid: String) {
        val w = ProtoWriter().apply { putString(1, cid) }
        runOnMain { cb -> bridge.dismissGroup(w.toByteArray(), cb) }
    }

    suspend fun transferGroup(cid: String, newOwnerUID: String) {
        val w = ProtoWriter().apply { putString(1, cid); putString(2, newOwnerUID) }
        runOnMain { cb -> bridge.transferGroup(w.toByteArray(), cb) }
    }

    suspend fun addMembers(cid: String, uids: List<String>): IMAddMembersResult {
        val w = ProtoWriter().apply { putString(1, cid); uids.forEach { putString(2, it) } }
        return IMAddMembersResult.fromBytes(runOnMain { cb -> bridge.addMembers(w.toByteArray(), cb) })
    }

    suspend fun removeMembers(cid: String, uids: List<String>) {
        val w = ProtoWriter().apply { putString(1, cid); uids.forEach { putString(2, it) } }
        runOnMain { cb -> bridge.removeMembers(w.toByteArray(), cb) }
    }

    suspend fun quitGroup(cid: String) {
        val w = ProtoWriter().apply { putString(1, cid) }
        runOnMain { cb -> bridge.quitGroup(w.toByteArray(), cb) }
    }

    suspend fun setMemberRole(cid: String, uid: String, role: Int) {
        val w = ProtoWriter().apply { putString(1, cid); putString(2, uid); putVarint(3, role.toLong()) }
        runOnMain { cb -> bridge.setMemberRole(w.toByteArray(), cb) }
    }

    suspend fun muteMember(cid: String, uid: String, durationSec: Long) {
        val w = ProtoWriter().apply { putString(1, cid); putString(2, uid); putVarint(3, durationSec) }
        runOnMain { cb -> bridge.muteMember(w.toByteArray(), cb) }
    }

    suspend fun muteAll(cid: String, muteAll: Boolean) {
        val w = ProtoWriter().apply { putString(1, cid); putBool(2, muteAll) }
        runOnMain { cb -> bridge.muteAll(w.toByteArray(), cb) }
    }

    suspend fun getGroup(cid: String): IMGroupInfo {
        val w = ProtoWriter().apply { putString(1, cid) }
        return IMGroupInfo.fromBytes(runOnMain { cb -> bridge.getGroup(w.toByteArray(), cb) })
    }

    suspend fun getMembers(cid: String, cursor: String = "", limit: Int = 200): IMMembersPage {
        val w = ProtoWriter().apply {
            putString(1, cid); if (cursor.isNotEmpty()) putString(2, cursor); if (limit > 0) putVarint(3, limit.toLong())
        }
        return IMMembersPage.fromBytes(runOnMain { cb -> bridge.getMembers(w.toByteArray(), cb) })
    }
}
