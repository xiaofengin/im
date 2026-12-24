package com.xiaofeng.imkit

class IMException(val code: Int, message: String) : Exception(message) {
    val isConversationNotFound: Boolean get() = code == 30001
    val isAccountDisabled: Boolean get() = code == 11003
    val isMuted: Boolean get() = code == 30005 || code == 30006
    val isRateLimited: Boolean get() = code == 10003
    val isAuthError: Boolean get() = code in 11000..11099 || code == 1003
}
