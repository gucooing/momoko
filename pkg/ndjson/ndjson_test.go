package ndjson

import (
	"errors"
	"io"
	"strings"
	"testing"
)

// 一行比缓冲长也读完整；最后不带换行的那行也给。
func TestNext(t *testing.T) {
	long := strings.Repeat("x", 200<<10)
	r := NewReader(strings.NewReader("{\"a\":1}\n" + long + "\n{\"b\":2}"))
	for _, want := range []string{`{"a":1}`, long, `{"b":2}`} {
		line, over, err := r.Next()
		if string(line) != want || over || (err != nil && !errors.Is(err, io.EOF)) {
			t.Fatalf("got %d bytes over=%v err=%v", len(line), over, err)
		}
	}
	if _, _, err := r.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("err = %v", err)
	}
}
