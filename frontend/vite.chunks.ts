import type { Rollup } from 'vite'

type ManualChunkMeta = Rollup.ManualChunkMeta

/**
 * 打包分块（管理后台和通行证共用）：进一个页面要下载的文件越少越好，又不下载用不到的代码。
 *
 * 不分组时 Rollup 把每个被几处共用的小组件、小模块各拆成一个 JS（带样式的再加一个 CSS），
 * 进一个页面要下载五六十到一百多个文件。这里每个模块都明确归到下面某一块：
 *
 * 第三方库：Vue 运行时核心一块；重型、边界清晰的库（ECharts、Monaco、xterm、xlsx、Lottie、heroicons）各一块；
 * 常用小工具一块；其余一块。Vite / Rollup 注入的运行时辅助一块。
 *
 * 自己的代码，按「哪些功能区会用到它」归块。功能区是动态加载的入口所在的地方：外壳（登录后的框架，layouts）、
 * views 下的一个目录（游戏 GM 按游戏分，Agent 的工作区与设置、应用控制台各自单独）、一个游戏的素材与数据、
 * 一组页面专用文案；页面里按需加载的组件（如文件编辑器）自成一个功能区，打开时才下载。
 * - 入口用到的 → app-entry（登录页也要）；
 * - 只有一个功能区用到的 → app-<功能区>（带重型库的另成 app-<功能区>-with-<库>，功能区里不需要它的页面不下载）；
 * - 外壳用到的，或者两个以上外壳里的功能区共用的 → app-shell / app-shared（登录后第一次进页面时下载，之后各页面共用）；
 * - 外壳以外的页面（登录、公开页……）和别的功能区共用的 → app-common（这些页面不下载外壳）；
 * - 共用的模块里带重型库的（顺着静态引用走得到 Monaco、xterm、ECharts、Lottie）→ app-with-<库>，只给要用的页面，
 *   不让外壳和共用块把重型库带给每个页面。
 *
 * 块之间的引用只会从「用到的地方少」指向「用到的地方多」、从「带重型库」指向「不带」，不会成环；
 * Rollup 会把手动分块里模块的「没归块的依赖」一起吸进这一块，所以每个模块都要归块，
 * 否则入口会反过来依赖页面块，登录页跟着下载页面代码和重型库。
 *
 * Vue 运行时的注意事项（块之间成环时浏览器里会 TDZ：`Cannot access 'Kt' before initialization`）：
 * - vue / @vue/* / vue-router / pinia / vue-demi / vue-i18n / @intlify 同一块，且这一块不得再依赖其它 vendor 块；
 * - @vueuse 不放进 vendor-vue：@vueuse/motion 依赖 popmotion 等，会形成 vendor-vue → vendor-misc → vendor-vue 环。
 */

const slash = (id: string) => id.replace(/\\/g, '/')

// 包根目录（兼容 pnpm：.../node_modules/<pkg>/...）
const isPkg = (id: string, pkg: string) => id.includes(`/node_modules/${pkg}/`)

const vendorChunk = (id: string) => {
  if (isPkg(id, 'vue') || isPkg(id, '@vue') || isPkg(id, 'vue-router') || isPkg(id, 'pinia') || isPkg(id, 'vue-demi') || isPkg(id, 'vue-i18n') || isPkg(id, '@intlify')) {
    return 'vendor-vue'
  }
  if (isPkg(id, '@heroicons/vue')) return id.includes('/24/solid/') ? 'vendor-hero-solid' : 'vendor-hero-outline'
  if (isPkg(id, 'echarts') || isPkg(id, 'vue-echarts')) return 'vendor-echarts'
  if (isPkg(id, 'zrender')) return 'vendor-zrender'
  if (isPkg(id, 'xlsx')) return 'vendor-xlsx'
  if (isPkg(id, 'lottie-web')) return 'vendor-lottie'
  if (isPkg(id, 'monaco-editor') || isPkg(id, '@guolao/vue-monaco-editor') || isPkg(id, '@monaco-editor')) return 'vendor-monaco'
  if (isPkg(id, '@xterm') || isPkg(id, 'xterm')) return 'vendor-xterm'
  if (isPkg(id, 'axios') || isPkg(id, 'dayjs') || isPkg(id, '@bufbuild') || isPkg(id, 'nprogress') || isPkg(id, 'platform')) {
    return 'vendor-utils'
  }
  return 'vendor-misc'
}

// 重型库，按优先级：一个模块走得到好几个时归到排在前面的那个
const HEAVY: Record<string, string> = {
  'vendor-monaco': 'monaco',
  'vendor-xterm': 'xterm',
  'vendor-echarts': 'echarts',
  'vendor-zrender': 'echarts',
  'vendor-lottie': 'lottie',
}
const HEAVY_ORDER = ['monaco', 'xterm', 'echarts', 'lottie']

const ENTRY = ' entry'
const SHELL = 'shell'

/** src 下的相对路径；不是自己的代码时为 undefined */
const srcRel = (id: string) => {
  const at = id.indexOf('/src/')
  return at >= 0 && !id.includes('/node_modules/') ? id.slice(at + 5) : undefined
}

/** 路径所在的功能区（外壳、views 下的目录、游戏、页面文案）；不在这些地方时为 undefined */
const pathArea = (rel: string) => {
  if (rel.startsWith('layouts/')) return SHELL
  const gm = rel.match(/^views\/game\/gm\/(gakumas|azurpromilia|overfield)\//)
  if (gm) return `gm-${gm[1]}`
  const agent = rel.match(/^views\/agent\/(workspace|settings)\//)
  if (agent) return `agent-${agent[1]}`
  if (rel.startsWith('views/instance/console/')) return 'instance-console'
  const view = rel.match(/^views\/([^/]+)\//)
  if (view) return view[1]!
  const game = rel.match(/^games\/([^/]+)\//)
  if (game) return `games-${game[1]}`
  const locale = rel.match(/^locales\/route\/([^/]+)\//)
  if (locale) return `locale-${locale[1]}`
  return undefined
}

/**
 * 动态加载的入口属于哪个功能区。按需加载的组件（不在上面那些地方的，如文件编辑器、文本预览）自成一个功能区，
 * 名字是「加载它的页面所在的功能区:自己的路径」：它仍然只在打开时下载，又能看出是不是外壳以外的页面在用。
 */
const entryArea = (rel: string, importers: readonly string[]) => {
  const own = pathArea(rel)
  if (own) return own
  const path = rel.replace(/\.\w+(\?.*)?$/, '')
  for (const importer of importers) {
    const r = srcRel(slash(importer))
    const area = r === undefined ? undefined : pathArea(r)
    if (area) return `${area}:${path}`
  }
  return `:${path}`
}

/** 功能区所在的页面功能区（按需加载的组件取加载它的那个） */
const baseArea = (area: string) => area.split(':')[0]!

/** 块名里用的功能区名 */
const chunkName = (area: string) => area.replace(/^:/, '').replace(/[:/]/g, '-')

interface Graph {
  /** 每个自己的模块被哪些功能区用到 */
  users: Map<string, Set<string>>
  /** 顺着静态引用走得到的重型库（没有时为空串） */
  heavy: Map<string, string>
}

const buildGraph = (meta: ManualChunkMeta): Graph => {
  const users = new Map<string, Set<string>>()
  // 从每个入口顺着静态引用往下走，给走到的自己的模块记上入口所在的功能区
  const mark = (start: string, area: string) => {
    const stack = [start]
    const seen = new Set<string>()
    while (stack.length) {
      const id = stack.pop()!
      if (seen.has(id)) continue
      seen.add(id)
      let set = users.get(id)
      if (!set) users.set(id, (set = new Set()))
      set.add(area)
      for (const dep of meta.getModuleInfo(id)?.importedIds ?? []) {
        if (srcRel(slash(dep)) !== undefined) stack.push(dep)
      }
    }
  }
  for (const id of meta.getModuleIds()) {
    const info = meta.getModuleInfo(id)
    if (!info) continue
    // 入口是 index.html，不在 src 下
    if (info.isEntry) {
      mark(id, ENTRY)
      continue
    }
    const rel = srcRel(slash(id))
    if (rel !== undefined && info.dynamicImporters.length) mark(id, entryArea(rel, info.dynamicImporters))
  }

  const heavy = new Map<string, string>()
  const heavyOf = (id: string): string => {
    const known = heavy.get(id)
    if (known !== undefined) return known
    heavy.set(id, '') // 环上先当作不带
    const found = new Set<string>()
    for (const dep of meta.getModuleInfo(id)?.importedIds ?? []) {
      const d = slash(dep)
      if (d.includes('/node_modules/')) {
        const lib = HEAVY[vendorChunk(d)]
        if (lib) found.add(lib)
      } else if (srcRel(d) !== undefined) {
        const lib = heavyOf(dep)
        if (lib) found.add(lib)
      }
    }
    const lib = HEAVY_ORDER.find((name) => found.has(name)) ?? ''
    heavy.set(id, lib)
    return lib
  }
  for (const id of users.keys()) heavyOf(id)
  return { users, heavy }
}

// Rollup 每次分块给一个 meta：每次构建各算一份
const graphs = new WeakMap<ManualChunkMeta, Graph>()

const appChunk = (id: string, meta: ManualChunkMeta, outsideShell: Set<string>) => {
  let graph = graphs.get(meta)
  if (!graph) graphs.set(meta, (graph = buildGraph(meta)))
  const set = graph.users.get(id)
  if (!set) return undefined
  if (set.has(ENTRY)) return 'app-entry'
  const areas = [...set]
  const lib = graph.heavy.get(id)
  if (areas.length === 1 && areas[0] !== SHELL) {
    // 只有一个功能区用到：带重型库的单独一块，功能区里不需要它的页面不下载
    return lib ? `app-${chunkName(areas[0]!)}-with-${lib}` : `app-${chunkName(areas[0]!)}`
  }
  const outside = areas.some((area) => outsideShell.has(baseArea(area)))
  if (lib) return outside ? `app-with-${lib}-common` : `app-with-${lib}`
  if (outside) return 'app-common'
  return set.has(SHELL) ? 'app-shell' : 'app-shared'
}

/**
 * 给 build.rollupOptions.output.manualChunks 用。outsideShell：在外壳以外单独显示的页面所在的功能区
 * （如登录、公开页），它们和别处共用的模块不并进外壳块，免得打开这些页面时下载外壳。
 */
export const manualChunksFor = (outsideShell: string[]) => {
  const outside = new Set(outsideShell)
  return (rawId: string, meta: ManualChunkMeta) => {
    // 入口自己（index.html）不归块
    if (meta.getModuleInfo(rawId)?.isEntry) return undefined
    const id = slash(rawId)
    if (id.includes('/node_modules/')) return vendorChunk(id)
    // 自己的代码（含单文件组件的样式等带查询参数的子模块）
    if (srcRel(id) !== undefined) return appChunk(id, meta, outside)
    // Vite / Rollup / 插件注入的运行时辅助（动态导入的预加载 __vitePreload、CommonJS 互操作、单文件组件的导出辅助……）
    return 'vendor-runtime'
  }
}
