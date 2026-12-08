# OIDC 身份提供方

让其他系统（Grafana、Gitea、自己写的应用……）用 Momoko 的后台账号登录。Momoko 是 OpenID Connect 的提供方，对方是客户端。

菜单：管理 → 系统设置 → OIDC 身份提供方。查看要 `oidc:view`，修改要 `oidc:edit`。

## 设置

| 设置 | 默认 | 说明 |
| --- | --- | --- |
| 启用 | 关 | |
| Issuer | 空 | 一般填管理后台的对外地址，如 `https://panel.example.com`。不填时按请求的地址推导。只能是 `http(s)://主机[:端口]` |
| Access Token 有效期 | 3600 秒 | |
| ID Token 有效期 | 3600 秒 | |
| 授权码有效期 | 300 秒 | |

**轮换签名密钥**：换掉签令牌的 RSA 密钥，旧密钥签的令牌立即失效。

## 添加客户端

1. 点「新建客户端」，填名称、回调地址（可以多个）、允许的 scope（必须含 `openid`）。
2. 保存后显示 Client ID 和完整的 Client Secret。Secret 之后只显示脱敏值，忘了只能刷新。
3. 把下面的地址填到对方系统里。

## 对方系统要填的

| 项 | 值 |
| --- | --- |
| Discovery | `<Issuer>/.well-known/openid-configuration` |
| 授权 | `<Issuer>/oidc/authorize` |
| Token | `<Issuer>/api/v1/oidc/token` |
| UserInfo | `<Issuer>/api/v1/oidc/userinfo` |
| JWKS | `<Issuer>/api/v1/oidc/jwks` |
| Scope | `openid`，可加 `email`、`profile` |
| 客户端认证 | `client_secret_basic` 或 `client_secret_post` |

支持的范围：

- 授权码模式（`authorization_code`），`response_type=code`；支持 PKCE（`plain`、`S256`）。
- ID Token 用 RS256 签名。
- 声明：`sub`、`name`、`preferred_username`、`email`。

## 用户看到什么

对方系统跳转到 Momoko 的授权页。没登录先登录后台账号，然后看到是哪个应用在请求，确认后跳回对方系统。停用的客户端不能登录。
