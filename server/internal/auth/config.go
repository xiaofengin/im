package auth

import (
	"github.com/xiaofeng/im/server/internal/config"
)

// FromConfig 把服务端配置转成签验器选项。
func FromConfig(c config.JWTConfig) Options {
	return Options{
		Issuer:     c.Issuer,
		TTL:        c.AccessTTL.Std(),
		PrivateKey: c.PrivateKey,
		PublicKey:  c.PublicKey,
		PublicKeys: c.PublicKeys,
	}
}
