<!-- 学マス · 玩家：共用的玩家列表（GmPlayerList），加上学マス 自己的钻石列、活跃趋势、导出 CSV（按当前筛选逐页读取，每页 200）
     与发礼物（勾选的玩家；没勾选时在礼物框里自己选）。 -->
<template>
  <div ref="rootEl" class="game-skin">
    <GmPlayerList :extra-columns="extraColumns" :level-title="t('gmData.players.colLevel')" :batch="PLAYER_LIST_BATCH">
      <template #actions="{ selected, filter, keyword }">
        <UButton color="neutral" variant="outline" icon="i-lucide-chart-line" @click="openTrend">{{ t('gmData.home.activeTrend') }}</UButton>
        <UButton color="neutral" variant="outline" icon="i-lucide-download" :loading="exporting" @click="exportCsv(filter, keyword)">
          {{ exporting ? t('gmData.players.exporting', { n: exported }) : t('gmData.players.export') }}
        </UButton>
        <UButton v-if="ctx.operation('gift.send')" color="primary" icon="i-lucide-gift" @click="openGift(selected)">{{ t('gmData.players.sendGift') }}</UButton>
      </template>
      <template #cell-jewel="{ row }">
        <span class="gpj">
          <GameImage v-if="jewelImage" :src="jewelImage" class="gpj__img" width="22" height="22" />
          <span class="gpj__free m-num">{{ num(raw(row).jewelFree) }}</span>
          <span class="gpj__paid m-num">/ {{ num(raw(row).jewelPaid) }}</span>
        </span>
      </template>
    </GmPlayerList>

    <GiftDialog v-model="giftOpen" :players="giftPlayers" />
    <TrendDialog v-model="trendOpen" field="active" :report="dash" :loading="dashLoading" :color="chartColor" />
  </div>
</template>

<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import dayjs from 'dayjs'
import { listPlayers } from '@/api/gakumas'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import type { Dashboard, Player } from '@/games/gakumas/types'
import type { GmPlayerPassport } from '@/types/v1/game_gm'
import { getRequestErrorMessage } from '@/utils/request'
import type { GmPlayerRow } from '../../../context'
import { downloadCsv, useGmFormat } from '../../../format'
import type { GmTargetRef } from '../../../operations/types'
import GmPlayerList from '../../../ui/GmPlayerList.vue'
import TrendDialog from '../../components/TrendDialog.vue'
import { useGakumasContext } from '../../context'
import { fetchDashboard, useGameChartColor } from '../../dashboard'
import { PLAYER_LIST_BATCH } from '../../operations'
import GiftDialog from '../../player/GiftDialog.vue'
import { catalogImage, isPermanentBan } from '../../player/shared/game'

defineOptions({ name: 'GmPlayersTab' })

const { t } = useI18n()
const ctx = useGakumasContext()
const { num } = useGmFormat()

const raw = (row: GmPlayerRow) => row.raw as Player
const extraColumns = computed<DataTableColumn[]>(() => [{ key: 'jewel', title: t('gmData.players.colJewel'), width: 170 }])
const jewelImage = computed(() => catalogImage(ctx.game.value, 'currency', { id: 'jewelFree' }))

// ---------- 发礼物 ----------
const giftOpen = ref(false)
const giftPlayers = ref<GmTargetRef[]>([])
const openGift = (list: GmPlayerRow[]) => {
  giftPlayers.value = list.map((p) => ({ pid: p.pid, name: p.name, avatar: p.avatar }))
  giftOpen.value = true
}

// ---------- 活跃趋势（dashboard 近 14 天，和工作台共用一份数据；点开时才读） ----------
const rootEl = ref<HTMLElement>()
const chartColor = useGameChartColor(rootEl)
const trendOpen = ref(false)
const dash = shallowRef<Dashboard>()
const dashLoading = ref(false)
const openTrend = () => {
  trendOpen.value = true
  if (dash.value || dashLoading.value) return
  dashLoading.value = true
  fetchDashboard(ctx.serverId.value)
    .then((r) => (dash.value = r))
    .catch(() => undefined)
    .finally(() => (dashLoading.value = false))
}

// ---------- 导出 CSV（按当前筛选与搜索） ----------
const exporting = ref(false)
const exported = ref(0)
const exportCsv = async (filter: string, keyword: string) => {
  if (exporting.value) return
  exporting.value = true
  exported.value = 0
  const all: Player[] = []
  const passports = new Map<string, GmPlayerPassport>()
  try {
    let cursor = ''
    const seen = new Set<string>()
    do {
      const data = await listPlayers({ serverId: ctx.serverId.value, q: keyword, filter, cursor, limit: 200 })
      all.push(...data.items)
      for (const l of data.passports) passports.set(l.pid, l)
      exported.value = all.length
      seen.add(cursor)
      cursor = data.nextCursor || ''
    } while (cursor && !seen.has(cursor))
    const fmt = (ms: number) => (ms ? dayjs(ms).format('YYYY-MM-DD HH:mm:ss') : '')
    downloadCsv(
      `players-${ctx.server.value?.name || 'server'}-${filter}-${dayjs().format('YYYYMMDD-HHmm')}.csv`,
      [
        'User ID',
        t('gmData.players.csv.account'),
        t('gmData.players.csv.name'),
        t('gmData.players.csv.level'),
        t('gmData.players.csv.jewelFree'),
        t('gmData.players.csv.jewelPaid'),
        t('gmData.players.csv.passport'),
        t('gmData.players.csv.created'),
        t('gmData.players.csv.lastLogin'),
        t('gmData.players.csv.online'),
        t('gmData.players.csv.platform'),
        t('gmData.players.csv.device'),
        t('gmData.players.csv.addr'),
        t('gmData.players.csv.bannedUntil'),
        t('gmData.players.csv.banReason'),
      ],
      all.map((x) => [
        x.displayId,
        x.account,
        x.name,
        x.level,
        x.jewelFree,
        x.jewelPaid,
        passports.get(x.pid)?.username || '',
        fmt(x.createdAt),
        fmt(x.lastLoginAt),
        x.online ? 1 : 0,
        x.platform,
        x.device,
        x.remoteAddr,
        x.bannedUntil ? (isPermanentBan(x.bannedUntil) ? 'permanent' : fmt(x.bannedUntil)) : '',
        x.banReason,
      ]),
    )
  } catch (e) {
    feedback.error(getRequestErrorMessage(e))
  } finally {
    exporting.value = false
  }
}
</script>

<style scoped>
.gpj {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.gpj__img {
  width: 22px;
  height: 22px;
}
.gpj__free {
  font-weight: 600;
}
.gpj__paid {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
</style>
