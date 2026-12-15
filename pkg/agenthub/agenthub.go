// Package agenthub 把推送分给订阅的连接。每个连接订阅一个主题（会话），另外都收广播（列表变化）。
// 连接收得太慢、缓冲满了就断开它的订阅，由连接那边重新连上、重新读一遍。
package agenthub

import "sync"

// buffer 每个订阅最多攒这么多条没收走的推送。
const buffer = 256

// Hub 一组订阅。
type Hub[T any] struct {
	mu   sync.Mutex
	subs map[*Sub[T]]struct{}
}

// Sub 一个订阅。
type Sub[T any] struct {
	topic  string
	ch     chan T
	closed bool
}

func New[T any]() *Hub[T] { return &Hub[T]{subs: map[*Sub[T]]struct{}{}} }

// Subscribe 订阅 topic（空为只收广播）。
func (h *Hub[T]) Subscribe(topic string) *Sub[T] {
	s := &Sub[T]{topic: topic, ch: make(chan T, buffer)}
	h.mu.Lock()
	h.subs[s] = struct{}{}
	h.mu.Unlock()
	return s
}

// C 推送；订阅被断开时关闭。
func (s *Sub[T]) C() <-chan T { return s.ch }

// Unsubscribe 不再收。
func (h *Hub[T]) Unsubscribe(s *Sub[T]) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.dropLocked(s)
}

func (h *Hub[T]) dropLocked(s *Sub[T]) {
	if s.closed {
		return
	}
	s.closed = true
	delete(h.subs, s)
	close(s.ch)
}

// Publish 推给订阅了 topic 的连接。
func (h *Hub[T]) Publish(topic string, m T) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		if s.topic == topic {
			h.sendLocked(s, m)
		}
	}
}

// Broadcast 推给所有连接。
func (h *Hub[T]) Broadcast(m T) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		h.sendLocked(s, m)
	}
}

func (h *Hub[T]) sendLocked(s *Sub[T], m T) {
	select {
	case s.ch <- m:
	default:
		h.dropLocked(s)
	}
}

// Close 断开所有订阅。
func (h *Hub[T]) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		h.dropLocked(s)
	}
}
