package auth_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"testing"
)

var errNotPEM = errors.New("not pem")

func mustPriv(t *testing.T) []byte {
	t.Helper()
	priv, _, err := genKeyPair(t, elliptic.P256())
	if err != nil {
		t.Fatal(err)
	}
	return priv
}

func mustPub(t *testing.T) []byte {
	t.Helper()
	_, pub, err := genKeyPair(t, elliptic.P256())
	if err != nil {
		t.Fatal(err)
	}
	return pub
}

func genKeyPair(t *testing.T, curve elliptic.Curve) (privPEM, pubPEM []byte, err error) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(curve, rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, nil, err
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER}),
		pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}), nil
}

func mustP384(t *testing.T) (privPEM, pubPEM []byte) {
	t.Helper()
	priv, pub, err := genKeyPair(t, elliptic.P384())
	if err != nil {
		t.Fatal(err)
	}
	return priv, pub
}

func mustRSA(t *testing.T) (privPEM, pubPEM []byte) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER}),
		pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
}

func parseTestPrivateKey(pemBytes []byte) (any, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errNotPEM
	}
	return x509.ParsePKCS8PrivateKey(block.Bytes)
}
