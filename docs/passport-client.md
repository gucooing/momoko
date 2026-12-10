# 游戏客户端接入通行证

给启动器、Android Hook、游戏内登录的开发者：客户端怎么用通行证登录、进哪台服务器、怎么上传日志；以及游戏服务端怎么校验启动票据。

客户端只连 Momoko 的**用户端**（通行证端口，默认 22634，对外地址见 系统设置 → 常规）。客户端不接触玩家的账号和密码，一律经浏览器授权登录。

## 回包格式

所有接口回 JSON：

```json
{ "code": 200, "message": "success", "data": { } }
```

出错时 HTTP 状态与 `code` 相同（400、401 等），`message` 是错误码，如 `PASSPORT_AUTH_PENDING`。字段名小驼峰，int64 是字符串，时间是 RFC3339。

登录后的接口带请求头 `Authorization: Bearer <访问令牌>`。

## 1. 登录：浏览器授权

```
客户端                         Momoko                       浏览器（玩家）
  │ POST /api/v1/auth/client  ─▶ │
  │ ◀─ deviceCode, userCode      │
  │ 打开 /authorize?code=userCode ────────────────────────────▶ │ 登录、确认
  │ 每 2 秒 POST /api/v1/auth/client/token ─▶ │
  │ ◀─ 令牌（玩家确认之后）       │
```

**发起** `POST /api/v1/auth/client`

| 字段 | 说明 |
| --- | --- |
| `game` | 客户端所属的游戏（`gakumas`、`azurpromilia`、`overfield`）；Momoko 启动器本身为空 |
| `deviceId` | 客户端第一次运行时生成并保存的随机 ID；同一设备只保留一个会话 |
| `device` | 设备名，显示在授权页和「登录设备」里 |
| `serverId` | 客户端已经选好的服务器；`game` 不为空而它为空时，玩家在授权页选一台 |
| `verifyCode` | 授权页是否显示 `userCode` 让玩家核对（客户端自己也显示时为 true） |

回 `deviceCode`（只给客户端）、`userCode`（`XXXX-XXXX`）、`interval`（轮询间隔，秒）、`expiresIn`（有效秒数，600）。

同一 IP 10 分钟内最多发起 30 次，超过回 `PASSPORT_TOO_MANY_REQUESTS`。

**打开授权页** `{用户端对外地址}/authorize?code=<userCode>`，用系统浏览器或内嵌 WebView。玩家没登录会先登录，然后确认或拒绝。

**领取** `POST /api/v1/auth/client/token`，`{deviceCode}`，每 `interval` 秒一次：

| 回包 | 含义 | 客户端怎么办 |
| --- | --- | --- |
| 200，令牌 | 玩家已确认 | 保存令牌，`deviceCode` 作废 |
| `PASSPORT_AUTH_PENDING` | 还没确认 | 继续轮询 |
| `PASSPORT_AUTH_SLOW_DOWN` | 轮询太快 | 间隔加 2 秒 |
| `PASSPORT_AUTH_DENIED` | 玩家拒绝了 | 停止 |
| `PASSPORT_AUTH_EXPIRED` | 过期或已领取 | 重新发起 |

令牌：`accessToken`、`refreshToken`、`expiresIn`、`serverId`（授权的服务器；Momoko 启动器为空）。

## 2. 令牌

| 令牌 | 有效期 | 用途 |
| --- | --- | --- |
| 访问令牌 | 1 小时 | 放在 `Authorization` 头里 |
| 刷新令牌 | 通行证设置的会话天数（默认 30 天） | 换新令牌 |

刷新：`POST /api/v1/auth/refresh`，`{refreshToken}`，回一对新令牌，旧刷新令牌作废。回 401 时会话已失效（玩家在别处退出、改了密码、被停用），重新走浏览器授权。

退出：`POST /api/v1/auth/logout`。

## 3. 选服务器、启动

| 接口 | 作用 |
| --- | --- |
| `GET /api/v1/launch/servers` | 玩家能玩的服务器，玩过的按最近启动在前，其余按名称 |
| `GET /api/v1/launch/servers/{serverId}` | 查一台（单服务器客户端用） |
| `POST /api/v1/launch/servers/{serverId}/ticket` | 申请启动票据 |

每台服务器：

| 字段 | 说明 |
| --- | --- |
| `server` | 服务器 id、名称、游戏、运行状态、在线人数等 |
| `endpoints` | 客户端连接的地址：`sdk`、`game`、`resource`（为空的用官方的） |
| `account` | 玩家在这台服务器上的游戏账号；没进过游戏时为空 |
| `access` | `ok` 能玩；`no_access` 没加入（引导玩家去通行证网页输入邀请码）；`banned` 被封禁（见 `ban`） |
| `ban` | `access` 为 `banned` 时的封禁：`until` 截止时间（为空是永久）、`reason` 原因，照着显示给玩家 |
| `ready` | false 时服务器暂时不能启动，只提示即可 |

申请票据的错误：`PASSPORT_LAUNCH_NO_ACCESS` 没加入这台服务器；`PASSPORT_LAUNCH_BANNED` 被禁止使用这台服务器；`PASSPORT_GAME_UNAVAILABLE` 服务器暂时启动不了；`PASSPORT_SERVER_NOT_FOUND` 服务器不存在或游戏不支持客户端启动。

拿到票据后交给这台服务器的 SDK（游戏服务端的 `POST /passport/ticket-login`）换游戏会话。票据 120 秒内有效，只能用一次。封禁只在 Momoko：被封禁的通行证申请不到票据。

## 4. 启动票据（游戏服务端实现）

```
lt2.<b64url(payload)>.<b64url(HMAC-SHA256(应用密钥, "momoko-launch-ticket.v2." + b64url(payload)))>
```

- 应用密钥：服务器的客户端应用密钥（UTF-8 字节），配置在 `momoko.app_secret`。b64url 不带填充。
- payload 是紧凑 JSON：

| 字段 | 说明 |
| --- | --- |
| `aid` | 客户端应用 ID（`app_` + 16 个小写 base32 字符） |
| `sid` | Momoko 的服务器 id |
| `uid` | 通行证用户 id（`pp_` + UUID） |
| `jti` | 16 字节随机数的 b64url |
| `iat` / `exp` | 签发、过期时间（Unix 秒，`exp = iat + 120`） |

`POST /passport/ticket-login {ticket}` 要做的：

1. 校验，失败回 401 `INVALID_TICKET`：
   - 前缀 `lt2.`、三段、payload 字段齐全且没有多余字段
   - `aid` 等于自己的应用 ID
   - 签名正确（常量时间比较）
   - `iat` 不比现在晚 60 秒以上，`exp` 晚于现在，`0 < exp - iat ≤ 300`
   - `jti` 没用过（记到票据过期）
2. 找 `uid` 对应的游戏账号，没有就新建一个，把 `uid` 记在账号上。一个 `uid` 在一台服务器上只对应一个账号，记上以后不变。
3. 开会话。

能不能玩（加入、封禁）由 Momoko 在签发时判断，游戏服务端不用再查，也没有账号封禁。游戏服务端要提供 MGP 踢下线（`POST /players/{pid}/kick`）：作废这个号的全部登录凭据，在线的断开，不在线也成功；Momoko 在封禁、移出、停用或删除通行证时调用它，之后玩家要重新申请票据。

## 5. 上传客户端日志

`POST /api/v1/client-logs`（要登录）。请求体可以 gzip 压缩（`Content-Encoding: gzip`）。

| 字段 | 说明 |
| --- | --- |
| `game` | `gakumas`、`azurpromilia`、`overfield` |
| `serverId` | 当前服务器，还没选时为空 |
| `reason` | `exception` 异常、`crash` 崩溃、`fatal` 初始化失败（以上自动上传）；`manual` 玩家手动上传 |
| `summary` | 摘要，最多 512 字 |
| `note` | 玩家填的说明，最多 500 字 |
| `device` | 设备，最多 200 字 |
| `clientVersion` | 客户端版本，最多 64 字 |
| `occurredAt` | 出错时间（Unix 毫秒），0 为上传时间 |
| `content` | 日志原文 |

限制：

- 请求体压缩后不超过 8 MiB，解压后不超过 32 MiB。
- 每个通行证用户每小时最多 30 份，超过回 `PASSPORT_CLIENT_LOG_RATE_LIMITED`。
- 每个通行证用户在每个游戏只保留最新 5 份。
- 字段不对回 `PASSPORT_CLIENT_LOG_INVALID`，太大回 `PASSPORT_CLIENT_LOG_TOO_LARGE`。

管理员在 GM 运营里查看，见 [GM 运营](gm.md)。

## 6. 付款

客户端不调 Momoko 的支付接口，只向自己的游戏服务端下单，拿到付款页地址后打开。见[支付接入](pay-integration.md)。

## 7. 取 Hook 包

启动器和安卓客户端的 Hook 从 Momoko 取，要通行证访问令牌，只给能玩这台服务器的玩家。拿到的只有加密包，包里的信息解密后才看得到；每次启动都要申请这个版本的密钥：

| 接口 | 作用 |
| --- | --- |
| `GET /api/v1/launch/servers/{serverId}/hooks/{platform}` | 现在的包是哪个版本：`id`、`sha256`、`size`、`publicKey` |
| `GET /api/v1/launch/servers/{serverId}/hooks/{platform}/{id}` | 下载加密包（`application/octet-stream`，不是 JSON 信封）；`id` 和缓存的一样时不用下载 |
| `POST /api/v1/launch/servers/{serverId}/hooks/{platform}/{id}/key` | `{request}`：用 `publicKey` 加密的会话密钥；回 `{key}`：用会话密钥加密的版本密钥 |

`platform` 为 `windows` 或 `android`。解密后读包头部的 `client`（对应的游戏客户端版本，如 `1.1.12`）：安卓与安装包的游戏版本比较，相同时使用、比安装包新时提示更新安装包、比安装包旧时用安装包内置的 Hook；Windows 启动器不比较，只显示。包的格式、加密方式、每一步怎么做和错误代码见[客户端 Hook](client-hook.md#客户端怎么取)。
