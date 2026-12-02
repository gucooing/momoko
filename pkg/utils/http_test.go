package utils

import (
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	t.Cleanup(func() { _ = SetTrustedProxies(nil) })
	cases := []struct {
		name    string
		trusted []string
		remote  string
		xff     []string
		realIP  string
		want    string
	}{
		// 不经代理直接连进来：客户端自己填的转发头一律不看
		{name: "direct spoofed xff", remote: "176.123.9.49:5000", xff: []string{"198.18.77.71"}, want: "176.123.9.49"},
		{name: "direct spoofed real ip", remote: "176.123.9.49:5000", realIP: "45.207.196.187", want: "176.123.9.49"},
		// nginx $proxy_add_x_forwarded_for：最左边是客户端伪造的，最右边才是 nginx 追加的真实地址
		{name: "proxy appends real ip", remote: "127.0.0.1:4000", xff: []string{"45.207.196.187, 176.123.9.49"}, want: "176.123.9.49"},
		{name: "spoofed private hop", remote: "172.19.0.2:4000", xff: []string{"10.0.0.1, 176.123.9.49"}, want: "176.123.9.49"},
		{name: "multiple headers", remote: "127.0.0.1:4000", xff: []string{"1.1.1.1", "176.123.9.49"}, want: "176.123.9.49"},
		{name: "proxy chain", remote: "127.0.0.1:4000", xff: []string{"176.123.9.49, 10.0.0.5"}, want: "176.123.9.49"},
		{name: "lan client", remote: "127.0.0.1:4000", xff: []string{"192.168.1.20"}, want: "192.168.1.20"},
		{name: "garbage hop", remote: "127.0.0.1:4000", xff: []string{"evil, 10.0.0.5"}, want: "10.0.0.5"},
		{name: "real ip from proxy", remote: "127.0.0.1:4000", realIP: "176.123.9.49", want: "176.123.9.49"},
		{name: "no headers", remote: "127.0.0.1:4000", want: "127.0.0.1"},
		{name: "ipv6 remote", remote: "[2001:db8::1]:443", xff: []string{"1.2.3.4"}, want: "2001:db8::1"},
		{name: "trust none", trusted: []string{"none"}, remote: "127.0.0.1:4000", xff: []string{"1.2.3.4"}, want: "127.0.0.1"},
		{name: "cdn configured", trusted: []string{"104.16.0.0/13", "127.0.0.1"}, remote: "127.0.0.1:4000", xff: []string{"9.9.9.9, 176.123.9.49, 104.23.122.83"}, want: "176.123.9.49"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := SetTrustedProxies(c.trusted); err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = c.remote
			for _, v := range c.xff {
				r.Header.Add("X-Forwarded-For", v)
			}
			if c.realIP != "" {
				r.Header.Set("X-Real-IP", c.realIP)
			}
			if got := ClientIP(r); got != c.want {
				t.Fatalf("ClientIP = %q, want %q", got, c.want)
			}
		})
	}
}

func TestClientIPTrustedForwarder(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "203.0.113.9:7000" // 主控的公网地址，不在可信代理里
	r.Header.Set("X-Forwarded-For", "176.123.9.49")
	if got := ClientIP(r); got != "203.0.113.9" {
		t.Fatalf("untrusted remote: ClientIP = %q", got)
	}
	r = r.WithContext(WithTrustedForwarder(r.Context()))
	if got := ClientIP(r); got != "176.123.9.49" {
		t.Fatalf("trusted forwarder: ClientIP = %q", got)
	}
}

func TestSetTrustedProxiesRejectsInvalid(t *testing.T) {
	t.Cleanup(func() { _ = SetTrustedProxies(nil) })
	if err := SetTrustedProxies([]string{"not-an-ip"}); err == nil {
		t.Fatal("want error")
	}
}
