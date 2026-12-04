// Package paysign 支付的 RSA 签名（SHA256withRSA，PKCS#1 v1.5）：商户用商户私钥签请求，Momoko 用商户公钥验；
// Momoko 用平台私钥签通知，商户用平台公钥验。密钥以 base64 的 DER（私钥 PKCS#8、公钥 PKIX）单行保存。
package paysign

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"strings"
)

const (
	HeaderMerchant  = "X-Momoko-Merchant"
	HeaderTimestamp = "X-Momoko-Timestamp"
	HeaderNonce     = "X-Momoko-Nonce"
	HeaderSignature = "X-Momoko-Signature"

	keyBits = 2048
)

// GenerateKey 新的密钥对：私钥与公钥。
func GenerateKey() (string, string, error) {
	k, err := rsa.GenerateKey(rand.Reader, keyBits)
	if err != nil {
		return "", "", err
	}
	priv, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return "", "", err
	}
	pub, err := PublicKeyOf(k)
	if err != nil {
		return "", "", err
	}
	return base64.StdEncoding.EncodeToString(priv), pub, nil
}

func PublicKeyOf(k *rsa.PrivateKey) (string, error) {
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(der), nil
}

func ParsePrivateKey(s string) (*rsa.PrivateKey, error) {
	der, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return nil, err
	}
	k, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, err
	}
	r, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("paysign: not an RSA private key")
	}
	return r, nil
}

func ParsePublicKey(s string) (*rsa.PublicKey, error) {
	der, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return nil, err
	}
	k, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, err
	}
	r, ok := k.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("paysign: not an RSA public key")
	}
	return r, nil
}

// Message 签名串：请求方法、请求路径（含查询）、时间戳、随机串、请求体，各占一行。
func Message(method, uri, timestamp, nonce string, body []byte) []byte {
	return []byte(strings.ToUpper(method) + "\n" + uri + "\n" + timestamp + "\n" + nonce + "\n" + string(body) + "\n")
}

func Sign(k *rsa.PrivateKey, msg []byte) (string, error) {
	sum := sha256.Sum256(msg)
	sig, err := rsa.SignPKCS1v15(rand.Reader, k, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sig), nil
}

func Verify(k *rsa.PublicKey, msg []byte, signature string) error {
	sig, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(msg)
	return rsa.VerifyPKCS1v15(k, crypto.SHA256, sum[:], sig)
}
