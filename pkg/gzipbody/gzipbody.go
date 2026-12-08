// Package gzipbody 解压请求体：Content-Encoding 为 gzip 的请求体在进入路由前解压，并限制压缩前后的大小。
package gzipbody

import (
	"compress/gzip"
	"io"
	"net/http"
	"strings"

	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"momoko/pkg/response"
)

var (
	ErrTooLarge    = response.BadRequest("请求内容太大")
	ErrEncoding    = response.BadRequest("不支持的请求压缩方式")
	ErrInvalidGzip = response.BadRequest("请求内容无法解压")
)

// Filter 解压 gzip 请求体：请求体（压缩时为压缩后）最多 maxBody 字节，解压后最多 maxDecoded 字节；
// 其他 Content-Encoding 拒绝。
func Filter(maxBody, maxDecoded int64) khttp.FilterFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength > maxBody {
				response.WriteError(w, r, ErrTooLarge)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, maxBody)
			switch strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Encoding"))) {
			case "", "identity":
			case "gzip":
				zr, err := gzip.NewReader(r.Body)
				if err != nil {
					response.WriteError(w, r, ErrInvalidGzip)
					return
				}
				r.Body = &decoded{Reader: io.LimitReader(zr, maxDecoded+1), gzip: zr, raw: r.Body, limit: maxDecoded}
				r.Header.Del("Content-Encoding")
				r.Header.Del("Content-Length")
				r.ContentLength = -1
			default:
				response.WriteError(w, r, ErrEncoding)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

type decoded struct {
	io.Reader
	gzip  *gzip.Reader
	raw   io.ReadCloser
	limit int64
	read  int64
}

func (d *decoded) Read(p []byte) (int, error) {
	n, err := d.Reader.Read(p)
	d.read += int64(n)
	if d.read > d.limit {
		return n, ErrTooLarge
	}
	return n, err
}

func (d *decoded) Close() error {
	_ = d.gzip.Close()
	return d.raw.Close()
}
