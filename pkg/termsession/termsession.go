// Package termsession 在内存里持有正在运行的终端程序：浏览器断开后程序继续运行，重新接入时先回放最近的输出。
// 最后一个连接断开后开始计时，超过无连接超时就结束程序；程序自己退出时会话随之移除。
package termsession

import (
	"io"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Program 一个在终端里运行的程序（本机伪终端里的 shell、SSH 会话里的 shell）。
type Program interface {
	// Read 读程序的输出；程序结束后返回错误。
	io.Reader
	// Write 写到程序的输入。
	io.Writer
	Resize(cols, rows int) error
	// Done 程序结束时关闭。
	Done() <-chan struct{}
	// Close 结束程序；可以重复调用。
	Close()
}

// 每个连接最多积压的输出块：浏览器跟不上时断开这个连接，它重新接入时从回放补上。
const viewerBacklog = 256

// Manager 保存正在运行的会话。M 是调用方给每个会话附带的信息。
type Manager[M any] struct {
	keep int

	mu       sync.Mutex
	idle     time.Duration
	sessions map[string]*Session[M]
}

// New keep 是每个会话为回放保留的输出字节数，idle 是无连接超时。
func New[M any](keep int, idle time.Duration) *Manager[M] {
	return &Manager[M]{keep: keep, idle: idle, sessions: map[string]*Session[M]{}}
}

// Session 一个正在运行的终端程序。
type Session[M any] struct {
	ID      string
	Meta    M
	Created time.Time

	manager *Manager[M]
	program Program

	mu      sync.Mutex
	timer   *time.Timer
	viewers map[chan []byte]struct{}
	output  ring
	ended   bool
}

// Start 登记一个已经启动的程序，并开始转发它的输出。一直没有连接接入时，按无连接超时结束程序。
func (m *Manager[M]) Start(meta M, program Program) *Session[M] {
	s := &Session[M]{
		ID:      uuid.NewString(),
		Meta:    meta,
		Created: time.Now(),
		manager: m,
		program: program,
		viewers: map[chan []byte]struct{}{},
		output:  ring{max: m.keep},
	}
	m.mu.Lock()
	m.sessions[s.ID] = s
	idle := m.idle
	m.mu.Unlock()
	s.mu.Lock()
	s.armLocked(idle)
	s.mu.Unlock()
	go s.pump()
	go func() {
		<-program.Done()
		s.end()
	}()
	return s
}

// List 全部会话，按创建时间排列。
func (m *Manager[M]) List() []*Session[M] {
	m.mu.Lock()
	out := make([]*Session[M], 0, len(m.sessions))
	for _, s := range m.sessions {
		out = append(out, s)
	}
	m.mu.Unlock()
	slices.SortFunc(out, func(a, b *Session[M]) int { return a.Created.Compare(b.Created) })
	return out
}

// Get 一个会话。
func (m *Manager[M]) Get(id string) (*Session[M], bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	return s, ok
}

// SetIdle 改无连接超时；正在计时的会话从现在起按新的时长重新计时。
func (m *Manager[M]) SetIdle(idle time.Duration) {
	m.mu.Lock()
	m.idle = idle
	m.mu.Unlock()
	for _, s := range m.List() {
		s.mu.Lock()
		if s.timer != nil {
			s.timer.Stop()
			s.timer = nil
			s.armLocked(idle)
		}
		s.mu.Unlock()
	}
}

// Shutdown 结束全部会话。
func (m *Manager[M]) Shutdown() {
	for _, s := range m.List() {
		s.Close()
	}
}

func (m *Manager[M]) currentIdle() time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.idle
}

// Close 结束程序并移除会话。
func (s *Session[M]) Close() {
	s.program.Close()
	s.end()
}

// Attach 接入一个连接：返回要先回放的输出、之后的实时输出和断开函数。会话已结束时 ok 为 false。
// 实时输出的通道在连接跟不上或会话结束时关闭。
func (s *Session[M]) Attach() (replay []byte, live <-chan []byte, detach func(), ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return nil, nil, nil, false
	}
	ch := make(chan []byte, viewerBacklog)
	s.viewers[ch] = struct{}{}
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	return s.output.bytes(), ch, func() { s.detach(ch) }, true
}

// Write 写到程序的输入。
func (s *Session[M]) Write(p []byte) error {
	_, err := s.program.Write(p)
	return err
}

// Resize 改终端尺寸。
func (s *Session[M]) Resize(cols, rows int) error { return s.program.Resize(cols, rows) }

func (s *Session[M]) detach(ch chan []byte) {
	idle := s.manager.currentIdle()
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.viewers[ch]; !ok {
		return
	}
	delete(s.viewers, ch)
	close(ch)
	s.armLocked(idle)
}

// armLocked 没有连接时开始计时。
func (s *Session[M]) armLocked(idle time.Duration) {
	if s.ended || len(s.viewers) > 0 || s.timer != nil {
		return
	}
	s.timer = time.AfterFunc(idle, s.Close)
}

// pump 一直读程序的输出：存进回放缓冲，转给接着的连接；跟不上的连接断开。
func (s *Session[M]) pump() {
	buf := make([]byte, 32<<10)
	for {
		n, err := s.program.Read(buf)
		if n > 0 {
			chunk := slices.Clone(buf[:n])
			dropped := false
			s.mu.Lock()
			s.output.write(chunk)
			for ch := range s.viewers {
				select {
				case ch <- chunk:
				default:
					delete(s.viewers, ch)
					close(ch)
					dropped = true
				}
			}
			s.mu.Unlock()
			if dropped {
				idle := s.manager.currentIdle()
				s.mu.Lock()
				s.armLocked(idle)
				s.mu.Unlock()
			}
		}
		if err != nil {
			return
		}
	}
}

func (s *Session[M]) end() {
	s.mu.Lock()
	if s.ended {
		s.mu.Unlock()
		return
	}
	s.ended = true
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	for ch := range s.viewers {
		delete(s.viewers, ch)
		close(ch)
	}
	s.mu.Unlock()
	s.manager.mu.Lock()
	delete(s.manager.sessions, s.ID)
	s.manager.mu.Unlock()
}

// ring 保留最近 max 个字节。
type ring struct {
	max  int
	data []byte
}

func (r *ring) write(p []byte) {
	if len(p) >= r.max {
		r.data = append(r.data[:0], p[len(p)-r.max:]...)
		return
	}
	if over := len(r.data) + len(p) - r.max; over > 0 {
		r.data = append(r.data[:0], r.data[over:]...)
	}
	r.data = append(r.data, p...)
}

func (r *ring) bytes() []byte { return slices.Clone(r.data) }
