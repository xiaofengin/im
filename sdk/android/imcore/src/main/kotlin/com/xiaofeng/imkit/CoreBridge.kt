package com.xiaofeng.imkit

import api.Callback
import api.HTTPDNSResolver
import api.Listener
import api.TokenProvider
import api.UploadProgress

/** 抽象 gomobile 绑定，便于在 JVM 单测中注入假实现而不加载 libgojni。 */
internal abstract class CoreBridge {
    open fun setListener(l: Listener) {}
    open fun setTokenProvider(t: TokenProvider?) {}
    open fun setUploadProgress(p: UploadProgress?) {}
    open fun setHTTPDNS(h: HTTPDNSResolver?) {}
    open fun setDeviceInfo(platform: Long, deviceName: String, appVersion: String, sdkVersion: String) {}
    open fun setAppState(foreground: Boolean) {}
    open fun setNetworkState(available: Boolean, networkType: Long) {}
    open fun getConnectionState(): Long = 0
    open fun cancelUpload(taskID: String) {}

    open fun login(uid: String, cb: Callback) { unsupported() }
    open fun logout(cb: Callback) { unsupported() }
    open fun createConversation(req: ByteArray, cb: Callback) { unsupported() }
    open fun getConversations(req: ByteArray, cb: Callback) { unsupported() }
    open fun getMessagesLocal(req: ByteArray, cb: Callback) { unsupported() }
    open fun getMessagesRemote(req: ByteArray, cb: Callback) { unsupported() }
    open fun sendMessage(req: ByteArray, cb: Callback): String = unsupportedStr()
    open fun sendMessageWithAttachment(req: ByteArray, cb: Callback): String = unsupportedStr()
    open fun uploadFile(req: ByteArray, cb: Callback): String = unsupportedStr()
    open fun editMessage(req: ByteArray, cb: Callback) { unsupported() }
    open fun recallMessage(req: ByteArray, cb: Callback) { unsupported() }
    open fun deleteMessage(req: ByteArray, cb: Callback) { unsupported() }
    open fun clearHistory(req: ByteArray, cb: Callback) { unsupported() }
    open fun markRead(req: ByteArray, cb: Callback) { unsupported() }
    open fun setConversationPinned(req: ByteArray, cb: Callback) { unsupported() }
    open fun setConversationMuted(req: ByteArray, cb: Callback) { unsupported() }
    open fun searchLocal(req: ByteArray, cb: Callback) { unsupported() }
    open fun getReadReceipt(req: ByteArray, cb: Callback) { unsupported() }

    open fun createGroup(req: ByteArray, cb: Callback) { unsupported() }
    open fun updateGroup(req: ByteArray, cb: Callback) { unsupported() }
    open fun dismissGroup(req: ByteArray, cb: Callback) { unsupported() }
    open fun transferGroup(req: ByteArray, cb: Callback) { unsupported() }
    open fun addMembers(req: ByteArray, cb: Callback) { unsupported() }
    open fun removeMembers(req: ByteArray, cb: Callback) { unsupported() }
    open fun quitGroup(req: ByteArray, cb: Callback) { unsupported() }
    open fun setMemberRole(req: ByteArray, cb: Callback) { unsupported() }
    open fun muteMember(req: ByteArray, cb: Callback) { unsupported() }
    open fun muteAll(req: ByteArray, cb: Callback) { unsupported() }
    open fun getGroup(req: ByteArray, cb: Callback) { unsupported() }
    open fun getMembers(req: ByteArray, cb: Callback) { unsupported() }
    open fun setPushToken(req: ByteArray, cb: Callback) { unsupported() }

    private fun unsupported(): Nothing = throw UnsupportedOperationException("bridge method not implemented")
    private fun unsupportedStr(): String = throw UnsupportedOperationException("bridge method not implemented")
}

internal class DefaultCoreBridge(private val raw: api.Client) : CoreBridge() {
    override fun setListener(l: Listener) = raw.setListener(l)
    override fun setTokenProvider(t: TokenProvider?) = raw.setTokenProvider(t)
    override fun setUploadProgress(p: UploadProgress?) = raw.setUploadProgress(p)
    override fun setHTTPDNS(h: HTTPDNSResolver?) = raw.setHTTPDNS(h)
    override fun setDeviceInfo(platform: Long, deviceName: String, appVersion: String, sdkVersion: String) =
        raw.setDeviceInfo(platform, deviceName, appVersion, sdkVersion)
    override fun setAppState(foreground: Boolean) = raw.setAppState(foreground)
    override fun setNetworkState(available: Boolean, networkType: Long) = raw.setNetworkState(available, networkType)
    override fun getConnectionState(): Long = raw.getConnectionState()
    override fun cancelUpload(taskID: String) = raw.cancelUpload(taskID)

    override fun login(uid: String, cb: Callback) = raw.login(uid, cb)
    override fun logout(cb: Callback) = raw.logout(cb)
    override fun createConversation(req: ByteArray, cb: Callback) = raw.createConversation(req, cb)
    override fun getConversations(req: ByteArray, cb: Callback) = raw.getConversations(req, cb)
    override fun getMessagesLocal(req: ByteArray, cb: Callback) = raw.getMessagesLocal(req, cb)
    override fun getMessagesRemote(req: ByteArray, cb: Callback) = raw.getMessagesRemote(req, cb)
    override fun sendMessage(req: ByteArray, cb: Callback): String = raw.sendMessage(req, cb)
    override fun sendMessageWithAttachment(req: ByteArray, cb: Callback): String = raw.sendMessageWithAttachment(req, cb)
    override fun uploadFile(req: ByteArray, cb: Callback): String = raw.uploadFile(req, cb)
    override fun editMessage(req: ByteArray, cb: Callback) = raw.editMessage(req, cb)
    override fun recallMessage(req: ByteArray, cb: Callback) = raw.recallMessage(req, cb)
    override fun deleteMessage(req: ByteArray, cb: Callback) = raw.deleteMessage(req, cb)
    override fun clearHistory(req: ByteArray, cb: Callback) = raw.clearHistory(req, cb)
    override fun markRead(req: ByteArray, cb: Callback) = raw.markRead(req, cb)
    override fun setConversationPinned(req: ByteArray, cb: Callback) = raw.setConversationPinned(req, cb)
    override fun setConversationMuted(req: ByteArray, cb: Callback) = raw.setConversationMuted(req, cb)
    override fun searchLocal(req: ByteArray, cb: Callback) = raw.searchLocal(req, cb)
    override fun getReadReceipt(req: ByteArray, cb: Callback) = raw.getReadReceipt(req, cb)

    override fun createGroup(req: ByteArray, cb: Callback) = raw.createGroup(req, cb)
    override fun updateGroup(req: ByteArray, cb: Callback) = raw.updateGroup(req, cb)
    override fun dismissGroup(req: ByteArray, cb: Callback) = raw.dismissGroup(req, cb)
    override fun transferGroup(req: ByteArray, cb: Callback) = raw.transferGroup(req, cb)
    override fun addMembers(req: ByteArray, cb: Callback) = raw.addMembers(req, cb)
    override fun removeMembers(req: ByteArray, cb: Callback) = raw.removeMembers(req, cb)
    override fun quitGroup(req: ByteArray, cb: Callback) = raw.quitGroup(req, cb)
    override fun setMemberRole(req: ByteArray, cb: Callback) = raw.setMemberRole(req, cb)
    override fun muteMember(req: ByteArray, cb: Callback) = raw.muteMember(req, cb)
    override fun muteAll(req: ByteArray, cb: Callback) = raw.muteAll(req, cb)
    override fun getGroup(req: ByteArray, cb: Callback) = raw.getGroup(req, cb)
    override fun getMembers(req: ByteArray, cb: Callback) = raw.getMembers(req, cb)
    override fun setPushToken(req: ByteArray, cb: Callback) = raw.setPushToken(req, cb)
}
