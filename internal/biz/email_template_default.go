package biz

import (
	_ "embed"
	"strings"

	"momoko/api/gen/v1"
)

// emailLayout 内置邮件模板的排版（Go html/template）。__TITLE__ / __INTRO__ / __NOTICE__ 按模板类型换成各自的文字；
// 只用 {{.code}} {{.minutes}} {{.site}} {{.email}} 这几个每种邮件都有的变量。
//
//go:embed emailtpl/layout.html
var emailLayout string

// emailInviteLayout 通行证游戏邀请的内置模板：变量 {{.site}} {{.email}} {{.name}}（被邀请的已有用户的显示名，填邮箱邀请时为空）
// {{.server}} {{.game}} {{.code}} {{.url}}（邀请链接）{{.expires}}（「长期有效」或「… 前有效」）。
//
//go:embed emailtpl/invite.html
var emailInviteLayout string

// emailInviteSubject 游戏邀请邮件的内置主题。
const emailInviteSubject = "{{.site}} 邀请你使用「{{.server}}」"

type emailTemplateText struct {
	subject string // 邮件主题（text/template）
	title   string // 大标题
	intro   string // 标题下的说明（可以用 {{.name}}，前提是这种邮件有 name）
	notice  string // 末尾「不是本人操作」的提示
}

// defaultEmailTemplateTexts 每种邮件的内置文字。后台和通行证分开：通行证邮件里的 {{.site}} 是通行证的显示名称，
// 不提供后台地址（{{.url}} 是空的）。
var defaultEmailTemplateTexts = map[v1.EmailTemplateType]emailTemplateText{
	v1.EmailTemplateType_EmailTemplateType_Register: {
		subject: "{{.code}} 是你的 {{.site}} 注册验证码",
		title:   "验证你的邮箱",
		intro:   "你正在注册 {{.site}} 账号。在注册页面输入下面的验证码，完成邮箱验证。",
		notice:  "如果你没有注册过，直接忽略这封邮件即可，不会创建任何账号。",
	},
	v1.EmailTemplateType_EmailTemplateType_Login: {
		subject: "{{.code}} 是你的 {{.site}} 登录验证码",
		title:   "登录验证码",
		intro:   "{{.name}}，你好。你正在用邮箱验证码登录 {{.site}}，在登录页面输入下面的验证码即可。",
		notice:  "如果这不是你本人在登录，请忽略这封邮件，并尽快修改密码。",
	},
	v1.EmailTemplateType_EmailTemplateType_ResetPassword: {
		subject: "{{.code}} 是你的 {{.site}} 重置密码验证码",
		title:   "重置密码",
		intro:   "{{.name}}，你好。你正在重置 {{.site}} 账号的密码，输入下面的验证码后就可以设置新密码。",
		notice:  "如果你没有申请重置密码，请忽略这封邮件，你的密码不会被修改。",
	},
	v1.EmailTemplateType_EmailTemplateType_PassportRegister: {
		subject: "{{.code}} 是你的 {{.site}} 注册验证码",
		title:   "验证你的邮箱",
		intro:   "你正在注册 {{.site}}。在注册页面输入下面的验证码，完成邮箱验证。",
		notice:  "如果你没有注册过，直接忽略这封邮件即可，不会创建任何账号。",
	},
	v1.EmailTemplateType_EmailTemplateType_PassportLogin: {
		subject: "{{.code}} 是你的 {{.site}} 登录验证码",
		title:   "登录验证码",
		intro:   "{{.name}}，你好。你正在用邮箱验证码登录 {{.site}}，在登录页面输入下面的验证码即可。",
		notice:  "如果这不是你本人在登录，请忽略这封邮件，并尽快修改密码。",
	},
	v1.EmailTemplateType_EmailTemplateType_PassportResetPassword: {
		subject: "{{.code}} 是你的 {{.site}} 找回密码验证码",
		title:   "找回密码",
		intro:   "{{.name}}，你好。你正在找回 {{.site}} 的密码，输入下面的验证码后就可以设置新密码。",
		notice:  "如果你没有申请找回密码，请忽略这封邮件，你的密码不会被修改。",
	},
	v1.EmailTemplateType_EmailTemplateType_PassportChangeEmail: {
		subject: "{{.code}} 是你的 {{.site}} 更换邮箱验证码",
		title:   "确认新邮箱",
		intro:   "{{.name}}，你好。你正在把 {{.site}} 账号的邮箱换成 {{.email}}，输入下面的验证码确认这个邮箱是你的。",
		notice:  "如果你没有申请更换邮箱，请忽略这封邮件，账号的邮箱不会改变。",
	},
}

// defaultEmailTemplate 内置默认模板：没在系统设置里自定义过的类型用它。不认识的类型返回 nil。
func defaultEmailTemplate(t v1.EmailTemplateType) *v1.EmailTemplate {
	if t == v1.EmailTemplateType_EmailTemplateType_PassportGameInvite {
		return &v1.EmailTemplate{Type: t, Subject: emailInviteSubject, Template: emailInviteLayout}
	}
	text, ok := defaultEmailTemplateTexts[t]
	if !ok {
		return nil
	}
	body := strings.NewReplacer("__TITLE__", text.title, "__INTRO__", text.intro, "__NOTICE__", text.notice).Replace(emailLayout)
	return &v1.EmailTemplate{Type: t, Subject: text.subject, Template: body}
}
