# 用户与权限

管理后台的账号、角色和权限。玩家账号是另一套，见[用户通行证](passport.md)。

菜单：管理 → 用户与权限（用户 / 角色 / 菜单 三个标签）。

## 权限怎么来的

```
用户 ──属于──▶ 角色 ──分配了──▶ 菜单和按钮 ──每个写着──▶ 权限码
```

- 每个菜单、按钮写一个权限码（可以不写）。给角色勾选菜单和按钮，角色就有了这些权限码。
- 用户的权限是他所有**启用中**角色的权限合起来。
- 菜单出现在侧边栏的条件：角色勾选了它。按钮显示、接口能调的条件：有它的权限码。
- 一个用户至少有一个角色；不分配时给「无权限」。

内置角色（不能删）：

| 角色 | 权限 |
| --- | --- |
| 超级管理员 | `*`，全部权限，看到全部菜单。初始化时创建的管理员就是它 |
| 无权限 | 没有权限；注册的新用户和没分配角色的用户用它 |

## 用户

- 新建、编辑、删除、启用 / 停用，可批量改状态和角色（内置超级管理员会被跳过）。
- 管理员重置密码后，这个用户所有登录都下线。
- 每个人在 个人中心 改自己的资料、密码、头像（要先在[系统设置 → 储存](system.md#储存)选好存放位置）、外观，看登录设备和登录记录。

## 登录

在 系统设置 的「登录」一节设置（只对之后的登录生效，已登录的不受影响）：

| 设置 | 默认 | 说明 |
| --- | --- | --- |
| 开放注册 | 关 | 关闭时只能由管理员建账号 |
| 注册须验证邮箱 | 关 | 要先配好邮件 |
| 用户名登录 | 开 | 用户名或邮箱 + 密码 |
| 邮箱验证码登录 | 关 | 要先配好邮件 |
| 访问令牌有效期 | 60 分钟 | |
| 刷新令牌有效期 | 14 天 | 这么久没用过就要重新登录 |
| 失败锁定次数 | 5 | 同一账号 + 同一 IP 连续失败这么多次就锁定；0 不锁 |
| 锁定时长 | 15 分钟 | |

忘记密码用邮箱验证码重置，重置后所有登录下线。

## 站内消息

顶栏的消息。有 `system_config:edit` 的管理员可以发通知给所有启用中的用户。

## 权限码

| 权限码 | 允许 |
| --- | --- |
| `*` | 全部（超级管理员） |
| `user:view` `user:add` `user:edit` `user:delete` | 查看、新建、编辑、删除用户 |
| `role:view` `role:add` `role:edit` `role:delete` | 查看、新建、编辑、删除角色 |
| `menu:view` `menu:add` `menu:edit` `menu:delete` | 查看、新建、编辑、删除菜单 |
| `system_config:view` `system_config:edit` | 查看、修改系统设置；查看操作记录；发站内通知 |
| `system:update` | 检查和安装更新 |
| `terminal` | 文件管理（整台机器的文件） |
| `shell:use` | 本机终端：以 Momoko 进程的身份执行任意命令 |
| `file:share` | 文件分享 |
| `file:source` | 管理文件来源 |
| `instance:manage` | 应用：增删改、控制台、应用目录的文件 |
| `docker:view` | 查看 Docker |
| `docker_config:edit` | 改 Docker 连接设置 |
| `docker_container:manage` | 管理容器 |
| `docker_image:manage` | 管理镜像 |
| `docker_network:manage` | 管理 Docker 网络 |
| `network:manage` | 端口转发 |
| `tunnel:manage` | 内网穿透 |
| `monitor:view` `monitor:edit` | 查看性能监控；改监控设置、清空历史 |
| `task:manage` | 查看和操作所有后台任务 |
| `node:view` | 查看节点、切换到节点 |
| `node:manage` | 添加、编辑、删除节点 |
| `api_key:view` | 「API Key」标签 |
| `api_key:manage` | 查看所有人的 API Key，吊销、延期、删除别人的 |
| `oidc:view` `oidc:edit` | 查看、修改 OIDC 设置和客户端 |
| `iqcheck:view` `iqcheck:edit` | 查看智商检测；修改并手动检测 |
| `agent:use` | 使用 Code：在服务器上运行 Agent（等于能在服务器上执行命令） |
| `agent:manage` | 管理大家共用的运行时和官方账户 |
| `agent:admin` | 查看和清理所有人的 Agent 会话与配置，添加共享的接口、MCP、技能 |
| `game:server` | 游戏服务器：接入、托管、设置、更新 |
| `game:gm` | GM 运营：所有服务器的全部 GM 操作，审批玩家申请 |
| `game:passport` | 用户通行证：玩家账号、邀请、通行证设置 |
| `game:hook` | 客户端 Hook：上传、删除启动器与安卓客户端用的 Hook 包 |
| `pay:view` | 查看商户、订单、钱包 |
| `pay:merchant` `pay:order` `pay:wallet` | 管理商户；处理订单；调整余额 |
| `sponsor:manage` | 赞助：通行证赞助页上的赞助渠道和每月成本 |

只用于节点授权的两项（本机只要登录就能用，见[多节点](node.md)）：`system:status` 机器状态，`ssh:manage` SSH 主机与终端。

`shell:use`、`agent:use`、`terminal` 都等于能动这台机器，只给信得过的人。

## 接口鉴权

给开发者：每个接口在 proto 方法上声明鉴权，由 `pkg/access` 的中间件统一执行。没有声明的接口，程序启动时报错。

```proto
option (momoko.access) = {permission: "docker:view"};
```

| 写法 | 含义 |
| --- | --- |
| `public: true` | 不用登录 |
| `login: true` | 登录即可（管理端是后台账号，通行证端口是通行证账号） |
| `permission: "<权限码>"` | 登录且有这个权限码 |
| `merchant: true` | 支付商户签名（只在通行证端口） |
| `node: true` | 节点之间调用（gRPC） |

WebSocket、下载、上传分片等不走 proto 的路由，由服务的 `Routes()` 列出，每条同样写明鉴权；另外还有「API Key」（MCP 用）和「凭证」（下载凭证、分享链接）两种。

管理端（22633）和通行证（22634）是两个 server：管理端的令牌在通行证端口无效，反之亦然。
