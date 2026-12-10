# Momoko

Momoko 是自托管的服务器管理面板：一个程序，自带网页界面，装好后在浏览器里管理服务器。它也能托管、运营游戏服务器，给玩家提供账号与支付，还能在服务器上运行 AI 编程 Agent。

## 功能

**服务器**

- 系统状态与历史监控、本机终端
- 文件管理：本地磁盘、S3 / OSS、FTP、WebDAV，在线编辑，对外分享
- 应用：把任意程序作为常驻进程运行，带控制台、开机自启、崩溃重启
- Docker：容器、镜像、网络
- 端口转发（TCP / UDP）、内网穿透（内置 frps）、Web SSH
- 多节点：一个面板管理多台装了 Momoko 的机器

**游戏**

- 游戏服务器：托管本机服务端（启停、配置、更新），或只接入远程服务端做运营
- GM 运营：玩家、邮件、兑换码、运营活动、玩家自助
- 用户通行证：玩家账号、邀请制服务器、启动器登录
- 支付：玩家余额（M 币）和商户接口，游戏服务端按接口接入
- 赞助：通行证里的赞助页，列出赞助渠道和每月成本

目前支持的游戏：学園アイドルマスター、蓝色星原、开放空间。

**AI**

- Code：在服务器上运行 Claude Code、Codex 等 Agent 写代码
- Momoko MCP：让 AI 凭 API Key 操作 Momoko
- 智商检测：定时向模型接口发题，公开展示回答

**账号与系统**

- 用户、角色、菜单与按钮权限
- OIDC 身份提供方：其他系统可以用 Momoko 账号登录
- 外观主题、站内消息、操作记录、后台任务、在线更新

## 快速开始

1. 从 [Releases](https://github.com/gucooing/momoko/releases) 下载对应系统的压缩包并解压。
2. 运行 `momoko`（Windows 上双击 `momoko.exe`）。
3. 浏览器打开 `http://<服务器地址>:22633`，按初始化向导选数据库（SQLite / MySQL / PostgreSQL）、创建管理员。

要长期运行，装成系统服务（开机自启、后台运行、可在网页里在线更新）：

```bash
momoko install
```

| 端口 | 用途 |
| --- | --- |
| 22633 | 管理后台 |
| 22634 | 用户通行证（玩家用） |
| 22733 | gRPC，给其他 Momoko 接入本机 |

## 文档

**使用**

- [安装与运行](docs/install.md)
- [用户与权限](docs/access.md)
- [系统设置](docs/system.md)
- [监控](docs/monitor.md)
- [应用](docs/instance.md)
- [文件与分享](docs/file.md)
- [Docker](docs/docker.md)
- [端口转发](docs/network.md)
- [内网穿透](docs/tunnel.md)
- [SSH 与终端](docs/ssh.md)
- [多节点](docs/node.md)
- [任务](docs/task.md)
- [外观主题](docs/theme.md)
- [OIDC 身份提供方](docs/oidc.md)
- [Code（Agent）](docs/agent.md)
- [Momoko MCP](docs/mcp.md)
- [智商检测](docs/iqcheck.md)
- [游戏服务器](docs/game-server.md)
- [GM 运营](docs/gm.md)
- [用户通行证](docs/passport.md)
- [支付](docs/pay.md)
- [赞助](docs/sponsor.md)
- [客户端 Hook](docs/client-hook.md)

**接入**

- [支付接入（商户）](docs/pay-integration.md)
- [游戏客户端接入通行证](docs/passport-client.md)

**开发**

- [开发与构建](docs/development.md)

## 许可证

[MIT](LICENSE)
