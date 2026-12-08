# Momoko MCP

Momoko 自己也是一个 MCP 服务器：Claude Code、Codex 等 AI 客户端接上它，就能直接让 Momoko 安装技能、添加 MCP 服务器，不用手动去页面上点。

菜单：管理 → Momoko MCP。页面上列出服务地址、全部工具和各自要的权限、你可以用作凭证的 API Key。

## 接入

1. 在 节点与 API Key → API Key 新建一个 Key，勾选工具要的权限（目前都是 `agent:manage`）。
2. 在 AI 客户端里添加 MCP 服务器：

   | 项 | 值 |
   | --- | --- |
   | 传输方式 | Streamable HTTP |
   | 地址 | `<对外地址>/api/v1/mcp` |
   | 请求头 | `Authorization: Bearer <API Key>` |

工具以 API Key 所属用户的身份执行，能调哪些工具 = Key 勾选的权限 ∩ 这个用户的权限。Key 不存在、过期、所属用户被停用时回 401。一次工具调用最多跑 10 分钟。

## 工具

| 工具 | 要的权限 | 作用 |
| --- | --- | --- |
| `install_skill` | `agent:manage` | 从 Git 仓库或 `.zip` 链接安装技能。里面有几个带 `SKILL.md` 的目录就装几个，并全部启用 |
| `add_mcp_server` | `agent:manage` | 在 Momoko 里登记一个 MCP 服务器（`stdio`：命令、参数、环境变量；`http`：地址、请求头），之后在 Agent 会话里可以开启 |

装上的技能和 MCP 服务器属于 API Key 的所属用户，见 [Code（Agent）](agent.md)。
