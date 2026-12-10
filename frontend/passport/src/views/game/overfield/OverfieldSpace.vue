<!-- 开放空间 的游戏空间：?tab=overview|limits|orders|self 切换页内标签，切到哪个就新建哪个、重新读数据。
     概览是我的号的资料与封禁情况；限制是禁言、加好友、上排行的限制（含已过期的）；订单是我的付费订单；自助服务是管理员开放的操作。
     物品名称取自游戏服务器，随这个页面创建与销毁。 -->
<template>
  <div class="of">
    <nav class="of__tabs pp-scroll-x" :aria-label="t('game.of.tabs.overview')">
      <button
        v-for="k in TABS"
        :key="k"
        type="button"
        class="of__tab"
        :class="{ 'is-on': tab === k }"
        :aria-current="tab === k ? 'page' : undefined"
        @click="setTab(k)"
      >
        {{ t(`game.of.tabs.${k}`) }}
        <span v-if="k === 'limits' && activeLimits" class="pp-num of__tab-n">{{ activeLimits }}</span>
      </button>
    </nav>

    <template v-if="tab === 'overview'">
      <section class="pp-card of__card">
        <div class="of__head">
          <span class="of__av">{{ (player.name || player.account || '?').slice(0, 1) }}</span>
          <span class="of__head-text">
            <span class="of__name">{{ player.name || t('game.noName') }}</span>
            <span class="pp-hint pp-num">{{ player.name ? t('game.of.playerId', { id: player.pid }) : t('game.of.noCharacter') }}</span>
          </span>
          <span class="pp-tag" :class="{ 'pp-tag--g': player.online }">{{ player.online ? t('game.of.online') : t('game.of.offline') }}</span>
        </div>
        <dl class="of__facts">
          <div v-for="f in facts" :key="f.key" class="of__fact">
            <dt class="pp-hint">{{ f.label }}</dt>
            <dd class="pp-num">{{ f.value }}</dd>
          </div>
        </dl>
        <p v-if="overview?.sign" class="of__sign">{{ overview.sign }}</p>
        <p v-if="!overview" class="pp-hint">{{ t('game.of.noData') }}</p>
      </section>
    </template>

    <template v-else-if="tab === 'limits'">
      <p class="pp-hint of__line">{{ t('game.of.limits.hint') }}</p>
      <section v-if="limits.length" class="of__limits">
        <div v-for="l in limits" :key="l.key" class="pp-card of__limit">
          <span class="of__limit-name">{{ l.name }}</span>
          <span class="pp-tag" :class="{ 'pp-tag--p': l.active }">{{ l.active ? t('game.of.limits.active') : t('game.of.limits.expired') }}</span>
          <span class="pp-hint pp-num">{{ l.until }}</span>
          <span v-if="l.reason" class="pp-hint">{{ l.reason }}</span>
        </div>
      </section>
      <PEmpty v-else class="pp-card" :title="t('game.of.limits.none')" />
    </template>

    <OverfieldOrders v-else-if="tab === 'orders'" :server-id="serverId" :item-names="itemNames" />
    <OverfieldSelf v-else :server-id="serverId" :server-name="serverName" :nickname="player.name" :item-names="itemNames" />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import PEmpty from '@passport/components/PEmpty.vue'
import * as of from '@passport/api/overfield'
import { fmtNum, fmtTime } from '@passport/utils/format'
import { createItemNames } from '@/games/overfield/items'
import type { PlayerDetail } from '@/types/v1/overfield/types'
import { FORBID_TYPES } from './limits'
import OverfieldOrders from './OverfieldOrders.vue'
import OverfieldSelf from './OverfieldSelf.vue'

const TABS = ['overview', 'limits', 'orders', 'self'] as const
type Tab = (typeof TABS)[number]

const props = defineProps<{ serverId: string; serverName: string; detail: PlayerDetail }>()
const { t } = useI18n()
const route = useRoute()
const router = useRouter()

const tab = computed<Tab>(() => ((TABS as readonly string[]).includes(String(route.query.tab)) ? (route.query.tab as Tab) : 'overview'))
const setTab = (k: Tab) => void router.replace({ query: { tab: k } })

// 物品名称：这台服务器的物品，随页面创建
const itemNames = createItemNames((q, ids, limit) => of.listItems(props.serverId, q, ids, limit))

const player = computed(() => props.detail.player!)
const overview = computed(() => props.detail.overview)

const facts = computed(() => {
  const p = player.value
  const o = overview.value
  const out = [
    { key: 'level', label: t('game.of.level'), value: p.level ? String(p.level) : '—' },
    { key: 'world', label: t('game.of.worldLevel'), value: p.worldLevel ? String(p.worldLevel) : '—' },
    { key: 'account', label: t('game.of.account'), value: p.account || '—' },
    { key: 'created', label: t('game.of.created'), value: p.createdAt ? fmtTime(p.createdAt) : '—' },
    { key: 'login', label: t('game.of.lastLogin'), value: p.lastLoginAt ? fmtTime(p.lastLoginAt) : '—' },
  ]
  if (o) {
    out.push(
      { key: 'exp', label: t('game.of.exp'), value: fmtNum(o.exp) },
      { key: 'likes', label: t('game.of.gardenLikes'), value: fmtNum(o.gardenLikes) },
    )
    if (o.birthday) out.push({ key: 'birthday', label: t('game.of.birthday'), value: o.birthday })
  }
  return out
})

const limitName = (type: number) => (FORBID_TYPES[type] ? t(`game.of.limits.types.${FORBID_TYPES[type]}`) : t('game.of.limits.types.other', { n: type }))
const limits = computed(() =>
  (props.detail.forbiddens || []).map((f, i) => ({
    key: `${f.type}:${i}`,
    name: limitName(f.type),
    active: f.active,
    until: f.until ? t('game.of.limits.until', { time: fmtTime(f.until) }) : t('game.of.limits.forever'),
    reason: f.reason,
  })),
)
const activeLimits = computed(() => limits.value.filter((l) => l.active).length)
</script>

<style scoped>
.of {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.of__tabs {
  display: flex;
  gap: 4px;
  border-bottom: 1px solid var(--m-line);
}
.of__tab {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 8px 12px;
  border: 0;
  border-bottom: 2px solid transparent;
  background: transparent;
  color: var(--m-ink2);
  font: inherit;
  white-space: nowrap;
  cursor: pointer;
}
.of__tab.is-on {
  border-bottom-color: var(--m-p);
  color: var(--m-ink);
  font-weight: 600;
}
.of__tab-n {
  font-size: 12px;
  color: var(--m-pInk);
}
.of__card {
  padding: 20px;
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.of__head {
  display: flex;
  align-items: center;
  gap: 12px;
}
.of__av {
  width: 48px;
  height: 48px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  background: var(--m-pSoft);
  color: var(--m-pInk);
  font-family: var(--app-font-display);
  font-size: 20px;
  font-weight: 600;
  flex: none;
}
.of__head-text {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.of__name {
  font-family: var(--app-font-display);
  font-size: 18px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.of__ban {
  margin: 0;
}
.of__facts {
  margin: 0;
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(160px, 1fr));
  gap: 12px;
  padding: 14px;
  border-radius: var(--app-radius-lg, 16px);
  background: var(--m-s2);
}
.of__fact {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.of__fact dd {
  margin: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.of__sign {
  margin: 0;
  color: var(--m-ink2);
  white-space: pre-wrap;
  word-break: break-word;
}
.of__line {
  margin: 0;
}
.of__limits {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(240px, 1fr));
  gap: 12px;
}
.of__limit {
  padding: 14px 16px;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
}
.of__limit-name {
  font-weight: 600;
}
</style>
