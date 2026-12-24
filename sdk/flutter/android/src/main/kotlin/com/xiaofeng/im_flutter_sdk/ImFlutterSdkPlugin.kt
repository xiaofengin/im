package com.xiaofeng.im_flutter_sdk

import android.content.Context
import api.Callback
import api.TokenProvider
import io.flutter.embedding.engine.plugins.FlutterPlugin
import io.flutter.plugin.common.BinaryMessenger
import java.io.ByteArrayOutputStream
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

/** Pigeon ImSdkHostApi 的 Android 实现：直接调用 Go Core `api.Client`，原样回传 protobuf 响应字节。 */
class ImFlutterSdkPlugin : FlutterPlugin, ImSdkHostApi {
    private var messenger: BinaryMessenger? = null
    private var flutterApi: ImSdkFlutterApi? = null
    private var appContext: Context? = null
    private var rawClient: api.Client? = null
    @Volatile private var currentToken: String = ""
    private val mainScope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
    private var configuredApiUrl: String = ""

    override fun onAttachedToEngine(binding: FlutterPlugin.FlutterPluginBinding) {
        appContext = binding.applicationContext
        messenger = binding.binaryMessenger
        flutterApi = ImSdkFlutterApi(binding.binaryMessenger)
        ImSdkHostApi.setUp(binding.binaryMessenger, this)
    }

    override fun onDetachedFromEngine(binding: FlutterPlugin.FlutterPluginBinding) {
        ImSdkHostApi.setUp(binding.binaryMessenger, null)
        try {
            rawClient?.logout(null)
        } catch (_: Exception) {
        }
        rawClient = null
        flutterApi = null
        messenger = null
        mainScope.cancel()
    }

    override fun configure(wsUrls: List<String>, apiUrl: String) {
        configuredApiUrl = apiUrl
        val cfg = MiniProto().apply {
            wsUrls.forEach { str(1, it) }
            num(2, 30)
            num(3, 1)
            if (apiUrl.isNotEmpty()) str(4, apiUrl)
        }.bytes()
        val ctx = appContext ?: throw FlutterError("context", "context unavailable", null)
        val dir = File(ctx.filesDir, "im-flutter-core-${System.currentTimeMillis()}").apply { mkdirs() }
        val c = api.Client(cfg, dir.absolutePath)
        c.setTokenProvider(object : TokenProvider {
            override fun fetchToken(): String = currentToken
        })
        c.setListener(object : api.Listener {
            override fun onConnectionState(state: Long, reason: Long) {
                val apiRef = flutterApi ?: return
                mainScope.launch {
                    try {
                        apiRef.onConnectionState(ImConnectionStateData(state, reason))
                    } catch (_: Exception) {
                    }
                }
            }

            override fun onEvent(eventType: String?, payload: ByteArray?) {
                val apiRef = flutterApi ?: return
                val type = eventType ?: ""
                val data = payload ?: ByteArray(0)
                mainScope.launch {
                    try {
                        apiRef.onEvent(type, data)
                    } catch (_: Exception) {
                    }
                }
            }
        })
        rawClient = c
    }

    private fun client(): api.Client = rawClient ?: throw FlutterError("not-configured", "call configure() first", null)

    private suspend fun bridgeCall(fn: (Callback) -> Unit): ByteArray = suspendCancellableCoroutine { cont ->
        try {
            fn(object : Callback {
                override fun onSuccess(data: ByteArray?) {
                    if (cont.isActive) cont.resume(data ?: ByteArray(0))
                }
                override fun onError(code: Long, msg: String?) {
                    if (cont.isActive) cont.resumeWithException(FlutterError(code.toInt().toString(), msg ?: "", null))
                }
            })
        } catch (e: Exception) {
            if (cont.isActive) cont.resumeWithException(e)
        }
    }

    override suspend fun login(uid: String, token: String): ByteArray {
        currentToken = token
        return bridgeCall { cb -> client().login(uid, cb) }
    }

    override suspend fun logout(): ByteArray = bridgeCall { cb -> client().logout(cb) }

    override fun setToken(token: String) { currentToken = token }

    override fun setNetworkState(available: Boolean, networkType: Long) = client().setNetworkState(available, networkType)

    override fun setAppState(foreground: Boolean) = client().setAppState(foreground)

    override fun getConnectionState(): Long = client().getConnectionState()

    override suspend fun createConversation(peerUid: String): ByteArray =
        bridgeCall { cb -> client().createConversation(MiniProto().str(1, peerUid).bytes(), cb) }

    override suspend fun getConversations(sinceTs: Long, cursor: String, limit: Long): ByteArray {
        val w = MiniProto().apply {
            if (sinceTs != 0L) num(1, sinceTs)
            if (cursor.isNotEmpty()) str(2, cursor)
            if (limit != 0L) num(3, limit)
        }
        return bridgeCall { cb -> client().getConversations(w.bytes(), cb) }
    }

    override suspend fun setConversationPinned(cid: String, pinned: Boolean): ByteArray =
        bridgeCall { cb -> client().setConversationPinned(MiniProto().str(1, cid).bool(2, pinned).bytes(), cb) }

    override suspend fun setConversationMuted(cid: String, muted: Boolean): ByteArray =
        bridgeCall { cb -> client().setConversationMuted(MiniProto().str(1, cid).bool(3, muted).bytes(), cb) }

    override suspend fun getMessagesLocal(cid: String, anchorSeq: Long, direction: Long, limit: Long): ByteArray =
        bridgeCall { cb -> client().getMessagesLocal(msgPageReq(cid, anchorSeq, direction, limit), cb) }

    override suspend fun getMessagesRemote(cid: String, anchorSeq: Long, direction: Long, limit: Long): ByteArray =
        bridgeCall { cb -> client().getMessagesRemote(msgPageReq(cid, anchorSeq, direction, limit), cb) }

    private fun msgPageReq(cid: String, anchorSeq: Long, direction: Long, limit: Long): ByteArray =
        MiniProto().str(1, cid).num(2, anchorSeq).num(3, direction).num(4, limit).bytes()

    override suspend fun sendMessage(cid: String, type: Long, content: ByteArray, clientMsgId: String): ByteArray {
        val w = MiniProto().str(1, cid).num(2, type).data(3, content)
        if (clientMsgId.isNotEmpty()) w.str(4, clientMsgId)
        return bridgeCall { cb -> client().sendMessage(w.bytes(), cb) }
    }

    override suspend fun editMessage(cid: String, seq: Long, content: ByteArray): ByteArray =
        bridgeCall { cb -> client().editMessage(MiniProto().str(1, cid).num(2, seq).data(3, content).bytes(), cb) }

    override suspend fun recallMessage(cid: String, seq: Long): ByteArray =
        bridgeCall { cb -> client().recallMessage(MiniProto().str(1, cid).num(2, seq).bytes(), cb) }

    override suspend fun deleteMessage(cid: String, seqs: List<Long>, forAll: Boolean): ByteArray {
        val w = MiniProto().str(1, cid)
        if (seqs.isNotEmpty()) {
            val sub = MiniProto().apply { seqs.forEach { rawVarint(it) } }.bytes()
            w.data(2, sub)
        }
        w.num(3, if (forAll) 2L else 1L)
        return bridgeCall { cb -> client().deleteMessage(w.bytes(), cb) }
    }

    override suspend fun clearHistory(cid: String): ByteArray =
        bridgeCall { cb -> client().clearHistory(MiniProto().str(1, cid).bytes(), cb) }

    override suspend fun markRead(cid: String, seq: Long): ByteArray =
        bridgeCall { cb -> client().markRead(MiniProto().str(1, cid).num(2, seq).bytes(), cb) }

    override suspend fun searchLocal(keyword: String, cid: String, limit: Long): ByteArray {
        val w = MiniProto().str(1, keyword)
        if (cid.isNotEmpty()) w.str(2, cid)
        if (limit > 0) w.num(7, limit)
        return bridgeCall { cb -> client().searchLocal(w.bytes(), cb) }
    }

    override suspend fun createGroup(name: String, memberUids: List<String>, avatar: String, notice: String): ByteArray {
        val w = MiniProto().str(1, name)
        if (avatar.isNotEmpty()) w.str(2, avatar)
        if (notice.isNotEmpty()) w.str(3, notice)
        memberUids.forEach { w.str(4, it) }
        return bridgeCall { cb -> client().createGroup(w.bytes(), cb) }
    }

    override suspend fun updateGroup(cid: String, name: String, avatar: String, notice: String, inviteMode: Long): ByteArray {
        val w = MiniProto().str(1, cid)
        if (name.isNotEmpty()) w.str(2, name)
        if (avatar.isNotEmpty()) w.str(3, avatar)
        if (notice.isNotEmpty()) w.str(4, notice)
        if (inviteMode != 0L) w.num(5, inviteMode)
        return bridgeCall { cb -> client().updateGroup(w.bytes(), cb) }
    }

    override suspend fun dismissGroup(cid: String): ByteArray =
        bridgeCall { cb -> client().dismissGroup(MiniProto().str(1, cid).bytes(), cb) }

    override suspend fun transferGroup(cid: String, newOwnerUid: String): ByteArray =
        bridgeCall { cb -> client().transferGroup(MiniProto().str(1, cid).str(2, newOwnerUid).bytes(), cb) }

    override suspend fun addMembers(cid: String, uids: List<String>): ByteArray {
        val w = MiniProto().str(1, cid)
        uids.forEach { w.str(2, it) }
        return bridgeCall { cb -> client().addMembers(w.bytes(), cb) }
    }

    override suspend fun removeMembers(cid: String, uids: List<String>): ByteArray {
        val w = MiniProto().str(1, cid)
        uids.forEach { w.str(2, it) }
        return bridgeCall { cb -> client().removeMembers(w.bytes(), cb) }
    }

    override suspend fun quitGroup(cid: String): ByteArray =
        bridgeCall { cb -> client().quitGroup(MiniProto().str(1, cid).bytes(), cb) }

    override suspend fun setMemberRole(cid: String, uid: String, role: Long): ByteArray =
        bridgeCall { cb -> client().setMemberRole(MiniProto().str(1, cid).str(2, uid).num(3, role).bytes(), cb) }

    override suspend fun muteMember(cid: String, uid: String, durationSec: Long): ByteArray =
        bridgeCall { cb -> client().muteMember(MiniProto().str(1, cid).str(2, uid).num(3, durationSec).bytes(), cb) }

    override suspend fun muteAll(cid: String, muteAll: Boolean): ByteArray =
        bridgeCall { cb -> client().muteAll(MiniProto().str(1, cid).bool(2, muteAll).bytes(), cb) }

    override suspend fun getGroup(cid: String): ByteArray =
        bridgeCall { cb -> client().getGroup(MiniProto().str(1, cid).bytes(), cb) }

    override suspend fun getMembers(cid: String, cursor: String, limit: Long): ByteArray {
        val w = MiniProto().str(1, cid)
        if (cursor.isNotEmpty()) w.str(2, cursor)
        if (limit > 0) w.num(3, limit)
        return bridgeCall { cb -> client().getMembers(w.bytes(), cb) }
    }

    override suspend fun uploadFile(fileName: String, mimeType: String, filePath: String, data: ByteArray, messageType: Long): ByteArray {
        val size = if (filePath.isNotEmpty()) File(filePath).length() else data.size.toLong()
        val w = MiniProto().str(1, fileName).num(2, size).str(3, mimeType).num(4, messageType)
        if (data.isNotEmpty()) w.data(5, data)
        if (filePath.isNotEmpty()) w.str(6, filePath)
        return bridgeCall { cb -> client().uploadFile(w.bytes(), cb) }
    }

    override fun cancelUpload(taskId: String) = client().cancelUpload(taskId)

    override suspend fun setPushToken(token: String, provider: String): ByteArray {
        val w = MiniProto()
        if (token.isNotEmpty()) w.str(1, token)
        w.str(2, provider)
        return bridgeCall { cb -> client().setPushToken(w.bytes(), cb) }
    }

    private class MiniProto {
        private val out = ByteArrayOutputStream()
        private fun varint(v: Long) {
            var x = v
            while (x and -128L != 0L) {
                out.write(((x and 0x7F) or 0x80).toInt())
                x = x ushr 7
            }
            out.write(x.toInt() and 0xFF)
        }
        fun rawVarint(v: Long) { varint(v) }
        private fun tag(f: Int, t: Int) = varint(((f shl 3) or t).toLong())
        fun num(f: Int, v: Long): MiniProto { tag(f, 0); varint(v); return this }
        fun bool(f: Int, v: Boolean): MiniProto = num(f, if (v) 1L else 0L)
        fun data(f: Int, b: ByteArray): MiniProto { tag(f, 2); varint(b.size.toLong()); out.write(b, 0, b.size); return this }
        fun str(f: Int, s: String): MiniProto = data(f, s.toByteArray(Charsets.UTF_8))
        fun bytes(): ByteArray = out.toByteArray()
    }
}
