// GM 外壳的服务器状态：只读 Momoko 后端的 GM 上下文（服务器摘要、时区、待审批数……），不请求游戏服务端。
// 游戏服务端能不能连上以后端定时探测的结果为准（server.mgpOk）：连不上时 GM 页面不加载游戏模块，也就不发任何游戏请求。
import { computed, inject, provide, ref, type ComputedRef, type InjectionKey, type Ref } from 'vue'
import { getGmContext } from '@/api/gameGm'
import { getRequestErrorMessage } from '@/utils/request'
import type { GameServerBrief } from '@/types/v1/game_common'

/** loading 第一次读取中 / error 读取失败 / noMgp 没接入 MGP / offline 游戏服务端连不上 / online 能用 */
export type GmServerState = 'loading' | 'error' | 'noMgp' | 'offline' | 'online'

export interface GmServer {
  serverId: Ref<string>
  server: Ref<GameServerBrief | undefined>
  /** 服务器时区（IANA） */
  timezone: Ref<string>
  pendingApprovals: Ref<number>
  selfServiceEnabled: Ref<number>
  passportPlayers: Ref<number>
  /** 读取失败的原因 */
  error: Ref<string>
  state: ComputedRef<GmServerState>
  refresh: () => Promise<void>
}

const GM_SERVER: InjectionKey<GmServer> = Symbol('gm-server')

// 上次打开的服务器：记在本机，进 GM 运营没带服务器时回到它（见 index.vue）。
const LAST_SERVER_KEY = 'gm-last-server'

/** 上次在 GM 运营里打开的服务器 id；没有为空。 */
export function lastGmServer(): string {
  try {
    return localStorage.getItem(LAST_SERVER_KEY) || ''
  } catch {
    return ''
  }
}

/** 记住或忘掉（id 为空）上次打开的服务器。 */
export function rememberGmServer(id: string) {
  try {
    if (id) localStorage.setItem(LAST_SERVER_KEY, id)
    else localStorage.removeItem(LAST_SERVER_KEY)
  } catch {
    // 本机存储不可用时不记
  }
}

/** 创建并提供服务器状态（GM 页面与玩家详情页的外壳调用）。 */
export function provideGmServer(serverId: Ref<string>): GmServer {
  const server = ref<GameServerBrief>()
  const timezone = ref('')
  const pendingApprovals = ref(0)
  const selfServiceEnabled = ref(0)
  const passportPlayers = ref(0)
  const error = ref('')
  const loaded = ref('')

  const refresh = async () => {
    const id = serverId.value
    if (!id) return
    try {
      const { data } = await getGmContext(id)
      if (serverId.value !== id) return
      server.value = data.server
      timezone.value = data.timezone || ''
      pendingApprovals.value = data.pendingApprovals || 0
      selfServiceEnabled.value = data.selfServiceEnabled || 0
      passportPlayers.value = data.passportPlayers || 0
      error.value = ''
      rememberGmServer(id)
    } catch (e) {
      if (serverId.value !== id) return
      error.value = getRequestErrorMessage(e)
    } finally {
      if (serverId.value === id) loaded.value = id
    }
  }

  const state = computed<GmServerState>(() => {
    if (loaded.value !== serverId.value) return 'loading'
    if (error.value || !server.value) return 'error'
    if (!server.value.mgpConfigured) return 'noMgp'
    return server.value.mgpOk ? 'online' : 'offline'
  })

  const gm: GmServer = { serverId, server, timezone, pendingApprovals, selfServiceEnabled, passportPlayers, error, state, refresh }
  provide(GM_SERVER, gm)
  return gm
}

/** 取服务器状态（只能在 GM 页面或玩家详情页的子组件里用）。 */
export function useGmServer(): GmServer {
  const gm = inject(GM_SERVER)
  if (!gm) throw new Error('useGmServer() must be used inside the GM page')
  return gm
}
