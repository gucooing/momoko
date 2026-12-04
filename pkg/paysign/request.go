package paysign

import (
	"bytes"
	"context"
	"crypto/rsa"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"momoko/pkg/cache"
)

// Skew 签名时间戳与本机时间允许的偏差；同一随机串在这段时间的两倍内只认一次。
const Skew = 5 * time.Minute

var ErrSignature = errors.New("paysign: signature invalid")

// Verifier 校验带签名的请求：时间戳在允许偏差内、签名能用对方公钥验过、随机串没用过。
type Verifier struct {
	mu     sync.Mutex
	nonces *cache.Cache[string, struct{}]
}

func NewVerifier() *Verifier {
	return &Verifier{
		nonces: cache.New[string, struct{}](2 * Skew),
	}
}

// Verify 认出请求方：key 按请求头里的商户号给出它的公钥。返回商户号。
func (v *Verifier) Verify(h http.Header, method, uri string, body []byte, key func(merchantID string) (*rsa.PublicKey, error)) (string, error) {
	id := strings.TrimSpace(h.Get(HeaderMerchant))
	ts := h.Get(HeaderTimestamp)
	nonce := h.Get(HeaderNonce)
	sig := h.Get(HeaderSignature)
	if id == "" || nonce == "" || len(nonce) > 64 || sig == "" {
		return "", ErrSignature
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return "", ErrSignature
	}
	now := time.Now()
	if d := now.Sub(time.Unix(sec, 0)); d > Skew || d < -Skew {
		return "", ErrSignature
	}
	pub, err := key(id)
	if err != nil {
		return "", err
	}
	if Verify(pub, Message(method, uri, ts, nonce, body), sig) != nil {
		return "", ErrSignature
	}
	seen := id + "/" + nonce
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, ok := v.nonces.Get(seen); ok {
		return "", ErrSignature
	}
	v.nonces.Set(seen, struct{}{})
	return id, nil
}

// Post 以 merchantID 的身份用 key 签名并 POST body（JSON）到 target；对方回 2xx 才算送达。
func Post(ctx context.Context, client *http.Client, target, merchantID string, key *rsa.PrivateKey, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return err
	}
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	nonce := uuid.NewString()
	sig, err := Sign(key, Message(http.MethodPost, req.URL.RequestURI(), ts, nonce, body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(HeaderMerchant, merchantID)
	req.Header.Set(HeaderTimestamp, ts)
	req.Header.Set(HeaderNonce, nonce)
	req.Header.Set(HeaderSignature, sig)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	return nil
}
