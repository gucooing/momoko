# Agent 重构 · 实现规范（本地版）

给本机的 Claude Code / Codex 用。仓库根目录是 Momoko（Go Kratos 后端 + `frontend/` Vue 3 前端）。
这是对现有 Agent 功能的**重构**，不是新功能：会话引擎、事件分发、进程看管、Git 面板、沙箱代理、通知、技能这些已经做好的，能复用的都复用，按原型改到一致。

## 0. 先读

1. 本目录的原型（清单见 `README.md`），以及 `canvas.json` 里 `n-why`、`n-own`、`n-via` 三张便签。原型已经和用户逐条确认过，布局、信息和每个控件的行为以原型为准。
2. `../IMPL_BRIEF.md`：前端通用规范（令牌只用 `--m-*`、通用组件、三语文案写在 `frontend/src/locales/extra/<模块>.ts`、检查命令）照旧。
3. 原型的读法：不要搬 HTML 或 CSS 类，用项目组件实现同样的布局和信息。模板是布局，`renderVals()` 里每个处理函数就是那个控件该有的效果。原型里的数据是示例；用户能看到、有意义的信息，后端没有就补上，不写兼容分支。
4. 第 6 节的实测清单。原型里有几处依赖还没在真机上确认的接口能力，Agent 不给的东西界面上就不显示，不估算、不编数字。

## 1. 用户这次定下的硬性要求（实现时逐条自查）

**整体**
- **不再按多用户设计**：只认这台服务器上装好的 Agent，每个都用服务器上的命令和它自己的登录（像 T3 Code）。登录、批准规则用 Agent 自己的配置。
- **网页里的客户端**：主体还是 Agent，但能看代码、改代码、执行命令。工作区顶栏一键切换 **Agent / IDE 两个模式**；看文件时整页都是编辑器，不是挤在侧边。
- **工作区和设置分开**：工作区只留干活的东西，设置单独一个页面，不往工作区里塞。工作区是独立的整页，左上角的 M 回到 Momoko 面板。
- **能配第三方 API**：设置 › 模型供应商里「本机登录」和「第三方接口」分开列，每个 Agent 选默认账户；会话里模型菜单最上面选用哪个账户。

**接法**
- **只用 Agent 原生的能力**：附件、模式、退回这些都照 Agent 自己客户端的做法接；Agent 本来不支持的功能不由 Momoko 另外补（比如 Codex 不能按消息还原文件，就不给它拍文件快照）。
- **有自己接口的用自己的**：Claude Code 走 Go 写的 Agent SDK 客户端（不要 Node），Codex 走 codex app-server。没有自己接口的（Gemini CLI、现有的 Antigravity、设置里自己加的）走 ACP。
- **两种不叠加**：有自己接法的不再加一层 ACP 兜底。迁移期间旧的 ACP 接法可以先留着，新接法跑稳后删掉，不长期并存。

**工作区（`Main.dc.html`）**
- 右边面板三个标签：**Git、任务、上下文**。不要「会话」标签，不要预览面板，不加内置浏览器。
- **Git 标签就是 Momoko 现在的 Git 面板**（`frontend/src/views/agent/code/git`、`locales/extra/agent-git.ts`、`pkg/agentgit`），顶栏的分支菜单用同一份状态。原版点提交或储藏在中间打开，这里 Agent 模式中间是对话，所以在面板里展开。
- **上下文标签只有 Claude Code 的会话有**，标签上直接显示百分比，内容和在 Claude Code 里输入 `/context` 看到的一样（系统提示、工具、MCP、记忆文件、消息各占多少），能直接压缩，每轮结束后自动更新。输入框右边的「上下文 N%」也打开它。
- **要有子 Agent**：主会话派出的子 Agent 在对话里一行，点开在中间标签里看它自己的对话（顶上能切回主会话），右边面板跟着换成它改的文件和任务；等待批准、完成、停止都有状态。
- 一轮没跑完时发的消息排队，能撤回、立即发送，或「插入」补进正在跑的这一轮。每轮结束一行摘要：token、缓存率、速度。
- 提问卡片（Agent 问你问题）、批准卡片、计划确认、退回这一轮、改旧消息再发、复刻都按原型做。

**设置（`Settings.dc.html`）**
- **多用弹窗，不要全部展开**：页面上只列结果，新建、编辑、配置都在弹窗里；删除统一再确认一次。
- MCP 服务器、技能、子智能体、钩子都**分两组**：Agent 自己配置的只读给你看；Momoko 加的在启动会话时带进去，**不改 Agent 自己的配置文件**。
- **本机登录也要能配代理**，代理照 Momoko 现在的做法：sing-box 节点加沙箱（`pkg/agentsandbox`、`pkg/agentproxy`），不用 `HTTPS_PROXY` 这类环境变量。配了代理的 Agent 进程连同它跑的命令和 MCP 服务器都关在沙箱里，代理断了就没网，不会改成直连。只有 Linux 有。
- 选「全部放行」（Claude Code）或「完全访问」（Codex）当默认模式前要再确认一次。

**尺寸和字**：照旧版的紧凑规范：按钮高约 30（小号 26）、胶囊形；图标按钮 26 到 30、圆角 8 到 9；输入框 32、圆角 10；菜单项 30；弹窗宽约 560、圆角 16。正文 13，说明 12，标签类 11.5，字重最多 600。

## 2. 架构改动

```
浏览器 ──HTTP / WebSocket──► Momoko server
                              ├─ 会话引擎 pkg/agentrun（统一的会话接口，事件落库带序号）
                              │    ├─ Claude Code：Go 写的 Agent SDK 客户端 ── stdin/stdout 流式 JSON ──► 本机 claude
                              │    ├─ Codex：app-server 客户端（pkg/jsonrpc）── JSON-RPC ──► codex app-server
                              │    └─ ACP 客户端（pkg/acp）──► Gemini CLI、Antigravity、自己加的 Agent
                              ├─ 事件分发 pkg/agenthub，进程看管 pkg/agentproc（管道，不是 PTY）
                              ├─ 沙箱 pkg/agentsandbox + sing-box
                              └─ Git pkg/agentgit、文件 pkg/agentfs、通知 pkg/agentnotify
```

现状：三家都经 ACP 适配器接（`pkg/agentdriver` 的 `claude-agent-acp`、`codex-acp`、`agy acp`），`Driver` 接口里 `Adapter`、`Launch` 都是为 ACP 服务写的，`pkg/agentrun` 也按 ACP 的会话更新组织。

要改的：
- **抽一层会话接口**：开会话、恢复、复刻、退回、发消息、补话（steer）、打断、回应批准和提问、换模型 / 推理强度 / 权限模式、读上下文和用量，以及一条统一的事件流。ACP 变成其中一种实现；`agentdriver` 里只和 ACP 有关的方法挪进 ACP 那一边。前端尽量只认统一后的事件。
- **Claude Code 客户端**：官方 Agent SDK 只有 Python 和 TypeScript，但它本身只是启动本机的 `claude`，走 stdin / stdout 的流式 JSON 加控制消息。用 Go 照官方 TypeScript SDK（`@anthropic-ai/claude-agent-sdk`）的源码做一份：启动参数、控制请求和回应的格式都照它。控制消息没有公开文档，要固定 Claude Code 的版本范围，跟着官方 SDK 的更新改。
- **Codex 客户端**：`codex app-server` 是一行一条的 JSON-RPC，直接用 `pkg/jsonrpc` 的连接。
- **第三方接口**：Claude Code 用 SDK 的 `env` 传（现在 `APIEnv` 的做法），Codex 在启动 app-server 时传配置（`-c` 是否被接受要实测，见第 6 节）。
- **Momoko 加的 MCP、技能、子智能体、钩子**：启动会话时作为参数带进去（Claude Code 的 `mcpServers`、`agents`、`hooks`、`skills`），不写进 `~/.claude`、`~/.codex` 或项目里的配置文件。

## 3. 每家接口对照

下面的名字都核对过官方文档（Claude Agent SDK TypeScript 参考、codex app-server 文档，2026-12）。

**Claude Code（Agent SDK 的选项和方法）**

| 原型里的东西 | 对应 |
|---|---|
| 六种权限模式：每次询问、自动接受编辑、只做计划、自动判断、不问就拒绝、全部放行 | `permissionMode`：`default`、`acceptEdits`、`plan`、`auto`、`dontAsk`、`bypassPermissions`；会话中途换用 `setPermissionMode`（换到 `bypassPermissions` 要先开 `allowDangerouslySkipPermissions`） |
| 批准卡片、「总是允许」 | `canUseTool` 回调；它给的 `suggestions` 原样回给 `updatedPermissions`，会写进 `.claude/settings.local.json` |
| 提问卡片 | `AskUserQuestion` 工具（`toolConfig.askUserQuestion`） |
| 计划确认 | 只做计划模式下的 `ExitPlanMode`，用户选了开始再 `setPermissionMode` |
| 模型、推理强度 | `setModel`、`supportedModels`；`effort`（`low` 到 `max`）、`thinking` |
| 打断、补话 | `interrupt`；输入流里接着写 |
| 恢复、复刻、退回对话 | `resume`、`forkSession`、`resumeSessionAt` |
| 按消息还原文件 | `enableFileCheckpointing` 加 `rewindFiles(userMessageId, { dryRun })`，先 dryRun 给用户看会改哪些 |
| 上下文明细 | `getContextUsage` |
| `/` 命令 | `supportedCommands`，中途变化看 `SDKCommandsChangedMessage` |
| 子 Agent | `agents`（`AgentDefinition`：`description`、`prompt`、`tools`、`model`、`effort`、`background`、`maxTurns`、`omitClaudeMd` 等）、`supportedAgents`；进度一句话 `agentProgressSummaries`；子 Agent 的消息带 `parent_tool_use_id` |
| 钩子 | `hooks`；对话里的钩子行来自钩子开始和结束的消息（`includeHookEvents`） |
| 下一句建议 | `promptSuggestions` |
| 花费上限 | `maxBudgetUsd`（客户端估算，要留余量） |
| 后台任务 | `backgroundTasks`、`stopTask`、`SDKTaskNotificationMessage` |
| 会话里的 MCP 开关 | `mcpServerStatus`、`toggleMcpServer`、`reconnectMcpServer` |
| 回复风格 | `outputStyle`，写在 `settings` 里，不是单独的选项 |
| 账户信息 | `accountInfo` |
| 添加文件夹 | `additionalDirectories` |

**Codex（app-server 的方法和通知）**

| 原型里的东西 | 对应 |
|---|---|
| 会话 | `thread/start`、`thread/resume`、`thread/fork`、`thread/list`、`thread/read`、`thread/name/set`、`thread/archive` |
| 退回对话 | `thread/revert`（只退回对话，不动文件；Codex 不能还原文件，Momoko 也不补）。`thread/rollback` 已经去掉了 |
| 发消息、补话、打断 | `turn/start`、`turn/steer`（要带 `expectedTurnId`）、`turn/interrupt` |
| 批准卡片 | `item/commandExecution/requestApproval`、`item/fileChange/requestApproval`（允许、本会话都允许、拒绝、取消，命令还能改执行规则） |
| 权限申请卡片 | `item/permissions/requestApproval`：给一部分网络或文件权限，范围是这一轮或整个会话 |
| 提问卡片 | `item/tool/requestUserInput` |
| 审查 | `review/start`：未提交的改动、和某个分支比、某个提交、按自定义要求 |
| 压缩 | `thread/compact/start` |
| 目标 | `thread/goal/set`、`thread/goal/get`、`thread/goal/clear`，变化看 `thread/goal/updated` |
| 计划、本轮改动 | `turn/plan/updated`、`turn/diff/updated` |
| 用量 | `thread/tokenUsage/updated` |
| 限额、套餐 | `account/rateLimits/read`、`account/rateLimits/updated`、`account/read` |
| 登录 | `account/login/start`（`chatgpt`、`chatgptDeviceCode`、`apiKey`）、`account/logout` |
| 网页搜索行 | `webSearch` 条目（搜索、打开页面、在页面里找） |
| 子 Agent | `collabToolCall` 条目，子会话的来源类型 `subAgent*`，`thread/list` 能按 `parentThreadId` 筛 |
| 模型、推理强度 | `model/list`（每个模型能选的推理强度）、`turn/start` 的 `effort` 和 `summary` |
| 沙箱和批准策略 | `thread/start` 的 `sandbox`（`readOnly`、`workspaceWrite`、`dangerFullAccess`）和 `approvalPolicy` |
| MCP、技能、钩子 | `mcpServerStatus/list`、`skills/list`、`hooks/list` |
| 从别的 Agent 导入配置 | `externalAgentConfig/detect`、`externalAgentConfig/import`（会写进 Codex 自己的配置，所以只在用户点了才做） |

**ACP**：`pkg/acp` 照旧；协议里没有退回，ACP Agent 不能退回。

## 4. 实施顺序

每一步一个 PR，做完一步就能用一步：

1. **实测**：先写个小程序在服务器上把第 6 节跑一遍，结果记在这个文件里，免得做到一半返工。
2. **抽出会话接口**：`pkg/agentrun`、`pkg/agentdriver` 按第 2 节拆开，ACP 变成其中一种实现，行为不变。
3. **接 Codex**：app-server 客户端，改动最小，正好验证新接口。
4. **接 Claude Code**：Go 版 Agent SDK 客户端，工作量最大。
5. **改前端**：`frontend/src/views/agent` 按原型改，先 Agent 模式和右边面板，再设置页的弹窗，最后 IDE 模式。
6. **补两家特有的功能，删旧接法**：审查、限额、目标、钩子、子智能体定义、下一句建议、花费上限；新接法跑稳后删掉 `claude-agent-acp`、`codex-acp` 那条路。

## 5. 不做的

- 不给有自己接口的 Agent 加 ACP 兜底。
- 不做预览面板，不加内置浏览器，右边面板没有「会话」标签。
- 不改 Agent 自己的配置文件（只有用户在设置里点「从别的 Agent 导入配置」时写 `~/.codex`）。
- 不估算 Agent 没给的数字（限额百分比、花费、上下文明细都只显示接口给的）。

## 6. 需要实测的清单

1. `codex app-server` 是否接受 `-c` 覆盖配置（app-server 文档没列这个参数）。第三方接口和沙箱设置怎么传都看这个结果。
2. Claude Code 控制消息在固定版本上的实际格式：批准、打断、换模式、换模型、`rewindFiles`、`getContextUsage`。注意有报告说 `getContextUsage` 在某些接入方式下会额外计费，只在打开上下文标签和一轮结束时取。
3. 各 Agent 实际的 `/` 命令列表。
4. Codex 限额实际有哪几个窗口（原型按 5 小时和每周画），本机登录以外的账户有没有。
5. Codex 子 Agent（`collabToolCall`）在事件里的样子，能不能像 Claude Code 那样单独打开它的对话。
6. Codex 钩子的事件名（原型里 Codex 那一组是空的）；`approvalPolicy` 各取值的原名。
7. `thread/goal` 的状态取值（原型写的是进行中、已暂停、已完成）。
8. `externalAgentConfig` 实际会搬哪些东西（原型写的是 MCP 服务器、技能、CLAUDE.md 变成 AGENTS.md）。
9. Claude Code 三种回复风格的正式名字（原型写默认、解释型、学习型）。
10. **登录限制**：Anthropic 不允许第三方产品提供 claude.ai 账号登录。Momoko 如果给别人用，Claude Code 这边要用 API 密钥。

## 7. 检查

- 后端：`go build ./...`、`go vet ./...`、相关包的 `go test`；改了 proto 先 `make api`。
- 前端：`cd frontend && pnpm exec vue-tsc --build`（内存不够时加 `NODE_OPTIONS=--max-old-space-size=6144`），打包 `pnpm exec vite build`。
- 功能自查：照第 1 节逐条过；原型里每个画出来的控件点一遍；Agent 不支持的能力对应的元素确实不出现。

## 参考

- Claude Agent SDK TypeScript 参考：<https://code.claude.com/docs/en/agent-sdk/typescript>
- codex app-server：<https://developers.openai.com/codex/app-server>
- ACP：<https://agentclientprotocol.com>
