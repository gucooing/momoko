package utils

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	httptransport "github.com/go-kratos/kratos/v2/transport/http"
)

// defaultTrustedProxies 不配置 server.http.trusted_proxies 时信任的反向代理：本机和内网地址。
var defaultTrustedProxies = []string{
	"127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "::1/128", "fc00::/7",
}

var trustedProxies atomic.Pointer[[]netip.Prefix]

func init() {
	if err := SetTrustedProxies(nil); err != nil {
		panic(err)
	}
}

// SetTrustedProxies 设置可信反向代理（IP 或 CIDR）。空表示用默认（本机和内网），["none"] 表示一个都不信。
func SetTrustedProxies(list []string) error {
	if len(list) == 0 {
		list = defaultTrustedProxies
	}
	prefixes := make([]netip.Prefix, 0, len(list))
	for _, raw := range list {
		raw = strings.TrimSpace(raw)
		if raw == "" || strings.EqualFold(raw, "none") {
			continue
		}
		if strings.Contains(raw, "/") {
			p, err := netip.ParsePrefix(raw)
			if err != nil {
				return fmt.Errorf("可信代理 %q 不是有效的 IP 或 CIDR", raw)
			}
			prefixes = append(prefixes, p.Masked())
			continue
		}
		addr, err := netip.ParseAddr(raw)
		if err != nil {
			return fmt.Errorf("可信代理 %q 不是有效的 IP 或 CIDR", raw)
		}
		addr = addr.Unmap()
		prefixes = append(prefixes, netip.PrefixFrom(addr, addr.BitLen()))
	}
	trustedProxies.Store(&prefixes)
	return nil
}

func isTrustedProxy(addr netip.Addr) bool {
	addr = addr.Unmap()
	for _, p := range *trustedProxies.Load() {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

type trustedForwarderKey struct{}

// WithTrustedForwarder 标记这条连接上的请求来自可信转发方（比如经节点隧道、已验过签名的主控），
// 它带的 X-Forwarded-For 照单全收，不看连接地址。
func WithTrustedForwarder(ctx context.Context) context.Context {
	return context.WithValue(ctx, trustedForwarderKey{}, true)
}

// parseHostIP 取 "1.2.3.4"、"1.2.3.4:80"、"[::1]:80"、"::1" 里的 IP。
func parseHostIP(raw string) (netip.Addr, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return netip.Addr{}, false
	}
	if addr, err := netip.ParseAddr(raw); err == nil {
		return addr.Unmap(), true
	}
	if host, _, err := net.SplitHostPort(raw); err == nil {
		if addr, err := netip.ParseAddr(host); err == nil {
			return addr.Unmap(), true
		}
	}
	return netip.Addr{}, false
}

// ClientIP 请求的真实来源 IP。只有直接连进来的是可信代理（见 SetTrustedProxies）时才看转发头：
// X-Forwarded-For 从右往左跳过可信代理，取第一个不可信的地址——最左边那些是客户端自己填的，可以随便伪造，
// 只有可信代理追加在右边的才可靠。没有 X-Forwarded-For 时用 X-Real-IP。
// 直接连进来的不是可信代理时，转发头一律不看，用连接地址。
func ClientIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	remote, ok := parseHostIP(r.RemoteAddr)
	trusted, _ := r.Context().Value(trustedForwarderKey{}).(bool)
	if !trusted {
		if !ok {
			return r.RemoteAddr
		}
		if !isTrustedProxy(remote) {
			return remote.String()
		}
	}
	if values := r.Header.Values("X-Forwarded-For"); len(values) > 0 {
		hops := strings.Split(strings.Join(values, ","), ",")
		var nearest netip.Addr
		for i := len(hops) - 1; i >= 0; i-- {
			addr, ok := parseHostIP(hops[i])
			if !ok {
				// 认不出的一跳：再往左的都不可信，停在已经确认的最近一跳
				break
			}
			if !isTrustedProxy(addr) {
				return addr.String()
			}
			nearest = addr
		}
		if nearest.IsValid() {
			return nearest.String()
		}
	} else if addr, ok := parseHostIP(r.Header.Get("X-Real-IP")); ok {
		return addr.String()
	}
	if ok {
		return remote.String()
	}
	return r.RemoteAddr
}

func ClientIPFromContext(ctx context.Context) string {
	httpReq, ok := httptransport.RequestFromServerContext(ctx)
	if !ok {
		return ""
	}
	return ClientIP(httpReq)
}

// NetError 把网络错误换成给人看、不带地址的说法：原始错误里有完整的请求地址，地址里可能带密钥或令牌。
// who 是对方的名字或主机名。调用方自己取消的原样交回 context.Canceled。
func NetError(ctx context.Context, who string, err error) error {
	if errors.Is(ctx.Err(), context.Canceled) {
		return context.Canceled
	}
	// 英文名和中文之间留空格（连不上 GitHub），中文名不留（连不上飞书）。
	name := who
	if who != "" && who[0] < utf8.RuneSelf {
		name = " " + who + " "
	}
	var ne net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()):
		return errors.New(strings.TrimSpace("连接" + name + "超时"))
	case errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF):
		return errors.New(strings.TrimSpace(name + "中途断开了连接"))
	}
	return errors.New(strings.TrimSpace("连不上" + name))
}
