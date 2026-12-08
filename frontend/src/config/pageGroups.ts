import { computed, defineAsyncComponent, type Component } from 'vue'
import { useRoute } from 'vue-router'

/**
 * 「一个菜单 = 一个页面」里的标签页分组。
 *
 * 原型里 Docker、节点与 API Key、用户与权限、任务与日志、系统设置、智商检测都是单个页面，
 * 页内用下划线标签切换（地址形如 /docker?tab=image）。每个分组只有一个菜单路由，标签是这个页面里的子视图：
 * 切换标签只换下面的子视图（换到的标签重新创建、重新读数据），页头和外层页面不动；子视图的代码第一次用到时才下载。
 *
 * 标签可见性：
 * - perm：需要的权限码（来自该菜单下的按钮权限项，同时控制对应接口）；为空表示有菜单即可见；
 * - nodePath：远程节点上下文中用于判断节点授权的虚拟路径（见 config/nodePermission.ts），默认 `${path}/${key}`。
 */
export interface PageTab {
  key: string
  labelKey: string
  perm?: string
  nodePath?: string
  /** 标签单独作为导航入口时的图标（heroicons 名，如 HOutline:FolderIcon） */
  icon?: string
  /** 下载子视图的代码 */
  load: () => Promise<unknown>
}

export interface PageGroup {
  path: string
  labelKey: string
  tabs: PageTab[]
  /** PC 侧边栏把各标签展开成独立入口（原型里「文件」分组是三个入口），页内不再显示子导航，手机端照常显示 */
  sidebarTabs?: boolean
}

export const PAGE_GROUPS = {
  file: {
    path: '/file',
    labelKey: 'pageGroup.file.label',
    sidebarTabs: true,
    tabs: [
      { key: 'index', labelKey: 'pageGroup.file.index', perm: 'terminal', icon: 'HOutline:FolderIcon', load: () => import('@/views/file/index/index.vue') },
      { key: 'share', labelKey: 'pageGroup.file.share', perm: 'file:share', icon: 'HOutline:ShareIcon', load: () => import('@/views/file/share/index.vue') },
      { key: 'source', labelKey: 'pageGroup.file.source', perm: 'file:source', icon: 'HOutline:CircleStackIcon', load: () => import('@/views/file/source/index.vue') },
    ],
  },
  docker: {
    path: '/docker',
    labelKey: 'pageGroup.docker.label',
    tabs: [
      { key: 'container', labelKey: 'pageGroup.docker.container', load: () => import('@/views/docker/container/index.vue') },
      { key: 'image', labelKey: 'pageGroup.docker.image', load: () => import('@/views/docker/image/index.vue') },
      { key: 'network', labelKey: 'pageGroup.docker.network', load: () => import('@/views/docker/network/index.vue') },
      { key: 'config', labelKey: 'pageGroup.docker.config', load: () => import('@/views/docker/config/index.vue') },
    ],
  },
  node: {
    path: '/node',
    labelKey: 'pageGroup.node.label',
    tabs: [
      { key: 'list', labelKey: 'pageGroup.node.list', perm: 'node:view', load: () => import('@/views/node/list/index.vue') },
      { key: 'key', labelKey: 'pageGroup.node.key', perm: 'api_key:view', load: () => import('@/views/node/key/index.vue') },
    ],
  },
  access: {
    path: '/system/access',
    labelKey: 'pageGroup.access.label',
    tabs: [
      { key: 'user', labelKey: 'pageGroup.access.user', perm: 'user:view', load: () => import('@/views/system/user/index.vue') },
      { key: 'role', labelKey: 'pageGroup.access.role', perm: 'role:view', load: () => import('@/views/system/role/index.vue') },
      { key: 'menu', labelKey: 'pageGroup.access.menu', perm: 'menu:view', load: () => import('@/views/system/menu/index.vue') },
    ],
  },
  logs: {
    path: '/system/logs',
    labelKey: 'pageGroup.logs.label',
    tabs: [
      { key: 'task', labelKey: 'pageGroup.logs.task', perm: 'task:manage', load: () => import('@/views/system/task/index.vue') },
      { key: 'operation', labelKey: 'pageGroup.logs.operation', perm: 'system_config:view', load: () => import('@/views/system/operation/index.vue') },
    ],
  },
  settings: {
    path: '/system/settings',
    labelKey: 'pageGroup.settings.label',
    tabs: [
      { key: 'general', labelKey: 'pageGroup.settings.general', perm: 'system_config:view', load: () => import('@/views/system/settings/general/index.vue') },
      { key: 'oidc', labelKey: 'pageGroup.settings.oidc', perm: 'oidc:view', load: () => import('@/views/system/oidc/index.vue') },
    ],
  },
  iqcheck: {
    path: '/iqcheck',
    labelKey: 'pageGroup.iqcheck.label',
    tabs: [
      { key: 'site', labelKey: 'pageGroup.iqcheck.site', load: () => import('@/views/iqcheck/site/index.vue') },
      { key: 'prompt', labelKey: 'pageGroup.iqcheck.prompt', load: () => import('@/views/iqcheck/prompt/index.vue') },
    ],
  },
  // Agent 设置：每个人自己的会话 / 工作区 / 模型供应商（第三方接口）/ MCP / 技能 / 通知，加上管理员共享给自己的。
  // 模型供应商里也能看到大家共用的官方账户（只读，管理在 Agent 管理页）
  agent: {
    path: '/agent/manage',
    labelKey: 'pageGroup.agent.label',
    tabs: [
      { key: 'sessions', labelKey: 'pageGroup.agent.sessions', icon: 'HOutline:ChatBubbleLeftRightIcon', load: () => import('@/views/agent/manage/sessions/index.vue') },
      { key: 'workspaces', labelKey: 'pageGroup.agent.workspaces', icon: 'HOutline:FolderIcon', load: () => import('@/views/agent/manage/workspaces/index.vue') },
      { key: 'providers', labelKey: 'pageGroup.agent.providers', icon: 'HOutline:KeyIcon', load: () => import('@/views/agent/manage/providers/index.vue') },
      { key: 'mcp', labelKey: 'pageGroup.agent.mcp', icon: 'HOutline:PuzzlePieceIcon', load: () => import('@/views/agent/manage/mcp/index.vue') },
      { key: 'skills', labelKey: 'pageGroup.agent.skills', icon: 'HOutline:BookOpenIcon', load: () => import('@/views/agent/manage/skills/index.vue') },
      { key: 'notify', labelKey: 'pageGroup.agent.notify', icon: 'HOutline:BellIcon', load: () => import('@/views/agent/manage/notify/index.vue') },
    ],
  },
  // Agent 管理（要 agent:admin）：所有人的会话 / 工作区 / 模型供应商 / MCP / 技能 / 通知，和 Agent 设置用同一套列表
  // （外层 provideAgentAll；通知是单独的所有人列表），别人的只能清理，共享的第三方接口、MCP、技能在这里加和改；
  // 再加上整个模块共用的运行时和官方账户（Claude Code、Codex 在服务器上登录的账户），这两个还要 agent:manage。
  // 从远程节点过去时只有运行时和官方账户（那台节点上的），所有人的那几个只看主控本机（见 config/nodePermission.ts）
  agentAdmin: {
    path: '/agent/admin',
    labelKey: 'pageGroup.agentAdmin.label',
    tabs: [
      { key: 'sessions', labelKey: 'pageGroup.agent.sessions', icon: 'HOutline:ChatBubbleLeftRightIcon', load: () => import('@/views/agent/manage/sessions/index.vue') },
      { key: 'workspaces', labelKey: 'pageGroup.agent.workspaces', icon: 'HOutline:FolderIcon', load: () => import('@/views/agent/manage/workspaces/index.vue') },
      { key: 'providers', labelKey: 'pageGroup.agent.providers', icon: 'HOutline:KeyIcon', load: () => import('@/views/agent/manage/providers/index.vue') },
      { key: 'mcp', labelKey: 'pageGroup.agent.mcp', icon: 'HOutline:PuzzlePieceIcon', load: () => import('@/views/agent/manage/mcp/index.vue') },
      { key: 'skills', labelKey: 'pageGroup.agent.skills', icon: 'HOutline:BookOpenIcon', load: () => import('@/views/agent/manage/skills/index.vue') },
      { key: 'notify', labelKey: 'pageGroup.agent.notify', icon: 'HOutline:BellIcon', load: () => import('@/views/agent/manage/notify/AllUsers.vue') },
      { key: 'runtimes', labelKey: 'pageGroup.agent.runtimes', perm: 'agent:manage', icon: 'HOutline:CpuChipIcon', load: () => import('@/views/agent/manage/runtimes/index.vue') },
      { key: 'accounts', labelKey: 'pageGroup.agent.accounts', perm: 'agent:manage', icon: 'HOutline:UserCircleIcon', load: () => import('@/views/agent/manage/accounts/index.vue') },
    ],
  },
  // 个人中心：个人资料 / 外观（任何登录用户都可见）
  profile: {
    path: '/profile',
    labelKey: 'pageGroup.profile.label',
    tabs: [
      { key: 'info', labelKey: 'pageGroup.profile.info', load: () => import('@/views/profile/infoTab.vue') },
      { key: 'appearance', labelKey: 'pageGroup.profile.appearance', load: () => import('@/views/profile/appearanceTab.vue') },
    ],
  },
} satisfies Record<string, PageGroup>

export type PageGroupKey = keyof typeof PAGE_GROUPS

/** 生成某个分组标签的地址（带上其它额外查询参数时传 extra）。 */
export const pageTabTo = (group: PageGroupKey, tab: string, extra?: Record<string, string>) => ({
  path: PAGE_GROUPS[group].path,
  query: { tab, ...(extra || {}) },
})

/** 当前用户在当前节点上能看到的标签。 */
export const visiblePageTabs = (def: PageGroup) => {
  const menuStore = useMenuStore()
  const nodeStore = useNodeStore()
  return def.tabs.filter(
    (tab) =>
      (!tab.perm || menuStore.hasButtonPermission(tab.perm)) &&
      nodeStore.canAccessRoute(tab.nodePath || `${def.path}/${tab.key}`),
  )
}

/** ?tab= 指的标签；无效或无权限时回落到第一个能看到的标签。 */
export const pickPageTab = (tabs: PageTab[], wanted: unknown) =>
  tabs.find((tab) => tab.key === wanted) || tabs[0]

// 每个标签一个异步组件定义（组件定义，不是页面实例）：同一个标签每次都用同一个定义，代码只下载一次
const tabComponents = new Map<PageTab, Component>()
export const pageTabComponent = (tab: PageTab) => {
  let component = tabComponents.get(tab)
  if (!component) {
    component = defineAsyncComponent(tab.load as () => Promise<{ default: Component }>)
    tabComponents.set(tab, component)
  }
  return component
}

/** 预取：地址是某个分组页时，下载它 ?tab= 指的子视图的代码。 */
export const loadPageTab = (path: string, wanted: unknown) => {
  const def = (Object.values(PAGE_GROUPS) as PageGroup[]).find((group) => group.path === path)
  return def ? pickPageTab(visiblePageTabs(def), wanted)?.load() : undefined
}

/** 当前分组里可见的标签与当前标签（跟随地址上的 ?tab=）。 */
export const usePageGroupTabs = (group: PageGroupKey) => {
  const route = useRoute()
  const def: PageGroup = PAGE_GROUPS[group]
  const tabs = computed(() => visiblePageTabs(def))
  const current = computed<PageTab | undefined>(() => pickPageTab(tabs.value, route.query.tab))
  return { def, tabs, current }
}
