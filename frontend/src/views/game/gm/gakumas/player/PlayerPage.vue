<!-- 学マス 玩家详情的内容（外壳 ./index.vue 判断服务器能用后渲染；这里提供游戏上下文）。
     返回「玩家」→ GM 运营标签 → 玩家卡（担当、昵称、在线状态、ID、通行证、等级经验、钱包、常用指令）
     → 分页（学マス 玩家数据的各分页 + Momoko 的客户端日志与 GM 记录）。数据来自学マス 接口与 Momoko。 -->
<template>
  <GmPlayerLayout
    ref="layout"
    class="game-skin"
    :player="row"
    :ban-label="banLabel"
    :error="pageError"
    :tabs="layoutTabs"
    :current="current?.id || ''"
    :quick="quick"
    :extra="PLAYER_PAGE_OPERATIONS"
    @refresh="reloadAll"
    @done="afterCommand"
  >
    <template #avatar>
      <span class="gp-hero__avatar">
        <GameImage v-if="bust" :src="bust" :alt="homeName" class="gp-hero__bust" eager />
        <GmPlayerAvatar v-else :src="row?.avatar" :name="row?.name" :size="80" />
      </span>
    </template>
    <template #meta>
      <span v-if="homeName">{{ t('gmData.player.home', { name: homeName }) }}</span>
    </template>
    <template #facts>
      <div v-if="overview" class="gp-hero__level">
        <span class="gp-hero__lv m-num">PLv {{ overview.level }}</span>
        <span class="gp-hero__bar" role="progressbar" :aria-valuenow="expPct" aria-valuemin="0" aria-valuemax="100">
          <span :style="{ width: `${expPct}%` }" />
        </span>
        <span class="gp-hero__exp m-num">{{ overview.nextLevelExp ? `EXP ${expPct}%` : t('gmData.player.maxLevel') }}</span>
      </div>
      <div v-if="overview" class="gp-hero__wallet">
        <div v-for="w in wallet" :key="w.key" class="gp-hero__cur">
          <GameImage v-if="w.image" :src="w.image" class="gp-hero__cur-img" width="36" height="36" />
          <span v-else class="gp-hero__cur-icon" aria-hidden="true">
            <component :is="menuStore.iconComponents[w.icon]" />
          </span>
          <span class="gp-hero__cur-text">
            <span class="gp-hero__cur-label">{{ w.label }}</span>
            <span class="gp-hero__cur-value m-num">{{ w.value }}</span>
          </span>
        </div>
      </div>
    </template>
    <template #aside>
      <div v-if="meishiImage || art" class="gp-hero__art">
        <img v-if="meishiImage" :src="meishiImage" alt="" class="gp-hero__art-img" />
        <GameImage v-else :src="art" class="gp-hero__art-img" eager />
        <span v-if="!meishiImage" class="gp-hero__art-tag">{{ t('gmData.player.lentMemory') }}</span>
      </div>
    </template>

    <KeepAlive>
      <component :is="current.component" v-if="current" :key="current.id" />
    </KeepAlive>
  </GmPlayerLayout>
</template>

<script setup lang="ts">
import { computed, ref, shallowRef, watch, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import type { GmPlayerRow } from '../../context'
import GmPlayerLayout, { type GmPlayerTab } from '../../ui/GmPlayerLayout.vue'
import '@/games'
import { getPlayer, getPlayerMeishiImage } from '@/api/gakumas'
import { imageDataUrl } from '@/games/gakumas/display'
import { getRequestErrorMessage } from '@/utils/request'
import type { PlayerDetail } from '@/games/gakumas/types'
import type { GmPlayerPassport } from '@/types/v1/game_gm'
import { provideGakumasContext } from '../context'
import { useGmServer } from '../../server'
import { PLAYER_PAGE_OPERATIONS } from '../operations'
import { CLIENT_LOG_TAB, GM_LOG_TAB, providePlayerPage } from './context'
import GmPlayerAvatar from '../../ui/GmPlayerAvatar.vue'
import { idolCardAvatar } from './shared/game'
import { catalogImage, charaBust, idolCardArt, isPermanentBan } from './shared/game'
import { useGmFormat } from '../../format'
import { catalogLookupFor } from './shared/lookup'
import { PLAYER_VIEWS, clientLogView, gmLogView } from './views'

defineOptions({ name: 'GameGmPlayerPage' })

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const menuStore = useMenuStore()
const { num, date, pct } = useGmFormat()

// 页面实例按路径缓存：服务器与玩家在这个实例里不会变
const pagePath = route.path
const serverRef = ref(typeof route.params.serverId === 'string' ? route.params.serverId : '')
const pid = ref(typeof route.params.pid === 'string' ? route.params.pid : '')

const ctx = provideGakumasContext(useGmServer())
const lookup = catalogLookupFor(ctx)


// ---------- 玩家 ----------
const player = shallowRef<PlayerDetail>()
const link = shallowRef<GmPlayerPassport>()
const gmCount = ref(0)
const error = ref('')
const version = ref(0)

const loadPlayer = async () => {
  error.value = ''
  try {
    const data = await getPlayer(serverRef.value, pid.value)
    player.value = data.player ? { ...data.player, overview: data.overview, logins: data.logins } : undefined
    link.value = data.passport || undefined
    gmCount.value = data.gmExecutions || 0
    if (!player.value) error.value = t('gmData.player.notFound')
  } catch (e) {
    error.value = getRequestErrorMessage(e)
  }
}
void loadPlayer()

const reloadAll = async () => {
  await Promise.all([ctx.refresh(), loadPlayer()])
  version.value++
}

const overview = computed(() => player.value?.overview)
const homeName = computed(() => (overview.value?.homeCharacterId ? lookup.name('character', overview.value.homeCharacterId) : ''))
const bust = computed(() => charaBust(ctx.game.value, overview.value?.homeCharacterId || ''))
const art = computed(() => idolCardArt(ctx.game.value, player.value?.avatarIdolCardId || ''))

// 资料名片（游戏里保存名片时上传的图片）作为玩家卡片的背景；默认名片没有图片，这时右侧显示出借记忆的卡面
const meishiImage = ref('')
const meishiPath = computed(() => overview.value?.meishiImagePath || '')
watch(
  () => [ctx.serverId.value, player.value?.pid || '', meishiPath.value] as const,
  async ([sid, pid, path]) => {
    meishiImage.value = ''
    if (!sid || !pid || !path) return
    const img = await getPlayerMeishiImage(sid, pid)
    if (sid === ctx.serverId.value && pid === player.value?.pid && path === meishiPath.value) meishiImage.value = imageDataUrl(img)
  },
  { immediate: true },
)

const expPct = computed(() => {
  const o = overview.value
  if (!o) return 0
  if (!o.nextLevelExp) return 100
  return Math.min(100, pct(o.levelExp, o.nextLevelExp))
})

// 封禁时状态里的文字
const banLabel = computed(() => {
  const until = player.value?.bannedUntil
  if (!until) return ''
  return isPermanentBan(until) ? t('gmData.players.bannedForever') : t('gmData.players.bannedUntil', { date: date(until) })
})
/** 玩家框架要的摘要。 */
const row = computed<GmPlayerRow | undefined>(() => {
  const p = player.value
  if (!p) return undefined
  return {
    pid: p.pid,
    name: p.name,
    displayId: p.displayId,
    account: p.account,
    avatar: idolCardAvatar(p.avatarIdolCardId),
    level: p.level,
    online: p.online,
    banned: !!p.bannedUntil,
    lastLoginAt: p.lastLoginAt,
    passport: link.value,
    raw: p,
  }
})
// 读不到 manifest 时整页显示原因
const pageError = computed(() => (ctx.liveLoaded.value && !ctx.manifest.value ? ctx.liveError.value || t('gm.shell.noManifestDesc') : error.value))

const wallet = computed(() => {
  const o = overview.value
  if (!o) return []
  const game = ctx.game.value
  return [
    {
      key: 'jewel',
      label: t('gmData.player.wallet.jewel'),
      value: `${num(o.jewelFree)} / ${num(o.jewelPaid + o.jewelWebStorePaid)}`,
      image: catalogImage(game, 'currency', { id: 'jewelFree' }),
      icon: '',
    },
    { key: 'money', label: t('gmData.player.wallet.money'), value: num(o.money), image: catalogImage(game, 'currency', { id: 'money' }), icon: '' },
    {
      key: 'ap',
      label: t('gmData.player.wallet.ap'),
      value: `${num(o.actionPoint)} / ${num(o.actionPointMax)}`,
      image: catalogImage(game, 'currency', { id: 'actionPoint' }),
      icon: '',
    },
    { key: 'fans', label: t('gmData.player.wallet.fans'), value: num(o.totalFanCount), image: '', icon: 'HOutline:UsersIcon' },
  ]
})

// ---------- 操作（框架负责对话框；分页里也经 providePlayerPage 的 run 调用） ----------
const layout = ref<InstanceType<typeof GmPlayerLayout>>()
const quick = ['gift.send', 'player.kick', 'archive.export']
const run = (operationId: string, initialParams: Record<string, unknown> = {}, summary: Record<string, string> = {}) =>
  layout.value?.run(operationId, initialParams, summary)
const openGift = () => run('gift.send')
const afterCommand = () => {
  void loadPlayer()
  version.value++
}

// ---------- 分页 ----------
interface PlayerTab {
  id: string
  title: string
  component: Component
  count?: number
}

const tabs = computed<PlayerTab[]>(() => {
  const list: PlayerTab[] = PLAYER_VIEWS.filter((v) => !v.mode || !!ctx.modes.value?.[v.mode]).map((v) => ({
    id: v.id,
    title: t(v.titleKey),
    component: v.component,
    count: player.value ? v.count?.(player.value) : undefined,
  }))
  list.push({ id: CLIENT_LOG_TAB, title: t('gmData.player.clientLogs'), component: clientLogView })
  list.push({ id: GM_LOG_TAB, title: t('gmData.player.gmLog'), component: gmLogView, count: gmCount.value })
  return list
})

// 只在本页面可见时跟随地址里的 ?tab=（缓存的实例不跟着别的页面变）
const wanted = ref(typeof route.query.tab === 'string' ? route.query.tab : '')
watch(
  () => [route.path, route.query.tab] as const,
  ([path, tab]) => {
    if (path === pagePath) wanted.value = typeof tab === 'string' ? tab : ''
  },
)
const current = computed(() => tabs.value.find((tab) => tab.id === wanted.value) || tabs.value[0])
const layoutTabs = computed<GmPlayerTab[]>(() => tabs.value.map((tab) => ({ key: tab.id, label: tab.title, count: tab.count })))

const goto = (tab: string) => {
  if (tab === current.value?.id) return
  void router.replace({ path: pagePath, query: { ...route.query, tab } })
}

providePlayerPage({
  pid,
  player,
  link,
  gmCount,
  version,
  run,
  openGift,
  goto,
  hasTab: (tab) => tabs.value.some((x) => x.id === tab),
  refresh: loadPlayer,
})
</script>

<style scoped lang="scss">
.gp-hero__avatar {
  flex: none;
  width: 76px;
  height: 76px;
  border-radius: 50%;
  overflow: hidden;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: var(--m-gSoft);
  border: 4px solid var(--el-bg-color);
  box-shadow: 0 0 0 3px var(--m-g);
}
.gp-hero__bust {
  flex: none;
  width: 170px;
  height: 170px;
  max-width: none;
  background: transparent;
}
.gp-hero__level {
  display: flex;
  align-items: center;
  gap: 10px;
  max-width: 420px;
}
.gp-hero__lv {
  flex: none;
  display: inline-flex;
  align-items: center;
  height: 26px;
  padding: 0 10px;
  border-radius: 999px;
  background: var(--m-gSoft);
  color: var(--m-gInk);
  font-size: 13px;
  font-weight: 600;
}
.gp-hero__bar {
  flex: 1;
  height: 8px;
  border-radius: 999px;
  background: var(--m-s2);
  overflow: hidden;
}
.gp-hero__bar span {
  display: block;
  height: 100%;
  border-radius: 999px;
  background: var(--m-g);
}
.gp-hero__exp {
  flex: none;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.gp-hero__wallet {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
}
.gp-hero__cur {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  padding: 10px 12px;
  border-radius: var(--app-radius);
  background: var(--el-fill-color-light);
}
.gp-hero__cur-img {
  flex: none;
  width: 36px;
  height: 36px;
  object-fit: contain;
  background: transparent;
}
.gp-hero__cur-icon {
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 36px;
  height: 36px;
  border-radius: 12px;
  background: var(--m-gSoft);
  color: var(--m-gInk);
}
.gp-hero__cur-icon svg {
  width: 20px;
  height: 20px;
}
.gp-hero__cur-text {
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.gp-hero__cur-label {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.gp-hero__cur-value {
  font-size: 14px;
  font-weight: 600;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
/* 出借记忆的卡面：玩家信息右侧的一栏，高度跟随左侧；卡片窄时不显示（头像已经是这张卡） */
.gp-hero__art {
  position: relative;
  flex: 0 0 32%;
  max-width: 320px;
  background: var(--m-gSoft);
}
@container (max-width: 760px) {
  .gp-hero__art {
    display: none;
  }
}
.gp-hero__art-img {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-position: 40% 30%;
}
.gp-hero__art-tag {
  position: absolute;
  right: 14px;
  bottom: 14px;
  padding: 4px 10px;
  border-radius: 999px;
  background: var(--el-bg-color);
  color: var(--el-text-color-primary);
  font-size: 12px;
  font-weight: 500;
}

@media (max-width: 760px) {
  .gp-hero__wallet {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .gp-hero__avatar {
    width: 56px;
    height: 56px;
  }
  .gp-hero__bust {
    width: 128px;
    height: 128px;
  }
}
</style>
