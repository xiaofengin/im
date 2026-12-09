// Package auth 负责 JWT 的签发与校验（ES256 / ECDSA P-256）。
//
// # 为什么用 ES256 而不是 HS256
//
// HS256 用同一个密钥签名和验签：网关持有密钥就能伪造任意用户的 token。
// 网关是无状态、水平扩容、跑在最外层的组件，它一旦被攻破就是全站账号沦陷。
// ES256 用私钥签名、公钥验签，网关只拿到公钥，泄露也无法伪造 token。
//
// # 密钥轮换
//
// token 生命周期（默认 24h）内要换密钥，不能让所有用户掉线。做法是：
//
//  1. 生成新密钥对，配置里 private_key 指向新私钥，旧公钥加进 public_keys；
//  2. 私钥自动派生 kid（公钥 SHA-256 缩略），写进 JWT 头；
//  3. 验签时按 kid 选公钥，因此在轮换期内新旧 token 都能验过；
//  4. 等旧 token 全部过期（≥ access_ttl），从 public_keys 删掉旧公钥。
//
// 支持同时保留多把验签公钥，所以一次可以从多把旧密钥平滑过渡。
//
// # token 里放什么
//
//	uid      用户 ID
//	tv       token_version，与 users.token_version 比对，+1 即让旧 token 全失效
//	role     user / admin
//	iss/iat/exp/nbf
//
// 不放 device_id：它在 AUTH 帧里由客户端上传，放进去反而会绑定死设备，
// 用户换设备就要重新登录。设备绑定由网关的「同类端数量」策略处理，见 PLAN D8。
package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	"github.com/xiaofeng/im/server/pkg/errs"
)

// Role 是 token 的权限等级，见 PLAN「权限简化为 admin / user」。
type Role string

const (
	// RoleUser 是普通用户。业务规则校验（是否群成员等）另行处理。
	RoleUser Role = "user"
	// RoleAdmin 是管理员，可执行 8xx 管理命令、对所有人删除消息、解散任意群。
	RoleAdmin Role = "admin"
)

// signingMethod 是唯一允许的签名算法。硬编码而不是从 token 头读取，
// 是防算法混淆攻击（alg=none / HS256 用公钥当密钥）的关键。
var signingMethod = jwt.SigningMethodES256

// Options 是签验器的配置。
type Options struct {
	Issuer     string        // iss 声明，也是校验时的期望值
	TTL        time.Duration // token 有效期，默认 24h
	PrivateKey string        // 私钥 PEM 文件路径（ES256）
	PublicKey  string        // 当前私钥对应的公钥 PEM 文件路径
	PublicKeys []string      // 轮换期额外保留的旧公钥文件路径
	// Now 注入时钟，仅供测试。
	Now func() time.Time
}

// Claims 是校验通过后返回的 token 内容。
type Claims struct {
	jwt.RegisteredClaims
	// UID 是业务方用户 ID。
	UID string `json:"uid"`
	// TokenVersion 对应 users.token_version；服务端比对该值以支持「使所有旧 token 失效」。
	TokenVersion int64 `json:"tv"`
	// Role 是权限等级。
	Role Role `json:"role"`
}

// Keys 是签验器，保存当前签名密钥与所有可验证签名的公钥。并发安全。
type Keys struct {
	issuer string
	ttl    time.Duration
	now    func() time.Time

	mu      sync.RWMutex
	signKey *ecdsa.PrivateKey
	signKID string
	verify  map[string]*ecdsa.PublicKey
}

// New 从 PEM 文件加载密钥。
func New(opts Options) (*Keys, error) {
	if opts.Issuer == "" {
		return nil, errors.New("auth: Issuer 不能为空")
	}
	if opts.TTL <= 0 {
		opts.TTL = 24 * time.Hour
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.PrivateKey == "" || opts.PublicKey == "" {
		return nil, errors.New("auth: 私钥与公钥路径不能为空")
	}

	k := &Keys{
		issuer: opts.Issuer,
		ttl:    opts.TTL,
		now:    opts.Now,
		verify: make(map[string]*ecdsa.PublicKey),
	}

	privPEM, err := os.ReadFile(opts.PrivateKey)
	if err != nil {
		return nil, fmt.Errorf("auth: 读取私钥 %s: %w", opts.PrivateKey, err)
	}
	priv, err := parsePrivateKey(privPEM)
	if err != nil {
		return nil, fmt.Errorf("auth: 解析私钥 %s: %w", opts.PrivateKey, err)
	}

	pubPEM, err := os.ReadFile(opts.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("auth: 读取公钥 %s: %w", opts.PublicKey, err)
	}
	pub, err := parsePublicKey(pubPEM)
	if err != nil {
		return nil, fmt.Errorf("auth: 解析公钥 %s: %w", opts.PublicKey, err)
	}
	// 公钥必须与私钥配对：配错会导致签发的 token 全都验不过，
	// 而且只在真实请求到来时才暴露。
	if !priv.PublicKey.Equal(pub) {
		return nil, fmt.Errorf("auth: 公钥 %s 与私钥不匹配", opts.PublicKey)
	}

	kids := map[string]*ecdsa.PublicKey{kidOf(pub): pub}
	for _, path := range opts.PublicKeys {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("auth: 读取轮换公钥 %s: %w", path, err)
		}
		old, err := parsePublicKey(data)
		if err != nil {
			return nil, fmt.Errorf("auth: 解析轮换公钥 %s: %w", path, err)
		}
		kids[kidOf(old)] = old
	}

	k.signKey = priv
	k.signKID = kidOf(&priv.PublicKey)
	k.verify = kids
	return k, nil
}

// KID 返回当前签名密钥的 kid。
func (k *Keys) KID() string {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return k.signKID
}

// KIDs 返回全部可验签的 kid，用于排查轮换状态。
func (k *Keys) KIDs() []string {
	k.mu.RLock()
	defer k.mu.RUnlock()
	out := make([]string, 0, len(k.verify))
	for id := range k.verify {
		out = append(out, id)
	}
	return out
}

// IssueOptions 是签发选项。
type IssueOptions struct {
	// TokenVersion 来自 users.token_version，0 表示 1（新用户默认）。
	TokenVersion int64
	// Role 为空时按 RoleUser 处理。
	Role Role
	// TTL 为 0 时使用 Options.TTL；REST 签发短期 token 时可覆盖。
	TTL time.Duration
}

// Issue 签发 token，同时返回过期时间。
func (k *Keys) Issue(uid string, opts IssueOptions) (string, time.Time, error) {
	if uid == "" {
		return "", time.Time{}, errors.New("auth: uid 不能为空")
	}
	role := opts.Role
	if role == "" {
		role = RoleUser
	}
	if role != RoleUser && role != RoleAdmin {
		return "", time.Time{}, fmt.Errorf("auth: 未知角色 %q", role)
	}
	tv := opts.TokenVersion
	if tv <= 0 {
		tv = 1
	}
	ttl := opts.TTL
	if ttl <= 0 {
		ttl = k.ttl
	}

	now := k.now()
	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    k.issuer,
			Subject:   uid,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now.Add(-30 * time.Second)), // 容忍客户端时钟略慢
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
		UID:          uid,
		TokenVersion: tv,
		Role:         role,
	}

	k.mu.RLock()
	priv, kid := k.signKey, k.signKID
	k.mu.RUnlock()

	tok := jwt.NewWithClaims(signingMethod, claims)
	tok.Header["kid"] = kid
	signed, err := tok.SignedString(priv)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("auth: 签发 token: %w", err)
	}
	return signed, claims.ExpiresAt.Time, nil
}

// Verify 校验 token 并返回 claims。
//
// 返回的错误是 *errs.Error，码为 11001（无效）或 11002（过期），
// 网关据此选择关闭码 4001。
func (k *Keys) Verify(tokenString string) (*Claims, error) {
	if tokenString == "" {
		return nil, errs.New(commonv1.Code_CODE_TOKEN_INVALID, "token 为空")
	}

	claims := &Claims{}
	_, err := jwt.ParseWithClaims(tokenString, claims,
		func(t *jwt.Token) (any, error) {
			// 只认 ES256；拒绝 none/HS* 等算法，也拒绝 ECDSA 的其他曲线。
			if t.Method.Alg() != signingMethod.Alg() {
				return nil, fmt.Errorf("签名算法 %q 不被接受", t.Method.Alg())
			}
			kid, _ := t.Header["kid"].(string)
			if kid == "" {
				return nil, errors.New("token 缺少 kid")
			}
			k.mu.RLock()
			pub, ok := k.verify[kid]
			k.mu.RUnlock()
			if !ok {
				return nil, fmt.Errorf("未知 kid %q", kid)
			}
			return pub, nil
		},
		jwt.WithValidMethods([]string{signingMethod.Alg()}),
		jwt.WithIssuer(k.issuer),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(k.now),
	)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, errs.Wrap(err, commonv1.Code_CODE_TOKEN_EXPIRED, "")
		}
		return nil, errs.Wrap(err, commonv1.Code_CODE_TOKEN_INVALID, "")
	}

	// RegisteredClaims 已校验 iss/exp/nbf/iat，这里补业务字段的完整性。
	if claims.UID == "" || claims.Subject != claims.UID {
		return nil, errs.New(commonv1.Code_CODE_TOKEN_INVALID, "token 缺少 uid")
	}
	if claims.Role != RoleUser && claims.Role != RoleAdmin {
		return nil, errs.New(commonv1.Code_CODE_TOKEN_INVALID, "token 角色非法")
	}
	return claims, nil
}

// Reload 重新读取密钥文件，用于热更新密钥（不重启进程）。
// 私钥文件变更会导致已签发的 token 仍可用（公钥保持），新 token 用新 kid。
func (k *Keys) Reload(opts Options) error {
	fresh, err := New(Options{
		Issuer:     k.issuer,
		TTL:        k.ttl,
		PrivateKey: opts.PrivateKey,
		PublicKey:  opts.PublicKey,
		PublicKeys: opts.PublicKeys,
		Now:        k.now,
	})
	if err != nil {
		return err
	}
	k.mu.Lock()
	k.signKey, k.signKID, k.verify = fresh.signKey, fresh.signKID, fresh.verify
	k.mu.Unlock()
	return nil
}

// GenerateKey 生成一对新的 ES256 密钥（PEM 编码的私钥和公钥）。
// 供密钥轮换脚本和测试使用。
func GenerateKey() (privPEM, pubPEM []byte, err error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("auth: 生成密钥: %w", err)
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, nil, fmt.Errorf("auth: 编码私钥: %w", err)
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		return nil, nil, fmt.Errorf("auth: 编码公钥: %w", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER}),
		pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}),
		nil
}

// kidOf 由公钥派生稳定的 kid：SHA-256 缩略的前 128 位，base64url 编码。
// 同一把公钥在任何进程、任何时间都得到同一个 kid，因此轮换时可以按 kid 精确匹配。
func kidOf(pub *ecdsa.PublicKey) string {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(der)
	return base64.RawURLEncoding.EncodeToString(sum[:16])
}

func parsePrivateKey(pemBytes []byte) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errors.New("不是有效的 PEM")
	}
	// PKCS#8（openssl genpkey / 本包 GenerateKey）
	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		ec, ok := key.(*ecdsa.PrivateKey)
		if !ok {
			return nil, errors.New("不是 ECDSA 私钥")
		}
		return ec, nil
	}
	// SEC1（openssl ecparam -genkey，scripts/gen-dev-keys.sh 生成的格式）
	key, err := x509.ParseECPrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("无法解析私钥: %w", err)
	}
	return key, nil
}

func parsePublicKey(pemBytes []byte) (*ecdsa.PublicKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errors.New("不是有效的 PEM")
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("无法解析公钥: %w", err)
	}
	ec, ok := pub.(*ecdsa.PublicKey)
	if !ok {
		return nil, errors.New("不是 ECDSA 公钥")
	}
	if ec.Curve != elliptic.P256() {
		return nil, errors.New("只支持 P-256 曲线（ES256）")
	}
	return ec, nil
}
