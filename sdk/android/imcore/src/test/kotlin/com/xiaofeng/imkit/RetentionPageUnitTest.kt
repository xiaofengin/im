package com.xiaofeng.imkit

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class RetentionPageUnitTest {
    @Test
    fun messagePageDecodesExpiredFlag() {
        // field 2 (has_more) varint 0 -> 0x10,0x00；field 3 (start_seq) 50 -> 0x18,0x32；field 4 (expired) true -> 0x20,0x01
        val bytes = byteArrayOf(0x10, 0x00, 0x18, 0x32, 0x20, 0x01)
        val page = IMMessagePage.fromBytes(bytes)
        assertTrue(page.expired)
        assertFalse(page.hasMore)
        assertEquals(50L, page.startSeq)
    }
}
