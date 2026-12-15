package biz

import (
	"fmt"
	"time"

	"momoko/pkg/nodeauth"
	"momoko/pkg/response"
)

var (
	// ErrSystem 内部错误：后台管理员能看到原始错误；不用登录的接口和通行证只回通用提示（见 response.HideInternal）
	ErrSystem = func(err error) error {
		return response.Internal(fmt.Sprintf("系统错误:%v", err))
	}
	ErrAdminNotFound             = response.BadRequest("用户不存在")
	ErrInvalidPassword           = response.BadRequest("密码错误")
	ErrTokenInvalid              = response.Unauthorized("token invalid")
	ErrUserNoRole                = response.BadRequest("用户没有角色")
	ErrNoPermission              = response.BadRequest("权限不足")
	ErrUserInactive              = response.BadRequest("账号已停用")
	ErrRegisterDisabled          = response.BadRequest("注册已关闭")
	ErrUsernameLoginDisabled     = response.BadRequest("用户名登录已关闭")
	ErrEmailLoginDisabled        = response.BadRequest("邮箱登录已关闭")
	ErrNotLoginType              = response.BadRequest("不可用的登录方式")
	ErrNotDeviceID               = response.BadRequest("device_id 不能为空")
	ErrEmailNot                  = response.BadRequest("邮箱未启用")
	ErrEmailNotFound             = response.BadRequest("邮件模板未配置")
	ErrEmailInvalid              = response.BadRequest("邮箱格式不正确")
	ErrEmailRegistered           = response.BadRequest("邮箱已注册")
	ErrUsernameEmpty             = response.BadRequest("用户名不能为空")
	ErrPasswordEmpty             = response.BadRequest("密码不能为空")
	ErrEmailEmpty                = response.BadRequest("邮箱不能为空")
	ErrUsernameRegistered        = response.BadRequest("用户名已注册")
	ErrUsernameEmailRegistered   = response.BadRequest("用户名或邮箱已注册")
	ErrEmailCodeInvalid          = response.BadRequest("邮箱验证码错误或已过期")
	ErrEmailTemplateType         = response.BadRequest("邮件模板类型不正确")
	ErrEmailTemplateSubject      = response.BadRequest("邮件主题不能为空")
	ErrEmailTemplateContent      = response.BadRequest("邮件模板内容不能为空")
	ErrInstanceNotFound          = response.BadRequest("实例不存在")
	ErrInstanceAccess            = response.BadRequest("您没有该实例权限")
	ErrInstanceTypeName          = response.BadRequest("类型名称不能为空")
	ErrInstanceTypeID            = response.BadRequest("类型ID不能为空")
	ErrSSHHostInvalid            = response.BadRequest("SSH服务端参数无效")
	ErrSSHAuthInvalid            = response.BadRequest("SSH认证方式无效")
	ErrSSHCredentialInvalid      = response.BadRequest("SSH凭据不能为空")
	ErrSSHStoredCredentialBroken = response.BadRequest("已存凭据无法解密（密钥变更或数据损坏）。请在编辑页重新填写密码/私钥后再测试并保存。")
	ErrSSHHostAccess             = response.BadRequest("您没有该SSH服务端权限")
	ErrTerminalEnded             = response.BadRequest("终端已结束")
	ErrTerminalIdleInvalid       = response.BadRequest("无连接超时要在 1 到 1440 分钟之间")
	ErrAgentNotFound             = response.BadRequest("这个 Agent 不存在")
	ErrAgentAccountNotFound      = response.BadRequest("这个第三方接口不存在")
	ErrAgentProjectNotFound      = response.BadRequest("这个工作区不存在")
	ErrAgentServerNotFound       = response.BadRequest("这个 MCP 服务器不存在")
	ErrAgentSkillNotFound        = response.BadRequest("这个技能不存在")
	ErrAgentHookNotFound         = response.BadRequest("这个钩子不存在")
	ErrAgentThreadNotFound       = response.BadRequest("这个会话不存在")
	ErrAgentNotRunning           = response.BadRequest("这个会话的 Agent 进程没在跑")
	ErrAgentMessageNotFound      = response.BadRequest("找不到这条消息")
	ErrAPIKeyNameEmpty           = response.BadRequest("API Key名称不能为空")
	ErrAPIKeyNotFound            = response.BadRequest("API Key不存在")
	ErrAPIKeyGenerate            = response.BadRequest("API Key生成失败")
	ErrAPIKeyPermission          = response.BadRequest("API Key 权限标识不合法")
	ErrFileNotExist              = response.BadRequest("文件不存在")
	ErrFileTaskNotFound          = response.BadRequest("文件任务不存在")
	ErrUploadRequestInvalid      = response.BadRequest("上传请求参数无效")
	ErrShareNotFound             = response.BadRequest("分享不存在或已失效")
	ErrShareUnavailable          = response.BadRequest("分享已关闭、过期或下载次数已用完")
	ErrShareDirectWithCode       = response.BadRequest("直链分享不能设置提取码")
	ErrDownloadExpired           = response.Unauthorized("下载链接已失效，请回到页面重新下载")
	ErrUploadSessionNotFound     = response.BadRequest("上传会话不存在")
	ErrUploadSessionConflict     = response.BadRequest("上传会话与当前文件不匹配")
	ErrUploadPartInvalid         = response.BadRequest("上传分片参数无效")
	ErrUploadIncomplete          = response.BadRequest("文件分片尚未全部上传完成")
	ErrUploadCompleted           = response.BadRequest("上传已完成")
	ErrInitializeDone            = response.BadRequest("系统已初始化")
	ErrInitializeDatabaseEmpty   = response.BadRequest("数据库配置不能为空")
	ErrInitializeAdminEmpty      = response.BadRequest("超级管理员不能为空")
	ErrFileSourceNotFound        = response.BadRequest("文件来源不存在")
	ErrFileSourceDisabled        = response.BadRequest("文件来源已停用")
	ErrFileSourceUnsupported     = response.BadRequest("当前文件来源不支持该操作")
	ErrFileSourceType            = response.BadRequest("文件来源类型不合法")
	ErrStorageSourceType         = response.BadRequest("储存只能选择填写了公开访问地址的对象存储（S3）来源")
	ErrFileSourcePublicURL       = response.BadRequest("公开访问地址需是 http:// 或 https:// 开头的完整地址（不带 ? 和 #）")
	ErrFileSourceCacheMaxAge     = response.BadRequest("缓存时长需在 0 到一年之间")
	ErrFileSourcePartSize        = response.BadRequest("分片大小需在 5 到 5120 MB 之间")
	ErrShareSessionInvalid       = response.Unauthorized("分享访问已失效，请重新打开分享页")
	ErrTaskNotFound              = response.BadRequest("任务不存在")
	ErrOIDCClientName            = response.BadRequest("OIDC 客户端名称不能为空")
	ErrOIDCRedirectURI           = response.BadRequest("OIDC 回调地址不正确")
	ErrOIDCClientNotFound        = response.BadRequest("OIDC 客户端不存在")
)

// 智商检测
var (
	ErrIQCheckPromptTitle    = response.BadRequest("提示词标题不能为空")
	ErrIQCheckPromptContent  = response.BadRequest("提示词内容不能为空")
	ErrIQCheckPromptNotFound = response.BadRequest("提示词不存在")
	ErrIQCheckSiteName       = response.BadRequest("站点名称不能为空")
	ErrIQCheckSiteAPIKey     = response.BadRequest("API Key 不能为空")
	ErrIQCheckSiteProtocol   = response.BadRequest("协议不合法")
	ErrIQCheckSiteModels     = response.BadRequest("请先勾选需要检测的模型")
	ErrIQCheckSiteNotFound   = response.BadRequest("检测站点不存在")
	ErrIQCheckEffort         = response.BadRequest("推理强度不合法")
	ErrIQCheckRunning        = response.BadRequest("该站点正在检测中，请稍后再试")
	ErrIQCheckNoPrompt       = response.BadRequest("没有启用的检测提示词，请先在提示词配置中添加")
	ErrIQCheckPublicNotFound = response.BadRequest("检测公示页不存在")
	ErrIQCheckEndpoint       = func(err error) error {
		return response.BadRequest(fmt.Sprintf("站点地址无效：%v", err))
	}
	ErrIQCheckUpstream = func(err error) error {
		return response.BadRequest(fmt.Sprintf("请求上游失败：%v", err))
	}
)

// 多节点
var (
	ErrNodeNameEmpty            = response.BadRequest("节点名称不能为空")
	ErrNodeAddressInvalid       = response.BadRequest("节点地址格式应为 host:port")
	ErrNodeAPIKeyEmpty          = response.BadRequest("节点 API Key 不能为空")
	ErrNodeNotFound             = response.BadRequest("节点不存在")
	ErrNodeKeyBroken            = response.BadRequest("节点 API Key 无法解密（主密钥已变更），请编辑节点重新填写")
	ErrNodeOperationUnsupported = response.BadRequest("该功能暂不支持在远程节点上使用")
	ErrNodeOperationForbidden   = response.BadRequest("该操作不对远程主控开放")
	// 以下鉴权错误由节点返回给主控；主控转发给浏览器前会改写状态码，避免触发主控登录态失效。
	ErrNodeAuthFailed          = response.Unauthorized("API Key 签名校验失败")
	ErrNodeAPIKeyExpired       = response.Unauthorized("API Key 已过期")
	ErrNodeAPIKeyOwnerInactive = response.Unauthorized("API Key 所属用户不存在或已停用")
	ErrNodeRequestReplay       = response.Unauthorized("请求已被使用（疑似重放）")
	ErrNodeClockSkew           = func(now time.Time) error {
		return response.Unauthorized(fmt.Sprintf("请求时间与节点时间偏差超过 %s，请同步系统时间（节点时间 %s）", nodeauth.MaxClockSkew, now.Format(time.DateTime)))
	}
	ErrNodePermissionDenied = func(perm string) error {
		return response.BadRequest(fmt.Sprintf("API Key 未授予该节点权限：%s", perm))
	}
)

// 外观主题（前端只在 code=500 时展示 message，故沿用 500）
var (
	ErrThemeNotFound          = response.BadRequest("主题不存在")
	ErrThemeNameEmpty         = response.BadRequest("主题名称不能为空")
	ErrThemeNameTooLong       = response.BadRequest("主题名称不能超过 40 个字")
	ErrThemeDescriptionLong   = response.BadRequest("主题说明不能超过 200 个字")
	ErrThemeLimit             = response.BadRequest("最多只能保存 50 个主题，请先删除不用的主题")
	ErrThemeAssetKind         = response.BadRequest("资源类型只能是图片（image）或字体（font）")
	ErrThemeAssetData         = response.BadRequest("文件内容为空或不是有效的 base64")
	ErrThemeAssetMissing      = response.BadRequest("主题引用的资源文件已丢失")
	ErrThemePackageData       = response.BadRequest("主题包内容为空或不是有效的 base64")
	ErrThemePackageTooLarge   = response.BadRequest("主题包不能超过 40 MB")
	ErrThemePackageInvalid    = response.BadRequest("不是有效的主题包（.momoko-theme）")
	ErrThemePackageEntries    = response.BadRequest("主题包里的文件太多（最多 64 个）")
	ErrThemePackageUnsafePath = response.BadRequest("主题包包含不安全的文件路径")
	ErrThemePackageNoManifest = response.BadRequest("主题包缺少 theme.json")
	ErrThemePackageManifest   = response.BadRequest("主题包里的 theme.json 格式不正确")
	ErrThemePackageNewer      = response.BadRequest("主题包来自更新的版本，请先升级 Momoko")
	ErrThemePackageEntryLarge = response.BadRequest("主题包里的文件过大")
	ErrThemeExportPage        = response.BadRequest("这个页面没有单独设置，无法单独导出")
	ErrThemeAsset             = func(err error) error {
		return response.BadRequest(err.Error())
	}
)
