# Momoko 支付接入

Momoko 支付对所有应用和游戏只有一套接口：商户接口（下单、查单、关单）、付款页和支付结果通知。任何应用、游戏服务端都按本文接入，不为某个游戏、某个平台另开支付接口。

职责边界：

| 谁 | 负责什么 |
| --- | --- |
| Momoko | 商户与密钥、订单、付款页（玩家用通行证余额付款）、支付结果通知、退款 |
| 商户（应用或游戏服务端） | 定价、把自己的商品和玩家的购买对应到订单、按通知或查单结果发货与回收、对自己的客户端提供下单入口 |
| 客户端（游戏客户端、启动器、Hook、App） | 向**自己的服务端**下单拿到付款页地址、打开付款页、等待结果、玩家放弃时请服务端关单 |

商户私钥只在商户服务端。客户端不调用商户接口，也不判断是否付款成功；发货只以 Momoko 的通知或商户服务端的查单结果为准。

## 基本概念

- **金额**：M 币的整数最小单位，1 M 币 = 100。不涉及现实货币。
- **商户**：在 Momoko 管理端「支付 → 商户」创建。
  - 通用商户：商户号形如 `mch_…`，通知地址由商户填写。
  - 游戏服务器商户：在游戏服务器的「连接设置 → 接入支付」生成。商户号是这台服务器的客户端应用 ID，通知地址是填写的游戏服务端根地址加上这款游戏的通知路径（游戏适配器的 `pay_notify_path`，现有游戏都是 `/pay/notify`）。
- **密钥**：RSA 2048，SHA256withRSA（PKCS#1 v1.5）。私钥为 base64 的 PKCS#8 DER，公钥为 base64 的 PKIX DER，都是单行。
  - 新建商户或更换密钥时，Momoko 只显示一次「商户私钥」和「平台公钥」，由商户保存。
  - 商户私钥签商户的请求，平台公钥验 Momoko 的通知。更换密钥后旧的商户私钥立即失效。
  - 托管的游戏服务器由 Momoko 把两把密钥写进服务端配置（`pay.merchant_private_key`、`pay.platform_public_key`）。
- **用户**：付款人是通行证用户，下单时用通行证用户 id（`pp_…`）指明。游戏服务端从启动票据或自己的账号绑定得到它。
- **订单号**：`merchantOrderNo` 是商户自己的订单号，`orderNo` 是 Momoko 的订单号。

## 签名

商户请求与 Momoko 通知用同一种签名，放在四个请求头里：

| 请求头 | 内容 |
| --- | --- |
| `X-Momoko-Merchant` | 商户号 |
| `X-Momoko-Timestamp` | Unix 秒，与对方时钟相差不能超过 5 分钟 |
| `X-Momoko-Nonce` | 随机串，最长 64 字符；同一商户 10 分钟内不能重复 |
| `X-Momoko-Signature` | base64(SHA256withRSA(签名串)) |

签名串是下面五项各占一行（每行以 `\n` 结尾，最后一行后面也有 `\n`）：

```
大写的请求方法
路径与查询（发送时的原样，如 /api/v1/pay/merchant/orders/A001）
时间戳
随机串
请求体原文（没有请求体时为空行）
```

签名的请求体必须是实际发送的字节。验签失败、时间戳超出范围或随机串重复时，Momoko 回 401 `PAY_SIGNATURE_INVALID`。商户验 Momoko 的通知也按这三条规则判断。

## 商户接口

地址是通行证（用户端）对外地址，即 Momoko「系统设置 · 常规」的用户端对外地址，例如 `https://user.example.com`。请求体是 JSON。

回包统一为 `{code, message, data}`：`code` 为 200 时 `data` 是订单，否则 `message` 是错误码。订单是 protojson：字段名小驼峰，int64（金额）是字符串，时间是 RFC3339。

### 下单

`POST /api/v1/pay/merchant/orders`

```json
{
  "merchantOrderNo": "A001",
  "userId": "pp_…",
  "amount": "499",
  "subject": "60 钻石",
  "attach": "",
  "expireTime": "2026-12-05T12:30:00Z"
}
```

- `merchantOrderNo`：字母、数字、`_` 与 `-`，最长 64。同一商户同一订单号只建一次：内容相同时返回已有订单，内容不同回 `PAY_ORDER_CONFLICT`。
- `amount`：大于 0 的最小单位金额。
- `subject`：玩家在付款页、钱包里看到的商品名，最长 128。
- `attach`：商户附加数据（最长 512），通知时原样带回。
- `expireTime`：支付截止时间，由商户决定，必须晚于现在。过了截止时间仍未付款，订单变为 `expired`。

回包里的订单带 `payUrl`（付款页地址，`{用户端对外地址}/pay/{orderNo}`），交给玩家打开。Momoko 没有设置用户端对外地址时下单失败。

### 查单与关单

- `GET /api/v1/pay/merchant/orders/{merchantOrderNo}`：订单当前状态，也带 `payUrl`。
- `POST /api/v1/pay/merchant/orders/{merchantOrderNo}/close`（请求体 `{}`）：关闭待支付的订单。已付款的订单不能关闭，回 `PAY_ORDER_NOT_OPEN`；商户应再查一次单，按已支付处理。

### 订单

| 字段 | 说明 |
| --- | --- |
| `orderNo` | Momoko 订单号 |
| `merchantId` | 商户号 |
| `merchantOrderNo`、`userId`、`amount`、`subject`、`attach` | 下单时的内容 |
| `status` | `created` 待支付、`paid` 已支付、`closed` 已关闭（商户或管理员关单）、`expired` 已超时、`refunded` 已退款 |
| `createTime`、`expireTime`、`paidTime`、`closedTime`、`refundedTime` | 各状态的时间 |
| `payUrl` | 付款页；只有商户接口的回包有，通知里没有 |

状态只会这样变化：`created` → `paid` → `refunded`，或 `created` → `closed` / `expired`。退款由 Momoko 管理员操作。

### 错误码

| 错误码 | 含义 |
| --- | --- |
| `PAY_SIGNATURE_INVALID`（HTTP 401） | 签名、时间戳或随机串不对，或商户不存在 |
| `PAY_MERCHANT_DISABLED` | 商户已停用 |
| `PAY_INVALID_ARGUMENT` | 参数不合法（订单号、金额、截止时间等） |
| `PAY_USER_NOT_FOUND` | 通行证用户不存在 |
| `PAY_ORDER_NOT_FOUND` | 订单不存在 |
| `PAY_ORDER_CONFLICT` | 同一订单号已用不同内容下过单 |
| `PAY_ORDER_NOT_OPEN` | 订单不是待支付，不能关闭 |

## 支付结果通知

订单变为 `paid` 或 `refunded` 时，Momoko 用这个商户专用的平台私钥签名，把订单（与商户接口 `data` 相同的 JSON，不带信封）`POST` 到商户的通知地址。

- **验签**：按「签名」一节用平台公钥验。商户号请求头必须是自己的商户号。
- **回应**：处理成功后回任意 2xx，通知即送达。非 2xx 或连不上时，Momoko 会继续通知：订单的付款循环每秒重试一次，之后定时任务每 5 分钟再补发未送达的。
- **幂等**：同一订单的同一状态可能通知多次，商户要按 `merchantOrderNo` 去重，发货和回收都只做一次。
- **顺序**：`refunded` 一定在 `paid` 之后。商户在收到 `refunded` 前已发货的，要回收；还没发货的，不再发货。

`closed` 和 `expired` 不通知。商户需要时用查单接口确认。

## 付款页

`payUrl` 是 Momoko 用户端的页面。玩家要用下单时指定的那个通行证用户登录，确认后用余额付款。

- 客户端可以在系统浏览器打开它，也可以在内嵌 WebView 里打开。内嵌 WebView 要和客户端的通行证登录共用网页登录状态，否则玩家需要再登录一次。
- 付款页只是付款入口，不会回调客户端。客户端通过自己的服务端得知结果：轮询服务端的查单接口，服务端在订单待支付时向 Momoko 查单。

## 商户服务端怎么做

每个商户服务端对自己的客户端只提供一套下单入口，所有平台、所有客户端共用，不为某个客户端单独做一套。推荐的形状（学園アイドルマスター 服务端的 SDK `/pay/orders`）：

| 接口 | 作用 |
| --- | --- |
| 下单 | 客户端给出自己的商品 id（以及客户端登记的购买），服务端定价、在 Momoko 下单，回订单号和 `payUrl` |
| 查单 | 回订单状态；订单待支付时向 Momoko 查单并按结果结算（不依赖通知是否先到） |
| 关单 | 玩家放弃付款时调用；已付款的订单按已支付返回 |

要点：

1. 金额由服务端定，客户端只给商品 id。
2. 下单时就确定这笔订单买什么、给哪个账号，发货只按订单内容来。
3. 收到 `paid`（通知或查单）时在玩家数据里发货并记下订单号，重复的通知不再发；收到 `refunded` 时回收。
4. 客户端声称付款成功时，服务端只认已支付的订单。

客户端（游戏 Hook、启动器、App）只和自己的服务端打交道：下单拿 `payUrl`，打开付款页，轮询查单直到 `paid`，玩家关闭时调关单。客户端怎么把结果交给游戏（例如交给 Unity IAP），由各自的 Hook 决定。

## 现有接入

| 游戏 | 服务端 | 客户端 |
| --- | --- | --- |
| 学園アイドルマスター（`gakumas`） | 游戏服务器商户；SDK `POST /pay/orders`、`GET` / `DELETE /pay/orders/{id}`（SDK ID token 认证），通知 `/pay/notify` | PC 启动器 Hook 与 Android Hook 都把 Unity IAP 的商店换成本地商店，用同一组 `/pay/orders`；PC 在系统浏览器打开付款页，Android 在应用内 WebView 打开 |
| 蓝色星原（`azurpromilia`） | 游戏服务器商户；游戏协议下单（18035/18038 的 `ext_info` 带 `payUrl`），通知 `/pay/notify` | 启动器在系统浏览器打开付款页，游戏内提示框等待结果 |
| 开放空间（`overfield`） | 游戏服务器商户；游戏协议 2101 下单得到订单号，SDK `POST /pay/orders/{订单号}/pay` 在 Momoko 下单并回 `payUrl`，`GET /pay/orders/{订单号}` 查单、`POST /pay/orders/{订单号}/close` 关单（票据登录回包的 `authToken` 认证）；金额为商品的人民币分 1:1 换成 M 币最小单位；通知 `/pay/notify` | 启动组件接管游戏 SDK 层的付款（不经 QuickSDK）：PC 由启动器在系统浏览器打开付款页、对话框等待结果，安卓在应用内打开付款页 |

## 接入检查清单

- [ ] 在 Momoko 建好商户（或给游戏服务器「接入支付」），保存好商户私钥与平台公钥
- [ ] 下单、查单、关单的请求都按「签名」一节签名，请求体签的就是发出的字节
- [ ] 通知验签、按 `merchantOrderNo` 去重、处理成功才回 2xx
- [ ] 发货只认 `paid`，`refunded` 要回收
- [ ] 客户端不持有商户私钥，不调用商户接口
- [ ] 每个商户服务端只有一套对客户端的下单入口，各平台共用
