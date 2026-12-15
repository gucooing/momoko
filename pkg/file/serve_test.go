package file

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestServeEntryInline(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"page.html": "<script>alert(1)</script>",
		"pic.svg":   `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`,
		"clip.mp4":  "\x00\x00\x00\x18ftypmp42",
		"noext":     "<html><script>alert(1)</script></html>",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	store, err := NewLocalStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, ctype, disposition string
	}{
		{"page.html", "text/html; charset=utf-8", `attachment; filename=page.html`},
		{"pic.svg", "image/svg+xml", `inline; filename=pic.svg`},
		{"clip.mp4", "video/mp4", `inline; filename=clip.mp4`},
		{"noext", "application/octet-stream", `attachment; filename=noext`},
	}
	for _, c := range cases {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/x", nil)
		if err := ServeEntry(context.Background(), store, c.name, true, w, r); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		h := w.Result().Header
		if got := h.Get("Content-Type"); got != c.ctype {
			t.Errorf("%s: Content-Type = %q, want %q", c.name, got, c.ctype)
		}
		if got := h.Get("Content-Disposition"); got != c.disposition {
			t.Errorf("%s: Content-Disposition = %q, want %q", c.name, got, c.disposition)
		}
		if h.Get("Content-Security-Policy") != "sandbox" || h.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: missing sandbox headers: %v", c.name, h)
		}
	}
}
