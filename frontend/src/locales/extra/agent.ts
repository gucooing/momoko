// Agent 在页面之外用到的文案：节点权限里 Agent 这一组的名称。页面文案在 locales/route/agent/。
export default {
  'zh-CN': {
    node: {
      permission: {
        groups: { agent: 'Agent' },
        items: {
          agentUse: '使用 Agent 工作区（在节点上和 Agent 对话、改代码、用 Git）',
          agentManage: '管理 Agent 设置（本机 Agent、模型供应商、工作区、MCP、技能、通知等）',
        },
      },
    },
  },
  'zh-HK': {
    node: {
      permission: {
        groups: { agent: 'Agent' },
        items: {
          agentUse: '使用 Agent 工作區（在節點上和 Agent 對話、改程式碼、用 Git）',
          agentManage: '管理 Agent 設定（本機 Agent、模型供應商、工作區、MCP、技能、通知等）',
        },
      },
    },
  },
  'en-US': {
    node: {
      permission: {
        groups: { agent: 'Agent' },
        items: {
          agentUse: 'Use the Agent workspace (talk to agents, change code and use Git on the node)',
          agentManage: 'Manage Agent settings (local agents, model providers, workspaces, MCP, skills, notifications and more)',
        },
      },
    },
  },
}
