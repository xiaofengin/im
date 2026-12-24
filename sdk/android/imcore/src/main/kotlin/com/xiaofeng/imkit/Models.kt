package com.xiaofeng.imkit

data class IMTextContent(val text: String) {
    companion object {
        fun fromBytes(data: ByteArray): IMTextContent? {
            val r = ProtoReader(data)
            var text: String? = null
            while (true) {
                val f = r.nextOrNull() ?: break
                if (f.number == 1 && f.wireType == 2) text = f.string()
            }
            return text?.let { IMTextContent(it) }
        }
    }
}

data class IMMessage(
    val cid: String,
    val seq: Long,
    val msgID: Long,
    val clientMsgID: String,
    val senderUID: String,
    val type: Int,
    val content: ByteArray,
    val status: Int,
    val version: Int,
    val editedAt: Long,
    val msgIndex: Long,
    val createdAt: Long,
) {
    val text: String?
        get() = when (type) {
            1 -> IMTextContent.fromBytes(content)?.text
            1000 -> {
                val r = ProtoReader(content)
                var t: String? = null
                while (true) {
                    val f = r.nextOrNull() ?: break
                    if (f.number == 2 && f.wireType == 2) t = f.string()
                }
                t
            }
            else -> null
        }

    companion object {
        fun fromBytes(data: ByteArray): IMMessage {
            var cid = ""; var seq = 0L; var msgID = 0L; var cmID = ""; var sender = ""
            var type = 0; var content = ByteArray(0); var status = 0; var version = 0
            var editedAt = 0L; var msgIndex = 0L; var createdAt = 0L
            val r = ProtoReader(data)
            while (true) {
                val f = r.nextOrNull() ?: break
                when (f.number) {
                    1 -> if (f.wireType == 2) cid = f.string()
                    2 -> if (f.wireType == 0) seq = f.varint
                    3 -> if (f.wireType == 0) msgID = f.varint
                    4 -> if (f.wireType == 2) cmID = f.string()
                    5 -> if (f.wireType == 2) sender = f.string()
                    6 -> if (f.wireType == 0) type = f.varint.toInt()
                    7 -> if (f.wireType == 2) content = f.bytes
                    8 -> if (f.wireType == 0) status = f.varint.toInt()
                    9 -> if (f.wireType == 0) version = f.varint.toInt()
                    10 -> if (f.wireType == 0) editedAt = f.varint
                    11 -> if (f.wireType == 0) msgIndex = f.varint
                    12 -> if (f.wireType == 0) createdAt = f.varint
                }
            }
            return IMMessage(cid, seq, msgID, cmID, sender, type, content, status, version, editedAt, msgIndex, createdAt)
        }
    }

    override fun equals(other: Any?): Boolean =
        other is IMMessage && cid == other.cid && seq == other.seq && msgID == other.msgID &&
            clientMsgID == other.clientMsgID && senderUID == other.senderUID && type == other.type &&
            content.contentEquals(other.content) && status == other.status && version == other.version

    override fun hashCode(): Int = cid.hashCode() * 31 + seq.hashCode()
}

data class IMConversation(
    val cid: String, val type: Int, val name: String, val avatar: String, val peerUID: String,
    val status: Long, val ownerUID: String, val memberCount: Long, val muteAll: Boolean,
    val inviteMode: Long, val notice: String, val extra: ByteArray, val myRole: Long,
    val myMutedUntil: Long, val left: Boolean, val maxSeq: Long, val startSeq: Long,
    val msgCount: Long, val readSeq: Long, val readMsgIndex: Long, val unreadCount: Long,
    val peerReadSeq: Long, val clearSeq: Long, val pinned: Boolean, val pinnedAt: Long,
    val muted: Boolean, val lastMsg: IMMessage?, val lastMsgAt: Long,
) {
    val displayName: String get() = name.ifEmpty { peerUID.ifEmpty { cid } }

    companion object {
        fun fromBytes(data: ByteArray): IMConversation {
            var cid = ""; var type = 0; var name = ""; var avatar = ""; var peerUID = ""
            var status = 0L; var ownerUID = ""; var memberCount = 0L; var muteAll = false
            var inviteMode = 0L; var notice = ""; var extra = ByteArray(0); var myRole = 0L
            var myMutedUntil = 0L; var left = false; var maxSeq = 0L; var startSeq = 0L
            var msgCount = 0L; var readSeq = 0L; var readMsgIndex = 0L; var unreadCount = 0L
            var peerReadSeq = 0L; var clearSeq = 0L; var pinned = false; var pinnedAt = 0L
            var muted = false; var lastMsg: IMMessage? = null; var lastMsgAt = 0L
            val r = ProtoReader(data)
            while (true) {
                val f = r.nextOrNull() ?: break
                when (f.number) {
                    1 -> cid = f.string(); 2 -> type = f.varint.toInt(); 3 -> name = f.string()
                    4 -> avatar = f.string(); 5 -> peerUID = f.string(); 6 -> status = f.varint
                    7 -> ownerUID = f.string(); 8 -> memberCount = f.varint
                    9 -> muteAll = f.varint != 0L; 10 -> inviteMode = f.varint
                    11 -> notice = f.string(); 12 -> extra = f.bytes; 13 -> myRole = f.varint
                    14 -> myMutedUntil = f.varint; 15 -> left = f.varint != 0L
                    16 -> maxSeq = f.varint; 17 -> startSeq = f.varint; 18 -> msgCount = f.varint
                    19 -> readSeq = f.varint; 20 -> readMsgIndex = f.varint
                    21 -> unreadCount = f.varint; 22 -> peerReadSeq = f.varint; 23 -> clearSeq = f.varint
                    24 -> pinned = f.varint != 0L; 25 -> pinnedAt = f.varint; 26 -> muted = f.varint != 0L
                    27 -> lastMsg = IMMessage.fromBytes(f.bytes); 28 -> lastMsgAt = f.varint
                }
            }
            return IMConversation(
                cid, type, name, avatar, peerUID, status, ownerUID, memberCount, muteAll, inviteMode,
                notice, extra, myRole, myMutedUntil, left, maxSeq, startSeq, msgCount, readSeq,
                readMsgIndex, unreadCount, peerReadSeq, clearSeq, pinned, pinnedAt, muted, lastMsg, lastMsgAt
            )
        }
    }
}

data class IMGroupInfo(
    val cid: String, val name: String, val avatar: String, val notice: String, val ownerUID: String,
    val memberCount: Long, val maxMembers: Long, val muteAll: Boolean, val inviteMode: Long,
    val status: Long, val extra: ByteArray, val createdAt: Long, val memberVersion: Long,
) {
    companion object {
        fun fromBytes(data: ByteArray): IMGroupInfo {
            var cid = ""; var name = ""; var avatar = ""; var notice = ""; var owner = ""
            var mc = 0L; var maxM = 0L; var muteAll = false; var invite = 0L; var status = 0L
            var extra = ByteArray(0); var created = 0L; var ver = 0L
            val r = ProtoReader(data)
            while (true) {
                val f = r.nextOrNull() ?: break
                when (f.number) {
                    1 -> cid = f.string(); 2 -> name = f.string(); 3 -> avatar = f.string()
                    4 -> notice = f.string(); 5 -> owner = f.string(); 6 -> mc = f.varint
                    7 -> maxM = f.varint; 8 -> muteAll = f.varint != 0L; 9 -> invite = f.varint
                    10 -> status = f.varint; 11 -> extra = f.bytes; 12 -> created = f.varint
                    13 -> ver = f.varint
                }
            }
            return IMGroupInfo(cid, name, avatar, notice, owner, mc, maxM, muteAll, invite, status, extra, created, ver)
        }
    }
}

data class IMGroupMember(
    val uid: String, val role: Long, val mutedUntil: Long, val inviterUID: String, val joinedAt: Long,
) {
    companion object {
        fun fromBytes(data: ByteArray): IMGroupMember {
            var uid = ""; var role = 0L; var muted = 0L; var inviter = ""; var joined = 0L
            val r = ProtoReader(data)
            while (true) {
                val f = r.nextOrNull() ?: break
                when (f.number) {
                    1 -> uid = f.string(); 2 -> role = f.varint; 3 -> muted = f.varint
                    4 -> inviter = f.string(); 5 -> joined = f.varint
                }
            }
            return IMGroupMember(uid, role, muted, inviter, joined)
        }
    }
}

data class IMEvent(
    val type: Int, val typeName: String, val cid: String, val channelSeq: Long, val userSeq: Long,
    val msgIndex: Long, val operatorUID: String, val createdAt: Long, val message: IMMessage?, val rawData: ByteArray,
) {
    companion object {
        fun fromBytes(data: ByteArray): IMEvent {
            var type = 0; var cid = ""; var chSeq = 0L; var userSeq = 0L; var msgIdx = 0L
            var operator = ""; var created = 0L; var msg: IMMessage? = null
            val r = ProtoReader(data)
            while (true) {
                val f = r.nextOrNull() ?: break
                when (f.number) {
                    1 -> type = f.varint.toInt(); 2 -> cid = f.string(); 3 -> chSeq = f.varint
                    4 -> userSeq = f.varint; 5 -> msgIdx = f.varint; 6 -> operator = f.string()
                    7 -> created = f.varint; 101 -> msg = IMMessage.fromBytes(f.bytes)
                }
            }
            return IMEvent(type, nameFor(type), cid, chSeq, userSeq, msgIdx, operator, created, msg, data)
        }

        fun nameFor(type: Int): String = when (type) {
            101 -> "message.new"; 102 -> "message.edited"; 103 -> "message.recalled"; 104 -> "message.deleted"
            110 -> "channel.created"; 111 -> "channel.updated"; 112 -> "channel.owner_transferred"; 113 -> "channel.dismissed"
            120 -> "member.added"; 121 -> "member.removed"; 122 -> "member.updated"
            201 -> "conversation.read"; 202 -> "conversation.settings"; 203 -> "conversation.cleared"
            204 -> "conversation.left"; 205 -> "message.hidden"; 230 -> "user.profile_updated"
            301 -> "peer.read"; 302 -> "channel.notify"; 303 -> "custom.signal"
            else -> "unknown.$type"
        }
    }
}

data class IMConversationPage(val conversations: List<IMConversation>, val nextCursor: String, val syncTs: Long) {
    companion object {
        fun fromBytes(data: ByteArray): IMConversationPage {
            val items = mutableListOf<IMConversation>()
            var cursor = ""; var ts = 0L
            val r = ProtoReader(data)
            while (true) {
                val f = r.nextOrNull() ?: break
                when (f.number) { 1 -> items.add(IMConversation.fromBytes(f.bytes)); 2 -> cursor = f.string(); 3 -> ts = f.varint }
            }
            return IMConversationPage(items, cursor, ts)
        }
    }
}

data class IMMessagePage(val messages: List<IMMessage>, val hasMore: Boolean, val startSeq: Long, val expired: Boolean = false) {
    companion object {
        fun fromBytes(data: ByteArray): IMMessagePage {
            val items = mutableListOf<IMMessage>()
            var more = false; var start = 0L; var expired = false
            val r = ProtoReader(data)
            while (true) {
                val f = r.nextOrNull() ?: break
                when (f.number) { 1 -> items.add(IMMessage.fromBytes(f.bytes)); 2 -> more = f.varint != 0L; 3 -> start = f.varint; 4 -> expired = f.varint != 0L }
            }
            return IMMessagePage(items, more, start, expired)
        }
    }
}

data class IMSendResult(val cid: String, val seq: Long, val msgID: Long, val createdAt: Long, val clientMsgID: String) {
    companion object {
        fun fromBytes(data: ByteArray): IMSendResult {
            var cid = ""; var seq = 0L; var id = 0L; var at = 0L; var cm = ""
            val r = ProtoReader(data)
            while (true) {
                val f = r.nextOrNull() ?: break
                when (f.number) { 1 -> cid = f.string(); 2 -> seq = f.varint; 3 -> id = f.varint; 4 -> at = f.varint; 5 -> cm = f.string() }
            }
            return IMSendResult(cid, seq, id, at, cm)
        }
    }
}

data class IMMembersPage(val members: List<IMGroupMember>, val nextCursor: String, val memberVersion: Long) {
    companion object {
        fun fromBytes(data: ByteArray): IMMembersPage {
            val items = mutableListOf<IMGroupMember>()
            var cursor = ""; var ver = 0L
            val r = ProtoReader(data)
            while (true) {
                val f = r.nextOrNull() ?: break
                when (f.number) { 1 -> items.add(IMGroupMember.fromBytes(f.bytes)); 2 -> cursor = f.string(); 3 -> ver = f.varint }
            }
            return IMMembersPage(items, cursor, ver)
        }
    }
}

data class IMAddMembersResult(val addedUIDs: List<String>, val failedUIDs: List<String>) {
    companion object {
        fun fromBytes(data: ByteArray): IMAddMembersResult {
            val added = mutableListOf<String>(); val failed = mutableListOf<String>()
            val r = ProtoReader(data)
            while (true) {
                val f = r.nextOrNull() ?: break
                when (f.number) { 1 -> added.add(f.string()); 2 -> failed.add(f.string()) }
            }
            return IMAddMembersResult(added, failed)
        }
    }
}

data class IMReadReceipt(val readCount: Long, val unreadCount: Long, val readUIDs: List<String>) {
    companion object {
        fun fromBytes(data: ByteArray): IMReadReceipt {
            var rc = 0L; var uc = 0L; val uids = mutableListOf<String>()
            val r = ProtoReader(data)
            while (true) {
                val f = r.nextOrNull() ?: break
                when (f.number) { 1 -> rc = f.varint; 2 -> uc = f.varint; 3 -> uids.add(f.string()) }
            }
            return IMReadReceipt(rc, uc, uids)
        }
    }
}

data class IMUploadResult(
    val objectKey: String, val url: String, val thumbURL: String, val format: String,
    val width: Long, val height: Long, val size: Long,
) {
    companion object {
        fun fromBytes(data: ByteArray): IMUploadResult {
            var key = ""; var url = ""; var thumb = ""; var fmt = ""; var w = 0L; var h = 0L; var s = 0L
            val r = ProtoReader(data)
            while (true) {
                val f = r.nextOrNull() ?: break
                when (f.number) {
                    1 -> key = f.string(); 2 -> url = f.string(); 3 -> thumb = f.string()
                    4 -> w = f.varint; 5 -> h = f.varint; 6 -> s = f.varint; 7 -> fmt = f.string()
                }
            }
            return IMUploadResult(key, url, thumb, fmt, w, h, s)
        }
    }
}

data class IMConnectionState(val state: Int, val reason: Int)
