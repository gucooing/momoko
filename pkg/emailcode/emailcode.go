// Package emailcode 一次性数字验证码：按键（如「用途:邮箱」）保存发出的验证码，限制重发间隔与输错次数。
package emailcode

import (
	"crypto/rand"
	"crypto/subtle"
	"math/big"
	"strings"
	"sync"
	"time"
)

// Policy 验证码规格。
type Policy struct {
	// Length 位数（纯数字）
	Length int
	// TTL 有效期，从发出时算起，期间不因读取而延长
	TTL time.Duration
	// Resend 同一个键两次发出的最短间隔
	Resend time.Duration
	// MaxFails 一个验证码最多输错几次，错满即作废
	MaxFails int
}

type entry struct {
	code    string
	expires time.Time
	fails   int
}

// Store 已发出的验证码。签发、校验都在同一把锁下进行，并发请求不能绕过输错次数。
type Store struct {
	policy Policy

	mu    sync.Mutex
	codes map[string]*entry
	sent  map[string]time.Time
}

// New 按 policy 建一个验证码存储，过期的记录由后台定期清掉。
func New(policy Policy) *Store {
	s := &Store{policy: policy, codes: map[string]*entry{}, sent: map[string]time.Time{}}
	go s.sweep()
	return s
}

// Issue 为 key 生成新验证码，之前发出的作废。距上次发出不足 Resend 时不生成，返回还要等多久。
func (s *Store) Issue(key string) (code string, wait time.Duration, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if at, ok := s.sent[key]; ok {
		if wait := s.policy.Resend - now.Sub(at); wait > 0 {
			return "", wait, nil
		}
	}
	code, err = digits(s.policy.Length)
	if err != nil {
		return "", 0, err
	}
	s.codes[key] = &entry{code: code, expires: now.Add(s.policy.TTL)}
	s.sent[key] = now
	return code, 0, nil
}

// Revoke 作废 key 的验证码并清掉发送记录（没能发出去时调用，可以马上重发）。
func (s *Store) Revoke(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.codes, key)
	delete(s.sent, key)
}

// Verify 校验并消费 key 的验证码：对了作废并返回 true；错了记一次，满 MaxFails 次作废；过期的作废。
func (s *Store) Verify(key, code string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.codes[key]
	if !ok {
		return false
	}
	if !time.Now().Before(e.expires) {
		delete(s.codes, key)
		return false
	}
	if subtle.ConstantTimeCompare([]byte(e.code), []byte(strings.TrimSpace(code))) != 1 {
		e.fails++
		if e.fails >= s.policy.MaxFails {
			delete(s.codes, key)
		}
		return false
	}
	delete(s.codes, key)
	return true
}

func (s *Store) sweep() {
	interval := min(s.policy.TTL, s.policy.Resend, time.Minute)
	if interval <= 0 {
		interval = time.Minute
	}
	for range time.Tick(interval) {
		now := time.Now()
		s.mu.Lock()
		for k, e := range s.codes {
			if !now.Before(e.expires) {
				delete(s.codes, k)
			}
		}
		for k, at := range s.sent {
			if now.Sub(at) >= s.policy.Resend {
				delete(s.sent, k)
			}
		}
		s.mu.Unlock()
	}
}

// digits n 位均匀分布的随机数字。
func digits(n int) (string, error) {
	out := make([]byte, n)
	ten := big.NewInt(10)
	for i := range out {
		d, err := rand.Int(rand.Reader, ten)
		if err != nil {
			return "", err
		}
		out[i] = byte('0' + d.Int64())
	}
	return string(out), nil
}
