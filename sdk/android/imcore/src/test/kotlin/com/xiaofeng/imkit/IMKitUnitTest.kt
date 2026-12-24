package com.xiaofeng.imkit

import api.Callback
import api.Listener
import java.util.Base64
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.asCoroutineDispatcher
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.Assert.*
import org.junit.Test

class IMKitUnitTest {
    private fun b64(s: String): ByteArray = Base64.getDecoder().decode(s)

    private fun hex(s: String): ByteArray =
        ByteArray(s.length / 2) { i -> s.substring(i * 2, i * 2 + 2).toInt(16).toByte() }

    @Test
    fun messageGoldenMatchesGoMarshal() {
        val m = IMMessage.fromBytes(b64(GoldenVectors.msg))
        assertEquals("g:123", m.cid)
        assertEquals(100L, m.seq)
        assertEquals(900000000000000001L, m.msgID)
        assertEquals("cm-uuid-1", m.clientMsgID)
        assertEquals("u100", m.senderUID)
        assertEquals(1, m.type)
        assertEquals(2, m.version)
        assertEquals("你好 IM 🚀", m.text)
    }

    @Test
    fun conversationGroupEventAndPagesMatchGoMarshal() {
        val c = IMConversation.fromBytes(b64(GoldenVectors.conv))
        assertEquals("g:123", c.cid)
        assertEquals("研发群", c.name)
        assertTrue(c.muteAll)
        assertTrue(c.pinned)
        assertEquals(5L, c.unreadCount)
        assertEquals(987654321012345L, c.maxSeq)
        assertEquals("你好 IM 🚀", c.lastMsg?.text)
        assertEquals("研发群", c.displayName)

        val gi = IMGroupInfo.fromBytes(b64(GoldenVectors.gi))
        assertEquals(500L, gi.maxMembers)
        assertEquals(44L, gi.memberVersion)

        val gm = IMGroupMember.fromBytes(b64(GoldenVectors.gm))
        assertEquals("u100", gm.uid)
        assertEquals(3L, gm.role)
        assertEquals(1700001111000L, gm.mutedUntil)

        val ev = IMEvent.fromBytes(b64(GoldenVectors.event))
        assertEquals(101, ev.type)
        assertEquals("message.new", ev.typeName)
        assertEquals("g:123", ev.cid)
        assertEquals(900000000000000001L, ev.message?.msgID)

        val page = IMConversationPage.fromBytes(b64(GoldenVectors.convList))
        assertEquals(1, page.conversations.size)
        assertEquals("cur:2", page.nextCursor)
        assertEquals(1700000999999L, page.syncTs)

        val mp = IMMessagePage.fromBytes(b64(GoldenVectors.msgPage))
        assertEquals(1, mp.messages.size)
        assertTrue(mp.hasMore)
        assertEquals(50L, mp.startSeq)

        val mmp = IMMembersPage.fromBytes(b64(GoldenVectors.membersPage))
        assertEquals(1, mmp.members.size)
        assertEquals("next-3", mmp.nextCursor)
        assertEquals(44L, mmp.memberVersion)
    }

    @Test
    fun writerMatchesGoBytes() {
        val w = ProtoWriter()
        w.putString(1, "s:a:b")
        w.putVarint(2, 1)
        w.putBytes(3, byteArrayOf(10, 5, 'h'.code.toByte(), 'e'.code.toByte(), 'l'.code.toByte(), 'l'.code.toByte(), 'o'.code.toByte()))
        w.putString(4, "cm1")
        assertArrayEquals(hex(GoldenVectors.sendReqHex), w.toByteArray())

        val cfg = IMClientConfig(
            listOf("wss://gw1.example.com/ws", "wss://gw2.example.com/ws"),
            apiUrl = "https://api.example.com", heartbeatSec = 25, logLevel = 2
        )
        assertArrayEquals(hex(GoldenVectors.sdkCfgHex), cfg.toProto())

        val packed = ProtoWriter()
        packed.putString(1, "a")
        packed.putPackedUInt64(2, listOf(1, 2, 3))
        packed.putVarint(3, 2)
        assertArrayEquals(hex("0a016112030102031802"), packed.toByteArray())
    }

    private class FakeBridge : CoreBridge() {
        var capturedListener: Listener? = null
        var nextError: Pair<Long, String>? = null
        val lastRequests = mutableListOf<ByteArray>()
        var sendThreadName: String = ""

        override fun setListener(l: Listener) { capturedListener = l }

        override fun sendMessage(req: ByteArray, cb: Callback): String {
            sendThreadName = Thread.currentThread().name
            lastRequests.add(req)
            val err = nextError
            Thread {
                if (err != null) cb.onError(err.first, err.second)
                else cb.onSuccess(Base64.getDecoder().decode(GoldenVectors.sendAck))
            }.start()
            return "cm-uuid-1"
        }
    }

    @Test
    fun coroutineResumeOnMainDispatcherAnd30001ErrorMapping() = runBlocking {
        val fake = FakeBridge()
        val mainExecutor = Executors.newSingleThreadExecutor { r -> Thread(r, "TestMainThread") }
        val mainDispatcher = mainExecutor.asCoroutineDispatcher()
        val poster = MainPoster { action -> mainExecutor.execute(action) }
        val client = IMClient(fake, poster, mainDispatcher)

        try {
            val result = client.sendText("g:123", "hello")
            assertEquals(100L, result.seq)
            assertEquals("cm-uuid-1", result.clientMsgID)
            assertTrue("bridge 调用应在 mainDispatcher 线程执行，实际 " + fake.sendThreadName, fake.sendThreadName.startsWith("TestMainThread"))

            fake.nextError = Pair(30001L, "会话不存在")
            try {
                client.sendText("s:x:y", "should fail")
                fail("expected IMException 30001")
            } catch (e: IMException) {
                assertEquals(30001, e.code)
                assertTrue(e.isConversationNotFound)
            }
        } finally {
            mainExecutor.shutdownNow()
        }
    }

    @Test
    fun flowsEmitViaMainPosterFromGoCallbackThread() = runBlocking {
        val fake = FakeBridge()
        val posterExecutor = Executors.newSingleThreadExecutor { r -> Thread(r, "MainPosterThread") }
        val executedThreadNames = java.util.Collections.synchronizedList(mutableListOf<String>())
        val poster = MainPoster { action ->
            posterExecutor.execute {
                executedThreadNames.add(Thread.currentThread().name)
                action()
            }
        }
        val client = IMClient(fake, poster, Dispatchers.Unconfined)

        val gotEvent = CompletableDeferred<IMEvent>()
        val job = launch(start = CoroutineStart.UNDISPATCHED) {
            gotEvent.complete(client.events.first())
        }
        val cbThread = Thread {
            fake.capturedListener?.onEvent("EVENT_MESSAGE_NEW", b64(GoldenVectors.event))
        }
        cbThread.start()
        cbThread.join()
        assertTrue("mainPoster 未执行回调", executedThreadNames.isNotEmpty())

        val ev = withTimeout(3000) { gotEvent.await() }
        assertEquals("message.new", ev.typeName)
        assertEquals("g:123", ev.cid)
        assertTrue(executedThreadNames.contains("MainPosterThread"))
        job.cancel()
        posterExecutor.shutdownNow()
        Unit
    }
}
