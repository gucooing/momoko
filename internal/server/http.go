package server

import (
	nethttp "net/http"

	"momoko/api/gen/v1"
	azurpromiliav1 "momoko/api/gen/v1/azurpromilia"
	gakumasv1 "momoko/api/gen/v1/gakumas"
	overfieldv1 "momoko/api/gen/v1/overfield"

	"momoko/internal/conf"
	"momoko/internal/service"
	"momoko/pkg/access"
	"momoko/pkg/response"
	"momoko/pkg/themeasset"

	"github.com/go-kratos/kratos/v2/errors"
	"github.com/go-kratos/kratos/v2/middleware/recovery"
	"github.com/go-kratos/kratos/v2/transport/http"
)

// NewHTTPServer new an HTTP server.
func NewHTTPServer(c *conf.Server,
	authorization *Authorization,
	nodeProxy *NodeProxy,
	operationLog *service.OperationLogMiddleware,
	authApi *service.AuthService,
	fileApi *service.FileService,
	userApi *service.UserService,
	systemApi *service.SystemService,
	initializeApi *service.InitializeService,
	instanceApi *service.InstanceService,
	openSSHApi *service.OpenSSHService,
	terminalApi *service.TerminalService,
	nodeApi *service.NodeService,
	networkApi *service.NetworkService,
	tunnelApi *service.TunnelService,
	dockerApi *service.DockerService,
	iqCheckApi *service.IQCheckService,
	oidcApi *service.OIDCService,
	taskApi *service.TaskService,
	monitorApi *service.MonitorService,
	themeAssets *themeasset.Manager,
	themeApi *service.ThemeService,
	gameServerApi *service.GameServerService,
	gameGMApi *service.GameGMService,
	gakumasGMApi *service.GakumasGMService,
	azurGMApi *service.AzurPromiliaGMService,
	overfieldGMApi *service.OverfieldGMService,
	passportAdminApi *service.PassportAdminService,
	payApi *service.PayAdminService,
	clientHookApi *service.ClientHookAdminService,
	sponsorApi *service.SponsorAdminService,
	agentSettingApi *service.AgentSettingService,
	agentApi *service.AgentService,
	agentGitApi *service.AgentGitService,
	agentFileApi *service.AgentFileService,
) (*http.Server, error) {
	if err := access.Check("v1"); err != nil {
		return nil, err
	}
	guard := authorization.Guard()
	var opts = []http.ServerOption{
		http.Filter(
			corsMiddleware(),
			themeAssets.Filter(),     // 主题资源（背景图 / 字体，公开）
			distMiddleware(),         // 前端资源
			authorization.Identify(), // 认出后台账号（是否需要登录由接口声明决定）
			nodeProxy.Filter(),       // 远程节点：WebSocket / 预签名上传下载经 gRPC 隧道转发
		),
		http.Middleware(
			operationLog.Middleware(),
			recovery.Recovery(),
			guard.Middleware(), // 按接口声明的鉴权执行
			Middleware(),
			nodeProxy.Middleware(), // 远程节点：一元接口按操作名经 gRPC 转发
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
	if c.Http.Network != "" {
		opts = append(opts, http.Network(c.Http.Network))
	}
	if c.Http.Addr != "" {
		opts = append(opts, http.Address(c.Http.Addr))
	}
	if c.Http.Timeout != nil {
		opts = append(opts, http.Timeout(c.Http.Timeout.AsDuration()))
	}
	srv := http.NewServer(opts...)
	v1.RegisterAuthServiceHTTPServer(srv, authApi)
	v1.RegisterFileManagerHTTPServer(srv, fileApi)
	v1.RegisterUserServiceHTTPServer(srv, userApi)
	v1.RegisterInitializeHTTPServer(srv, initializeApi)
	v1.RegisterSystemHTTPServer(srv, systemApi)
	v1.RegisterInstanceManagerHTTPServer(srv, instanceApi)
	v1.RegisterOpenSSHManagerHTTPServer(srv, openSSHApi)
	v1.RegisterTerminalServiceHTTPServer(srv, terminalApi)
	v1.RegisterNodeServiceHTTPServer(srv, nodeApi)
	v1.RegisterNetworkManagerHTTPServer(srv, networkApi)
	v1.RegisterTunnelManagerHTTPServer(srv, tunnelApi)
	v1.RegisterDockerManagerHTTPServer(srv, dockerApi)
	v1.RegisterIQCheckManagerHTTPServer(srv, iqCheckApi)
	v1.RegisterIQCheckPublicHTTPServer(srv, iqCheckApi)
	v1.RegisterOIDCServiceHTTPServer(srv, oidcApi)
	v1.RegisterTaskManagerHTTPServer(srv, taskApi)
	v1.RegisterMonitorManagerHTTPServer(srv, monitorApi)
	v1.RegisterThemeServiceHTTPServer(srv, themeApi)
	v1.RegisterGameServerServiceHTTPServer(srv, gameServerApi)
	v1.RegisterGameGMServiceHTTPServer(srv, gameGMApi)
	gakumasv1.RegisterGakumasGMServiceHTTPServer(srv, gakumasGMApi)
	azurpromiliav1.RegisterAzurPromiliaGMServiceHTTPServer(srv, azurGMApi)
	overfieldv1.RegisterOverfieldGMServiceHTTPServer(srv, overfieldGMApi)
	v1.RegisterPassportAdminServiceHTTPServer(srv, passportAdminApi)
	v1.RegisterPayAdminServiceHTTPServer(srv, payApi)
	v1.RegisterClientHookAdminServiceHTTPServer(srv, clientHookApi)
	v1.RegisterSponsorAdminServiceHTTPServer(srv, sponsorApi)
	v1.RegisterAgentSettingServiceHTTPServer(srv, agentSettingApi)
	v1.RegisterAgentServiceHTTPServer(srv, agentApi)
	v1.RegisterAgentGitServiceHTTPServer(srv, agentGitApi)
	v1.RegisterAgentFileServiceHTTPServer(srv, agentFileApi)
	guard.Mount(srv, gameGMApi.Routes()...)
	guard.Mount(srv, gameServerApi.Routes()...)
	guard.Mount(srv, oidcApi.Routes()...)
	guard.Mount(srv, instanceApi.Routes()...)
	guard.Mount(srv, terminalApi.Routes()...)
	guard.Mount(srv, fileApi.Routes()...)
	guard.Mount(srv, dockerApi.Routes()...)
	guard.Mount(srv, agentApi.Routes()...)
	guard.Mount(srv, systemApi.Routes()...)
	return srv, nil
}

func NewInitializeHTTPServer(c *conf.Server, initializeApi *service.InitializeService) *http.Server {
	var opts = []http.ServerOption{
		http.Filter(
			corsMiddleware(),
			distMiddleware(),
		),
		http.Middleware(
			recovery.Recovery(),
			Middleware(),
		),
		http.ResponseEncoder(response.ResponseEncoder),
		http.ErrorEncoder(response.ErrorEncoder),
	}
	if c.Http.Network != "" {
		opts = append(opts, http.Network(c.Http.Network))
	}
	if c.Http.Addr != "" {
		opts = append(opts, http.Address(c.Http.Addr))
	}
	if c.Http.Timeout != nil {
		opts = append(opts, http.Timeout(c.Http.Timeout.AsDuration()))
	}

	srv := http.NewServer(opts...)
	v1.RegisterInitializeHTTPServer(srv, initializeApi)
	return srv
}
