// Package clientpack 客户端 Hook 包的格式与加密。
//
// Hook 包不压缩，直接按字节存：
//
//	4 字节   魔数 "MHK1"
//	4 字节   头部长度 N（小端无符号）
//	N 字节   头部 JSON：game、platform、client（客户端版本号）、version，以及 files（每个文件的 name 与 size，按存放顺序）
//	其余     各个文件的原始字节，按 files 的顺序首尾相接，长度之和正好是剩下的字节数
//
// 每个版本有自己的随机密钥和 RSA 密钥对：
//   - 整个包用版本密钥加密（AES-256-GCM），发给客户端的是 12 字节 nonce 后接密文（含 GCM 校验）；
//   - 客户端每次启动生成 32 字节会话密钥，用版本的 RSA 公钥加密（RSA-OAEP，SHA-256）后申请版本密钥；
//     回给它的版本密钥用会话密钥加密（AES-256-GCM，附加数据为版本 id），同样是 nonce 后接密文。
package clientpack

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
)

const (
	Magic = "MHK1"

	PlatformWindows = "windows"
	PlatformAndroid = "android"

	// MaxPackage 一个包最大多少字节。
	MaxPackage = 128 << 20
	// MaxFiles 包里最多多少个文件。
	MaxFiles = 256
	// maxHeader 头部最多多少字节。
	maxHeader = 64 << 10

	// KeySize 版本密钥与会话密钥的字节数。
	KeySize   = 32
	nonceSize = 12
	rsaBits   = 2048
)

var (
	ErrFormat     = errors.New("不是 Hook 包")
	ErrDecrypt    = errors.New("解密失败")
	ErrKeyRequest = errors.New("取密钥的请求解不开")

	gamePattern   = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)
	clientPattern = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z._-]{0,31}$`)
)

// Manifest 包的信息。
type Manifest struct {
	Game     string `json:"game"`
	Platform string `json:"platform"`
	// Client 对应的游戏客户端版本（游戏自己的版本号，如 1.1.12）
	Client string `json:"client"`
	// Version 给人看的 Hook 版本号
	Version string `json:"version"`
}

// File 包里的一个文件，Name 用 / 分隔。
type File struct {
	Name string
	Data []byte
}

// header 头部 JSON。
type header struct {
	Manifest
	Files []fileEntry `json:"files"`
}

type fileEntry struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// Check 检查信息的各个字段。
func (m Manifest) Check() error {
	if !gamePattern.MatchString(m.Game) {
		return fmt.Errorf("游戏 ID 不对：%q", m.Game)
	}
	if m.Platform != PlatformWindows && m.Platform != PlatformAndroid {
		return fmt.Errorf("平台只能是 windows 或 android：%q", m.Platform)
	}
	if !clientPattern.MatchString(m.Client) {
		return fmt.Errorf("游戏客户端版本不对：%q", m.Client)
	}
	if v := strings.TrimSpace(m.Version); v == "" || v != m.Version || len(v) > 64 {
		return fmt.Errorf("版本号不对：%q", m.Version)
	}
	return nil
}

// Pack 把信息和文件打成包。
func Pack(m Manifest, files []File) ([]byte, error) {
	if err := m.Check(); err != nil {
		return nil, err
	}
	if len(files) == 0 || len(files) > MaxFiles {
		return nil, fmt.Errorf("文件数要在 1 到 %d 之间", MaxFiles)
	}
	h := header{Manifest: m, Files: make([]fileEntry, 0, len(files))}
	seen := map[string]bool{}
	for _, f := range files {
		if err := checkName(f.Name, seen); err != nil {
			return nil, err
		}
		h.Files = append(h.Files, fileEntry{Name: f.Name, Size: int64(len(f.Data))})
	}
	head, err := json.Marshal(h)
	if err != nil {
		return nil, err
	}
	if len(head) > maxHeader {
		return nil, fmt.Errorf("头部太大：%d 字节", len(head))
	}
	var out bytes.Buffer
	out.WriteString(Magic)
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(head)))
	out.Write(head)
	for _, f := range files {
		out.Write(f.Data)
	}
	if out.Len() > MaxPackage {
		return nil, fmt.Errorf("包有 %d 字节，超过上限 %d", out.Len(), MaxPackage)
	}
	return out.Bytes(), nil
}

// Read 检查包并读出信息。
func Read(data []byte) (Manifest, error) {
	m, _, err := Unpack(data)
	return m, err
}

// Unpack 检查包，回信息和各个文件（按存放顺序；Data 指向 data 里的那一段，不复制）。
func Unpack(data []byte) (Manifest, []File, error) {
	var h header
	if len(data) > MaxPackage {
		return h.Manifest, nil, fmt.Errorf("包超过上限 %d 字节", MaxPackage)
	}
	if len(data) < len(Magic)+4 || string(data[:len(Magic)]) != Magic {
		return h.Manifest, nil, ErrFormat
	}
	n := int64(binary.LittleEndian.Uint32(data[len(Magic):]))
	start := int64(len(Magic) + 4)
	if n == 0 || n > maxHeader || start+n > int64(len(data)) {
		return h.Manifest, nil, fmt.Errorf("%w：头部长度不对", ErrFormat)
	}
	dec := json.NewDecoder(bytes.NewReader(data[start : start+n]))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&h); err != nil {
		return h.Manifest, nil, fmt.Errorf("%w：头部读不出", ErrFormat)
	}
	if err := h.Check(); err != nil {
		return h.Manifest, nil, err
	}
	if len(h.Files) == 0 || len(h.Files) > MaxFiles {
		return h.Manifest, nil, fmt.Errorf("%w：文件数不对", ErrFormat)
	}
	offset := start + n
	seen := map[string]bool{}
	files := make([]File, 0, len(h.Files))
	for _, e := range h.Files {
		if err := checkName(e.Name, seen); err != nil {
			return h.Manifest, nil, err
		}
		if e.Size < 0 || e.Size > int64(len(data))-offset {
			return h.Manifest, nil, fmt.Errorf("%w：%s 的长度不对", ErrFormat, e.Name)
		}
		files = append(files, File{Name: e.Name, Data: data[offset : offset+e.Size]})
		offset += e.Size
	}
	if offset != int64(len(data)) {
		return h.Manifest, nil, fmt.Errorf("%w：文件长度之和与包的大小对不上", ErrFormat)
	}
	return h.Manifest, files, nil
}

// NewKey 一个版本的随机密钥。
func NewKey() ([]byte, error) {
	key := make([]byte, KeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	return key, nil
}

// Seal 用 key 加密整个包：回 nonce 后接密文。
func Seal(key, plain []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, nonceSize, nonceSize+len(plain)+gcm.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plain, nil), nil
}

// Open 用 key 解开 Seal 的结果，回包。
func Open(key, sealed []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(sealed) < nonceSize+gcm.Overhead() {
		return nil, ErrDecrypt
	}
	plain, err := gcm.Open(nil, sealed[:nonceSize], sealed[nonceSize:], nil)
	if err != nil {
		return nil, ErrDecrypt
	}
	return plain, nil
}

// NewKeyPair 一个版本的 RSA 密钥对：私钥（PKCS8 DER 的 base64）与公钥（PKIX DER 的 base64）。
func NewKeyPair() (string, string, error) {
	k, err := rsa.GenerateKey(rand.Reader, rsaBits)
	if err != nil {
		return "", "", err
	}
	priv, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return "", "", err
	}
	pub, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		return "", "", err
	}
	return base64.StdEncoding.EncodeToString(priv), base64.StdEncoding.EncodeToString(pub), nil
}

// NewKeyRequest 客户端做的事：生成会话密钥，用版本公钥加密成取密钥的请求。
func NewKeyRequest(publicKey string) (session, request []byte, err error) {
	der, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil {
		return nil, nil, err
	}
	k, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, nil, err
	}
	pub, ok := k.(*rsa.PublicKey)
	if !ok {
		return nil, nil, errors.New("不是 RSA 公钥")
	}
	if session, err = NewKey(); err != nil {
		return nil, nil, err
	}
	request, err = rsa.EncryptOAEP(sha256.New(), rand.Reader, pub, session, nil)
	return session, request, err
}

// OpenKeyRequest 用版本私钥解开取密钥的请求，回客户端的会话密钥。
func OpenKeyRequest(privateKey string, request []byte) ([]byte, error) {
	der, err := base64.StdEncoding.DecodeString(privateKey)
	if err != nil {
		return nil, err
	}
	k, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, err
	}
	priv, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("不是 RSA 私钥")
	}
	session, err := rsa.DecryptOAEP(sha256.New(), nil, priv, request, nil)
	if err != nil || len(session) != KeySize {
		return nil, ErrKeyRequest
	}
	return session, nil
}

// SealKey 用会话密钥加密版本密钥，附加数据为版本 id：回 nonce 后接密文。
func SealKey(session, key []byte, id string) ([]byte, error) {
	gcm, err := newGCM(session)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, nonceSize, nonceSize+len(key)+gcm.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, key, []byte(id)), nil
}

// OpenKey 客户端做的事：用会话密钥解开 SealKey 的结果，回版本密钥。
func OpenKey(session, sealed []byte, id string) ([]byte, error) {
	gcm, err := newGCM(session)
	if err != nil {
		return nil, err
	}
	if len(sealed) < nonceSize+gcm.Overhead() {
		return nil, ErrDecrypt
	}
	key, err := gcm.Open(nil, sealed[:nonceSize], sealed[nonceSize:], []byte(id))
	if err != nil || len(key) != KeySize {
		return nil, ErrDecrypt
	}
	return key, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("密钥要是 %d 字节", KeySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// checkName 包里的文件名：相对路径、/ 分隔、没有 . 和 ..、没有控制字符和 Windows 文件名里不能用的字符，不分大小写也不重复。
func checkName(name string, seen map[string]bool) error {
	if name == "" || len(name) > 255 || strings.ContainsAny(name, `\:*?"<>|`) || strings.HasPrefix(name, "/") || path.Clean(name) != name {
		return fmt.Errorf("%w：文件名不对：%q", ErrFormat, name)
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("%w：文件名不对：%q", ErrFormat, name)
		}
	}
	for _, part := range strings.Split(name, "/") {
		if part == "." || part == ".." {
			return fmt.Errorf("%w：文件名不对：%q", ErrFormat, name)
		}
	}
	key := strings.ToLower(name)
	if seen[key] {
		return fmt.Errorf("%w：文件重复：%q", ErrFormat, name)
	}
	seen[key] = true
	return nil
}
