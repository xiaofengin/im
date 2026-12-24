package com.xiaofeng.imkit

import api.Callback
import androidx.lifecycle.Lifecycle
import java.util.concurrent.CompletableFuture
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.Assert.*
import org.junit.Test

interface FakePushTaskListener {
    fun onComplete(task: FakePushTask)
}

class FakePushTask(
    private val success: Boolean,
    private val value: String?,
    private val failure: Throwable?,
) {
    fun isSuccessful(): Boolean = success
    fun getResult(): String? = value
    fun getException(): Throwable? = failure
    fun addOnCompleteListener(listener: FakePushTaskListener) {
        Thread { listener.onComplete(this) }.start()
    }
}

class IMPlatformPushUnitTest {
    private class SimpleFakeBridge : CoreBridge() {
        val appStates = mutableListOf<Boolean>()
        var lastPushBytes: ByteArray? = null
        var pushFailFirstN = 0
        var pushAttempts = AtomicInteger(0)

        override fun setAppState(foreground: Boolean) { appStates.add(foreground) }

        override fun setPushToken(req: ByteArray, cb: Callback) {
            lastPushBytes = req
            val n = pushAttempts.incrementAndGet()
            if (n <= pushFailFirstN) cb.onError(1001L, "network down") else cb.onSuccess(ByteArray(0))
        }
    }

    @Test
    fun networkMapStateAndLifecycleEvents() {
        assertEquals(Pair(true, 1), IMNetworkMonitor.mapState(true, true, false, false))
        assertEquals(Pair(true, 2), IMNetworkMonitor.mapState(true, false, true, false))
        assertEquals(Pair(true, 3), IMNetworkMonitor.mapState(true, false, false, true))
        assertEquals(Pair(false, 0), IMNetworkMonitor.mapState(false, false, false, false))

        val bridge = SimpleFakeBridge()
        val client = IMClient(bridge, MainPoster { action -> action.invoke() }, Dispatchers.Unconfined)
        val lifecycle = IMLifecycleCoordinator(client)
        lifecycle.onLifecycleEvent(Lifecycle.Event.ON_START)
        lifecycle.onLifecycleEvent(Lifecycle.Event.ON_STOP)
        lifecycle.onLifecycleEvent(Lifecycle.Event.ON_CREATE)
        assertEquals(listOf(true, false), bridge.appStates)
        assertFalse(lifecycle.isForeground)
        lifecycle.stop()
    }

    @Test
    fun setPushTokenEncodesExpectedWireFields() = runBlocking {
        val bridge = SimpleFakeBridge()
        val client = IMClient(bridge, MainPoster { action -> action.invoke() }, Dispatchers.Unconfined)
        client.setPushToken("push-token-1", "apns")
        val bytes = bridge.lastPushBytes!!
        val r = ProtoReader(bytes)
        var f1: String? = null; var f2: String? = null
        while (true) {
            val f = r.nextOrNull() ?: break
            if (f.number == 1) f1 = f.string()
            if (f.number == 2) f2 = f.string()
        }
        assertEquals("push-token-1", f1)
        assertEquals("apns", f2)
    }

    @Test
    fun pushTokenUploaderRetriesAndDeduplicates() = runBlocking {
        val bridge = SimpleFakeBridge()
        bridge.pushFailFirstN = 2
        val client = IMClient(bridge, MainPoster { action -> action.invoke() }, Dispatchers.Unconfined)
        val result = CompletableFuture<Pair<Boolean, Int>>()
        val uploader = PushTokenUploader(
            CoroutineScope(SupervisorJob() + Dispatchers.Default), maxRetries = 3,
            uploader = { token, provider -> client.setPushToken(token, provider) },
            onResult = { _, _, err -> result.complete(Pair(err == null, bridge.pushAttempts.get())) },
        )
        uploader.report("  tok-abc  ", " FCM ")
        uploader.report("tok-abc", "fcm") // 并发相同 token 去重
        val (ok, attempts) = withTimeout(5000) { result.get(4, TimeUnit.SECONDS) }
        assertTrue(ok)
        assertEquals(3, attempts)
    }

    @Test
    fun awaitTaskResultReflectsAndProxiesOnComplete() = runBlocking {
        val okTask = FakePushTask(true, "huawei-token-999", null)
        val value = withTimeout(3000) { awaitTaskResult(okTask, FakePushTaskListener::class.java.name) }
        assertEquals("huawei-token-999", value)

        val failEx = IllegalStateException("hsms error")
        val badTask = FakePushTask(false, null, failEx)
        try {
            withTimeout(3000) { awaitTaskResult(badTask, FakePushTaskListener::class.java.name) }
            fail("expected exception")
        } catch (e: Throwable) {
            assertTrue(e.toString().contains("hsms error"))
        }
    }

    @Test
    fun parseConversationIdSupportsDirectAndJsonExtras() {
        assertEquals("g:1", parseConversationId(mapOf("cid" to "g:1")))
        assertEquals("s:a:b", parseConversationId(mapOf("conversation_id" to "s:a:b")))
        assertEquals("g:99", parseConversationId(mapOf("payload" to "{\"title\":\"hi\",\"cid\":\"g:99\"}")))
        assertNull(parseConversationId(mapOf("foo" to "bar")))
    }

    @Test
    fun handleNotificationExtrasCallbackAndEdgeCases() {
        var opened: String? = null
        val cid = dispatchConversationTap(mapOf("cid" to "s:alice:bob")) { opened = it }
        assertEquals("s:alice:bob", cid)
        assertEquals("s:alice:bob", opened)

        opened = null
        val cid2 = dispatchConversationTap(mapOf("payload" to "{\"cid\":\"g:88\"}")) { opened = it }
        assertEquals("g:88", cid2)
        assertEquals("g:88", opened)

        opened = null
        assertNull(dispatchConversationTap(mapOf("other" to "x")) { opened = it })
        assertNull(opened)
    }
}
