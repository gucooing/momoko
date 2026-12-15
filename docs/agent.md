# Agent

在网页上用服务器上装的 AI 编程 Agent（Claude Code、Codex，或任何支持 ACP 的 Agent）写代码：发消息，看它改文件、跑命令，需要时批准；在 IDE 里看文件、改代码、用 Git。

Momoko 是套在 Agent 外面的界面：Agent 用服务器上正常装的那一份，会话就是 Agent 自己的会话。Momoko 只用 Agent 自己有的能力，照它自己客户端的做法接（附件的写法、模式的选法都一样）；Agent 本来做不到的事，Momoko 不另外补一套。Momoko 开的会话，在服务器上直接用 `claude --resume`、`codex resume` 也能看到、接着用；在命令行里开的，点「同步」后出现在 Momoko 里。会话内容只在 Agent 自己那里，Momoko 只存会话的快照（索引和状态）。

菜单：Agent → Agent 工作区 / Agent 设置。有权限的人看到的是同一份数据，不按人分。

| 权限码 | 允许 |
| --- | --- |
| `agent:use` | Agent 工作区：会话、同步、IDE、Git、文件 |
| `agent:manage` | Agent 设置：Agent、账号、MCP、技能、钩子、工作区、会话清理、运行、编辑器 |

**Agent 能在服务器上执行任意命令**，权限和 Momoko 进程一样（系统服务时是 root）。`agent:use` 只给信得过的人。

## 页面

- **Agent 工作区**（`/agent/workspace`）：外壳里的普通页面，铺满内容区。顶栏的按钮在新标签页打开同一个页面的独立整页（`/agent/workspace/standalone`，没有外壳）。整页里只有左上角的 M 回到管理面板，别的都不离开这个整页：设置在弹窗里打开，设置里的「查看文件」、会话名在这个整页里打开（关掉设置）；终端停靠栏里的「管理主机」在新标签页打开。页内参数 `?workspace=`（工作区 id，`home` 是无文件夹，在服务器用户的主目录里跑）、`?session=`（当前会话）、`?view=ide`。
  - Agent 模式：左边栏（能收起、拖宽）是 Agent / IDE 切换，新建、搜索，会话按工作区分组（无文件夹也是一组，能折叠，组上能同步、在这里新建），最底下是设置；顶栏是会话标题。
    - 中间是对话：两段回复之间的思考和工具调用合成一组，上面一行概要（「已运行 3 个命令」）、下面左边一道线；做完后折叠，点开看过程，还在进行的那组展开着、概要跟着更新。子智能体只显示一行，点它在侧边栏里看。
    - 工具调用按 Agent 给的数据显示，后端原样交、页面决定样子；同一次调用的每次更新（结果、转到后台、结束）都带着这次调用完整的样子，页面显示最新那次：命令用 Agent 自己拆成的几步（Codex 的 `commandActions`），都是读文件、搜索、列目录的就显示成读了哪些文件、搜了什么、列了哪个目录，否则显示拆好的命令（展开能看完整命令）；看图片、生成图片的展开时显示那张图，点它看大图。新会话只有输入框，框上面连着的一条选文件夹、Agent、选项（MCP、花费上限）。
    - 输入框照 Codex 桌面版：框里左边是添加附件和模式，右边是模型按钮、上下文用量和一个按钮——没在跑时是发送；跑着时框里空着是停止（Esc 也停），写了东西是发送：能插话的 Agent 回车插进这一轮、Ctrl+Enter 排到这一轮之后，不能插话的回车就排队，框里的提示写着这几个键。模型按钮显示模型和推理强度（开了快速档前面有闪电），点开的小面板上面是速度开关、推理强度和模型（点模型换账号和模型）、恢复默认，下面是推理强度的滑块（能拖、能点、能用方向键）；「持续」在滑块右边单独一个按钮。档位越高颜色越亮：Max 带星点，Ultra 由蓝转紫，持续是满格的深紫；滑块下面是 Ultracode 开关（在用的模型能开才显示，开着时模型按钮上也写着）。切到 Ultra、持续，打开 Ultracode 时先提示一下额度消耗更快。模式菜单先问「应如何批准操作」，每种模式一行图标、名称和说明，会放开限制的用警示色。模型按钮旁边是上下文用量（照 Claude 桌面版）：一个小横条跟着 Agent 随回复报的已用走（Claude Code 是这一轮结果里主对话最近一次请求的 token 数和 `modelUsage` 里的上下文窗口，Codex 是 `tokenUsage`），悬停显示已用 / 窗口和百分比；点开是一块面板，Agent 给明细的（Claude Code 的 `/context`）按类别分色列出、记忆文件和 MCP 服务器能展开，明细只在用户点开、点刷新时读，读过以后 Agent 报了新的已用，下次点开再读；不给明细的（Codex）只有已用和窗口。
    - 输入框能粘贴、拖入文件当附件，从文件树拖进来是引用；IDE 里选中几行能引用这几行（只有认这种写法的 Agent）。
    - 文件不管从哪来（上传的附件、消息里引用的、回复里链接的、工具看的图片、IDE 里点开的）都用文件管理的组件看：图片、视频、音频用媒体查看，其余用只读查看（Markdown、HTML 打开时是渲染后的样子，能切到源码），地址是文件管理的下载（分段、续传）。消息里的图片显示缩略图，其它文件是小块，点开查看、能下载。回复里指向本机文件的链接和图片（`file://`、盘符或 `/` 开头的绝对路径）显示成链接，点了打开查看。能看的文件不限目录：Agent 本来就能读服务器上的文件。回复里的 html、markdown 代码块默认显示渲染后的样子（文件管理的文档渲染），能切到代码、复制；还在输出时照普通代码块显示。
    - 右边能开侧边栏和活动面板（都能拖宽）。侧边栏是分页的：更改（Git）、文件（文件树，点文件到 IDE 里打开）、终端（要 `shell:use`，见下面「终端」）、后台任务（全部，点开看命令和输出；Agent 把输出写在文件里的——Claude Code 转到后台的命令——点「查看输出」用文件管理的只读查看打开）、子智能体（全部，点一个看它自己的整段对话）。活动面板是环境（Agent、账号、文件夹、分支）、使用情况、进行中的子智能体和任务。使用情况照 Claude 桌面版，收起时只显示用得最多的那项额度：官方账号的套餐和额度（见下面「官方账号的额度」，和设置里的是同一份，变了会推过来，右上角能刷新），这个会话一共用的 token 和缓存命中（Agent 报的累计数：Claude Code 每一轮结果里的 `modelUsage`，Codex 的 `tokenUsage.total`），用第三方接口时再加 Agent 估算的花费。
  - IDE 模式整页是 IDE：左边活动栏（文件树、搜索、Git）和侧栏（顶上一行是 Agent / IDE 切换，侧栏关着时切换在活动栏顶上），中间编辑器（Monaco，打开文件时才下载），右边是会话；侧栏和会话能拖宽（和 Agent 模式共用宽度）。编辑器下面能开终端（要 `shell:use`），能拖动改高度。图片、视频、音频在标签页里显示（文件管理的媒体显示区：适应、缩放、拖动、播放）；不是文本、太大的给下载；Markdown、HTML 默认显示渲染后的样子（编辑器里现在的内容），路径那一行用文件管理的「预览 / 源码」切换，切到源码编辑。打开、切到一个文件时文件树展开到它、滚到它。没保存的改动和提交说明在页面里切换时保留。
  - 终端：IDE 编辑器下面和 Agent 模式侧边栏的「终端」是同一个面板、同一组终端，照 JetBrains 的终端窗口——上面一排是开着的终端（标题是哪种 shell 或哪台 SSH 主机，同名的带编号），「+」开一个默认的本机终端，「⌄」选开哪种（和悬浮终端同一个选择列表：服务器找到的几种本机 shell、SSH 主机，见[SSH 与终端](ssh.md)），「—」收起。终端按会话分开记（还没有会话时按工作区，主目录也算一个），新开的从会话（工作区）的目录起；在 IDE 和 Agent 模式之间切换、收起再打开都接着用同一个，内容由服务器回放。收起、切走只断开；关掉一个才结束它，关掉最后一个也收起；离开页面时全部结束。
- **Agent 设置**（`/agent/settings`，`?tab=` 分区）：外壳里的普通页面。

点什么只请求什么：打开页面、弹窗只读 Momoko 自己存的东西，不启动 Agent、不读 Agent 的文件；检测、安装、登录、同步、读一个会话的记录都在点了之后才做。

## Agent

适配层在 `pkg/agentrun`：Claude Code、Codex 各有专门的适配层，ACP 是通用适配层。

| Agent | 怎么接 | 会话记录 |
| --- | --- | --- |
| Claude Code | 照官方 Agent SDK 的做法启动服务器上的 `claude`，标准输入输出上的流式 JSON | `pkg/claudesdk`：Go 写的官方 Agent SDK 会话函数（`listSessions`、`getSessionMessages`、`listSubagents`、`getSubagentMessages`、`deleteSession`），结果和官方逐字段一致（本机真实会话上与官方 SDK 对照测试），不自己解析会话文件；和官方一样按所在进程（Momoko）的环境变量找配置目录（`CLAUDE_CONFIG_DIR` 或 `~/.claude`） |
| Codex | 服务器上的 `codex app-server`，JSON-RPC | `thread/list`（按目录）、`thread/turns/list`（按轮分页） |
| ACP | Agent Client Protocol，添加时填名称和启动命令 | `session/list`、`session/load`（Agent 支持时） |

- Claude Code、Codex 总在列表里，用服务器上装的命令（在 PATH 里找，`~/.local/bin` 也算：官方安装脚本装到这里）。点「安装」在悬浮终端里打开一个终端，敲入官方文档里的安装命令（Claude Code：`curl -fsSL https://claude.ai/install.sh | bash`，Windows 上 `irm https://claude.ai/install.ps1 | iex`；Codex：`curl -fsSL https://chatgpt.com/codex/install.sh | sh`，Windows 上 `powershell -ExecutionPolicy ByPass -c "irm https://chatgpt.com/codex/install.ps1 | iex"`），和自己在服务器上装一样。装好的显示「更新」：Claude Code 敲 `claude update`，Codex 再跑一次官方安装命令（它对装好的就是更新）。之后的事都在终端里，Momoko 不跟着处理，装完点「检测」。
- 「检测」找服务器上的命令，没有就记下没装；有就启动一次，记下版本、登录状态、模型（连同每个模型能选的推理强度和服务档位、能不能开 Ultracode）、模式，以及 Agent 自己设置里的模型、推理强度、速度和模式（Codex 用 `config/read` 读 `config.toml`；会话没选的就按这些显示）。检测结果存着，列表只读存下的。
- 别的 Agent 经 ACP 添加，可以改名称和启动命令、移除。
- 每个 Agent 声明自己能做什么（恢复、复刻、退回对话、还原文件、插话、图片、引用几行、子智能体、审查、目标、花费上限、能选的模式、能在终端里做的事、能用哪种第三方接口），工作区按它显示按钮，做不到的不显示。Codex 能从别的 Agent 导入配置（点了才做，写进 Codex 自己的配置）。
- Agent 自己的配置（它自己的 MCP、技能、子智能体、钩子、规则）Momoko 不读、不列、不改。

## 账号

- **官方账号**：Agent 自己的登录。「登录」「退出登录」在悬浮终端里打开这个 Agent 环境里的终端（配了代理的在沙箱里）并敲入命令：Claude Code 是 `claude`（在它自己的界面里登录），Codex 是 `codex login` / `codex logout`；ACP Agent 只打开终端，由人运行它自己的登录。终端是普通的终端会话，跑完不关，Momoko 不跟着处理。登录、安装要有 `shell:use`。Claude Code、Codex 用官方账号时能看套餐和额度（见下一条）。
- **官方账号的额度**：每个 Agent 只存一份，在它的检测结果里，设置（模型供应商里官方账号那一行）和工作区的活动面板看的都是它，不各自另存。额度分三类：按时间窗口的（5 小时、每周、每月，可能分额度桶或模型单独算，比如 Claude Code 的「每周 · Fable」）、按数量的（点数余额，花费上限的已用 / 上限）、重置卡（能用几张，有明细的列标题、说明和到期时间）。平时是被动更新：会话里 Agent 随回复报的（Codex 的 `account/rateLimits/updated`，Claude Code 的 `rate_limit_event`，只有用订阅登录的会报）报了哪项就换哪项、没报的留着，存好后推给在看的工作区页面；用第三方接口的会话报的不算。主动去读只在用户点刷新时（设置里的「刷新用量」、活动面板的刷新）和检测时，读到的整份换掉存着的：Codex 是 `account/rateLimits/read`（全部额度桶、点数余额、花费上限、重置卡），Claude Code 和它的 `/usage` 一样，拿它存在配置目录里的登录凭据（`.credentials.json`）问官方的用量接口（配了代理的经沙箱发；凭据过期时提示用它跑一轮续上），得到各窗口、单个模型的每周限额（回复里 `limits` 的 `weekly_scoped`，接口列了哪个模型就有哪个）和每月的额外用量（金额单位接口没说，只显示百分比）。随回复报的只有整个账户的窗口和 Fable 的每周限额（`seven_day_overage_included`）。Claude Code 没有公开重置卡，不显示。
- **第三方接口**：Anthropic 兼容、OpenAI 兼容、DeepSeek。填地址、API Key、模型目录；可以测试、拉模型列表（弹窗里勾选），DeepSeek 能查余额（每种币种都列）。模型目录里每个模型能设推理等级（会话里显示的名字和交给 Agent 的值，值为空是关掉思考）、最长上下文和最长输出（能写 1m、128k）。启动 Agent 时由 Momoko 带进去，不改 Agent 自己的配置：Claude Code 的推理等级走 `--effort`，长度走 `CLAUDE_CODE_MAX_CONTEXT_TOKENS`、`CLAUDE_CODE_MAX_OUTPUT_TOKENS`；Codex 的推理等级是每一轮的 effort，最长上下文写进 `model_context_window`（Codex 没有最长输出的设置）。
- **官方账号的模型长度**：Agent 自己的默认不够时（比如 Codex 默认 272k，模型能到 1m），在模型供应商里官方账号那一行点「模型长度」，给上一次检测报的每个模型设最长上下文（Codex、Claude Code）和最长输出（Claude Code），写法和第三方接口的一样。启动会话时交给 Agent、不改它自己的配置：Codex 写进 `model_context_window`，自动压缩阈值一起设成它的 90%；Claude Code 走 `CLAUDE_CODE_MAX_CONTEXT_TOKENS`、`CLAUDE_CODE_MAX_OUTPUT_TOKENS`。会话没选模型时按 Agent 自己设置里的那个模型找。改了之后，用官方账号在跑的会话重启。
- 新会话用哪个账号在输入框的模型面板里选。换账号时模型、推理强度、速度、Ultracode 回到这个账号的默认，和账号一起交出去；模型必须是这个账号的（第三方接口要在它的模型目录里，后端检查）。会话里换账号会重启 Agent 进程，再接着原来的会话。会话里换模型、推理强度、模式、Ultracode 不用重启，下一次请求就用上；中途换不了的要重启进程（Claude Code：关掉或重新打开思考、换到长度设置不同的模型、模型改回默认），和换账号一样要等这一轮结束，下一条消息再启动。

## 工作区与会话

- **工作区**：服务器上的一个目录，或者从 Git 克隆（后台进行，最长 30 分钟）。带新会话的默认 Agent、账号、模型、模式。移除只删记录。不用工作区时，会话在服务器用户的主目录里跑。
- **新会话**只有输入框：框上面选文件夹（一个工作区，或者不用工作区在服务器用户的主目录里跑）、Agent、选项（MCP 服务器、花费上限），框里选账号和模型（推理强度、速度）、模式。服务器上没装的 Agent 不能选。
- **记住选择**：新会话里每改一项（Agent、账号、模型、推理强度、速度、模式），Momoko 就记在那个 Agent 上，发出第一条消息时也记一次；下次新会话（刷新页面也一样）照上次用的 Agent 和它上次的选择开始。工作区设了默认 Agent 的，在那个工作区里按工作区的默认。Ultracode 不记，每个新会话都从关着开始。从命令行同步进来的会话用 Agent 自己的登录。
- **附件**：上传的存在会话自己的目录（`data/agents/threads/<id>/attachments`），引用的是工作目录里的文件或文件夹。各家照自己客户端的写法交给 Agent。后端只把消息按 Agent 记录里的样子原样交给页面（发出时推送的和读记录读到的一样；附件只带位置，页面按位置去取，Agent 记录里只有内容的图片——在 Claude Code 里贴的图——照原样带内容），引用的文件怎么拆成小块、哪段是正文由页面按这些写法显示：
  - Claude Code 照 Claude 桌面版：上传的图片（PNG、JPEG、GIF、WebP）是图片块；其余文件在文字最前面写成 `@"路径"`，引用几行写成 `@"路径#L起-止"`，由 Claude Code 自己读。
  - Codex 照 Codex 桌面版：文字前面列出文件（`# Files mentioned by the user`，每个文件「名字: 路径」，图片注明 `Image attachment: true`），后面是 `## My request` 和正文；图片另外按路径交给 Codex（`localImage`）。Codex 没有引用几行的写法，不能引用几行。
  - ACP：图片是图片块（Agent 收图片时），其余文件是资源链接。
- 在 Claude Code 里直接跑的命令（记录里是 `<command-name>` 写法），页面按敲的样子显示（「/usage」），它的输出（`local_command`）显示成等宽的一段。
- **出错**：一轮出错只在这一轮结尾显示一次：一张卡片，标题按 Agent 报的错误类型写（Codex 的 `codexErrorInfo`，比如请求被接口拒绝、额度用完、连不上接口），带上游的 HTTP 状态码，下面是原话（长了先收起，能复制）。子智能体的错误在对话里提示一行。
- **快照**：每个会话在 Momoko 里只有一条快照——Agent、Agent 自己的会话 id、目录、标题、账号和选项、置顶、归档、时间，以及退回、复刻还没生效时接到哪里。会话内容不存。
- **读记录**：打开哪个会话，才读这一个会话的记录（进程在跑时由这个进程读）。Agent 能分页的按它自己的分页读：Codex 用 `thread/turns/list` 从新到旧一页 10 轮；Claude Code 用官方 `getSessionMessages` 读出现在这条对话（大文件只有最后一次压缩之后的，和官方一样），从新到旧一页 10 轮（按用户发的话算）；打开时读最新一页，往上翻到顶时读更早的一页（看着的地方不动）。ACP 一次读完。Claude Code 的记录里只有官方接口给的：工具的结构化结果（后台命令的输出文件等）、在 Claude Code 里直接跑的命令的输出只在跑着时的推送里有。退回、复刻还没生效时截到那条消息之前（比它新的整页跳过）；退回、复刻找那条消息时从最新一页往前找。和 Agent 之间（JSON-RPC）一条消息最长 256 MB：Codex 一轮里生成的图片都在同一条回复里；超过的那次调用马上报错，不会一直等。正在跑的会话，新内容经 WebSocket 推给页面，不落库；文字、思考边生成边推，Agent 给出完整的那条时换成完整的，这一轮结束或会话空闲时没生成完的不留（打断时 Agent 自己把没说完的丢了）；还在等回应的批准、提问在实时状态里，打开页面也能看到。
- **同步**：左边栏每组上的「同步」列一次那个工作区（或主目录）里各个 Agent 自己的会话：新的加进来；在别处聊过的（Agent 那边更新得更晚），标题和时间换成 Agent 那边的。上次检测时没装的、列不了会话的 Agent 不参与；某个 Agent 列不出来的，提示原因，别的照常同步。
- 对话：Agent 忙时消息排队，可以撤回、插话或马上发；批准、提问、计划确认在对话里回应。
- **退回**：只做 Agent 自己能做的，Momoko 不另外拍文件快照。Claude Code 能退回对话、还原文件（它自己的文件检查点，先看会还原哪些），可以一起退回或只做一样；对话在下次启动时接到那条消息之前，在它写完下一轮之前记录只显示到那里。Codex 只退回对话（`thread/revert`，文件不动）。ACP 不能退回，改旧消息时放回输入框。
- **复刻**：到某条消息之前或整段，下一条消息发出时 Agent 才真正分出新会话；在那之前显示复刻来源的记录。
- 改名、置顶、归档只改快照；**删除**连同 Agent 自己的会话一起删（Claude Code 用官方 `deleteSession`，Codex `thread/delete`；ACP 没有删除，只删快照），再删附件。在跑的不能归档、删除。
- 让 Agent 写提交说明时开一个只读的临时会话，能不记进 Agent 自己记录的就不记。
- 进程：每个会话一个 Agent 进程；空闲 5 分钟结束（可改，0 为不结束），下一条消息再启动并接着原来的会话。

## Git 与文件

- Git 作用于会话（或工作区、主目录）目录所在的那一个仓库：状态、差异、按文件或按行暂存与撤销、提交（可以让 Agent 写提交说明）、分支、拉取推送、储藏、历史、合并与变基中的继续和放弃、解决冲突。
- 文件：列目录、读文本、保存（期间被别人改过会提示）、新建、移动、删除；按文件名查找用 `git ls-files`，不是 Git 仓库时逐层读、有上限；内容搜索用 `git grep`。路径相对会话（或工作区、主目录）的目录；读文本和文件本身的地址也收绝对路径（消息、回复里提到的文件），不限目录。
- 下载：Agent 的接口（`POST /api/v1/agent/files/download`）给文件开一张文件管理的下载凭证，之后照文件管理的下载走（`/api/v1/downloads/<凭证>`，分段、续传，`inline` 时在页面里显示），见[文件管理](file.md)。

## MCP、技能、钩子

设置里只有 Momoko 自己这份，启用的在启动会话时带给支持它的 Agent，不写进 Agent 自己的配置文件。

- **MCP 服务器**：stdio（命令、参数、环境变量）或 HTTP（地址、请求头）；可设新会话默认开启；可粘贴 `mcpServers` JSON 导入。
- **技能**：带 `SKILL.md` 的目录，存为插件结构 `data/agents/skills/<id>/`。可以新建、编辑，或从压缩包（≤ 64 MB）、Git 地址、服务器上的目录导入。
- **钩子**：在某个时机（用工具前后、发消息、一轮结束等）运行的命令，可按工具名匹配、设超时（Claude Code）。

## 模式与速度

能选哪些模式由各家照自己客户端的选法给出，输入框和工作区设置用同一份：

- Claude Code：它自己的五种权限模式——自动判断、每次询问、自动接受编辑、只做计划、全部放行。
- Codex 照桌面版三种：请求批准（可以改工作区、按需批准、由人批）、帮我批准（同上，由 Codex 自己审查，`approvalsReviewer: auto_review`，只有检测到风险的才问人）、完全访问权限（`danger-full-access`，不再批准）。
- ACP Agent 用它报上来的模式。

会放开限制的（全部放行、完全访问权限）选之前确认一次。会话没选时显示 Agent 自己设置里的那种。工作区可以设新会话默认的模式。

**速度**：交给 Codex 的是服务档位（请求里的 `service_tier`）。官方账号用模型自己报的档位（现在每个模型报一档 Fast，即 `priority`，说明是 2x 或 1.5x 速度）；第三方接口用 Codex 能交的全部档位（Fast、Flex），上游接不接受由它自己定。只有一档时模型面板上的闪电是开关，几档时点开选；选标准速度交 `default`。没动过时按 Codex 自己设置里的 `service_tier`（写 `fast` 就是 `priority`），第三方接口也一样。

**Ultracode**（Claude Code）：大型编程任务由它先规划，再用工作流分给多个子智能体做；和推理强度互不影响，哪一档都能开。照 Claude Code 的做法只跟着这个会话：启动时用 `--settings` 里的 `ultracode` 带进去，跑着时开关用控制请求 `apply_flag_settings` 马上生效，不写进 Claude Code 自己的设置；重启进程接着会话时还在。哪些模型能开由检测时问 Claude Code（`get_settings` 的 `ultracodeAvailable`，模型要支持、工作流没被关掉），没检测过或者版本太旧答不了的不显示；第三方接口的模型按完整名字对上检测结果里的才显示。换模型、换账号时关掉。写提交说明的临时会话不开。

## 代理与沙箱（只有 Linux）

Agent 和第三方接口都可以配代理（分享链接或 sing-box 出站 JSON），连同时区和语言。配了代理的进程（连同安装脚本、检测、登录、会话）在沙箱里跑，只能经代理联网，代理不通就没网。sing-box 由 Momoko 下载到 `data/agents/runtimes/sing-box`。

## 接口

| 服务 | 前缀 | 权限 |
| --- | --- | --- |
| `AgentSettingService` | `/api/v1/agent/…`（Agent 的列表、检测，账号、工作区、MCP、技能、钩子、设置） | `agent:manage`；新建会话要读的工作区、目录、运行与编辑器设置、会话选项，和记住新会话的选择（`…/agents/{agent_id}/choice`）是 `agent:use`；打开 Agent 的终端（`…/agents/{id}/terminal`）是 `shell:use` |
| `AgentService` | `/api/v1/agent/threads…`（快照、记录 `…/{id}/history`、子智能体的对话 `…/{id}/subagents/{subagent_id}/history`、同步 `…/sync`、消息与操作） | `agent:use` |
| `AgentGitService` | `/api/v1/agent/git/…` | `agent:use` |
| `AgentFileService` | `/api/v1/agent/files/…`、`/api/v1/agent/uploads` | `agent:use` |

WebSocket：`/api/v1/agent/stream`（会话推送，`agent:use`）。登录、安装开的终端是普通的终端会话，经终端模块接入，见[SSH 与终端](ssh.md)。切到远程节点时这些接口和 WebSocket 转发到节点，见[多节点](node.md)。

## 数据

- 表：`agents`（Claude Code、Codex 各一行，加上添加的 ACP Agent：代理、官方账号各模型的长度、上次在新会话里的选择（账号和选项、选的时间）、上一次检测的结果）、`agent_accounts`、`agent_projects`、`agent_servers`、`agent_skill_packs`、`agent_hooks`、`agent_threads`（会话快照）。会话内容不存。
- 空闲时长、编辑器设置存在系统配置（`agent.*`）。
- 文件在 `data/agents/`：`skills/`、`runtimes/`、`threads/<id>/attachments/`（上传的附件）、`tmp/`。
- 第三方接口的 API Key、代理节点、MCP 的环境变量和请求头加密保存，页面上只显示末四位或摘要。
