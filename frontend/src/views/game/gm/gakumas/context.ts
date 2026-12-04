// 学マス GM 的上下文：共用上下文（../context.ts，学マス 给出操作表、参数表单、发礼物界面与玩家列表）加上游戏服务端的
// manifest 与实时 status、目录查询。
// GakumasGm.vue 与玩家详情页提供，学マス 的标签、玩家详情与组件用 useGakumasContext() 取用。
import { computed, inject, provide, reactive, ref, shallowRef, type ComputedRef, type InjectionKey, type Ref } from 'vue'
import * as api from '@/api/gakumas'
import { gmConfigApi } from '@/api/gameGm'
import { getCurrentLocale } from '@/locales'
import { createCatalogStore, type ServerCatalogs } from '@/games/gakumas/catalog'
import type { GashaConfig } from '@/games/gakumas/types'
import type { CatalogEntry, CatalogQuery, ListPage } from '@/games/mgp'
import type { Manifest, Modes, Status } from '@/types/v1/gakumas/types'
import { provideGmContext, type GmContext } from '../context'
import type { GmServer } from '../server'
import GakumasParams from './components/GakumasParams.vue'
import GmGiftSend from './components/GmGiftSend.vue'
import { DETAIL_OPERATIONS, gakumasOperations, PLAYER_PAGE_OPERATIONS, PRICE_OPERATIONS } from './operations'
import { idolCardAvatar } from './player/shared/game'

export const GAKUMAS = 'gakumas'

export interface GakumasContext extends GmContext {
  manifest: Ref<Manifest | undefined>
  status: Ref<Status | undefined>
  /** manifest / status 读完了（失败也算；manifest 为空说明读取失败） */
  liveLoaded: Ref<boolean>
  /** 读取 manifest / status 失败的原因 */
  liveError: Ref<string>
  /** 已配置的玩法 */
  modes: ComputedRef<Modes | undefined>
  /** 目录查询（静态游戏数据与卡池配置，在浏览器里筛选分页） */
  catalog: (kind: string, query?: CatalogQuery) => Promise<ListPage<CatalogEntry>>
  /** 重读一类服务器目录（发布卡池配置后） */
  refreshCatalog: (kind: string) => void
}

const GAKUMAS_CONTEXT: InjectionKey<GakumasContext> = Symbol('gakumas-gm-context')

// 卡池是 GM 编辑的数据文件（Gasha.json）：从已发布的卡池配置整理，按 order、ID 排列（与游戏服务端的卡池顺序相同）
const serverCatalogs: ServerCatalogs = {
  gasha: async (serverId) => {
    const { content } = await gmConfigApi('gasha').get(serverId)
    const gashas = ((content ? JSON.parse(content) : {}) as Partial<GashaConfig>).gashas || []
    return [...gashas]
      .sort((a, b) => (a.order || 0) - (b.order || 0) || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0))
      .map((g) => ({
        id: g.id,
        name: g.name,
        resourceType: 0,
        type: g.type,
        assetId: g.bannerAssetId,
        startTime: g.startTime,
        endTime: g.endTime,
      }))
  },
}

const errorText = (e: unknown) => (e instanceof Error ? e.message : String(e))

/** 创建并提供学マス 的上下文（服务器能用时调用）：读一次 manifest / status。 */
export function provideGakumasContext(gm: GmServer): GakumasContext {
  const manifest = shallowRef<Manifest>()
  const status = shallowRef<Status>()
  const liveLoaded = ref(false)
  const liveError = ref('')
  const catalogs = createCatalogStore(() => GAKUMAS, getCurrentLocale, serverCatalogs)

  // 服务端目录里的名称（前端名称表里没有的种类，如卡池、研修，才会用到）：按 ID 成批查询
  const serverNames = reactive(new Map<string, string>())
  const wanted = new Map<string, Set<string>>()
  let flushing = false
  const flush = () => {
    flushing = false
    const sid = gm.serverId.value
    for (const [kind, ids] of wanted) {
      wanted.delete(kind)
      const list = [...ids]
      catalogs
        .query(sid, kind, { ids: list, limit: list.length })
        .then((page) => {
          for (const id of list) serverNames.set(`${sid}|${kind}|${id}`, '')
          for (const e of page.items) serverNames.set(`${sid}|${kind}|${e.id}`, e.name)
        })
        .catch(() => {
          for (const id of list) serverNames.set(`${sid}|${kind}|${id}`, '')
        })
    }
  }
  const serverName = (kind: string, id: string): string => {
    const key = `${gm.serverId.value}|${kind}|${id}`
    if (serverNames.has(key)) return serverNames.get(key) || ''
    let ids = wanted.get(kind)
    if (!ids) {
      ids = new Set()
      wanted.set(kind, ids)
    }
    ids.add(id)
    if (!flushing) {
      flushing = true
      queueMicrotask(flush)
    }
    return ''
  }

  const loadLive = async () => {
    const id = gm.serverId.value
    const [m, st] = await Promise.allSettled([api.getManifest(id), api.getStatus(id)])
    if (gm.serverId.value !== id) return
    if (m.status === 'fulfilled') manifest.value = m.value
    status.value = st.status === 'fulfilled' ? st.value : undefined
    liveError.value = m.status === 'rejected' ? errorText(m.reason) : st.status === 'rejected' ? errorText(st.reason) : ''
    liveLoaded.value = true
  }
  void loadLive()

  const base = provideGmContext(gm, {
    operations: gakumasOperations,
    paramsForm: GakumasParams,
    operationViews: { 'gift.send': GmGiftSend },
    hiddenFromRun: [...DETAIL_OPERATIONS, ...PLAYER_PAGE_OPERATIONS, ...PRICE_OPERATIONS],
    playerFilters: ['all', 'online', 'activeToday', 'banned'],
    listPlayers: async (q, filter, cursor, limit) => {
      const page = await api.listPlayers({ serverId: gm.serverId.value, q, filter, cursor, limit })
      const passports = new Map(page.passports.map((x) => [x.pid, x]))
      return {
        items: page.items.map((p) => ({
          pid: p.pid,
          name: p.name,
          displayId: p.displayId,
          account: p.account,
          avatar: idolCardAvatar(p.avatarIdolCardId),
          level: p.level,
          online: p.online,
          banned: !!p.bannedUntil,
          lastLoginAt: p.lastLoginAt,
          lastLoginNote: [p.platform, p.device].filter(Boolean).join(' · '),
          passport: passports.get(p.pid),
          raw: p,
        })),
        nextCursor: page.nextCursor,
        total: page.total,
        counts: page.summary ? { ...page.summary } : undefined,
      }
    },
    serverName,
    reload: loadLive,
  })
  const ctx: GakumasContext = {
    ...base,
    manifest,
    status,
    liveLoaded,
    liveError,
    modes: computed(() => manifest.value?.modes),
    catalog: (kind, query = {}) => catalogs.query(gm.serverId.value, kind, query),
    refreshCatalog: catalogs.refresh,
  }
  provide(GAKUMAS_CONTEXT, ctx)
  return ctx
}

/** 取学マス 的上下文（只能在学マス 的 GM 页面或玩家详情页的子组件里用）。 */
export function useGakumasContext(): GakumasContext {
  const ctx = inject(GAKUMAS_CONTEXT)
  if (!ctx) throw new Error('useGakumasContext() must be used inside the 学マス GM page')
  return ctx
}
