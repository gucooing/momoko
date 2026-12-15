package jsonrpc

import (
	"bufio"
	"context"
	"io"
	"testing"
	"time"
)

// 对端回完最后一条应答立刻退出（stdout 关闭）：调用要拿到应答，而不是「连接已关闭」。
func TestReplyBeforePeerExit(t *testing.T) {
	for range 50 {
		toPeerR, toPeerW := io.Pipe()
		fromPeerR, fromPeerW := io.Pipe()
		conn := NewConn(fromPeerR, toPeerW, nil)
		go func() {
			line, _ := bufio.NewReader(toPeerR).ReadBytes('\n')
			msg := Parse(line)
			_, _ = fromPeerW.Write([]byte(`{"jsonrpc":"2.0","id":` + string(msg.ID) + `,"result":{"ok":true}}` + "\n"))
			_ = fromPeerW.Close()
		}()
		var out struct{ OK bool }
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		err := conn.Call(ctx, "ping", nil, &out)
		cancel()
		if err != nil || !out.OK {
			t.Fatalf("call = %+v, %v", out, err)
		}
		<-conn.Done()
		if err := conn.Call(context.Background(), "ping", nil, nil); err == nil {
			t.Fatal("call after close succeeded")
		}
	}
}

// 超长的应答换成这个调用的错误应答；超长的通知、请求丢掉。
func TestTooLarge(t *testing.T) {
	for head, id := range map[string]string{
		`{"id":2,"result":{"thread":`:                  `2`,
		`{"jsonrpc":"2.0","id":"a\"b","error":{"code"`: `"a\"b"`,
	} {
		m := tooLarge([]byte(head))
		if m == nil || string(m.ID) != id || m.Error == nil {
			t.Fatalf("%s: %+v", head, m)
		}
	}
	for _, head := range []string{`{"method":"item/completed","params":{`, `{"id":3,"method":"x","params":{`} {
		if m := tooLarge([]byte(head)); m != nil {
			t.Fatalf("%s: %+v", head, m)
		}
	}
}
