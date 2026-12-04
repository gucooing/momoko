package server

import (
	"context"
	"io"
	nethttp "net/http"
	"strings"

	"github.com/go-kratos/kratos/v2/errors"
	"github.com/go-kratos/kratos/v2/middleware"
	"github.com/go-kratos/kratos/v2/middleware/recovery"
	"github.com/go-kratos/kratos/v2/transport"
	"github.com/go-kratos/kratos/v2/transport/http"

	v1 "momoko/api/gen/v1"
	azurpromiliav1 "momoko/api/gen/v1/azurpromilia"
	gakumasv1 "momoko/api/gen/v1/gakumas"
	"momoko/internal/biz"
	"momoko/internal/conf"
	"momoko/internal/service"
	"momoko/pkg/passporttoken"
	"momoko/pkg/response"
	"momoko/pkg/themeasset"
)

// PassportAPIPrefix 用户通行证接口的路径前缀。通行证是独立端口上的独立服务，这个端口上只有通行证自己的接口，
// 所以路由就是普通的 /api/v1/...（管理后台的接口在这里根本不存在）。
const PassportAPIPrefix = "/api/v1/"

// passportCredential 通行证端口上的接口认的凭证。
type passportCredential int

const (
	// passportToken 通行证访问令牌（不在 passportCredentials 表里的接口都认它）
	passportToken passportCredential = iota
	passportPublic
	// passportMerchant 支付商户的请求签名
	passportMerchant
)

// passportCredentials 通行证端口上不认通行证访问令牌的接口。游戏客户端上传错误日志（service.PassportClientLogPath）
// 不经 Kratos 路由，由处理函数自己校验游戏服务端签发的上传票据。
var passportCredentials = map[string]passportCredential{
	v1.OperationPassportServiceGetPassportConfig:        passportPublic,
	v1.OperationPassportServiceSendPassportRegisterCode: passportPublic,
	v1.OperationPassportServicePassportRegister:         passportPublic,
	v1.OperationPassportServiceSendPassportLoginCode:    passportPublic,
	v1.OperationPassportServicePassportLogin:            passportPublic,
	v1.OperationPassportServicePassportLoginMfa:         passportPublic,
	v1.OperationPassportServicePassportRefresh:          passportPublic,
	v1.OperationPassportServiceSendPassportResetCode:    passportPublic,
	v1.OperationPassportServicePassportResetPassword:    passportPublic,
	// 客户端浏览器授权：发起与领取不用登录（授权与拒绝要网页会话）
	v1.OperationPassportServiceStartPassportClientAuth: passportPublic,
	v1.OperationPassportServiceClaimPassportClientAuth: passportPublic,
	// 邀请页按邀请码查询邀请不用登录（接受邀请要登录）
	v1.OperationPassportServiceGetPassportInvite: passportPublic,

	v1.OperationPayMerchantServiceCreateMerchantPayOrder: passportMerchant,
	v1.OperationPayMerchantServiceGetMerchantPayOrder:    passportMerchant,
	v1.OperationPayMerchantServiceCloseMerchantPayOrder:  passportMerchant,
}

// passportAuth 通行证端口的鉴权：按接口在 passportCredentials 里认的凭证校验，认出的玩家或商户放进上下文。
// 管理后台的令牌签名域不同，在这里一律无效。
func passportAuth(passport *biz.PassportUsecase, pay *biz.PayUsecase) middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			tr, ok := transport.FromServerContext(ctx)
			if !ok {
				return nil, biz.ErrPassportUnauthorized
			}
			switch passportCredentials[tr.Operation()] {
			case passportPublic:
				return next(ctx, req)
			case passportMerchant:
				r, ok := http.RequestFromServerContext(ctx)
				if !ok {
					return nil, biz.ErrPayMerchantUnauthorized
				}
				body, err := io.ReadAll(r.Body)
				if err != nil {
					return nil, biz.ErrPayMerchantInvalid
				}
				m, err := pay.AuthenticateMerchant(ctx, r.Header, r.Method, r.URL.RequestURI(), body)
				if err != nil {
					return nil, err
				}
				return next(biz.WithPayMerchant(ctx, m), req)
			}
			token, ok := strings.CutPrefix(tr.RequestHeader().Get("Authorization"), "Bearer ")
			if !ok {
				return nil, biz.ErrPassportUnauthorized
			}
			claims, err := passport.Authenticate(ctx, strings.TrimSpace(token))
			if err != nil {
				return nil, err
			}
			return next(passporttoken.NewContext(ctx, claims), req)
		}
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

// passportSystemErrorCode 通行证内部错误回给前端的代码（前端翻译成「系统出错了」），原始错误只记日志。
const passportSystemErrorCode = "PASSPORT_SYSTEM_ERROR"

// NewPassportServer 创建用户通行证 server（默认 0.0.0.0:22634）；没启用时为 nil，不加进应用。
// 主题资源（背景图 / 字体）和管理后台同一份：通行证套用全站默认主题时从这里取。
func NewPassportServer(c *conf.Passport, passportApi *service.PassportService, gakumasApi *service.GakumasPassportService,
	azurApi *service.AzurPromiliaPassportService, payUserApi *service.PayUserService, payMerchantApi *service.PayMerchantService,
	pay *biz.PayUsecase, themeAssets *themeasset.Manager) *PassportServer {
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
		),
		http.Middleware(
			recovery.Recovery(),
			// 通行证面向玩家：内部错误只回通用代码，原始错误记日志
			response.HideInternalMiddleware(passportSystemErrorCode),
			Middleware(),
			passportAuth(passportApi.Usecase(), pay),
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
	v1.RegisterPayUserServiceHTTPServer(srv, payUserApi)
	v1.RegisterPayMerchantServiceHTTPServer(srv, payMerchantApi)
	passportApi.RegisterClientLogServer(srv)
	return &PassportServer{Server: srv}
}
