import Foundation

// 模型与 im.*.v1 proto 字段一一对应（字段号见 api/proto/im/{channel,message,event,user}/v1/*.proto）。

public struct IMMessage: Equatable {
    public let cid: String
    public let seq: UInt64
    public let msgID: UInt64
    public let clientMsgID: String
    public let senderUID: String
    public let type: Int
    public let content: Data
    public let status: Int
    public let version: UInt32
    public let editedAt: Int64
    public let msgIndex: UInt64
    public let createdAt: Int64

    public init(data: Data) {
        var cid = "", clientMsgID = "", senderUID = ""
        var seq: UInt64 = 0, msgID: UInt64 = 0, content = Data(), msgIndex: UInt64 = 0
        var type = 0, status = 0, version: UInt32 = 0
        var editedAt: Int64 = 0, createdAt: Int64 = 0
        var r = ProtoReader(data: data)
        while let f = try? r.next(), !r.isAtEnd || f.number > 0 {
            switch (f.number, f.wireType) {
            case (1, 2): cid = f.bytes.utf8String
            case (2, 0): seq = f.varint
            case (3, 0): msgID = f.varint
            case (4, 2): clientMsgID = f.bytes.utf8String
            case (5, 2): senderUID = f.bytes.utf8String
            case (6, 0): type = Int(f.varint)
            case (7, 2): content = f.bytes
            case (8, 0): status = Int(f.varint)
            case (9, 0): version = UInt32(f.varint)
            case (10, 0): editedAt = Int64(bitPattern: f.varint)
            case (11, 0): msgIndex = f.varint
            case (12, 0): createdAt = Int64(bitPattern: f.varint)
            default: break
            }
            if r.isAtEnd { break }
        }
        self.cid = cid
        self.seq = seq
        self.msgID = msgID
        self.clientMsgID = clientMsgID
        self.senderUID = senderUID
        self.type = type
        self.content = content
        self.status = status
        self.version = version
        self.editedAt = editedAt
        self.msgIndex = msgIndex
        self.createdAt = createdAt
    }

    /// 文本/系统通知的纯文本摘要（便于会话列表与聊天页直接展示）。
    public var text: String? {
        switch type {
        case 1: // MSG_TEXT -> TextContent.text (1)
            return IMTextContent(data: content)?.text
        case 1000: // MSG_SYSTEM -> SystemNoticeContent.text (2)
            var r = ProtoReader(data: content)
            while let f = try? r.next() {
                if f.number == 2 && f.wireType == 2 { return f.bytes.utf8String }
                if r.isAtEnd { break }
            }
            return nil
        default:
            return nil
        }
    }
}

public struct IMTextContent {
    public let text: String
    public init?(data: Data) {
        var text: String?
        var r = ProtoReader(data: data)
        while let f = try? r.next() {
            if f.number == 1 && f.wireType == 2 { text = f.bytes.utf8String }
            if r.isAtEnd { break }
        }
        guard let t = text else { return nil }
        self.text = t
    }
}

public struct IMConversation: Equatable {
    public let cid: String
    public let type: Int
    public let name: String
    public let avatar: String
    public let peerUID: String
    public let status: UInt32
    public let ownerUID: String
    public let memberCount: UInt32
    public let muteAll: Bool
    public let inviteMode: UInt32
    public let notice: String
    public let extra: Data
    public let myRole: UInt32
    public let myMutedUntil: Int64
    public let left: Bool
    public let maxSeq: UInt64
    public let startSeq: UInt64
    public let msgCount: UInt64
    public let readSeq: UInt64
    public let readMsgIndex: UInt64
    public let unreadCount: UInt32
    public let peerReadSeq: UInt64
    public let clearSeq: UInt64
    public let pinned: Bool
    public let pinnedAt: Int64
    public let muted: Bool
    public let lastMsg: IMMessage?
    public let lastMsgAt: Int64

    public var displayName: String { name.isEmpty ? (peerUID.isEmpty ? cid : peerUID) : name }

    public init(data: Data) {
        var cid = "", name = "", avatar = "", peerUID = "", ownerUID = "", notice = ""
        var type = 0, status: UInt32 = 0, memberCount: UInt32 = 0, inviteMode: UInt32 = 0, myRole: UInt32 = 0
        var muteAll = false, left = false, pinned = false, muted = false
        var myMutedUntil: Int64 = 0, pinnedAt: Int64 = 0, lastMsgAt: Int64 = 0
        var maxSeq: UInt64 = 0, startSeq: UInt64 = 0, msgCount: UInt64 = 0, readSeq: UInt64 = 0
        var readMsgIndex: UInt64 = 0, peerReadSeq: UInt64 = 0, clearSeq: UInt64 = 0
        var unreadCount: UInt32 = 0, extra = Data(), lastMsg: IMMessage?
        var r = ProtoReader(data: data)
        while let f = try? r.next() {
            switch (f.number, f.wireType) {
            case (1, 2): cid = f.bytes.utf8String
            case (2, 0): type = Int(f.varint)
            case (3, 2): name = f.bytes.utf8String
            case (4, 2): avatar = f.bytes.utf8String
            case (5, 2): peerUID = f.bytes.utf8String
            case (6, 0): status = UInt32(f.varint)
            case (7, 2): ownerUID = f.bytes.utf8String
            case (8, 0): memberCount = UInt32(f.varint)
            case (9, 0): muteAll = f.varint != 0
            case (10, 0): inviteMode = UInt32(f.varint)
            case (11, 2): notice = f.bytes.utf8String
            case (12, 2): extra = f.bytes
            case (13, 0): myRole = UInt32(f.varint)
            case (14, 0): myMutedUntil = Int64(bitPattern: f.varint)
            case (15, 0): left = f.varint != 0
            case (16, 0): maxSeq = f.varint
            case (17, 0): startSeq = f.varint
            case (18, 0): msgCount = f.varint
            case (19, 0): readSeq = f.varint
            case (20, 0): readMsgIndex = f.varint
            case (21, 0): unreadCount = UInt32(f.varint)
            case (22, 0): peerReadSeq = f.varint
            case (23, 0): clearSeq = f.varint
            case (24, 0): pinned = f.varint != 0
            case (25, 0): pinnedAt = Int64(bitPattern: f.varint)
            case (26, 0): muted = f.varint != 0
            case (27, 2): lastMsg = IMMessage(data: f.bytes)
            case (28, 0): lastMsgAt = Int64(bitPattern: f.varint)
            default: break
            }
            if r.isAtEnd { break }
        }
        self.cid = cid
        self.type = type
        self.name = name
        self.avatar = avatar
        self.peerUID = peerUID
        self.status = status
        self.ownerUID = ownerUID
        self.memberCount = memberCount
        self.muteAll = muteAll
        self.inviteMode = inviteMode
        self.notice = notice
        self.extra = extra
        self.myRole = myRole
        self.myMutedUntil = myMutedUntil
        self.left = left
        self.maxSeq = maxSeq
        self.startSeq = startSeq
        self.msgCount = msgCount
        self.readSeq = readSeq
        self.readMsgIndex = readMsgIndex
        self.unreadCount = unreadCount
        self.peerReadSeq = peerReadSeq
        self.clearSeq = clearSeq
        self.pinned = pinned
        self.pinnedAt = pinnedAt
        self.muted = muted
        self.lastMsg = lastMsg
        self.lastMsgAt = lastMsgAt
    }
}

public struct IMGroupInfo: Equatable {
    public let cid, name, avatar, notice, ownerUID: String
    public let memberCount, maxMembers, inviteMode, status: UInt32
    public let muteAll: Bool
    public let extra: Data
    public let createdAt: Int64
    public let memberVersion: UInt64

    public init(data: Data) {
        var cid = "", name = "", avatar = "", notice = "", ownerUID = "", extra = Data()
        var memberCount: UInt32 = 0, maxMembers: UInt32 = 0, inviteMode: UInt32 = 0, status: UInt32 = 0
        var muteAll = false, createdAt: Int64 = 0, memberVersion: UInt64 = 0
        var r = ProtoReader(data: data)
        while let f = try? r.next() {
            switch (f.number, f.wireType) {
            case (1, 2): cid = f.bytes.utf8String
            case (2, 2): name = f.bytes.utf8String
            case (3, 2): avatar = f.bytes.utf8String
            case (4, 2): notice = f.bytes.utf8String
            case (5, 2): ownerUID = f.bytes.utf8String
            case (6, 0): memberCount = UInt32(f.varint)
            case (7, 0): maxMembers = UInt32(f.varint)
            case (8, 0): muteAll = f.varint != 0
            case (9, 0): inviteMode = UInt32(f.varint)
            case (10, 0): status = UInt32(f.varint)
            case (11, 2): extra = f.bytes
            case (12, 0): createdAt = Int64(bitPattern: f.varint)
            case (13, 0): memberVersion = f.varint
            default: break
            }
            if r.isAtEnd { break }
        }
        self.cid = cid; self.name = name; self.avatar = avatar; self.notice = notice; self.ownerUID = ownerUID
        self.memberCount = memberCount; self.maxMembers = maxMembers; self.muteAll = muteAll
        self.inviteMode = inviteMode; self.status = status; self.extra = extra
        self.createdAt = createdAt; self.memberVersion = memberVersion
    }
}

public struct IMGroupMember: Equatable {
    public let uid: String
    public let role: UInt32
    public let mutedUntil: Int64
    public let inviterUID: String
    public let joinedAt: Int64

    public init(data: Data) {
        var uid = "", inviterUID = ""
        var role: UInt32 = 0, mutedUntil: Int64 = 0, joinedAt: Int64 = 0
        var r = ProtoReader(data: data)
        while let f = try? r.next() {
            switch (f.number, f.wireType) {
            case (1, 2): uid = f.bytes.utf8String
            case (2, 0): role = UInt32(f.varint)
            case (3, 0): mutedUntil = Int64(bitPattern: f.varint)
            case (4, 2): inviterUID = f.bytes.utf8String
            case (5, 0): joinedAt = Int64(bitPattern: f.varint)
            default: break
            }
            if r.isAtEnd { break }
        }
        self.uid = uid; self.role = role; self.mutedUntil = mutedUntil; self.inviterUID = inviterUID; self.joinedAt = joinedAt
    }
}

public struct IMEvent: Equatable {
    public let type: Int
    public let typeName: String
    public let cid: String
    public let channelSeq: UInt64
    public let userSeq: UInt64
    public let msgIndex: UInt64
    public let operatorUID: String
    public let createdAt: Int64
    public let message: IMMessage?
    public let rawData: Data

    public init(data: Data) {
        rawData = data
        var type = 0, cid = "", operatorUID = ""
        var channelSeq: UInt64 = 0, userSeq: UInt64 = 0, msgIndex: UInt64 = 0
        var createdAt: Int64 = 0, message: IMMessage?
        var r = ProtoReader(data: data)
        while let f = try? r.next() {
            switch (f.number, f.wireType) {
            case (1, 0): type = Int(f.varint)
            case (2, 2): cid = f.bytes.utf8String
            case (3, 0): channelSeq = f.varint
            case (4, 0): userSeq = f.varint
            case (5, 0): msgIndex = f.varint
            case (6, 2): operatorUID = f.bytes.utf8String
            case (7, 0): createdAt = Int64(bitPattern: f.varint)
            case (101, 2): message = IMMessage(data: f.bytes)
            default: break
            }
            if r.isAtEnd { break }
        }
        self.type = type; self.typeName = IMEvent.name(for: type); self.cid = cid
        self.channelSeq = channelSeq; self.userSeq = userSeq; self.msgIndex = msgIndex
        self.operatorUID = operatorUID; self.createdAt = createdAt; self.message = message
    }

    public static func name(for type: Int) -> String {
        switch type {
        case 101: return "message.new"
        case 102: return "message.edited"
        case 103: return "message.recalled"
        case 104: return "message.deleted"
        case 110: return "channel.created"
        case 111: return "channel.updated"
        case 112: return "channel.owner_transferred"
        case 113: return "channel.dismissed"
        case 120: return "member.added"
        case 121: return "member.removed"
        case 122: return "member.updated"
        case 201: return "conversation.read"
        case 202: return "conversation.settings"
        case 203: return "conversation.cleared"
        case 204: return "conversation.left"
        case 205: return "message.hidden"
        case 230: return "user.profile_updated"
        case 301: return "peer.read"
        case 302: return "channel.notify"
        case 303: return "custom.signal"
        default: return "unknown.\(type)"
        }
    }
}

public struct IMConversationPage: Equatable {
    public let conversations: [IMConversation]
    public let nextCursor: String
    public let syncTs: Int64

    public init(data: Data) {
        var items: [IMConversation] = []
        var cursor = "", ts: Int64 = 0
        var r = ProtoReader(data: data)
        while let f = try? r.next() {
            switch (f.number, f.wireType) {
            case (1, 2): items.append(IMConversation(data: f.bytes))
            case (2, 2): cursor = f.bytes.utf8String
            case (3, 0): ts = Int64(bitPattern: f.varint)
            default: break
            }
            if r.isAtEnd { break }
        }
        self.conversations = items; self.nextCursor = cursor; self.syncTs = ts
    }
}

public struct IMMessagePage: Equatable {
    public let messages: [IMMessage]
    public let hasMore: Bool
    public let startSeq: UInt64
    /// 已触及服务端保留边界，更早的消息已过期（UI 提示「更早的消息已过期」）。
    public let expired: Bool

    public init(data: Data) {
        var items: [IMMessage] = []
        var more = false, start: UInt64 = 0, exp = false
        var r = ProtoReader(data: data)
        while let f = try? r.next() {
            switch (f.number, f.wireType) {
            case (1, 2): items.append(IMMessage(data: f.bytes))
            case (2, 0): more = f.varint != 0
            case (3, 0): start = f.varint
            case (4, 0): exp = f.varint != 0
            default: break
            }
            if r.isAtEnd { break }
        }
        self.messages = items; self.hasMore = more; self.startSeq = start; self.expired = exp
    }
}

public struct IMSendResult: Equatable {
    public let cid: String
    public let seq: UInt64
    public let msgID: UInt64
    public let createdAt: Int64
    public let clientMsgID: String

    public init(data: Data) {
        var cid = "", cmID = ""
        var seq: UInt64 = 0, msgID: UInt64 = 0, createdAt: Int64 = 0
        var r = ProtoReader(data: data)
        while let f = try? r.next() {
            switch (f.number, f.wireType) {
            case (1, 2): cid = f.bytes.utf8String
            case (2, 0): seq = f.varint
            case (3, 0): msgID = f.varint
            case (4, 0): createdAt = Int64(bitPattern: f.varint)
            case (5, 2): cmID = f.bytes.utf8String
            default: break
            }
            if r.isAtEnd { break }
        }
        self.cid = cid; self.seq = seq; self.msgID = msgID; self.createdAt = createdAt; self.clientMsgID = cmID
    }
}

public struct IMMembersPage: Equatable {
    public let members: [IMGroupMember]
    public let nextCursor: String
    public let memberVersion: UInt64

    public init(data: Data) {
        var items: [IMGroupMember] = []
        var cursor = "", version: UInt64 = 0
        var r = ProtoReader(data: data)
        while let f = try? r.next() {
            switch (f.number, f.wireType) {
            case (1, 2): items.append(IMGroupMember(data: f.bytes))
            case (2, 2): cursor = f.bytes.utf8String
            case (3, 0): version = f.varint
            default: break
            }
            if r.isAtEnd { break }
        }
        self.members = items; self.nextCursor = cursor; self.memberVersion = version
    }
}

public struct IMAddMembersResult: Equatable {
    public let addedUIDs: [String]
    public let failedUIDs: [String]

    public init(data: Data) {
        var added: [String] = [], failed: [String] = []
        var r = ProtoReader(data: data)
        while let f = try? r.next() {
            switch (f.number, f.wireType) {
            case (1, 2): added.append(f.bytes.utf8String)
            case (2, 2): failed.append(f.bytes.utf8String)
            default: break
            }
            if r.isAtEnd { break }
        }
        self.addedUIDs = added; self.failedUIDs = failed
    }
}

public struct IMReadReceipt: Equatable {
    public let readCount: UInt32
    public let unreadCount: UInt32
    public let readUIDs: [String]

    public init(data: Data) {
        var rc: UInt32 = 0, uc: UInt32 = 0, uids: [String] = []
        var r = ProtoReader(data: data)
        while let f = try? r.next() {
            switch (f.number, f.wireType) {
            case (1, 0): rc = UInt32(f.varint)
            case (2, 0): uc = UInt32(f.varint)
            case (3, 2): uids.append(f.bytes.utf8String)
            default: break
            }
            if r.isAtEnd { break }
        }
        self.readCount = rc; self.unreadCount = uc; self.readUIDs = uids
    }
}

public struct IMUploadResult: Equatable {
    public let objectKey, url, thumbURL, format: String
    public let width, height: UInt32
    public let size: UInt64

    public init(data: Data) {
        var key = "", url = "", thumb = "", format = ""
        var w: UInt32 = 0, h: UInt32 = 0, size: UInt64 = 0
        var r = ProtoReader(data: data)
        while let f = try? r.next() {
            switch (f.number, f.wireType) {
            case (1, 2): key = f.bytes.utf8String
            case (2, 2): url = f.bytes.utf8String
            case (3, 2): thumb = f.bytes.utf8String
            case (4, 0): w = UInt32(f.varint)
            case (5, 0): h = UInt32(f.varint)
            case (6, 0): size = f.varint
            case (7, 2): format = f.bytes.utf8String
            default: break
            }
            if r.isAtEnd { break }
        }
        self.objectKey = key; self.url = url; self.thumbURL = thumb
        self.width = w; self.height = h; self.size = size; self.format = format
    }
}

public struct IMConnectionState: Equatable {
    public let state: Int
    public let reason: Int

    public init(state: Int, reason: Int) {
        self.state = state
        self.reason = reason
    }
}
