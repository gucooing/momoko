// Package ticket 服务端登记的短期凭证：签发时记下持有人与内容，按 id 取回，到期或撤销后失效。
package ticket

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"
)

type entry[T any] struct {
	owner   string
	value   T
	expires time.Time
}

type pending struct {
	id      string
	expires time.Time
}

// Store 一类凭证；同一 Store 的凭证有效期相同，按签发顺序过期。
type Store[T any] struct {
	ttl   time.Duration
	mu    sync.Mutex
	items map[string]*entry[T]
	queue []pending
}

// New 有效期为 ttl 的凭证表。
func New[T any](ttl time.Duration) *Store[T] {
	return &Store[T]{
		ttl:   ttl,
		items: make(map[string]*entry[T]),
	}
}

// TTL 凭证有效期。
func (s *Store[T]) TTL() time.Duration { return s.ttl }

// Issue 给 owner 签发一张凭证，返回它的 id。
func (s *Store[T]) Issue(owner string, value T) (string, error) {
	return s.IssueUntil(owner, value, time.Now().Add(s.ttl))
}

// IssueUntil 签发一张在 until 之前有效的凭证（不会晚于表的有效期）。
func (s *Store[T]) IssueUntil(owner string, value T, until time.Time) (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	id := base64.RawURLEncoding.EncodeToString(buf)
	now := time.Now()
	if limit := now.Add(s.ttl); until.After(limit) {
		until = limit
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweep(now)
	s.items[id] = &entry[T]{
		owner:   owner,
		value:   value,
		expires: until,
	}
	s.queue = append(s.queue, pending{id: id, expires: now.Add(s.ttl)})
	return id, nil
}

// Get 取回有效的凭证：持有人与内容。
func (s *Store[T]) Get(id string) (string, T, bool) {
	var zero T
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweep(now)
	e, ok := s.items[id]
	if !ok || !now.Before(e.expires) {
		return "", zero, false
	}
	return e.owner, e.value, true
}

// Revoke 作废一张凭证。
func (s *Store[T]) Revoke(id string) {
	s.mu.Lock()
	delete(s.items, id)
	s.mu.Unlock()
}

// sweep 清掉已过期的凭证；队列按签发时间排列，表的有效期固定，所以只看队头。
func (s *Store[T]) sweep(now time.Time) {
	n := 0
	for n < len(s.queue) && !now.Before(s.queue[n].expires) {
		delete(s.items, s.queue[n].id)
		n++
	}
	if n > 0 {
		s.queue = append(s.queue[:0], s.queue[n:]...)
	}
}
