package com.xiaofeng.imkit

import java.io.ByteArrayOutputStream

class ProtoException(message: String) : Exception(message)

/** 轻量 Protobuf wire 解析，支持 0/1/2/5 类型并跳过未知字段（与 iOS 实现逻辑一致）。 */
data class ProtoField(val number: Int, val wireType: Int, val varint: Long = 0, val bytes: ByteArray = ByteArray(0)) {
    fun string(): String = String(bytes, Charsets.UTF_8)

    override fun equals(other: Any?): Boolean =
        other is ProtoField && number == other.number && wireType == other.wireType &&
            varint == other.varint && bytes.contentEquals(other.bytes)

    override fun hashCode(): Int = (31 * number + wireType)
}

class ProtoReader(private val data: ByteArray) {
    private var pos = 0
    val isAtEnd: Boolean get() = pos >= data.size

    private fun readByte(): Int {
        if (pos >= data.size) throw ProtoException("truncated varint")
        return data[pos++].toInt() and 0xFF
    }

    private fun readVarint(): Long {
        var result = 0L
        var shift = 0
        while (true) {
            val b = readByte()
            if (shift >= 64) throw ProtoException("varint overflow")
            result = result or ((b and 0x7F).toLong() shl shift)
            if (b and 0x80 == 0) return result
            shift += 7
        }
    }

    fun next(): ProtoField? {
        if (isAtEnd) return null
        val tag = readVarint()
        val wireType = (tag and 7L).toInt()
        val number = (tag ushr 3).toInt()
        if (number == 0) throw ProtoException("invalid field number 0")
        return when (wireType) {
            0 -> ProtoField(number, wireType, varint = readVarint())
            2 -> {
                val len = readVarint()
                if (len < 0 || len > Int.MAX_VALUE || pos + len.toInt() > data.size) {
                    throw ProtoException("truncated bytes field")
                }
                val size = len.toInt()
                val slice = data.copyOfRange(pos, pos + size)
                pos += size
                ProtoField(number, wireType, bytes = slice)
            }
            1 -> {
                if (pos + 8 > data.size) throw ProtoException("truncated fixed64")
                val slice = data.copyOfRange(pos, pos + 8)
                pos += 8
                ProtoField(number, wireType, bytes = slice)
            }
            5 -> {
                if (pos + 4 > data.size) throw ProtoException("truncated fixed32")
                val slice = data.copyOfRange(pos, pos + 4)
                pos += 4
                ProtoField(number, wireType, bytes = slice)
            }
            else -> throw ProtoException("unsupported wire type $wireType")
        }
    }

    fun nextOrNull(): ProtoField? = if (isAtEnd) null else try {
        next()
    } catch (_: Exception) {
        pos = data.size
        null
    }
}

class ProtoWriter {
    private val out = ByteArrayOutputStream()

    fun appendVarint(value: Long) {
        var v = value
        while (v and 0x7FL.inv() != 0L) {
            out.write(((v and 0x7F) or 0x80).toInt())
            v = v ushr 7
        }
        out.write(v.toInt() and 0xFF)
    }

    fun putVarint(field: Int, value: Long) {
        appendVarint(((field shl 3) or 0).toLong())
        appendVarint(value)
    }

    fun putBool(field: Int, value: Boolean) = putVarint(field, if (value) 1L else 0L)

    fun putBytes(field: Int, value: ByteArray) {
        appendVarint(((field shl 3) or 2).toLong())
        appendVarint(value.size.toLong())
        out.write(value, 0, value.size)
    }

    fun putString(field: Int, value: String) = putBytes(field, value.toByteArray(Charsets.UTF_8))

    fun putPackedUInt64(field: Int, values: List<Long>) {
        if (values.isEmpty()) return
        val sub = ProtoWriter()
        values.forEach { sub.appendVarint(it) }
        putBytes(field, sub.toByteArray())
    }

    fun toByteArray(): ByteArray = out.toByteArray()
}
