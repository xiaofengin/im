package auth_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/pkg/errs"
)

// keyFiles 把一对密钥写到临时文件，返回路径。
func keyFiles(t *testing.T) (privPath, pubPath string) {
	t.Helper()
	priv, pub, err := auth.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	privPath = filepath.Join(dir, "priv.pem")
	pubPath = filepath.Join(dir, "pub.pem")
	if err := os.WriteFile(privPath, priv, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pubPath, pub, 0o644); err != nil {
		t.Fatal(err)
	}
	return privPath, pubPath
}

func newKeys(t *testing.T, opts ...func(*auth.Options)) *auth.Keys {
	t.Helper()
	priv, pub := keyFiles(t)
	o := auth.Options{
		Issuer:     "im-test",
		TTL:        time.Hour,
		PrivateKey: priv,
		PublicKey:  pub,
	}
	for _, fn := range opts {
		fn(&o)
	}
	k, err := auth.New(o)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestIssueAndVerify(t *testing.T) {
	k := newKeys(t)

	token, exp, err := k.Issue("u1001", auth.IssueOptions{TokenVersion: 3, Role: auth.RoleUser})
	if err != nil {
		t.Fatal(err)
	}
	if exp.Before(time.Now()) {
		t.Error("过期时间应在未来")
	}

	claims, err := k.Verify(token)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if claims.UID != "u1001" {
		t.Errorf("uid = %q", claims.UID)
	}
	if claims.TokenVersion != 3 {
		t.Errorf("token_version = %d, want 3", claims.TokenVersion)
	}
	if claims.Role != auth.RoleUser {
		t.Errorf("role = %q", claims.Role)
	}
	if claims.Issuer != "im-test" {
		t.Errorf("iss = %q", claims.Issuer)
	}
}

func TestIssueDefaults(t *testing.T) {
	k := newKeys(t)
	// 未指定 TokenVersion / Role 时按 1 / user 处理。
	token, _, err := k.Issue("u1", auth.IssueOptions{})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := k.Verify(token)
	if err != nil {
		t.Fatal(err)
	}
	if claims.TokenVersion != 1 || claims.Role != auth.RoleUser {
		t.Errorf("默认值 = tv:%d role:%q", claims.TokenVersion, claims.Role)
	}
}

func TestIssueAdmin(t *testing.T) {
	k := newKeys(t)
	token, _, err := k.Issue("admin", auth.IssueOptions{Role: auth.RoleAdmin})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := k.Verify(token)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Role != auth.RoleAdmin {
		t.Errorf("role = %q, want admin", claims.Role)
	}
}

func TestIssueRejectsBadInput(t *testing.T) {
	k := newKeys(t)
	if _, _, err := k.Issue("", auth.IssueOptions{}); err == nil {
		t.Error("空 uid 应报错")
	}
	if _, _, err := k.Issue("u1", auth.IssueOptions{Role: "root"}); err == nil {
		t.Error("未知角色应报错")
	}
}

// 过期 token 返回 11002，网关据此关闭码 4001。
func TestExpiredToken(t *testing.T) {
	now := time.Now()
	priv, pub := keyFiles(t)
	k, err := auth.New(auth.Options{
		Issuer: "im-test", TTL: time.Second,
		PrivateKey: priv, PublicKey: pub,
		Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := k.Issue("u1", auth.IssueOptions{})
	if err != nil {
		t.Fatal(err)
	}

	// 快进 2 小时。
	later := func() time.Time { return now.Add(2 * time.Hour) }
	k2, err := auth.New(auth.Options{
		Issuer: "im-test", TTL: time.Second,
		PrivateKey: priv, PublicKey: pub, Now: later,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = k2.Verify(token)
	if !errs.IsCode(err, commonv1.Code_CODE_TOKEN_EXPIRED) {
		t.Fatalf("err = %v, want CODE_TOKEN_EXPIRED", err)
	}
}

// 篡改内容后签名失效。
func TestTamperedToken(t *testing.T) {
	k := newKeys(t)
	token, _, err := k.Issue("u1", auth.IssueOptions{})
	if err != nil {
		t.Fatal(err)
	}

	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatal("JWT 应有 3 段")
	}
	// 改 payload 的一个字节。
	tampered := parts[0] + "." + parts[1][:len(parts[1])-1] + "A" + "." + parts[2]
	if _, err := k.Verify(tampered); !errs.IsCode(err, commonv1.Code_CODE_TOKEN_INVALID) {
		t.Fatalf("篡改后的 token 应判为无效, got %v", err)
	}
}

// 用另一套密钥签发的 token 必须验不过。
func TestWrongKeyRejected(t *testing.T) {
	issuer := newKeys(t)
	verifier := newKeys(t)

	token, _, err := issuer.Issue("u1", auth.IssueOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifier.Verify(token); !errs.IsCode(err, commonv1.Code_CODE_TOKEN_INVALID) {
		t.Fatalf("异密钥 token 应无效, got %v", err)
	}
}

// 拒绝 alg=none：算法混淆攻击的典型手法。
func TestRejectNoneAlgorithm(t *testing.T) {
	k := newKeys(t)
	claims := auth.Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "im-test",
			Subject:   "u1",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
		UID:          "u1",
		TokenVersion: 1,
		Role:         auth.RoleUser,
	}
	// 用 none 算法伪造。
	none := jwt.NewWithClaims(jwt.SigningMethodNone, claims)
	none.Header["kid"] = k.KID()
	unsigned, err := none.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := k.Verify(unsigned); err == nil {
		t.Fatal("alg=none 的 token 必须被拒绝")
	}
}

// 缺 kid 或 kid 未知（例如轮换期间旧 token 且旧公钥已移除）都要拒绝。
func TestUnknownKID(t *testing.T) {
	k := newKeys(t)
	token, _, err := k.Issue("u1", auth.IssueOptions{})
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(token, ".")

	// 换掉头部的 kid。
	header := `{"alg":"ES256","typ":"JWT","kid":"deadbeef"}`
	bad := b64([]byte(header)) + "." + parts[1] + "." + parts[2]
	if _, err := k.Verify(bad); !errs.IsCode(err, commonv1.Code_CODE_TOKEN_INVALID) {
		t.Fatalf("未知 kid 应无效, got %v", err)
	}

	noKID := `{"alg":"ES256","typ":"JWT"}`
	bad2 := b64([]byte(noKID)) + "." + parts[1] + "." + parts[2]
	if _, err := k.Verify(bad2); err == nil {
		t.Fatal("缺 kid 应无效")
	}
}

func TestVerifyEmpty(t *testing.T) {
	k := newKeys(t)
	if _, err := k.Verify(""); !errs.IsCode(err, commonv1.Code_CODE_TOKEN_INVALID) {
		t.Fatalf("空 token 应无效, got %v", err)
	}
}

// 密钥轮换：新私钥签发，旧公钥仍在 verify 集合里，旧 token 继续可用。
func TestKeyRotation(t *testing.T) {
	// 第一代密钥。
	oldPriv, oldPub, err := auth.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	oldPrivPath := filepath.Join(dir, "old_priv.pem")
	oldPubPath := filepath.Join(dir, "old_pub.pem")
	writeFile(t, oldPrivPath, oldPriv, 0o600)
	writeFile(t, oldPubPath, oldPub, 0o644)

	first, err := auth.New(auth.Options{
		Issuer: "im-test", TTL: time.Hour,
		PrivateKey: oldPrivPath, PublicKey: oldPubPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	oldToken, _, err := first.Issue("u1", auth.IssueOptions{})
	if err != nil {
		t.Fatal(err)
	}

	// 生成第二代密钥，旧公钥保留在 public_keys 中。
	newPriv, newPub, err := auth.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	newPrivPath := filepath.Join(dir, "new_priv.pem")
	newPubPath := filepath.Join(dir, "new_pub.pem")
	writeFile(t, newPrivPath, newPriv, 0o600)
	writeFile(t, newPubPath, newPub, 0o644)

	second, err := auth.New(auth.Options{
		Issuer: "im-test", TTL: time.Hour,
		PrivateKey: newPrivPath, PublicKey: newPubPath,
		PublicKeys: []string{oldPubPath},
	})
	if err != nil {
		t.Fatal(err)
	}

	// 新 token 用新 kid。
	if second.KID() == first.KID() {
		t.Fatal("轮换后 kid 应变化")
	}
	if got := len(second.KIDs()); got != 2 {
		t.Errorf("可验签 kid 数 = %d, want 2", got)
	}
	// 轮换期内旧 token 仍可用。
	if _, err := second.Verify(oldToken); err != nil {
		t.Fatalf("轮换期内旧 token 应仍有效: %v", err)
	}
	// 新签发 token 带新 kid。
	newToken, _, err := second.Issue("u2", auth.IssueOptions{})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := second.Verify(newToken)
	if err != nil {
		t.Fatal(err)
	}
	if claims.UID != "u2" {
		t.Errorf("uid = %q", claims.UID)
	}
}

// Reload 在不重启进程的情况下切换到新密钥。
func TestReload(t *testing.T) {
	dir := t.TempDir()
	priv1, pub1, _ := auth.GenerateKey()
	p1 := filepath.Join(dir, "p.pem")
	q1 := filepath.Join(dir, "q.pem")
	writeFile(t, p1, priv1, 0o600)
	writeFile(t, q1, pub1, 0o644)

	k, err := auth.New(auth.Options{Issuer: "im", TTL: time.Hour, PrivateKey: p1, PublicKey: q1})
	if err != nil {
		t.Fatal(err)
	}
	oldKID := k.KID()
	oldToken, _, _ := k.Issue("u1", auth.IssueOptions{})

	// 原地替换密钥文件内容（模拟密钥管理系统下发）。
	priv2, pub2, _ := auth.GenerateKey()
	writeFile(t, p1, priv2, 0o600)
	writeFile(t, q1, pub2, 0o644)
	// 旧公钥作为轮换公钥保存在另一个路径。
	oldPubPath := filepath.Join(dir, "old_pub.pem")
	writeFile(t, oldPubPath, pub1, 0o644)

	if err := k.Reload(auth.Options{PrivateKey: p1, PublicKey: q1, PublicKeys: []string{oldPubPath}}); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if k.KID() == oldKID {
		t.Fatal("Reload 后 kid 应变化")
	}
	if _, err := k.Verify(oldToken); err != nil {
		t.Fatalf("Reload 后旧 token 应仍有效: %v", err)
	}
	newToken, _, _ := k.Issue("u2", auth.IssueOptions{})
	if _, err := k.Verify(newToken); err != nil {
		t.Fatalf("Reload 后新 token 应有效: %v", err)
	}
}

// 公钥与私钥不匹配必须在启动期就失败。
func TestMismatchedKeyPair(t *testing.T) {
	dir := t.TempDir()
	privA, _, _ := auth.GenerateKey()
	_, pubB, _ := auth.GenerateKey()
	p := filepath.Join(dir, "a.pem")
	q := filepath.Join(dir, "b.pem")
	writeFile(t, p, privA, 0o600)
	writeFile(t, q, pubB, 0o644)

	if _, err := auth.New(auth.Options{Issuer: "im", PrivateKey: p, PublicKey: q}); err == nil {
		t.Fatal("公钥不匹配应报错")
	}
}

func TestNewValidation(t *testing.T) {
	priv, pub := keyFiles(t)
	cases := []struct {
		name string
		opts auth.Options
	}{
		{"缺 issuer", auth.Options{PrivateKey: priv, PublicKey: pub}},
		{"缺私钥路径", auth.Options{Issuer: "im", PublicKey: pub}},
		{"缺公钥路径", auth.Options{Issuer: "im", PrivateKey: priv}},
	}
	for _, tc := range cases {
		if _, err := auth.New(tc.opts); err == nil {
			t.Errorf("%s 应报错", tc.name)
		}
	}

	// 文件不存在。
	if _, err := auth.New(auth.Options{Issuer: "im", PrivateKey: "/nope/p.pem", PublicKey: pub}); err == nil {
		t.Error("私钥不存在应报错")
	}
}

// scripts/gen-dev-keys.sh 用 SEC1 格式生成私钥，必须能解析。
func TestParseSEC1PrivateKey(t *testing.T) {
	// openssl ecparam -genkey 输出的是 SEC1（EC PRIVATE KEY）。
	ecKey := generateSEC1(t)
	dir := t.TempDir()
	p := filepath.Join(dir, "p.pem")
	q := filepath.Join(dir, "q.pem")
	writeFile(t, p, ecKey.priv, 0o600)
	writeFile(t, q, ecKey.pub, 0o644)

	k, err := auth.New(auth.Options{Issuer: "im", TTL: time.Hour, PrivateKey: p, PublicKey: q})
	if err != nil {
		t.Fatalf("SEC1 私钥应可解析: %v", err)
	}
	if _, _, err := k.Issue("u1", auth.IssueOptions{}); err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, path string, data []byte, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, data, mode); err != nil {
		t.Fatal(err)
	}
}

// 返回的错误必须能追溯到 pkg/errs 的错误码，网关据此决定关闭码。
func TestErrorCodes(t *testing.T) {
	k := newKeys(t)
	_, err := k.Verify("not-a-jwt")
	if !errors.Is(err, errs.ErrTokenInvalid) {
		t.Errorf("err = %v, want ErrTokenInvalid", err)
	}
	if got := errs.From(err).Code(); got != commonv1.Code_CODE_TOKEN_INVALID {
		t.Errorf("code = %v", got)
	}
	if st := errs.ToStatus(err); st.Message() == "" {
		t.Error("status 应有面向客户端的文案")
	}
}

// b64 做 base64url 无填充编码，用于手工拼 JWT 头。
func b64(b []byte) string { return base64RawURL(b) }

// sec1Key 是 SEC1 格式的密钥对（openssl ecparam -genkey 的输出格式）。
type sec1Key struct{ priv, pub []byte }

func generateSEC1(t *testing.T) sec1Key {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	privDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return sec1Key{
		priv: pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: privDER}),
		pub:  pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}),
	}
}

func base64RawURL(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

// 签发时覆盖 TTL（REST 可为某些场景签发短期 token）。
func TestIssueCustomTTL(t *testing.T) {
	k := newKeys(t)
	_, exp, err := k.Issue("u1", auth.IssueOptions{TTL: 5 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Until(exp); d > 6*time.Minute || d < 4*time.Minute {
		t.Errorf("过期时间距现在 %v, want ≈5m", d)
	}
}

// 签名正确但业务字段缺失/矛盾，也要判为无效。
func TestVerifyRejectsBadClaims(t *testing.T) {
	priv, pub := keyFiles(t)
	k, err := auth.New(auth.Options{Issuer: "im-test", TTL: time.Hour, PrivateKey: priv, PublicKey: pub})
	if err != nil {
		t.Fatal(err)
	}
	privKey, err := os.ReadFile(priv)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := parseTestPrivateKey(privKey)
	if err != nil {
		t.Fatal(err)
	}

	sign := func(c auth.Claims) string {
		tok := jwt.NewWithClaims(jwt.SigningMethodES256, c)
		tok.Header["kid"] = k.KID()
		s, err := tok.SignedString(parsed)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	base := auth.Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "im-test",
			Subject:   "u1",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
		UID:          "u1",
		TokenVersion: 1,
		Role:         auth.RoleUser,
	}

	noUID := base
	noUID.UID = ""
	if _, err := k.Verify(sign(noUID)); !errs.IsCode(err, commonv1.Code_CODE_TOKEN_INVALID) {
		t.Errorf("缺 uid 应无效, got %v", err)
	}

	mismatch := base
	mismatch.Subject = "u2"
	if _, err := k.Verify(sign(mismatch)); !errs.IsCode(err, commonv1.Code_CODE_TOKEN_INVALID) {
		t.Errorf("sub 与 uid 不一致应无效, got %v", err)
	}

	badRole := base
	badRole.Role = "root"
	if _, err := k.Verify(sign(badRole)); !errs.IsCode(err, commonv1.Code_CODE_TOKEN_INVALID) {
		t.Errorf("非法角色应无效, got %v", err)
	}

	// 缺过期时间的 token 也必须拒绝（防止永不失效的 token）。
	noExp := base
	noExp.ExpiresAt = nil
	if _, err := k.Verify(sign(noExp)); err == nil {
		t.Error("缺 exp 的 token 应被拒绝")
	}
}

// 各种非法密钥文件要在启动期给出明确错误。
func TestKeyParsingErrors(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) string {
		p := filepath.Join(dir, name)
		writeFile(t, p, []byte(data), 0o644)
		return p
	}

	badPEM := write("bad.pem", "not a pem file\n")
	pubOK := write("pubok.pem", string(mustPub(t)))
	privOK := write("privok.pem", string(mustPriv(t)))

	// 私钥不是 PEM。
	if _, err := auth.New(auth.Options{Issuer: "im", PrivateKey: badPEM, PublicKey: pubOK}); err == nil {
		t.Error("非法私钥 PEM 应报错")
	}
	// 公钥不是 PEM。
	if _, err := auth.New(auth.Options{Issuer: "im", PrivateKey: privOK, PublicKey: badPEM}); err == nil {
		t.Error("非法公钥 PEM 应报错")
	}

	// RSA 密钥应被拒绝。
	rsaPriv, rsaPub := mustRSA(t)
	rsaPrivPath := write("rsa_priv.pem", string(rsaPriv))
	rsaPubPath := write("rsa_pub.pem", string(rsaPub))
	if _, err := auth.New(auth.Options{Issuer: "im", PrivateKey: rsaPrivPath, PublicKey: rsaPubPath}); err == nil {
		t.Error("RSA 私钥应报错")
	}

	// P-384 公钥应被拒绝（只支持 ES256）。
	p384Priv, p384Pub := mustP384(t)
	p384PrivPath := write("p384_priv.pem", string(p384Priv))
	p384PubPath := write("p384_pub.pem", string(p384Pub))
	if _, err := auth.New(auth.Options{Issuer: "im", PrivateKey: p384PrivPath, PublicKey: p384PubPath}); err == nil {
		t.Error("P-384 应报错")
	}
}

// 轮换公钥路径不存在时启动失败，而不是静默丢掉旧 token 的验签能力。
func TestMissingRotationKey(t *testing.T) {
	priv, pub := keyFiles(t)
	if _, err := auth.New(auth.Options{
		Issuer: "im", PrivateKey: priv, PublicKey: pub,
		PublicKeys: []string{"/nope/old.pem"},
	}); err == nil {
		t.Fatal("轮换公钥不存在应报错")
	}
}

// Reload 使用非法参数时保留原密钥，不影响正在服务的进程。
func TestReloadFailureKeepsOldKeys(t *testing.T) {
	k := newKeys(t)
	kid := k.KID()
	if err := k.Reload(auth.Options{PrivateKey: "/nope.pem", PublicKey: "/nope2.pem"}); err == nil {
		t.Fatal("非法路径应导致 Reload 失败")
	}
	if k.KID() != kid {
		t.Error("Reload 失败后密钥不应改变")
	}
	if _, _, err := k.Issue("u1", auth.IssueOptions{}); err != nil {
		t.Errorf("Reload 失败后签发仍应可用: %v", err)
	}
}

// FromConfig 必须把 config.Duration 正确转成 time.Duration（24h 不能变 24ns）。
func TestFromConfig(t *testing.T) {
	priv, pub := keyFiles(t)
	cfg := config.JWTConfig{
		Issuer:     "im",
		PrivateKey: priv,
		PublicKey:  pub,
		PublicKeys: []string{pub},
		AccessTTL:  config.Duration(24 * time.Hour),
	}
	opts := auth.FromConfig(cfg)
	if opts.TTL != 24*time.Hour {
		t.Errorf("TTL = %v, want 24h", opts.TTL)
	}
	if opts.Issuer != "im" || opts.PrivateKey != priv || len(opts.PublicKeys) != 1 {
		t.Errorf("字段映射错误: %+v", opts)
	}
}
