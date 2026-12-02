package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"

	"golang.org/x/crypto/bcrypt"
)

// bcryptCost 控制 bcrypt 计算强度（越高越慢、越抗暴力破解）。
const bcryptCost = bcrypt.DefaultCost

// 密码哈希 = bcrypt(base64(HMAC-SHA256(pepper, 密码)))。pepper 从主密钥 auth.secret 派生，
// 只在配置文件里、不在数据库里：光拿到数据库里的哈希，没有配置文件就没法离线猜密码。
// 更换 auth.secret 后所有密码都会失效，需要重设。

// errNoSecret 没配置 auth.secret 时不生成哈希（不能用空密钥做 pepper）。
var errNoSecret = errors.New("auth.secret 未配置，不能生成密码哈希")

// passwordPepperKey 从主密钥派生密码专用的子密钥（HMAC-SHA256 域分离，和 JWT 签名、数据加密的子密钥互相独立）。
func passwordPepperKey() []byte {
	mac := hmac.New(sha256.New, []byte(AuthSecretKey))
	mac.Write([]byte("momoko:password:pepper:v1"))
	return mac.Sum(nil)
}

// peppered 返回 base64(HMAC-SHA256(pepper, 密码))，44 字节，不会碰到 bcrypt 的 72 字节上限。
func peppered(password string) []byte {
	mac := hmac.New(sha256.New, passwordPepperKey())
	mac.Write([]byte(password))
	return []byte(base64.StdEncoding.EncodeToString(mac.Sum(nil)))
}

// HashPassword 生成密码哈希：bcrypt(HMAC(pepper, 密码))。
func HashPassword(password string) (string, error) {
	if AuthSecretKey == "" {
		return "", errNoSecret
	}
	hash, err := bcrypt.GenerateFromPassword(peppered(password), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// VerifyPassword 校验明文口令与存储的哈希是否匹配。
func VerifyPassword(password, stored string) bool {
	if stored == "" || AuthSecretKey == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(stored), peppered(password)) == nil
}
