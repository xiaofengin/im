import Foundation

public struct IMError: Error, LocalizedError, Equatable {
    public let code: Int
    public let message: String

    public init(code: Int, message: String) {
        self.code = code
        self.message = message
    }

    public var errorDescription: String? { message.isEmpty ? "IM 错误 \(code)" : message }

    /// 30001：会话尚未创建，引导 UI 调 createConversation(peerUID:) 后用同一 clientMsgID 重发。
    public var isConversationNotFound: Bool { code == 30001 }
    public var isAccountDisabled: Bool { code == 11003 }
    public var isMuted: Bool { code == 30005 || code == 30006 }
    public var isRateLimited: Bool { code == 10003 }
    public var isAuthError: Bool { (11000..<11100).contains(code) || code == 1003 }
}
