import Foundation

/// 极简 Protobuf wire 编解码：避免移动端额外引入 SwiftProtobuf 依赖（控制包体），
/// 只处理 IM proto 用到的 wire type（0 varint / 1 fixed64 / 2 length-delimited / 5 fixed32），
/// 未知字段自动跳过，保证前向兼容。
public enum ProtoWireError: Error, Equatable {
    case truncated
    case invalidTag
    case unsupportedWireType(Int)
}

public struct ProtoField {
    public let number: Int
    public let wireType: Int
    public let varint: UInt64
    public let bytes: Data
}

public struct ProtoReader {
    private let buffer: [UInt8]
    private(set) public var index: Int = 0

    public init(data: Data) {
        self.buffer = Array(data)
        self.index = 0
    }

    public var isAtEnd: Bool { index >= buffer.count }

    @discardableResult
    private mutating func readVarint() throws -> UInt64 {
        var value: UInt64 = 0
        var shift: UInt64 = 0
        while true {
            if index >= buffer.count { throw ProtoWireError.truncated }
            let byte = buffer[index]
            index += 1
            if shift >= 64 { throw ProtoWireError.invalidTag }
            value |= UInt64(byte & 0x7F) << shift
            if byte & 0x80 == 0 { return value }
            shift += 7
        }
    }

    public mutating func next() throws -> ProtoField? {
        if isAtEnd { return nil }
        let tag = try readVarint()
        let wireType = Int(tag & 0x07)
        let number = Int(tag >> 3)
        if number == 0 { throw ProtoWireError.invalidTag }
        switch wireType {
        case 0:
            let v = try readVarint()
            return ProtoField(number: number, wireType: wireType, varint: v, bytes: Data())
        case 2:
            let length = try readVarint()
            guard length <= UInt64(Int.max) else { throw ProtoWireError.truncated }
            let count = Int(length)
            guard count >= 0, index + count <= buffer.count else { throw ProtoWireError.truncated }
            let slice = Data(buffer[index..<(index + count)])
            index += count
            return ProtoField(number: number, wireType: wireType, varint: 0, bytes: slice)
        case 1:
            guard index + 8 <= buffer.count else { throw ProtoWireError.truncated }
            let slice = Data(buffer[index..<(index + 8)])
            index += 8
            return ProtoField(number: number, wireType: wireType, varint: 0, bytes: slice)
        case 5:
            guard index + 4 <= buffer.count else { throw ProtoWireError.truncated }
            let slice = Data(buffer[index..<(index + 4)])
            index += 4
            return ProtoField(number: number, wireType: wireType, varint: 0, bytes: slice)
        default:
            throw ProtoWireError.unsupportedWireType(wireType)
        }
    }
}

public struct ProtoWriter {
    private var buffer: [UInt8] = []

    public init() {}

    public mutating func appendVarint(_ value: UInt64) {
        var v = value
        while v >= 0x80 {
            buffer.append(UInt8((v & 0x7F) | 0x80))
            v >>= 7
        }
        buffer.append(UInt8(v))
    }

    public mutating func putVarint(_ field: Int, _ value: UInt64) {
        appendVarint(UInt64((field << 3) | 0))
        appendVarint(value)
    }

    public mutating func putInt64(_ field: Int, _ value: Int64) {
        putVarint(field, UInt64(bitPattern: value))
    }

    public mutating func putBool(_ field: Int, _ value: Bool) {
        putVarint(field, value ? 1 : 0)
    }

    public mutating func putBytes(_ field: Int, _ data: Data) {
        appendVarint(UInt64((field << 3) | 2))
        appendVarint(UInt64(data.count))
        buffer.append(contentsOf: data)
    }

    public mutating func putString(_ field: Int, _ value: String) {
        putBytes(field, Data(value.utf8))
    }

    /// packed repeated uint64（用于 DeleteMsgReq.seq 等）
    public mutating func putPackedUInt64(_ field: Int, _ values: [UInt64]) {
        guard !values.isEmpty else { return }
        var sub = ProtoWriter()
        for v in values { sub.appendVarint(v) }
        putBytes(field, sub.data)
    }

    public var data: Data { Data(buffer) }
}

extension Data {
    var utf8String: String { String(decoding: self, as: UTF8.self) }
}
