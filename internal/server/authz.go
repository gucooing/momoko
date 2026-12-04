package server

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-kratos/kratos/v2/middleware"
	"github.com/go-kratos/kratos/v2/transport"

	v1 "momoko/api/gen/v1"
	"momoko/internal/biz"
	"momoko/pkg/auth"
	"momoko/pkg/constant"
	"momoko/pkg/response"
	"momoko/pkg/utils"
)

// operationWritePermissions 登记“写/管理类”操作所需的更高权限。
// 未在此登记、但落在 servicePrefixPermissions 前缀下的操作，回退到该服务的默认（查看）权限，
// 因此即使将来新增方法忘记登记，也不会退化成“仅需登录”——fail-safe。
var operationWritePermissions = map[string]constant.Permissions{
	// —— Docker 容器（管理）——
	v1.OperationDockerManagerCreateDockerContainer:   constant.DockerContainerManage,
	v1.OperationDockerManagerUpdateDockerContainer:   constant.DockerContainerManage,
	v1.OperationDockerManagerRecreateDockerContainer: constant.DockerContainerManage,
	v1.OperationDockerManagerStartDockerContainer:    constant.DockerContainerManage,
	v1.OperationDockerManagerStopDockerContainer:     constant.DockerContainerManage,
	v1.OperationDockerManagerRestartDockerContainer:  constant.DockerContainerManage,
	v1.OperationDockerManagerKillDockerContainer:     constant.DockerContainerManage,
	v1.OperationDockerManagerPauseDockerContainer:    constant.DockerContainerManage,
	v1.OperationDockerManagerUnpauseDockerContainer:  constant.DockerContainerManage,
	v1.OperationDockerManagerRenameDockerContainer:   constant.DockerContainerManage,
	v1.OperationDockerManagerDeleteDockerContainer:   constant.DockerContainerManage,
	// —— Docker 镜像（管理）——
	v1.OperationDockerManagerPullDockerImage:       constant.DockerImageManage,
	v1.OperationDockerManagerUpdateDockerImageTags: constant.DockerImageManage,
	v1.OperationDockerManagerTagDockerImage:        constant.DockerImageManage,
	v1.OperationDockerManagerDeleteDockerImage:     constant.DockerImageManage,
	v1.OperationDockerManagerPruneDockerImages:     constant.DockerImageManage,
	// 取消 Docker 后台任务（页面上只在拉取镜像卡片提供）
	v1.OperationDockerManagerCancelDockerTask: constant.DockerImageManage,
	// —— Docker 网络（管理）——
	v1.OperationDockerManagerCreateDockerNetwork:     constant.DockerNetworkManage,
	v1.OperationDockerManagerUpdateDockerNetwork:     constant.DockerNetworkManage,
	v1.OperationDockerManagerRecreateDockerNetwork:   constant.DockerNetworkManage,
	v1.OperationDockerManagerDeleteDockerNetwork:     constant.DockerNetworkManage,
	v1.OperationDockerManagerConnectDockerNetwork:    constant.DockerNetworkManage,
	v1.OperationDockerManagerDisconnectDockerNetwork: constant.DockerNetworkManage,
	v1.OperationDockerManagerPruneDockerNetworks:     constant.DockerNetworkManage,
	// —— Docker 配置（编辑）——
	v1.OperationDockerManagerUpdateDockerConfig:     constant.DockerConfigEdit,
	v1.OperationDockerManagerTestDockerConfig:       constant.DockerConfigEdit,
	v1.OperationDockerManagerTestDockerRegistryAuth: constant.DockerConfigEdit,
	// —— 文件分享（管理）——
	v1.OperationFileManagerCreateShare:    constant.FileShare,
	v1.OperationFileManagerListShares:     constant.FileShare,
	v1.OperationFileManagerUpdateShare:    constant.FileShare,
	v1.OperationFileManagerDeleteShare:    constant.FileShare,
	v1.OperationFileManagerGetShareQRCode: constant.FileShare,

	// —— 文件来源（管理）——
	// 列表(ListFileSources)不登记：回退到 FileManager 默认(constant.Terminal)，
	// 使文件浏览器的来源下拉对所有有文件管理权限的用户可用；增删改/测试需文件来源管理权限。
	v1.OperationFileManagerCreateFileSource: constant.FileSource,
	v1.OperationFileManagerUpdateFileSource: constant.FileSource,
	v1.OperationFileManagerDeleteFileSource: constant.FileSource,
	v1.OperationFileManagerTestFileSource:   constant.FileSource,

	// —— 智商检测（编辑）——
	v1.OperationIQCheckManagerCreateIQCheckPrompt: constant.IQCheckEdit,
	v1.OperationIQCheckManagerUpdateIQCheckPrompt: constant.IQCheckEdit,
	v1.OperationIQCheckManagerDeleteIQCheckPrompt: constant.IQCheckEdit,
	v1.OperationIQCheckManagerCreateIQCheckSite:   constant.IQCheckEdit,
	v1.OperationIQCheckManagerUpdateIQCheckSite:   constant.IQCheckEdit,
	v1.OperationIQCheckManagerDeleteIQCheckSite:   constant.IQCheckEdit,
	v1.OperationIQCheckManagerFetchIQCheckModels:  constant.IQCheckEdit,
	v1.OperationIQCheckManagerTriggerIQCheck:      constant.IQCheckEdit,

	// —— 用户管理 ——
	v1.OperationUserServiceListUser:          constant.UserView,
	v1.OperationUserServiceUserInfo:          constant.UserView,
	v1.OperationUserServiceAddUser:           constant.UserAdd,
	v1.OperationUserServiceEditUser:          constant.UserEdit,
	v1.OperationUserServiceDeleteUser:        constant.UserDelete,
	v1.OperationUserServiceBatchUpdateUser:   constant.UserEdit,
	v1.OperationUserServiceResetUserPassword: constant.UserEdit,

	// —— 系统：菜单/权限 ——
	v1.OperationSystemAdminPermissions:       constant.MenuView,
	v1.OperationSystemAdminPermissionsInfo:   constant.MenuView,
	v1.OperationSystemAdminAddPermissions:    constant.MenuAdd,
	v1.OperationSystemAdminEditPermissions:   constant.MenuEdit,
	v1.OperationSystemAdminDeletePermissions: constant.MenuDelete,
	// —— 系统：角色 ——
	v1.OperationSystemAdminRoles:      constant.RoleView,
	v1.OperationSystemAdminRole:       constant.RoleView,
	v1.OperationSystemAdminAddRole:    constant.RoleAdd,
	v1.OperationSystemAdminEditRole:   constant.RoleEdit,
	v1.OperationSystemAdminDeleteRole: constant.RoleDelete,
	// —— 系统：配置 / 邮件 / 操作日志 ——
	v1.OperationSystemUpdateLoginConfig:           constant.SystemConfigEdit,
	v1.OperationSystemSiteConfig:                  constant.SystemConfigView,
	v1.OperationSystemUpdateSiteConfig:            constant.SystemConfigEdit,
	v1.OperationSystemEmailConfig:                 constant.SystemConfigView,
	v1.OperationSystemUpdateEmailConfig:           constant.SystemConfigEdit,
	v1.OperationSystemEmailTemplate:               constant.SystemConfigView,
	v1.OperationSystemUpdateEmailTemplate:         constant.SystemConfigEdit,
	v1.OperationSystemTestEmailConfig:             constant.SystemConfigEdit,
	v1.OperationSystemStorageConfig:               constant.SystemConfigView,
	v1.OperationSystemUpdateStorageConfig:         constant.SystemConfigEdit,
	v1.OperationSystemListOperationLogs:           constant.SystemConfigView,
	v1.OperationSystemListEmailTemplates:          constant.SystemConfigView,
	v1.OperationSystemOperationLogStats:           constant.SystemConfigView,
	v1.OperationSystemUpdateOperationLogRetention: constant.SystemConfigEdit,
	// 全站默认外观主题（ThemeService 其余操作是只对自己生效的自助操作，仅需登录）
	v1.OperationThemeServiceSetSiteTheme: constant.SystemConfigEdit,

	// —— 系统：更新检查与在线更新 ——
	v1.OperationSystemCheckUpdate:  constant.SystemUpdate,
	v1.OperationSystemUpdateStatus: constant.SystemUpdate,
	v1.OperationSystemStartUpdate:  constant.SystemUpdate,
	v1.OperationSystemApplyUpdate:  constant.SystemUpdate,
	v1.OperationSystemCancelUpdate: constant.SystemUpdate,
	// 下载管理（ListDownloads 等）只要登录：每个下载要的权限不同，在接口里按条过滤

	// —— 站内消息：发布通知（推送给全部用户）——
	v1.OperationAuthServicePublishMessage: constant.SystemConfigEdit,

	// —— OIDC 服务端 ——
	v1.OperationOIDCServiceOIDCConfig:              constant.OIDCView,
	v1.OperationOIDCServiceListOIDCClients:         constant.OIDCView,
	v1.OperationOIDCServiceUpdateOIDCConfig:        constant.OIDCEdit,
	v1.OperationOIDCServiceCreateOIDCClient:        constant.OIDCEdit,
	v1.OperationOIDCServiceUpdateOIDCClient:        constant.OIDCEdit,
	v1.OperationOIDCServiceDeleteOIDCClient:        constant.OIDCEdit,
	v1.OperationOIDCServiceRefreshOIDCClientSecret: constant.OIDCEdit,
	v1.OperationOIDCServiceRotateOIDCSigningKey:    constant.OIDCEdit,

	// —— 性能监控（修改设置 / 清空历史；查看与导出回退到 MonitorManager 默认的 monitor:view）——
	v1.OperationMonitorManagerUpdateMonitorSettings: constant.MonitorEdit,
	v1.OperationMonitorManagerClearMonitorHistory:   constant.MonitorEdit,

	// —— 远程节点 ——
	v1.OperationNodeServiceListNodes:      constant.NodeView,
	v1.OperationNodeServiceGetNodeContext: constant.NodeView,
	v1.OperationNodeServiceCreateNode:     constant.NodeManage,
	v1.OperationNodeServiceUpdateNode:     constant.NodeManage,
	v1.OperationNodeServiceDeleteNode:     constant.NodeManage,
	v1.OperationNodeServiceTestNode:       constant.NodeManage,

	// —— Agent：改大家共用的运行时和官方账户（服务器上的登录）要 agent:manage；会话、工作区、第三方接口、MCP、技能、
	// 通知每个人管自己的，只要 agent:use（AgentService 的默认权限），能不能动别人的、共享的在接口里按 agent:admin 判断 ——
	v1.OperationAgentServiceSetAgentRuntimeMode:        constant.AgentManage,
	v1.OperationAgentServiceDetectAgentRuntime:         constant.AgentManage,
	v1.OperationAgentServiceSetAgentRuntimeModels:      constant.AgentManage,
	v1.OperationAgentServiceGetAgentRuntimeModelLevels: constant.AgentManage,
	v1.OperationAgentServiceUpdateAgentRuntime:         constant.AgentManage,
	v1.OperationAgentServiceCreateAgentRuntime:         constant.AgentManage,
	v1.OperationAgentServiceDeleteAgentRuntime:         constant.AgentManage,
	v1.OperationAgentServiceUpdateAgentRunSettings:     constant.AgentManage,
	v1.OperationAgentServiceSetAgentRuntimeProxy:       constant.AgentManage,
	v1.OperationAgentServiceUpdateAgentSandbox:         constant.AgentManage,

	v1.OperationPayAdminServiceAdjustPayWallets:            constant.PayWalletEdit,
	v1.OperationPayAdminServiceRefundPayOrder:             constant.PayOrderEdit,
	v1.OperationPayAdminServiceClosePayOrder:              constant.PayOrderEdit,
	v1.OperationPayAdminServiceMarkPayOrderPaid:           constant.PayOrderEdit,
	v1.OperationPayAdminServiceNotifyPayOrder:             constant.PayOrderEdit,
	v1.OperationPayAdminServiceNotifyUndeliveredPayOrders: constant.PayOrderEdit,
	v1.OperationPayAdminServiceCreatePayMerchant:          constant.PayMerchantEdit,
	v1.OperationPayAdminServiceUpdatePayMerchant:          constant.PayMerchantEdit,
	v1.OperationPayAdminServiceResetPayMerchantKey:        constant.PayMerchantEdit,
	v1.OperationGameServerServiceConnectGameServerPay:     constant.PayMerchantEdit,
}

// servicePrefixPermissions 为高危服务设定默认（最低）权限，按操作名前缀匹配。
// 这些服务此前仅校验登录、不校验权限，这里统一兜底。
var servicePrefixPermissions = []struct {
	prefix string
	perm   constant.Permissions
}{
	{"/v1.DockerManager/", constant.DockerView},
	{"/v1.FileManager/", constant.Terminal},
	{"/v1.TaskManager/", constant.TaskManage},
	{"/v1.InstanceManager/", constant.Instance},
	{"/v1.NetworkManager/", constant.Network},
	{"/v1.TunnelManager/", constant.Tunnel},
	{"/v1.IQCheckManager/", constant.IQCheckView},
	{"/v1.MonitorManager/", constant.MonitorView},
	{"/v1.GameServerService/", constant.GameServer},
	{"/v1.GameGMService/", constant.GameGM},
	{"/v1.gakumas.GakumasGMService/", constant.GameGM},
	{"/v1.azurpromilia.AzurPromiliaGMService/", constant.GameGM},
	{"/v1.PassportAdminService/", constant.GamePassport},
	{"/v1.PayAdminService/", constant.PayView},
	{"/v1.AgentService/", constant.AgentUse},
}

// operationLoginOnly 落在 servicePrefixPermissions 前缀下、但只要登录的操作：分片上传的查状态、完成、取消
// 只按上传 id 和当前用户找自己的上传记录（谁预签名的谁能动），实例文件、Agent 附件这些不同权限的上传都要用。
var operationLoginOnly = map[string]bool{
	v1.OperationFileManagerGetFileUploadStatus: true,
	v1.OperationFileManagerCompleteFileUpload:  true,
	v1.OperationFileManagerCancelFileUpload:    true,
}

// requiredPermission 返回某操作所需的权限；ok=false 表示该操作无需特定权限（仅需登录的自助类操作）。
func requiredPermission(operation string) (constant.Permissions, bool) {
	if operationLoginOnly[operation] {
		return "", false
	}
	if perm, ok := operationWritePermissions[operation]; ok {
		return perm, true
	}
	for _, sp := range servicePrefixPermissions {
		if strings.HasPrefix(operation, sp.prefix) {
			return sp.perm, true
		}
	}
	return "", false
}

// wsRoutePermissions 为绕过 Kratos 中间件的原始 WebSocket 路由按路径设定所需权限。
// 这些 handler 经 srv.Handle 注册，不走 operation 中间件，故在 HTTP filter 内单独校验。
var wsRoutePermissions = map[string]constant.Permissions{
	biz.DockerContainerExecWSPath: constant.DockerContainerManage,
	biz.DockerContainerLogsWSPath: constant.DockerView,
	biz.DockerTaskWSPath:          constant.DockerView,
	biz.InstanceWsPath:            constant.Instance,
	// 托管游戏服务器的控制台
	biz.GameServerConsoleWsPath: constant.GameServer,
	// 镜像导出 / 导入（原始 HTTP 流，不走 operation 中间件）
	biz.DockerImageExportPath: constant.DockerImageManage,
	biz.DockerImageImportPath: constant.DockerImageManage,
	// Agent 会话事件
	biz.AgentWsPath: constant.AgentUse,
	// 官方账户的登录终端（在服务器上跑登录命令）
	biz.AgentLoginWsPath: constant.AgentManage,
	// 本机终端
	biz.ShellWSPath: constant.Shell,
	// 上传程序文件更新（原始 HTTP 流）
	biz.SystemUpdateUploadPath: constant.SystemUpdate,
}

// publicSystemErrorMessage 不用登录的后台接口（登录、注册、发验证码等）出内部错误时回的提示，原始错误只记日志。
const publicSystemErrorMessage = "系统出错了，请稍后再试"

// PermissionMiddleware 对已认证请求按操作所需权限做集中式鉴权（功能级越权防护）。
// 公开/未认证路由没有 auth 上下文，直接放行，由各自 handler 自校验（如签名链接）。
func (a *Authorization) PermissionMiddleware() middleware.Middleware {
	return func(handler middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			// 无认证上下文 = 公开路由（login/register/initialize/public/*），跳过权限校验；
			// 内部错误不把原始错误（SQL 报错等）回给没登录的人。
			if _, ok := auth.FromContext(ctx); !ok {
				reply, err := handler(ctx, req)
				return reply, response.HideInternal(err, publicSystemErrorMessage)
			}
			tr, ok := transport.FromServerContext(ctx)
			if !ok {
				return handler(ctx, req)
			}
			if perm, need := requiredPermission(tr.Operation()); need {
				if err := a.system.Check(ctx, perm); err != nil {
					return nil, err
				}
			}
			return handler(ctx, req)
		}
	}
}

// checkWSPermission 校验原始 WS 路由所需权限，由 HTTP filter 在认证成功后调用。
// 返回 nil 表示无需特定权限或校验通过。
func (a *Authorization) checkWSPermission(ctx context.Context, path string) error {
	if perm, ok := wsRoutePermissions[path]; ok {
		return a.system.Check(ctx, perm)
	}
	return nil
}

// serveMcp Momoko MCP（mcp.Path）的凭证是 API Key：请求头 Authorization: Bearer <API Key>，不收登录 token。
// 凭证不存在、过期或所属用户停用时 401；每个工具要的权限在调用时由 McpUsecase.Authorize 检查，不够时 400。
func (a *Authorization) serveMcp(w http.ResponseWriter, r *http.Request, next http.Handler) {
	token := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	ctx, err := a.mcpUc.Authenticate(r.Context(), token, utils.ClientIP(r))
	if err != nil {
		response.WriteError(w, r, err)
		return
	}
	next.ServeHTTP(w, r.WithContext(ctx))
}
