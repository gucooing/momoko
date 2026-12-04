# 用户通行证：使用权限、邀请与游戏接入

通行证是玩家的账号（注册、登录、安全、设备），游戏服务器（一台服务器就是一个应用）只管游戏和游戏账号。
两者之间只有一种关系：**这个通行证能不能用这台服务器**（使用权限）。没有「绑定 / 未绑定」。

游戏账号由游戏自己管：玩家用通行证登录游戏时，游戏服务端按通行证用户 id 找到他的账号，没有就新建一个。Momoko 不建游戏账号，也不保存「谁的号是哪个」，要用时问游戏。
不让某个玩家玩，是在游戏里封禁（GM 玩家页），通行证这边不另做一套。

## 1. 使用权限

- 每台服务器的使用权限（`game_servers.passport_access`）：
  - `public` 公开：所有通行证都能用，不用点任何东西。
  - `invite` 仅邀请：接受过这台服务器邀请的人才能用。
- 接受邀请后记一条 `passport_grants`（唯一 `(user_id, server_id)`，记接受的邀请 id），之后一直能玩。管理员也可以不用邀请码直接把人加进仅邀请的游戏（邀请 id 为空），或把人移出（删掉这一条：之后打不开这个游戏，正在玩的被踢下线，游戏里的号和数据不动；要处罚还是在游戏里封禁）。
- 公开改成仅邀请：没有接受过邀请的人不能再用，在线的经 MGP 踢下线（`POST /players/{pid}/kick`，pid 经下面的 `GET /passport/users/{uid}` 查到；查不到或游戏连不上就算了）。游戏数据不删，之后接受邀请或改回公开，登录的还是原来的号。
- 不能用时：游戏空间、自助服务、兑换码、启动票据都不能用；游戏账号和数据留在游戏里。

## 2. 邀请

- 一个邀请只对应一台服务器。每个邀请有邀请码（10 位，字母表 `BCDFGHJKLMNPQRSTVWXZ23456789`，不区分大小写）和邀请链接 `{passport.public_url}/invite/{code}`。
- 两种：
  - `open` 多人邀请：拿到就能用。可设次数上限（0 不限）、有效期、备注，可自定义邀请码。
  - `personal` 指定人邀请：管理员选多个人（已有的通行证，或直接填邮箱），每人生成一个只能用一次的邀请码；有邮箱的可以发邮件（邮件模板「通行证 · 游戏邀请」）。只有本人能用：指定账号的只有那个账号，指定邮箱的只有邮箱相同（不区分大小写）的通行证。
- 接受邀请：
  - 通行证网页上点「输入邀请码」弹出输入框，输入后看到是哪台服务器，确认接受。
  - 打开邀请链接到邀请页 `/invite/{code}`：显示服务器、游戏、有效期；没登录的先登录或注册（注册方式为「仅邀请」时凭邀请也能注册，指定邮箱的邀请预填邮箱；注册方式为「关闭」时只能登录已有账号），然后接受。
- 接受时：邀请可用（没作废、没过期、没用完）、是给我的 → 写 `passport_grants`，次数加一。已经能用的直接成功，不占次数。
- 作废的邀请不影响已经接受了它的人。
- 注册方式「仅邀请」：没有单独的注册邀请码；凭任意可用的游戏邀请注册，注册成功即接受这个邀请。

## 3. 游戏接入

### 3.1 登录：启动票据（v2）

客户端（启动器、APK、游戏内登录）先经浏览器授权拿到通行证会话，再向 Momoko 申请启动票据（`POST /api/v1/launch/apps/{appId}/ticket`），交给游戏服务端 SDK 的 `POST /passport/ticket-login` 换游戏会话。Momoko 只给能用这台服务器的通行证签发。

```
"lt2." + b64url(payload) + "." + b64url(HMAC-SHA256(应用密钥, "momoko-launch-ticket.v2." + b64url(payload)))
```

- 应用密钥是 Momoko 生成的客户端应用密钥（字符串的 UTF-8 字节），配置在游戏服务端（学マス：`momoko.app_id`、`momoko.app_secret`）。MGP 密钥不参与。
- b64url 为无填充的 base64url。payload 为紧凑 JSON，字段依次为：

| 字段 | 说明 |
|---|---|
| `aid` | 客户端应用 ID（`app_` + 16 个小写 base32 字符） |
| `sid` | Momoko 的服务器 id |
| `uid` | 通行证用户 id（`pp_` + UUID），游戏用它作为这个玩家的外部身份 |
| `jti` | 16 字节随机数的 b64url |
| `iat` / `exp` | 签发时间与过期时间（Unix 秒，`exp = iat + 120`） |

游戏服务端 `POST /passport/ticket-login {ticket}`：

1. 校验：前缀 `lt2.`、三段、payload 字段齐全且没有多余字段、`aid` 等于自己的应用 ID、签名（常量时间比较）、时间（`iat` 不晚于现在 60 秒以上、`exp` 晚于现在、`0 < exp - iat ≤ 300`）、`jti` 只能用一次（保留到票据过期）。失败 401 `INVALID_TICKET`。
2. 找账号：`uid` 对应的游戏账号；没有就新建一个（与注册相同的初始数据，服务端生成用户名、没有密码），并把 `uid` 记在这个账号上。一个 `uid` 在一台服务器上只对应一个账号，一个账号只属于一个 `uid`，记上以后不变。
3. 账号被封禁 403；成功后开会话，回复与以前相同（含 `playerId`）。

游戏服务端不判断能不能用：由 Momoko 在签发票据时判断；封禁由游戏自己判断。

### 3.2 MGP

Momoko 调用游戏服务端 MGP v1（签名、信封、错误码不变）。和通行证相关的：

- `GET /mgp/v1/passport/users/{uid}`：这个通行证在这台服务器上的游戏账号，`data` 为玩家条目（与 `/players` 列表里的条目相同）；还没进过游戏时 404 `PLAYER_NOT_FOUND`。通行证网页的游戏空间、自助服务、兑换码，以及启动器列表里的账号摘要都用它。
- 玩家条目（`/players`、`/players/{pid}`、上面的接口）带上 `passportUid`：这个账号属于的通行证用户 id，没有时为空串。GM 页面据此显示玩家属于哪个通行证。
- `POST /players/{pid}/kick`（已有）：服务器改成仅邀请时踢下线。

### 3.3 启动器接口

都要通行证访问令牌（`Authorization: Bearer`），路径在通行证 server 上。

- `GET /api/v1/launch/apps`：我现在能用、并且可以启动（游戏支持客户端启动、接入了 MGP、生成了客户端应用凭据、填好了这款游戏客户端必需的地址）的应用；玩过的在前（按最近启动倒序），其余按名称。
- `GET /api/v1/launch/apps/{appId}`：一个应用（单服务器客户端用），不能用时照常返回。应用 ID 不存在或不能启动时 400 `PASSPORT_APP_NOT_FOUND`。
- `POST /api/v1/launch/apps/{appId}/ticket`：签发启动票据 `{ticket, expiresIn: 120}`，并记一次启动。不能用 400 `PASSPORT_APP_NO_ACCESS`，应用 ID 不存在或不能启动 400 `PASSPORT_APP_NOT_FOUND`，应用密钥不可用 400 `PASSPORT_GAME_UNAVAILABLE`。

应用（`PassportLaunchApp`）：

```
{ appId, server, endpoints {sdk, game, resource}, icon, background,
  access: "ok" | "no_access",
  account: { playerId, displayId, account, nickname, level, avatarAsset } | null,   // 我在游戏里的号（没进过游戏、不能用或游戏连不上时为 null）
  lastLaunchAt }                                                                     // 最近一次启动（没启动过为 null）
```

不能用（`no_access`）时，客户端引导玩家用浏览器打开通行证的 `{passport 地址}/invite`（弹出输入邀请码），接受后回来刷新。第一次登录时游戏自动建号。

## 4. Momoko 保存的东西

- `passport_grants`：加入了哪些仅邀请的游戏（接受邀请或管理员添加，见 1）。
- `passport_invites`：邀请（见 2）。
- `passport_plays`：游玩记录，每个通行证每台服务器一行：第一次和最近一次启动的时间，以及最近一次从游戏读到的账号摘要（pid、游戏内 ID、昵称、等级、头像），只是游戏数据的缓存，以游戏为准。签发启动票据时写入或更新启动时间；向游戏查到账号时刷新摘要。
- 不保存游戏账号的归属。

## 5. 后台（用户通行证，权限 game:passport）

每个接口只做一件事，改动类接口不返回数据（页面改完自己重新取）；见 `api/proto/v1/passport_admin.proto`。

- 账号：列表（搜索、按状态筛选）、详情、停用 / 启用、重置密码、修改邮箱、关闭两步验证、撤销注销、删除。
- 账号详情是单独的页面 `/game/passport/users/:id`：账号信息与操作、能玩的游戏（能不能玩、怎么加入的、游戏里的号；可以添加仅邀请的游戏、移出，封禁去 GM 玩家页）、登录设备（一台下线 / 全部下线）、登录记录。
- 「游戏」标签：选一个游戏，列出加入了它的人，可以添加（不用邀请码）、移出；公开的游戏只说明所有人都能玩。加人、移出与账号页用同一组接口（`PUT` / `DELETE /api/v1/game/passport/users/{user_id}/games/{server_id}`），成员列表是 `GET /api/v1/game/passport/servers/{server_id}/members`。
- 邀请：列表、详情、接受了它的人、新建、作废、发邀请邮件。
- 设置。
