package termsession

import (
	"io"
	"sync"
	"testing"
	"time"
)

// fakeProgram 输出由测试写入，结束时 Read 返回 EOF。
type fakeProgram struct {
	out    *io.PipeReader
	feed   *io.PipeWriter
	done   chan struct{}
	once   sync.Once
	mu     sync.Mutex
	input  []byte
	closed bool
}

func newFake() *fakeProgram {
	r, w := io.Pipe()
	return &fakeProgram{out: r, feed: w, done: make(chan struct{})}
}

func (f *fakeProgram) Read(p []byte) (int, error) { return f.out.Read(p) }
func (f *fakeProgram) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.input = append(f.input, p...)
	return len(p), nil
}
func (f *fakeProgram) Resize(int, int) error  { return nil }
func (f *fakeProgram) Done() <-chan struct{} { return f.done }
func (f *fakeProgram) Close() {
	f.once.Do(func() {
		f.mu.Lock()
		f.closed = true
		f.mu.Unlock()
		_ = f.feed.Close()
		close(f.done)
	})
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestReplayAndLive(t *testing.T) {
	m := New[string](8, time.Hour)
	p := newFake()
	s := m.Start("shell", p)
	_, _ = p.feed.Write([]byte("hello world"))
	waitFor(t, func() bool { s.mu.Lock(); defer s.mu.Unlock(); return len(s.output.data) == 8 })

	replay, live, detach, ok := s.Attach()
	if !ok || string(replay) != "lo world" {
		t.Fatalf("replay = %q, ok = %v", replay, ok)
	}
	_, _ = p.feed.Write([]byte("!"))
	if got := <-live; string(got) != "!" {
		t.Fatalf("live = %q", got)
	}
	detach()
	if _, open := <-live; open {
		t.Fatal("live channel stays open after detach")
	}
	if err := s.Write([]byte("ls\n")); err != nil || string(p.input) != "ls\n" {
		t.Fatalf("input = %q, err = %v", p.input, err)
	}
}

func TestIdleTimeoutEndsUnattachedSession(t *testing.T) {
	m := New[string](64, 30*time.Millisecond)
	p := newFake()
	s := m.Start("shell", p)
	_, _, detach, ok := s.Attach()
	if !ok {
		t.Fatal("attach failed")
	}
	time.Sleep(80 * time.Millisecond)
	if _, found := m.Get(s.ID); !found {
		t.Fatal("attached session ended")
	}
	detach()
	waitFor(t, func() bool { _, found := m.Get(s.ID); return !found })
	if !p.closed {
		t.Fatal("program not closed")
	}
}

func TestSetIdleRearmsWaitingSessions(t *testing.T) {
	m := New[string](64, time.Hour)
	s := m.Start("shell", newFake())
	m.SetIdle(20 * time.Millisecond)
	waitFor(t, func() bool { _, found := m.Get(s.ID); return !found })
}

func TestProgramExitRemovesSession(t *testing.T) {
	m := New[string](64, time.Hour)
	p := newFake()
	s := m.Start("shell", p)
	_, live, _, _ := s.Attach()
	p.Close()
	waitFor(t, func() bool { return len(m.List()) == 0 })
	if _, open := <-live; open {
		t.Fatal("live channel stays open after exit")
	}
	if _, _, _, ok := s.Attach(); ok {
		t.Fatal("attached to an ended session")
	}
}

func TestSlowViewerIsDropped(t *testing.T) {
	m := New[string](1<<20, time.Hour)
	p := newFake()
	s := m.Start("shell", p)
	_, live, _, _ := s.Attach()
	for range viewerBacklog + 1 {
		_, _ = p.feed.Write([]byte("x"))
	}
	waitFor(t, func() bool { s.mu.Lock(); defer s.mu.Unlock(); return len(s.viewers) == 0 })
	n := 0
	for range live {
		n++
	}
	if n != viewerBacklog {
		t.Fatalf("got %d chunks before drop", n)
	}
}
