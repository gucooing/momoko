// GM 页面的共用上下文：服务器能用（GmServerGate 放行）后由游戏模块提供。服务器信息来自外壳的 GmServer；
// 游戏模块给出这款游戏的 GM 操作、玩家列表的数据来源与操作参数的表单（GmGame），共用的页面（标签条、执行操作、
// GM 记录、玩家权限……）只经过这里和游戏打交道，所以每款游戏的 GM 页面长得一样，只是功能与数据不同。
// 各游戏自己的数据（学マス 的 manifest、目录……）在 ./<游戏>/context.ts。
import { computed, inject, provide, type Component, type ComputedRef, type InjectionKey, type Ref } from 'vue'
import { getCurrentLocale, i18n } from '@/locales'
import { lookupGameName } from '@/games/names'
import type { OperationDef, OperationOutcome } from '@/games/mgp'
import type { GmExecution, GmPlayerPassport } from '@/types/v1/game_gm'
import { executionOutcome } from './runOperation'
import { GM_PASSPORT_OPERATIONS } from './passportBan'
import type { GmServer } from './server'
import type { GameServerBrief } from '@/types/v1/game_common'

/** 一名玩家在列表里的摘要：各游戏把自己的玩家条目换成它（选玩家、批量操作、玩家列表共用）。 */
export interface GmPlayerRow {
  pid: string
  name: string
  displayId: string
  account: string
  /** 头像图片（游戏里的头像；没有为空） */
  avatar: string
  level: number
  online: boolean
  /** 最后登录（Unix 毫秒，没有为 0）与旁边的说明（例如设备） */
  lastLoginAt: number
  lastLoginNote?: string
  /** 属于的通行证（没有为空）；ban 为通行证在这台服务器上的封禁（封禁只在通行证上） */
  passport?: GmPlayerPassport
  /** 游戏自己的玩家条目（游戏加的列用） */
  raw: unknown
}

/** 玩家列表的一页：nextCursor 为空串表示没有下一页；counts 为各筛选的人数（游戏给出时）。 */
export interface GmPlayerPage {
  items: GmPlayerRow[]
  nextCursor: string
  total: number
  counts?: Record<string, number>
}

/**
 * 一款游戏给 GM 页面的东西。paramsForm 是操作参数的表单组件：
 * props { operation: OperationDef; modelValue: Record<string, unknown>; targets: GmTargetRef[]; locked: string[]; disabled: boolean }，
 * emits update:modelValue 与 update:invalid（参数没填好时给出原因，空串为可以执行）。
 */
export interface GmGame {
  /** 这款游戏的 GM 操作（菜单与表单；执行统一经 runGmOperation） */
  operations: OperationDef[]
  paramsForm: Component
  /** 有自己界面的操作（例如学マス 的发礼物带预览）：props { players: GmTargetRef[]; fixedTargets: boolean; resetKey: number }，emits done */
  operationViews?: Record<string, Component>
  /** 不在「执行操作」里列出的操作（在玩家详情或卡片详情里执行） */
  hiddenFromRun?: string[]
  /** 玩家列表的筛选（第一个为全部） */
  playerFilters: string[]
  listPlayers: (q: string, filter: string, cursor: string, limit: number) => Promise<GmPlayerPage>
  /** GM 记录 → 页面显示的结果（游戏对结果有自己的换算时给出；默认 executionOutcome） */
  outcomeOf?: (e: GmExecution, op?: OperationDef) => OperationOutcome
  /** 服务端目录里的名称（前端名称表里没有的种类） */
  serverName?: (kind: string, id: string) => string
  /** 刷新时要重读的游戏服务端实时数据 */
  reload?: () => Promise<void>
}

export interface GmContext {
  serverId: Ref<string>
  server: Ref<GameServerBrief | undefined>
  /** 服务器时区（IANA） */
  timezone: Ref<string>
  pendingApprovals: Ref<number>
  selfServiceEnabled: Ref<number>
  passportPlayers: Ref<number>
  /** 游戏 id；只用于取名称表与素材，不显示 */
  game: ComputedRef<string>
  /** 游戏名称（显示用） */
  gameName: ComputedRef<string>
  /** 重读服务器信息与这款游戏的实时数据 */
  refresh: () => Promise<void>
  operations: OperationDef[]
  operation: (id: string) => OperationDef | undefined
  paramsForm: Component
  operationViews: Record<string, Component>
  hiddenFromRun: string[]
  playerFilters: string[]
  listPlayers: GmGame['listPlayers']
  /** GM 记录 → 页面显示的结果（执行面板、GM 记录详情共用） */
  outcomeOf: (e: GmExecution) => OperationOutcome
  /**
   * 游戏里的东西（角色、卡、道具……）的名称（响应式），从不返回 ID：
   * 前端名称表（当前语言的译名 → 游戏原文名）→ 游戏模块给的服务端名称 → fallback。
   */
  name: (kind: string, id: string | null | undefined, fallback?: string) => string
  /** 同 name，查不到名称时显示「未命名」。 */
  label: (kind: string, id: string | null | undefined) => string
  /** 操作结果里一项变化（kind + resourceId）的名称：道具等显示条目名称，货币与等级等显示对应文案。 */
  changeLabel: (kind: string, resourceId?: string) => string
  /** 操作的名称：当前语言有译名（gm.commands.<游戏>.<操作 id>）时用译名，否则用服务端给的标题。 */
  commandTitle: (command: string, fallback: string) => string
}

const GM_CONTEXT: InjectionKey<GmContext> = Symbol('gm-context')

/** 创建并提供共用上下文（游戏模块在服务器能用时调用）。 */
export function provideGmContext(gm: GmServer, game: GmGame): GmContext {
  const { serverId, server } = gm
  const gameId = computed(() => server.value?.game || '')
  const gameName = computed(() => {
    const key = `game.adapters.${gameId.value}`
    return server.value?.gameName || (gameId.value && i18n.global.te(key) ? i18n.global.t(key) : i18n.global.t('game.unnamed'))
  })

  const refresh = async () => {
    await gm.refresh()
    if (gm.state.value === 'online') await game.reload?.()
  }

  const name = (kind: string, id: string | null | undefined, fallback = ''): string => {
    if (!id || !kind) return fallback
    const local = lookupGameName(gameId.value, getCurrentLocale(), kind, id)
    if (local) return local
    if (local === undefined) return fallback
    return game.serverName?.(kind, id) || fallback
  }
  const label = (kind: string, id: string | null | undefined) => name(kind, id) || i18n.global.t('game.unnamed')
  const changeLabel = (kind: string, resourceId?: string) => {
    if (resourceId) return label(kind, resourceId)
    const key = `gm.change.${kind}`
    if (i18n.global.te(key)) return i18n.global.t(key)
    return name('currency', kind) || kind
  }
  const commandTitle = (command: string, fallback: string) => {
    const key = `gm.commands.${gameId.value}.${command}`
    return command && i18n.global.te(key) ? i18n.global.t(key) : fallback
  }

  // 游戏的操作，加上 Momoko 自己执行的封禁、解封（作用于玩家属于的通行证）
  const operations = [...game.operations, ...GM_PASSPORT_OPERATIONS]
  const ctx: GmContext = {
    serverId,
    server,
    timezone: gm.timezone,
    pendingApprovals: gm.pendingApprovals,
    selfServiceEnabled: gm.selfServiceEnabled,
    passportPlayers: gm.passportPlayers,
    game: gameId,
    gameName,
    refresh,
    operations,
    operation: (id) => operations.find((op) => op.id === id),
    paramsForm: game.paramsForm,
    operationViews: game.operationViews || {},
    hiddenFromRun: game.hiddenFromRun || [],
    playerFilters: game.playerFilters,
    listPlayers: game.listPlayers,
    outcomeOf: (e) => {
      const op = operations.find((o) => o.id === e.command)
      return game.outcomeOf ? game.outcomeOf(e, op) : executionOutcome(e, op)
    },
    name,
    label,
    changeLabel,
    commandTitle,
  }
  provide(GM_CONTEXT, ctx)
  return ctx
}

/** 取共用上下文（只能在 GM 页面或玩家详情页的子组件里用）。 */
export function useGmContext(): GmContext {
  const ctx = inject(GM_CONTEXT)
  if (!ctx) throw new Error('useGmContext() must be used inside the GM page')
  return ctx
}

/** 这款游戏有没有对玩家执行的操作（「执行操作」「玩家权限」只在这时出现）。 */
export const hasPlayerOperations = (ctx: GmContext) => ctx.operations.some((op) => op.target === 'player' || op.target === 'players')
