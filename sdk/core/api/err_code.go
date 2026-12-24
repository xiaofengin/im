package api

import (
	"errors"

	"github.com/xiaofeng/im/sdk/core/protocol"
)

// failRPC 在服务端返回业务错误（protocol.RPCError）时透传原始业务错误码（如 30007/10003），
// 非 RPC 错误（网络断开/超时）使用本地回退码（通常为 1001）。
func failRPC(cb Callback, fallback int, err error) {
	var rpcErr *protocol.RPCError
	if errors.As(err, &rpcErr) {
		fail(cb, int(rpcErr.Code), err)
		return
	}
	fail(cb, fallback, err)
}
