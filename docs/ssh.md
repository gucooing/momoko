# SSH 与终端

在浏览器里开终端：本机终端，或者 SSH 到别的服务器。

## 悬浮终端

页面上随时打开的终端窗口，可以开多个标签，切页面不断开。点「+」选（和 Agent 工作区里新建终端是同一个选择列表）：

- **本机终端**：在 Momoko 所在的机器上开一个 shell，以 Momoko 进程的身份运行（系统服务时是 root / LocalSystem）。要 `shell:use`。可以直接开在某个目录，比如当前 Agent 会话的目录。能开哪几种由服务器每次按现在的环境找，不是写死的：Windows 上照 Windows Terminal、JetBrains 找的那几种——PowerShell 7（PATH 里的 `pwsh`，或 `Program Files\PowerShell` 下的）、Windows PowerShell、Command Prompt（`COMSPEC`）、Git Bash（Git for Windows 在注册表里记的安装目录，或者顺着 PATH 里的 `git.exe` 找）、注册表里记的 WSL 发行版（Docker Desktop 自用的不算）；Linux、macOS 是用户的登录 shell 和 `/etc/shells` 里列的（按登录 shell 起）。默认的那种排在最前（Windows 上有 PowerShell 7 就是它，其次 Windows PowerShell；其它系统是 `$SHELL`）。
- **SSH 主机**：下面「SSH 主机」里保存的主机。

新开的本机终端用的是现在的环境变量，不用重启 Momoko：Windows 上按注册表现在的系统、用户变量把 Momoko 启动后新增、改过、删掉的补上（和在资源管理器里新开一个终端一样），找 shell 也用这份 PATH，所以新装的 PowerShell 7、Git 马上就能选；其它系统由登录 shell 自己读配置文件。终端标签上写的是哪种 shell。

窗口外观（不透明度、模糊、字号）记在本机。断线时显示「重新连接」。

## SSH 主机

菜单：工具 → SSH 终端。登录即可使用；每个人只看到自己建的和别人分享给自己的主机。

| 设置 | 说明 |
| --- | --- |
| 名称、备注、标签 | |
| 主机、端口、用户名 | |
| 认证方式 | 密码，或私钥（可带口令） |
| 主机指纹 | SHA256 指纹。测试连接时自动读出；保存后主机密钥变了会拒绝连接。空为不校验 |
| 快捷命令 | 终端里一键发送的常用命令 |
| 分享给 | 选其他后台用户，他们也能连这台主机 |

- **测试**：新建、编辑时测试能不能连上，不保存结果。
- **批量测试**：测已保存的主机（不选就测全部），记下延迟、成功与否和失败原因。
- 终端支持彩色输出、窗口大小同步。

## 远程节点

切到远程节点时，SSH 主机和本机终端是那台节点的，需要节点的 API Key 授予 `ssh:manage`，见[多节点](node.md)。分享 SSH 主机只在本机能用。
