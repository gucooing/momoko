package server

import (
	"context"
	"io"
	nethttp "net/http"
	"strings"

	"github.com/go-kratos/kratos/v2/errors"
	"github.com/go-kratos/kratos/v2/middleware/recovery"
	"github.com/go-kratos/kratos/v2/transport/http"

	v1 "momoko/api/gen/v1"
	azurpromiliav1 "momoko/api/gen/v1/azurpromilia"
	gakumasv1 "momoko/api/gen/v1/gakumas"
	overfieldv1 "momoko/api/gen/v1/overfield"
	"momoko/internal/biz"
	"momoko/internal/conf"
	"momoko/internal/service"
	"momoko/pkg/access"
	"momoko/pkg/gzipbody"
	"momoko/pkg/passporttoken"
	"momoko/pkg/response"
	"momoko/pkg/themeasset"
)

// PassportAPIPrefix 用户通行证接口的路径前缀。通行证是独立端口上的独立服务，这个端口上只有通行证自己的接口，
// 所以路由就是普通的 /api/v1/...（管理后台的接口在这里根本不存在）。
const PassportAPIPrefix = "/api/v1/"

// passportGuard 通行证端口认可的鉴权：通行证登录与支付商户签名；管理后台的令牌签名域不同，在这里一律无效。
func passportGuard(passport *biz.PassportUsecase, pay *biz.PayUsecase) access.Guard {
	return access.Guard{
		Login: func(ctx context.Context, r *nethttp.Request) (context.Context, error) {
			token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok {
				return nil, biz.ErrPassportUnauthorized
			}
			claims, err := passport.Authenticate(ctx, strings.TrimSpace(token))
			if err != nil {
				return nil, err
			}
			return passporttoken.NewContext(ctx, claims), nil
		},
		Merchant: func(ctx context.Context, r *nethttp.Request) (context.Context, error) {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, biz.ErrPayMerchantInvalid
			}
			m, err := pay.AuthenticateMerchant(ctx, r.Header, r.Method, r.URL.RequestURI(), body)
			if err != nil {
				return nil, err
			}
			return biz.WithPayMerchant(ctx, m), nil
		},
		Denied: biz.ErrPassportUnauthorized,
	}
}

// PassportServer 用户通行证（玩家端）独立 HTTP server：只注册玩家路由与它自己的前端产物，
// 管理接口在这个端口上根本不存在。
type PassportServer struct {
	*http.Server
}

// PassportEnabled 用户通行证是否启用（不写时默认启用）。
func PassportEnabled(c *conf.Passport) bool {
	return c == nil || c.Enabled == nil || *c.Enabled
}

// passportMaxBody、passportMaxDecodedBody 通行证接口请求体（压缩时为压缩后）与解压后的大小上限（客户端日志最大）。
const (
	passportMaxBody        = 8 << 20
	passportMaxDecodedBody = 32 << 20
)

// passportSystemErrorCode 通行证内部错误回给前端的代码（前端翻译成「系统出错了」），原始错误只记日志。
const passportSystemErrorCode = "PASSPORT_SYSTEM_ERROR"

// NewPassportServer 创建用户通行证 server（默认 0.0.0.0:22634）；没启用时为 nil，不加进应用。
// 主题资源（背景图 / 字体）和管理后台同一份：通行证套用全站默认主题时从这里取。
func NewPassportServer(c *conf.Passport, passportApi *service.PassportService, gakumasApi *service.GakumasPassportService,
	azurApi *service.AzurPromiliaPassportService, overfieldApi *service.OverfieldPassportService, payUserApi *service.PayUserService, payMerchantApi *service.PayMerchantService,
	clientHookApi *service.ClientHookService, sponsorApi *service.SponsorService, pay *biz.PayUsecase, themeAssets *themeasset.Manager) *PassportServer {
	if !PassportEnabled(c) {
		return nil
	}
	addr := "0.0.0.0:22634"
	if c != nil && c.Addr != "" {
		addr = c.Addr
	}
	opts := []http.ServerOption{
		http.Address(addr),
		http.Filter(
			corsMiddleware(),
			themeAssets.Filter(),     // 主题资源（公开）
			passportDistMiddleware(), // 通行证前端
			gzipbody.Filter(passportMaxBody, passportMaxDecodedBody),
		),
		http.Middleware(
			recovery.Recovery(),
			// 通行证面向玩家：内部错误只回通用代码，原始错误记日志
			response.HideInternalMiddleware(passportSystemErrorCode),
			Middleware(),
			passportGuard(passportApi.Usecase(), pay).Middleware(),
		),
		http.NotFoundHandler(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
			response.WriteError(w, r, errors.NotFound("NOT_FOUND", "Not Found"))
		})),
		http.MethodNotAllowedHandler(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
			response.WriteError(w, r, errors.New(nethttp.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Method Not Allowed"))
		})),
		http.ResponseEncoder(response.ResponseEncoder),
		http.ErrorEncoder(response.ErrorEncoder),
	}
	if c != nil && c.Timeout != nil {
		opts = append(opts, http.Timeout(c.Timeout.AsDuration()))
	}
	srv := http.NewServer(opts...)
	v1.RegisterPassportServiceHTTPServer(srv, passportApi)
	gakumasv1.RegisterGakumasPassportServiceHTTPServer(srv, gakumasApi)
	azurpromiliav1.RegisterAzurPromiliaPassportServiceHTTPServer(srv, azurApi)
	overfieldv1.RegisterOverfieldPassportServiceHTTPServer(srv, overfieldApi)
	v1.RegisterPayUserServiceHTTPServer(srv, payUserApi)
	v1.RegisterPayMerchantServiceHTTPServer(srv, payMerchantApi)
	v1.RegisterClientHookServiceHTTPServer(srv, clientHookApi)
	v1.RegisterSponsorServiceHTTPServer(srv, sponsorApi)
	return &PassportServer{Server: srv}
}
