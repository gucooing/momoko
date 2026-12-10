<!-- GM 运营的外壳：/game/gm/:serverId。页头是服务器切换与刷新；下面先看服务器状态（GmServerGate），
     能用时才渲染这台服务器所属游戏的 GM 模块，连不上时不加载游戏模块、不发游戏请求。没有带服务器时回到上次打开的那台（记在本机），它已经不在或打不开时进入第一台。 -->
<template>
  <div class="gm" :data-game="gm.server.value?.game || undefined">
    <template v-if="serverId">
      <div class="gm__head">
        <GameServerPicker :model-value="serverId" :selected="gm.server.value" :search="searchServers" @select="switchServer">
          <template #trigger="{ open }">
            <button type="button" class="gm__switch" :aria-expanded="open" :aria-label="t('gm.shell.switchServer')">
              <ServerIcon :src="gm.server.value?.appIcon" :size="32" aria-hidden="true" />
              <span class="gm__switch-text">
                <span class="gm__switch-name">{{ gm.server.value?.name || '…' }}</span>
                <span class="gm__switch-sub">{{ subline }}</span>
              </span>
              <component :is="menuStore.iconComponents['HOutline:ChevronUpDownIcon']" class="gm__switch-icon" />
            </button>
          </template>
        </GameServerPicker>
        <span class="gm__spacer" />
        <AppIconButton icon="HOutline:ArrowPathIcon" :label="t('gm.shell.refresh')" :box="32" @click="gm.refresh()" />
      </div>
      <GmServerGate>
        <component :is="gameModule" :key="serverId" />
      </GmServerGate>
    </template>
    <EmptyState
      v-else-if="resolved"
      icon="HOutline:PuzzlePieceIcon"
      :title="t('gm.shell.noServerTitle')"
      :description="t('gm.shell.noServerDesc')"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, ref, watch, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { getGmContext, searchGmServers } from '@/api/gameGm'
import ServerIcon from '@/components/game/ServerIcon.vue'
import GameServerPicker from '@/views/game/components/GameServerPicker.vue'
import type { GameServerBrief } from '@/types/v1/game_common'
import GmServerGate from './GmServerGate.vue'
import { lastGmServer, provideGmServer, rememberGmServer } from './server'

defineOptions({ name: 'GameGmView' })

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const menuStore = useMenuStore()

const serverId = computed(() => (typeof route.params.serverId === 'string' ? route.params.serverId : ''))
const serverRef = ref('')
watch(serverId, (id) => {
  if (id) serverRef.value = id
}, { immediate: true })

const gm = provideGmServer(serverRef)
watch(serverRef, () => void gm.refresh(), { immediate: true })

// 每款游戏一个 GM 模块，按需加载：只下载当前服务器所属游戏的代码（打包时各归各的功能区块）
const GAME_MODULES: Record<string, Component> = {
  gakumas: defineAsyncComponent(() => import('./gakumas/GakumasGm.vue')),
  azurpromilia: defineAsyncComponent(() => import('./azurpromilia/AzurGm.vue')),
  overfield: defineAsyncComponent(() => import('./overfield/OverfieldGm.vue')),
}
const gameModule = computed(() => GAME_MODULES[gm.server.value?.game || ''] || GAME_MODULES.gakumas)

const searchServers = async (q: string) => (await searchGmServers({ q, limit: 20 })).data

// 没有带服务器：回到上次打开的那台；它已经不在或打不开时忘掉它，进入第一台
const resolved = ref(false)
const lastOpenable = async (id: string) => {
  if (!id) return false
  try {
    await getGmContext(id)
    return true
  } catch {
    rememberGmServer('')
    return false
  }
}
const resolveDefault = async () => {
  if (serverId.value) return
  try {
    const last = lastGmServer()
    const target = (await lastOpenable(last)) ? last : (await searchServers('')).items?.[0]?.id
    if (target && !serverId.value) await router.replace({ path: `/game/gm/${encodeURIComponent(target)}`, query: route.query })
  } finally {
    resolved.value = true
  }
}
watch(
  () => route.path,
  (path) => {
    if (path === '/game/gm') void resolveDefault()
  },
  { immediate: true },
)

const switchServer = (s: GameServerBrief | undefined) => {
  if (!s || s.id === serverId.value) return
  void router.push({ path: `/game/gm/${encodeURIComponent(s.id)}`, query: { tab: route.query.tab } })
}

// 模式 · 在线人数 · MGP 状态（都来自后端定时探测的结果）
const subline = computed(() => {
  const s = gm.server.value
  if (!s) return ''
  const parts = [t(`game.server.mode.${s.mode}`)]
  if (s.mgpOk && s.online >= 0) parts.push(t('game.server.online', { n: s.online }))
  parts.push(s.mgpOk ? t('gm.shell.mgpOk') : s.state === 'unknown' ? t('gm.shell.mgpUnknown') : t('gm.shell.mgpDown'))
  return parts.join(' · ')
})
</script>

<style scoped lang="scss">
.gm {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
}
.gm__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
}
.gm__spacer {
  flex: 1;
}
.gm__switch {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 40px;
  padding: 6px 14px 6px 6px;
  border-radius: 999px;
  border: 1.5px solid var(--m-gLine, var(--el-border-color-light));
  background: var(--m-gSoft, var(--el-fill-color-light));
  color: var(--el-text-color-primary);
  font: inherit;
  cursor: pointer;
  max-width: 100%;
}
.gm__switch-text {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  min-width: 0;
}
.gm__switch-name {
  font-size: 13px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 60vw;
}
.gm__switch-sub {
  font-size: 12px;
  font-weight: 600;
  color: var(--m-gInk, var(--el-text-color-secondary));
}
.gm__switch-icon {
  width: 16px;
  height: 16px;
  color: var(--m-gInk, var(--el-text-color-secondary));
}
</style>
