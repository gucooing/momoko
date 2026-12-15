// Package termws 把浏览器终端的 WebSocket 连接接到一个终端会话上。
// 客户端的文本帧要么是原样写给程序的输入，要么是 {"type":"resize","cols":N,"rows":N} 尺寸帧；
// 服务端的文本帧是程序输出，总是合法的 UTF-8（被截断的多字节字符留到下一帧）。
package termws

import (
	"encoding/json"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/net/websocket"
)

const pingInterval = 20 * time.Second

// Terminal 能被浏览器接入的终端会话。
type Terminal interface {
	Attach() (replay []byte, live <-chan []byte, detach func(), ok bool)
	Write(p []byte) error
	Resize(cols, rows int) error
}

type resize struct {
	Type string `json:"type"`
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
}

// Serve 先回放 t 最近的输出，再转发实时输出和浏览器的输入，直到任一端结束。
func Serve(conn *websocket.Conn, t Terminal) {
	defer conn.Close()
	replay, live, detach, ok := t.Attach()
	if !ok {
		return
	}
	defer detach()

	var sendMu sync.Mutex
	send := func(text string) error {
		sendMu.Lock()
		defer sendMu.Unlock()
		return websocket.Message.Send(conn, text)
	}
	ping := func() error {
		sendMu.Lock()
		defer sendMu.Unlock()
		kind := conn.PayloadType
		conn.PayloadType = websocket.PingFrame
		defer func() { conn.PayloadType = kind }()
		_, err := conn.Write(nil)
		return err
	}

	closed := make(chan struct{})
	var closeOnce sync.Once
	stop := func() { closeOnce.Do(func() { close(closed); _ = conn.Close() }) }

	go func() {
		defer stop()
		var pending []byte
		flush := func(chunk []byte) bool {
			pending = append(pending, chunk...)
			cut := completeRunes(pending)
			if cut == 0 {
				return true
			}
			if send(strings.ToValidUTF8(string(pending[:cut]), "�")) != nil {
				return false
			}
			pending = append(pending[:0], pending[cut:]...)
			return true
		}
		if !flush(trimLeadingContinuation(replay)) {
			return
		}
		ticker := time.NewTicker(pingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-closed:
				return
			case chunk, ok := <-live:
				if !ok || !flush(chunk) {
					return
				}
			case <-ticker.C:
				if ping() != nil {
					return
				}
			}
		}
	}()

	for {
		var input string
		if err := websocket.Message.Receive(conn, &input); err != nil {
			stop()
			return
		}
		if r, ok := parseResize(input); ok {
			_ = t.Resize(r.Cols, r.Rows)
			continue
		}
		if err := t.Write([]byte(input)); err != nil {
			stop()
			return
		}
	}
}

func parseResize(input string) (resize, bool) {
	if !strings.HasPrefix(input, "{") {
		return resize{}, false
	}
	var r resize
	if json.Unmarshal([]byte(input), &r) != nil || r.Type != "resize" || r.Cols <= 0 || r.Rows <= 0 {
		return resize{}, false
	}
	return r, true
}

// completeRunes b 里到最后一个完整 UTF-8 字符为止的长度。
func completeRunes(b []byte) int {
	n := len(b)
	for i := 1; i < utf8.UTFMax && i <= n; i++ {
		c := b[n-i]
		if c < utf8.RuneSelf {
			return n
		}
		if utf8.RuneStart(c) {
			if utf8.FullRune(b[n-i:]) {
				return n
			}
			return n - i
		}
	}
	return n
}

// trimLeadingContinuation 回放缓冲可能从一个字符的中间开始，去掉开头不完整的字节。
func trimLeadingContinuation(b []byte) []byte {
	i := 0
	for i < len(b) && i < utf8.UTFMax && !utf8.RuneStart(b[i]) {
		i++
	}
	return b[i:]
}
