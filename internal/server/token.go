package server

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-kratos/kratos/v2/errors"
	"github.com/go-kratos/kratos/v2/middleware"
	httpm "github.com/go-kratos/kratos/v2/transport/http"
	"go.einride.tech/aip/fieldbehavior"
	"google.golang.org/protobuf/proto"

	"momoko/internal/biz"
	"momoko/pkg/access"
	"momoko/pkg/auth"
	"momoko/pkg/constant"
	"momoko/pkg/response"
	"momoko/pkg/utils"
)

// Middleware is a middleware that validates the request message with [FieldBehavior](https://google.aip.dev/203)
func Middleware() middleware.Middleware {
	return func(handler middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (reply any, err error) {
			if msg, ok := req.(proto.Message); ok {
				if err := fieldbehavior.ValidateRequiredFields(msg); err != nil {
					return nil, errors.BadRequest("VALIDATOR", err.Error()).WithCause(err)
				}
			}
			return handler(ctx, req)
		}
	}
}

var ErrTokenInvalid = response.Unauthorized("token invalid")

// publicSystemErrorMessage 不用登录的后台接口（登录、注册、发验证码等）出内部错误时回的提示，原始错误只记日志。
const publicSystemErrorMessage = "系统出错了，请稍后再试"

type Authorization struct {
	ar     biz.AuthRepo
	system *biz.SystemUsecase
	agent  *biz.NodeAgentUsecase
	mcpUc  *biz.McpUsecase
}

func NewAuthorization(ar biz.AuthRepo, system *biz.SystemUsecase, agent *biz.NodeAgentUsecase, mcpUc *biz.McpUsecase) *Authorization {
	return &Authorization{
		ar:     ar,
		system: system,
		agent:  agent,
		mcpUc:  mcpUc,
	}
}

// isWebSocketUpgrade 判断请求是否为 WebSocket 握手（Upgrade: websocket）。
// 仅此类请求允许用 query 参数携带 token（浏览器 WS API 无法设置请求头）。
func isWebSocketUpgrade(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
}

// Identify 认出请求的后台账号：带有效的访问令牌时把身份放进上下文，否则原样放行（是否需要登录由接口声明决定）。
// 经节点隧道进入的请求已由节点完成 API Key 鉴权，以 API Key 所属用户的身份继续。
func (a *Authorization) Identify() httpm.FilterFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if principal, ok := biz.NodePrincipalFromContext(r.Context()); ok {
				next.ServeHTTP(w, r.WithContext(auth.NewContext(r.Context(), principal.Auth())))
				return
			}
			if ctx, ok := a.session(r); ok {
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// session 校验访问令牌（kind=access，会话、设备、用户与噪声都匹配）并记录会话活跃。
func (a *Authorization) session(r *http.Request) (context.Context, bool) {
	authorization := r.Header.Get("Authorization")
	if authorization == "" && isWebSocketUpgrade(r) {
		authorization = r.URL.Query().Get("accessToken")
	}
	token, ok := strings.CutPrefix(authorization, "Bearer ")
	if !ok {
		return nil, false
	}
	authInfo, err := auth.ParseToken(token)
	if err != nil || authInfo.Kind != auth.TokenKindAccess {
		return nil, false
	}
	authData, err := a.ar.GetAuth(r.Context(), authInfo.SessionID)
	if err != nil || authData.DeviceID != authInfo.DeviceId || authData.UserID != authInfo.UserID ||
		authData.AccessNoise == "" || authData.AccessNoise != authInfo.Noise {
		return nil, false
	}
	a.ar.TouchSession(r.Context(), authInfo.SessionID, utils.ClientIP(r))
	return auth.NewContext(r.Context(), authInfo), true
}

// Guard 管理端认可的鉴权：登录（后台账号）、权限（角色）与 API Key（MCP）。
func (a *Authorization) Guard() access.Guard {
	return access.Guard{
		Login: func(ctx context.Context, _ *http.Request) (context.Context, error) {
			if _, ok := auth.FromContext(ctx); !ok {
				return nil, ErrTokenInvalid
			}
			return ctx, nil
		},
		Allowed: func(ctx context.Context, permission string) error {
			return a.system.Check(ctx, constant.Permissions(permission))
		},
		APIKey: func(ctx context.Context, r *http.Request) (context.Context, error) {
			token := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
			return a.mcpUc.Authenticate(ctx, token, utils.ClientIP(r))
		},
		PublicError: func(err error) error {
			return response.HideInternal(err, publicSystemErrorMessage)
		},
		Denied: biz.ErrNoPermission,
	}
}
