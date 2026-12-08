# 安装与运行

## 下载

[Releases](https://github.com/gucooing/momoko/releases) 里每个版本有：

| 文件 | 内容 |
| --- | --- |
| `momoko_<版本>_<系统>-<架构>.zip / .tar.gz` | 程序、`configs/config.yaml`、README、LICENSE |
| `momoko_<版本>_games.zip` | 游戏图片素材（用到游戏功能时才需要，见 [系统设置 → 储存](system.md#储存)） |

系统：Windows、Linux、macOS、NetBSD；架构：amd64、arm64（Linux 另有 ppc64le、riscv64）。

## 直接运行

解压后在目录里运行 `momoko`（Windows 双击 `momoko.exe`）。配置读 `./configs`，数据放 `./data`。关掉窗口就停了，适合先试用。

浏览器打开 `http://<服务器地址>:22633` 进入初始化向导：

1. 选数据库：SQLite（填文件路径，不存在会自动创建）、MySQL 或 PostgreSQL（填地址、用户名、密码、库名）。可以先测试连接。
2. 创建超级管理员：用户名、密码、邮箱、昵称。没有默认账号。
3. 确认。Momoko 建表、写入内置菜单和角色，把数据库配置和新生成的 `auth.secret` 写进 `configs/config.yaml`，创建 `data/initialized.json`，然后自动重启进入正常模式。

初始化完成前只有向导可用，用户通行证端口不开。

## 安装成系统服务

```bash
momoko install                              # 会问安装目录和后台端口，回车用默认值
momoko install -y                           # 不提问，全用默认值
momoko install -dir /data/momoko -port 8080 -y
```

| 系统 | 默认安装目录 | 服务 | 日志 |
| --- | --- | --- | --- |
| Linux | `/opt/momoko` | systemd，root 运行 | `journalctl -u momoko -f` |
| macOS | `/usr/local/momoko` | launchd，root 运行 | `<安装目录>/logs/momoko.log` |
| Windows | `C:\Program Files\Momoko` | Windows 服务，LocalSystem 运行 | `<安装目录>\logs\momoko.log` |

- 程序、`configs`、`data` 都在安装目录里。目录里已经有 Momoko 的配置和数据就直接沿用。
- 需要管理员权限时自动申请：Windows 弹一次 UAC，Linux / macOS 用 sudo 重新运行。
- 开机自启、后台运行、不用登录。
- 安装目录加进 PATH（Linux / macOS 在 `/usr/local/bin` 建 `momoko` 链接）。
- 防火墙：Windows 放行 `momoko.exe`；Linux 上 ufw 或 firewalld 在运行时放行后台端口和通行证端口。

管理命令：

| 命令 | 作用 |
| --- | --- |
| `momoko status` | 服务状态和面板地址 |
| `momoko start` / `stop` / `restart` | 启动、停止、重启 |
| `momoko run` | 在前台运行已安装的 Momoko，看输出排查问题（先 `momoko stop`） |
| `momoko uninstall` | 删除服务；程序、配置和数据留在安装目录 |
| `momoko -version` | 显示版本 |

## 更新

装成系统服务后，在 系统设置 → 版本更新 里更新：

- **从 GitHub 更新**：按更新通道（正式版 / 测试版）取最新版本，下载本机系统对应的包，校验后替换。
- **上传程序**：上传下载好的程序文件，校验后替换。

替换后服务退出，由系统服务管理器拉起新程序；旧程序留在安装目录的 `momoko.old`（Windows 为 `momoko.exe.old`）。直接运行（不是系统服务）时不能在线更新。

也可以下载新版本，用新程序运行 `momoko install`：替换已安装的程序并重启服务，新程序起不来时自动换回旧的。

默认每天自动检查一次更新（系统设置 → 常规 可关）；再打开「自动安装」，发现新版本就自动下载、安装、重启。超级管理员进工作台时也会检查，有更新时弹窗显示更新内容。

## 端口

| 默认端口 | 配置项 | 用途 | 要对外开放吗 |
| --- | --- | --- | --- |
| 22633 | `server.http.addr` | 管理后台 | 管理员能访问即可 |
| 22634 | `passport.addr` | 用户通行证：玩家网页、启动器、支付商户接口 | 有玩家时要 |
| 22733 | `server.grpc.addr` | 其他 Momoko 作为主控接入本机 | 只对主控开放 |

gRPC 默认不加密。对公网开放时配上证书，或放在 TLS 反向代理后面，主控添加节点时勾选「使用 TLS」：

```yaml
server:
  grpc:
    tls_cert_file: ./configs/grpc.crt
    tls_key_file: ./configs/grpc.key
```

不需要通行证时设 `passport.enabled: false`。全部配置项见[开发与构建 → 配置文件](development.md#配置文件)。

## 反向代理

用 Nginx 等放在前面时：

- 管理后台和通行证用两个域名分别代理到 22633、22634。
- 要转发 WebSocket（终端、控制台、日志都用它）。
- 在 系统设置 → 常规 里填两个对外地址，分享链接、邀请链接、付款页、OIDC 都用它们拼地址。
- 代理不在本机或内网时，把它的地址填进 `server.http.trusted_proxies`，否则取不到用户真实 IP。
