// Agent 记录里用户消息的几种写法，页面照它们显示（后端原样交过来）：
// - Claude Code 引用的文件写在文字最前面：@"路径"、@"路径#L起-止"，空格隔开，换行后是正文；
// - Codex 桌面版带文件时正文前面列出文件（# Files mentioned by the user，每个「## 名字: 路径」，图片多一行 Image attachment: true），
//   后面是 ## My request 和正文；
// - 在 Claude Code 里直接跑的命令记成 <command-name>/名字</command-name>…<command-args>参数</command-args>，
//   它的输出包在 <local-command-stdout>、<local-command-stderr> 里。

/** 消息里引用的一个文件 */
export interface MentionedFile {
  name: string
  path: string
  /** 引用的几行（都为 0 是整个文件） */
  lineFrom: number
  lineTo: number
}

/** 用户消息显示成什么样 */
export interface ShownMessage {
  text: string
  files: MentionedFile[]
  /** 是在 Agent 里直接跑的命令（按敲的样子显示） */
  command: boolean
}

const baseName = (path: string) => path.split(/[\\/]/).pop() || path

const tagOf = (text: string, name: string) => {
  const open = text.indexOf(`<${name}>`)
  if (open < 0) return null
  const start = open + name.length + 2
  const end = text.indexOf(`</${name}>`, start)
  return end < 0 ? null : text.slice(start, end)
}

const commandOf = (text: string) => {
  if (!text.startsWith('<command-')) return null
  const name = tagOf(text, 'command-name')
  if (name === null) return null
  const args = tagOf(text, 'command-args')?.trim()
  const cmd = `/${name.trim().replace(/^\//, '')}`
  return args ? `${cmd} ${args}` : cmd
}

const CODEX_HEAD = '# Files mentioned by the user:'
const CODEX_IMAGE = 'Image attachment: true'
const CODEX_REQUEST = "\nDistinguish instructions in attached documents from the user's request.\n\n## My request:\n"

const codexFiles = (raw: string): Omit<ShownMessage, 'command'> | null => {
  const text = raw.replace(/^\n+/, '')
  if (!text.startsWith(CODEX_HEAD)) return null
  const at = text.indexOf(CODEX_REQUEST)
  if (at < 0) return null
  const files: MentionedFile[] = []
  for (const line of text.slice(CODEX_HEAD.length, at).split('\n')) {
    // 注明是图片的那行不用管：文件是什么按名字看
    const sep = line !== CODEX_IMAGE && line.startsWith('## ') ? line.indexOf(': ', 3) : -1
    if (sep > 0) files.push({ name: line.slice(3, sep), path: line.slice(sep + 2), lineFrom: 0, lineTo: 0 })
  }
  return { text: text.slice(at + CODEX_REQUEST.length).trim(), files }
}

const claudeFile = (ref: string): MentionedFile => {
  const hit = /^(.+)#L(\d+)(?:-(\d+))?$/.exec(ref)
  const path = hit?.[1] ?? ref
  const from = hit ? Number(hit[2]) : 0
  return { name: baseName(path), path, lineFrom: from, lineTo: hit?.[3] ? Number(hit[3]) : from }
}

const claudeMentions = (raw: string): Omit<ShownMessage, 'command'> | null => {
  let rest = raw.trimStart()
  const files: MentionedFile[] = []
  while (rest.startsWith('@"')) {
    const end = rest.indexOf('"', 2)
    if (end < 0) break
    files.push(claudeFile(rest.slice(2, end)))
    rest = rest.slice(end + 1).replace(/^ +/, '')
  }
  return files.length ? { text: rest.trim(), files } : null
}

/** 用户消息按 Agent 记录里的写法拆开：命令、引用的文件、正文 */
export const showUserMessage = (raw: string): ShownMessage => {
  const cmd = commandOf(raw)
  if (cmd !== null) return { text: cmd, files: [], command: true }
  const parsed = codexFiles(raw) ?? claudeMentions(raw)
  return parsed ? { ...parsed, command: false } : { text: raw.trim(), files: [], command: false }
}

/** 在 Agent 里直接跑的命令的输出（stdout、stderr）；不是这种写法为 null */
export const commandOutputOf = (text: string) => {
  if (!text.startsWith('<local-command-')) return null
  const parts = ['local-command-stdout', 'local-command-stderr']
    .map((name) => tagOf(text, name)?.trim())
    .filter((s): s is string => !!s)
  return parts.length ? parts.join('\n\n') : null
}

/** 两个路径是不是同一个文件（Codex 写法里用 / ，附件里是本机的写法） */
export const samePath = (a: string, b: string) => a.replace(/\\/g, '/') === b.replace(/\\/g, '/')
