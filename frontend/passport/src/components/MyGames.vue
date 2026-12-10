<!-- 我的游戏：我现在能用的服务器，按游戏分组，每台服务器一行；卡片头图与图标是第一台服务器上传的应用背景与应用图标（没有上传时空白）。
     进过游戏的显示游戏里的号，没进过的提示用客户端登录后自动建号；礼物箱提醒按需（逐台）向游戏服务端取摘要。 -->
<template>
  <div class="mg" :class="{ 'mg--compact': compact }">
    <article v-for="g in groups" :key="g.game" class="mg__card pp-card" :data-game="g.game">
      <div class="mg__band" aria-hidden="true">
        <ServerBackground :src="g.server?.appBackground" class="mg__band-img" />
      </div>
      <div class="mg__body">
        <div class="mg__head">
          <span class="mg__mark"><ServerIcon :src="g.server?.appIcon" :size="compact ? 32 : 36" /></span>
          <span class="mg__title">
            <span class="mg__name">{{ g.name }}</span>
            <span class="pp-hint">{{ t('home.games.servers', { n: g.items.length }) }}</span>
          </span>
        </div>
        <div class="mg__rows">
          <component
            :is="x.ban ? 'div' : RouterLink"
            v-for="x in g.items"
            :key="x.server?.id"
            :to="x.ban ? undefined : `/games/${x.server?.id}`"
            class="mg__row"
            :class="{ 'is-banned': !!x.ban }"
          >
            <LinkAvatar :game="x.server?.game || ''" :asset="x.account?.avatarAsset" :name="x.account?.nickname || x.server?.name" :size="32" />
            <span class="mg__who">
              <span class="mg__server">
                {{ x.server?.name }}
                <span v-if="x.access === 'invite'" class="pp-tag pp-tag--g">{{ t('home.games.invited') }}</span>
              </span>
              <span class="pp-hint mg__line">{{ x.ban ? banText(x.ban) : who(x) }}</span>
            </span>
            <PPill v-if="x.ban" tone="bad">{{ t('game.ban.banned') }}</PPill>
            <template v-else>
              <span v-if="badge(x)" class="pp-tag pp-tag--g">{{ badge(x) }}</span>
              <PPill v-else-if="stateTone(x)" :tone="stateTone(x)">{{ t(`home.games.state.${x.server?.state}`) }}</PPill>
              <ChevronRightIcon class="mg__chev" aria-hidden="true" />
            </template>
          </component>
        </div>
        <div v-if="!compact && hints(g).length" class="mg__hints">
          <span v-for="h in hints(g)" :key="h" class="pp-tag pp-tag--g">{{ h }}</span>
        </div>
      </div>
    </article>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import { ChevronRightIcon } from '@heroicons/vue/24/outline'
import ServerBackground from '@/components/game/ServerBackground.vue'
import ServerIcon from '@/components/game/ServerIcon.vue'
import LinkAvatar from '@passport/components/LinkAvatar.vue'
import PPill from '@passport/components/PPill.vue'
import { banText } from '@passport/utils/ban'
import * as api from '@passport/api/passport'
import * as gk from '@passport/api/gakumas'
import type { GameServerBrief } from '@/types/v1/game_common'
import type { PassportGame } from '@/types/v1/passport'

const props = defineProps<{ games: PassportGame[]; compact?: boolean }>()

const { t } = useI18n()

interface Brief {
  unreceived: number
  expiring: number
}
const briefs = reactive<Record<string, Brief>>({})

interface Group {
  game: string
  name: string
  server?: GameServerBrief
  items: PassportGame[]
}

const groups = computed(() => {
  const map = new Map<string, Group>()
  for (const x of props.games) {
    const key = x.server?.game || ''
    let g = map.get(key)
    if (!g) {
      g = { game: key, name: x.server?.gameName || key, server: x.server, items: [] }
      map.set(key, g)
    }
    g.items.push(x)
  }
  return [...map.values()]
})

const spaced = (id: string) => id.replace(/(\d{3})(?=\d)/g, '$1 ')

const who = (x: PassportGame) => {
  const a = x.account
  if (!a) return t('home.games.noAccount')
  const parts = [a.nickname || a.account]
  if (a.level) parts.push(t('home.games.level', { n: a.level }))
  if (a.displayId) parts.push(`ID ${spaced(a.displayId)}`)
  return parts.filter(Boolean).join(' · ')
}

const badge = (x: PassportGame) => {
  const b = briefs[x.server?.id || '']
  return b && b.unreceived > 0 ? t('home.games.gifts', { n: b.unreceived }) : ''
}

type Tone = 'warn' | 'bad' | 'off'
const stateTone = (x: PassportGame): Tone | undefined => {
  switch (x.server?.state) {
    case 'maintenance':
      return 'warn'
    case 'unreachable':
    case 'stopped':
      return 'bad'
    default:
      return undefined
  }
}

const hints = (g: { items: PassportGame[] }) => {
  const out: string[] = []
  for (const x of g.items) {
    const b = briefs[x.server?.id || '']
    if (b && b.expiring > 0) out.push(t('home.games.expiring', { server: x.server?.name || '', n: b.expiring }))
  }
  return out
}

// 首页卡片的礼物箱摘要：进过游戏的服务器每台一次请求，最多 8 台，逐台进行。
let loadedFor = ''
watch(
  () => props.games.map((x) => x.server?.id).join(','),
  async (key) => {
    if (!key || key === loadedFor) return
    loadedFor = key
    for (const x of props.games.filter((g) => g.account).slice(0, 8)) {
      const id = x.server?.id
      if (!id || briefs[id]) continue
      try {
        // 刷新游戏里的号的摘要；礼物提醒来自游戏模块的玩家概览
        await api.getGameBrief(id)
        if (x.server?.game !== 'gakumas') continue
        const gifts = (await gk.getMyPlayer(id)).overview?.gifts
        briefs[id] = { unreceived: gifts?.unreceived ?? 0, expiring: gifts?.expiring ?? 0 }
      } catch {
        // 服务器暂时连不上：不显示提醒
      }
    }
  },
  { immediate: true },
)
</script>

<style scoped>
.mg {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(320px, 100%), 1fr));
  gap: 14px;
}
.mg__card {
  overflow: hidden;
  display: flex;
  flex-direction: column;
}
.mg__band {
  position: relative;
  height: 96px;
  background: var(--m-gSoft, var(--m-pSoft));
  overflow: hidden;
}
.mg__band-img {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
  object-position: 50% 30%;
}
.mg__body {
  padding: 0 14px 16px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.mg__head {
  display: flex;
  align-items: flex-end;
  gap: 12px;
  margin-top: -16px;
  position: relative;
}
.mg__mark {
  display: inline-flex;
  padding: 6px;
  border-radius: 14px;
  background: var(--m-s);
  border: 1px solid var(--m-line);
  transform: rotate(-4deg);
  box-shadow: 3px 3px 0 var(--m-g, var(--m-p));
}
.mg__title {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.mg__name {
  font-size: 14px;
  font-weight: 600;
}
.mg__rows > * + * {
  border-top: 1px solid var(--m-line);
}
.mg__rows {
  border-top: 1px solid var(--m-line);
}
.mg__row.is-banned {
  cursor: default;
}
.mg__row {
  display: flex;
  align-items: center;
  gap: 12px;
  min-height: 50px;
  padding: 0 4px;
  color: var(--m-ink);
  text-decoration: none;
}
.mg__row:hover {
  background: var(--m-s2);
}
.mg__who {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.mg__server {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  font-weight: 600;
}
.mg__line {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.mg__chev {
  width: 18px;
  height: 18px;
  color: var(--m-ink2);
  flex: none;
}
.mg__hints {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.mg--compact {
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
}
.mg--compact .mg__band {
  height: 72px;
}
@media (max-width: 768px) {
  .mg {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
