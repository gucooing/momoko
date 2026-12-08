// Package access 按接口自己声明的鉴权执行鉴权。
//
// proto 里的每个 rpc 用方法选项 (momoko.access) 声明鉴权；原始 HTTP 路由由定义它的服务在 Route 里声明。
// Guard 是一个 server 认可的鉴权方式，按声明认出调用者并放进上下文；没有声明或 server 不认可的方式一律拒绝。
package access

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"

	"github.com/go-kratos/kratos/v2/middleware"
	"github.com/go-kratos/kratos/v2/transport"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	momoko "momoko/api/gen/momoko"
	"momoko/pkg/response"
)

// Kind 鉴权方式。
type Kind int

const (
	// Public 不需要登录
	Public Kind = iota + 1
	// Login 需要登录，不需要额外权限
	Login
	// Permission 需要登录且有 Rule.Permission
	Permission
	// Merchant 支付商户的请求签名
	Merchant
	// Node 节点之间的调用
	Node
	// APIKey API Key（MCP）
	APIKey
	// Ticket 服务端签发的短期凭证（下载链接、分享链接），由路由自带的 Identify 认
	Ticket
)

// Rule 一个接口声明的鉴权。
type Rule struct {
	Kind       Kind
	Permission string
	// Ticket 认凭证（Kind 为 Ticket 时）
	Ticket Identify
}

func ForPublic() Rule             { return Rule{Kind: Public} }
func ForLogin() Rule              { return Rule{Kind: Login} }
func ForPermission(p string) Rule { return Rule{Kind: Permission, Permission: p} }
func ForMerchant() Rule           { return Rule{Kind: Merchant} }
func ForNode() Rule               { return Rule{Kind: Node} }
func ForAPIKey() Rule             { return Rule{Kind: APIKey} }

// ForTicket 凭证访问：identify 认出凭证并把它放进上下文，认不出即拒绝。
func ForTicket(identify Identify) Rule { return Rule{Kind: Ticket, Ticket: identify} }

var (
	loadOnce sync.Once
	rules    map[string]Rule
	missing  []string

	routeMu          sync.Mutex
	routePermissions = map[string]bool{}
)

func ruleOf(a *momoko.Access) (Rule, bool) {
	switch r := a.GetRule().(type) {
	case *momoko.Access_Public:
		return ForPublic(), r.Public
	case *momoko.Access_Login:
		return ForLogin(), r.Login
	case *momoko.Access_Permission:
		return ForPermission(r.Permission), r.Permission != ""
	case *momoko.Access_Merchant:
		return ForMerchant(), r.Merchant
	case *momoko.Access_Node:
		return ForNode(), r.Node
	}
	return Rule{}, false
}

func load() {
	rules = map[string]Rule{}
	protoregistry.GlobalFiles.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		services := fd.Services()
		for i := 0; i < services.Len(); i++ {
			s := services.Get(i)
			methods := s.Methods()
			for j := 0; j < methods.Len(); j++ {
				m := methods.Get(j)
				op := "/" + string(s.FullName()) + "/" + string(m.Name())
				a, _ := proto.GetExtension(m.Options(), momoko.E_Access).(*momoko.Access)
				if r, ok := ruleOf(a); ok {
					rules[op] = r
				} else {
					missing = append(missing, op)
				}
			}
		}
		return true
	})
	sort.Strings(missing)
}

// Check 确认包名以 packages 之一开头的 proto 服务里，每个 rpc 都声明了鉴权；server 启动时调用。
func Check(packages ...string) error {
	loadOnce.Do(load)
	var bad []string
	for _, op := range missing {
		for _, p := range packages {
			if strings.HasPrefix(op, "/"+p+".") {
				bad = append(bad, op)
				break
			}
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf("access: rpc without (momoko.access): %s", strings.Join(bad, ", "))
	}
	return nil
}

// Of 操作（Kratos operation，如 /v1.GameServerService/ListGameServers）声明的鉴权。
func Of(operation string) (Rule, bool) {
	loadOnce.Do(load)
	r, ok := rules[operation]
	return r, ok
}

// Permissions 声明过的全部权限码（rpc 与已挂载的原始路由），升序。
func Permissions() []string {
	loadOnce.Do(load)
	set := map[string]bool{}
	for _, r := range rules {
		if r.Kind == Permission {
			set[r.Permission] = true
		}
	}
	routeMu.Lock()
	for p := range routePermissions {
		set[p] = true
	}
	routeMu.Unlock()
	out := make([]string, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// Identify 认出调用者并把它放进上下文。r 是 HTTP 请求（gRPC 调用时为 nil，从 transport 取请求头）。
type Identify func(ctx context.Context, r *http.Request) (context.Context, error)

// Guard 一个 server 认可的鉴权方式；为 nil 的方式这个 server 不认可。
type Guard struct {
	Login    Identify
	Allowed  func(ctx context.Context, permission string) error
	Merchant Identify
	Node     Identify
	APIKey   Identify
	// PublicError 改写公开接口返回的错误（例如不把内部错误回给没登录的人）；nil 原样返回
	PublicError func(error) error
	// Denied 没有声明或这个 server 不认可时回的错误
	Denied error
}

func (g Guard) admit(ctx context.Context, r *http.Request, rule Rule) (context.Context, error) {
	identify := map[Kind]Identify{
		Login:      g.Login,
		Permission: g.Login,
		Merchant:   g.Merchant,
		Node:       g.Node,
		APIKey:     g.APIKey,
	}
	if rule.Kind == Public {
		return ctx, nil
	}
	if rule.Kind == Ticket {
		identify[Ticket] = rule.Ticket
	}
	who := identify[rule.Kind]
	if who == nil {
		return nil, g.Denied
	}
	ctx, err := who(ctx, r)
	if err != nil {
		return nil, err
	}
	if rule.Kind == Permission {
		if g.Allowed == nil {
			return nil, g.Denied
		}
		if err := g.Allowed(ctx, rule.Permission); err != nil {
			return nil, err
		}
	}
	return ctx, nil
}

// Middleware 按 rpc 声明的鉴权执行。
func (g Guard) Middleware() middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			tr, ok := transport.FromServerContext(ctx)
			if !ok {
				return nil, g.Denied
			}
			rule, ok := Of(tr.Operation())
			if !ok {
				return nil, g.Denied
			}
			r, _ := khttp.RequestFromServerContext(ctx)
			ctx, err := g.admit(ctx, r, rule)
			if err != nil {
				return nil, err
			}
			reply, err := next(ctx, req)
			if err != nil && rule.Kind == Public && g.PublicError != nil {
				err = g.PublicError(err)
			}
			return reply, err
		}
	}
}

// Route 原始 HTTP 路由：路径（Prefix 时按前缀匹配）、鉴权与处理函数。
type Route struct {
	Path    string
	Prefix  bool
	Rule    Rule
	Handler http.Handler
}

// Mount 按路由声明的鉴权挂载原始 HTTP 路由。
func (g Guard) Mount(srv *khttp.Server, routes ...Route) {
	for _, rt := range routes {
		if rt.Rule.Kind == Permission {
			routeMu.Lock()
			routePermissions[rt.Rule.Permission] = true
			routeMu.Unlock()
		}
		h := g.wrap(rt.Rule, rt.Handler)
		if rt.Prefix {
			srv.HandlePrefix(rt.Path, h)
		} else {
			srv.Handle(rt.Path, h)
		}
	}
}

func (g Guard) wrap(rule Rule, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, err := g.admit(r.Context(), r, rule)
		if err != nil {
			response.WriteError(w, r, err)
			return
		}
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}
