// 用官方 Agent SDK 读写会话，结果按 JSON 输出，供 official_test.go 对照。
//   node official.mjs <sdk 目录> <命令> '<参数 JSON>'   命令：list、info、messages、subagents、subagent、delete
//   node official.mjs <sdk 目录> batch                  标准输入给 [{"cmd":…,"args":{…}}, …]，输出同样顺序的 [{"value":…} 或 {"error":"…"}]
import { pathToFileURL } from 'node:url'

const [, , sdkDir, cmd, argJson] = process.argv
const sdk = await import(pathToFileURL(`${sdkDir}/sdk.mjs`).href)

async function run(cmd, a) {
  switch (cmd) {
    case 'list':
      return sdk.listSessions(a)
    case 'info':
      return sdk.getSessionInfo(a.id, a)
    case 'messages':
      return sdk.getSessionMessages(a.id, a)
    case 'subagents':
      return sdk.listSubagents(a.id, a)
    case 'subagent':
      return sdk.getSubagentMessages(a.id, a.agentId, a)
    case 'delete':
      await sdk.deleteSession(a.id, a)
      return true
  }
  throw new Error(`unknown command ${cmd}`)
}

async function settle(cmd, a) {
  try {
    const value = await run(cmd, a)
    return { value: value === undefined ? null : value }
  } catch (e) {
    return { error: String(e?.message ?? e) }
  }
}

let out
if (cmd === 'batch') {
  const chunks = []
  for await (const c of process.stdin) chunks.push(c)
  const reqs = JSON.parse(Buffer.concat(chunks).toString('utf8'))
  out = []
  for (const r of reqs) out.push(await settle(r.cmd, r.args ?? {}))
} else {
  out = await settle(cmd, JSON.parse(argJson || '{}'))
}
process.stdout.write(JSON.stringify(out))
