<!-- 玩家列表（所有游戏的「玩家」标签共用）：标题与人数 → 筛选（GmGame.playerFilters，带人数）与搜索 → 表格（可多选；玩家、等级、
     游戏自己的列、通行证、状态、查看与「⋯」单人操作）/ 手机卡片 → 翻页 → 勾选后的批量条（batch 里的操作，其余带着勾选的玩家去
     「操作与日志」）。数据来自 GmGame.listPlayers；操作用共用的操作对话框，游戏给了自己界面的操作（如学マス 的发礼物）用它。
     游戏可以加列（extraColumns + cell-<key> 插槽，行里的 raw 是游戏自己的玩家条目）与标题右边的按钮（actions 插槽）。 -->
<template>
  <div class="gpl">
    <PageHeader>
      <template #title>{{ t('gm.list.title') }}</template>
      <template #description>
        <span class="m-num">{{ t('gm.list.countAll', { n: num(counts?.all ?? total) }) }}</span>
        <template v-if="counts?.online != null">
          ·
          <span class="gpl__online m-num">{{ t('gm.list.countOnline', { n: num(counts.online) }) }}</span>
        </template>
        ·
        <span class="m-num">{{ t('gm.list.countPassport', { n: num(ctx.passportPlayers.value) }) }}</span>
      </template>
      <template #actions>
        <slot name="actions" :selected="selectedRows" :filter="filter" :keyword="keyword.trim()" />
      </template>
    </PageHeader>

    <ListToolbar
      v-model:status="filter"
      v-model:keyword="keyword"
      :chips="chips"
      :chips-label="t('gm.list.filterLabel')"
      :placeholder="t('gm.list.search')"
      @search="reload"
    />
    <div v-if="error" class="gpl__error">{{ error }}</div>

    <DataTable
      v-if="!menuStore.isMobile"
      v-model="selected"
      :columns="columns"
      :rows="(rows as unknown as Record<string, unknown>[])"
      row-key="pid"
      selectable
      :loading="loading"
      :empty-text="keyword || filter !== allFilter ? t('gm.list.noMatch') : t('gm.list.empty')"
      @row-click="(row) => view(r(row))"
    >
      <template #cell-player="{ row }">
        <span class="gpl__who">
          <GmPlayerAvatar :src="r(row).avatar" :name="r(row).name" :size="40" :online="r(row).online" />
          <span class="gpl__who-text">
            <span class="gpl__name">{{ r(row).name || t('gm.player.noName') }}</span>
            <span class="gpl__dim m-num">{{ idLine(r(row)) }}</span>
          </span>
        </span>
      </template>
      <template #cell-level="{ row }">
        <span class="gpl__strong m-num">{{ r(row).level }}</span>
      </template>
      <template v-for="col in extraColumns" :key="col.key" #[`cell-${col.key}`]="{ row }">
        <slot :name="`cell-${col.key}`" :row="r(row)" />
      </template>
      <template #cell-last="{ row }">
        <span class="gpl__stack">
          <span class="m-num">{{ r(row).lastLoginAt ? ago(r(row).lastLoginAt) : t('gm.list.neverLogin') }}</span>
          <span v-if="r(row).lastLoginNote" class="gpl__dim">{{ r(row).lastLoginNote }}</span>
        </span>
      </template>
      <template #cell-passport="{ row }">
        <RouterLink v-if="r(row).passport" class="gpl__pp" :to="passportUserPath(r(row).passport!.passportUserId)" @click.stop>
          <component :is="menuStore.iconComponents['HOutline:IdentificationIcon']" class="gpl__pp-icon" />
          {{ r(row).passport!.name || r(row).passport!.username }}
        </RouterLink>
        <span v-else class="gpl__dim">{{ t('gm.list.noPassport') }}</span>
      </template>
      <template #cell-status="{ row }">
        <StatusPill :variant="statusOf(r(row)).variant" :label="statusOf(r(row)).label" :dot="!r(row).passport?.ban" />
      </template>
      <template #cell-op="{ row }">
        <div class="gpl__acts" @click.stop>
          <AppIconButton icon="HOutline:EyeIcon" :label="t('gm.list.view', { name: r(row).name })" :box="30" :size="16" @click="view(r(row))" />
          <ActionMenu v-if="rowMenu.length" :items="rowMenu" :label="t('gm.list.more', { name: r(row).name })" @select="(key) => runOn(key, [r(row)])" />
        </div>
      </template>
    </DataTable>

    <template v-else>
      <EmptyState v-if="!loading && !rows.length" icon="HOutline:UsersIcon" :title="keyword || filter !== allFilter ? t('gm.list.noMatch') : t('gm.list.empty')" />
      <div v-else class="gpl__cards">
        <button v-for="pl in rows" :key="pl.pid" type="button" class="gpl__card" @click="view(pl)">
          <GmPlayerAvatar :src="pl.avatar" :name="pl.name" :size="40" :online="pl.online" />
          <span class="gpl__who-text">
            <span class="gpl__name">{{ pl.name || t('gm.player.noName') }}</span>
            <span class="gpl__dim m-num">{{ idLine(pl) }} · Lv {{ pl.level }}</span>
          </span>
          <StatusPill :variant="statusOf(pl).variant" :label="statusOf(pl).label" :dot="!pl.passport?.ban" />
        </button>
      </div>
    </template>

    <CursorPager
      :page="pages.page.value"
      :total="pages.total.value"
      :has-prev="pages.hasPrev.value"
      :has-next="pages.hasNext.value"
      :loading="loading"
      @prev="pages.prev()"
      @next="pages.next()"
    />

    <Transition name="gpl-bar">
      <div v-if="selected.length" class="gpl__bar" role="toolbar" :aria-label="t('gm.list.selected', { n: selected.length })">
        <span class="gpl__bar-n m-num">{{ t('gm.list.selected', { n: selected.length }) }}</span>
        <UButton v-for="op in batchOps" :key="op.id" size="sm" color="neutral" variant="soft" @click="runOn(op.id, selectedRows)">
          {{ ctx.commandTitle(op.id, op.title) }}
        </UButton>
        <UButton size="sm" trailing-icon="i-lucide-arrow-right" @click="toOperations(selectedRows)">{{ t('gm.list.toRun') }}</UButton>
        <UButton size="sm" color="neutral" variant="ghost" @click="selected = []">{{ t('gm.list.clear') }}</UButton>
      </div>
    </Transition>

    <GmOperationDialog v-model="opOpen" :operation="dialogOp" :targets="opTargets" @done="afterRun" />
    <FormDialog v-model="viewOpen" :title="viewOp?.title" :width="640" :show-footer="false">
      <component :is="ctx.operationViews[viewOp.id]" v-if="viewOp" :players="opTargets" fixed-targets :reset-key="viewKey" @done="afterRun" />
    </FormDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import type { ActionMenuItem } from '@/components/ui/ActionMenu.vue'
import type { ToolbarChip } from '@/components/ui/ListToolbar.vue'
import type { OperationDef } from '@/games/mgp'
import { passportUserPath } from '@/views/game/passport/links'
import { useGmContext, type GmPlayerRow } from '../context'
import { gmPlayerPath } from '../links'
import GmOperationDialog from '../operations/GmOperationDialog.vue'
import type { GmTargetRef } from '../operations/types'
import CursorPager from './CursorPager.vue'
import GmPlayerAvatar from './GmPlayerAvatar.vue'
import { useCursorPages } from './cursorPages'
import { useGmFormat } from '../format'

const props = withDefaults(
  defineProps<{
    /** 游戏自己的列（放在等级后面；内容用 cell-<key> 插槽） */
    extraColumns?: DataTableColumn[]
    /** 等级列的标题（游戏自己的叫法，例如学マス 的制作人等级） */
    levelTitle?: string
    /** 勾选后批量条里直接执行的操作 */
    batch?: string[]
  }>(),
  { extraColumns: () => [], levelTitle: '', batch: () => [] },
)

const PAGE_SIZE = 20

const { t } = useI18n()
const router = useRouter()
const menuStore = useMenuStore()
const ctx = useGmContext()

const num = (v: number) => new Intl.NumberFormat().format(v)
const { ago } = useGmFormat()
const r = (row: Record<string, unknown>) => row as unknown as GmPlayerRow
const idLine = (p: GmPlayerRow) => [p.displayId && `ID ${p.displayId}`, p.account].filter(Boolean).join(' · ')

const allFilter = ctx.playerFilters[0] || 'all'
const filter = ref(allFilter)
// 从工作台「找玩家」带 ?q= 过来：用它当搜索词
const route = useRoute()
const queryQ = () => (typeof route.query.q === 'string' ? route.query.q : '')
const keyword = ref(queryQ())
const counts = ref<Record<string, number>>()
const pages = useCursorPages<GmPlayerRow>(async (cursor) => {
  const page = await ctx.listPlayers(keyword.value.trim(), filter.value, cursor, PAGE_SIZE)
  counts.value = page.counts
  return page
})
const rows = computed(() => pages.items.value)
const total = computed(() => pages.total.value)
const loading = computed(() => pages.loading.value)
const error = computed(() => pages.error.value)
const reload = () => pages.reset()
watch(filter, () => void reload())
watch(queryQ, (q) => {
  if (!q || q === keyword.value) return
  keyword.value = q
  void reload()
})
void reload()
defineExpose({ reload })

const chips = computed<ToolbarChip<string>[]>(() =>
  ctx.playerFilters.map((f) => ({ label: t(`gmData.players.filter.${f}`), value: f, count: counts.value?.[f] ?? null })),
)

const columns = computed<DataTableColumn[]>(() => [
  { key: 'player', title: t('gm.list.player'), minWidth: 240 },
  { key: 'level', title: props.levelTitle || t('gm.list.level'), width: 110 },
  ...props.extraColumns,
  { key: 'last', title: t('gm.list.lastLogin'), width: 160 },
  { key: 'passport', title: t('gm.list.passport'), width: 150 },
  { key: 'status', title: t('gm.list.status'), width: 130 },
  { key: 'op', title: t('gm.list.actions'), width: 100 },
])

const statusOf = (p: GmPlayerRow): { variant: 'success' | 'error' | 'neutral'; label: string } =>
  p.passport?.ban ? { variant: 'error', label: t('gm.list.banned') } : p.online ? { variant: 'success', label: t('gm.list.online') } : { variant: 'neutral', label: t('gm.list.offline') }

// ---------- 勾选与操作 ----------
const selected = ref<string[]>([])
const known = new Map<string, GmPlayerRow>()
watch(rows, (list) => list.forEach((p) => known.set(p.pid, p)), { immediate: true })
const selectedRows = computed(() => selected.value.map((pid) => known.get(pid)).filter((p): p is GmPlayerRow => !!p))
const target = (p: GmPlayerRow): GmTargetRef => ({ pid: p.pid, name: p.name, avatar: p.avatar })

const playerOps = computed(() => ctx.operations.filter((op) => (op.target === 'player' || op.target === 'players') && !ctx.hiddenFromRun.includes(op.id)))
const batchOps = computed(() => props.batch.map((id) => ctx.operation(id)).filter((op): op is OperationDef => !!op))
const rowMenu = computed<ActionMenuItem[]>(() => playerOps.value.map((op) => ({ key: op.id, label: ctx.commandTitle(op.id, op.title) })))

const opOpen = ref(false)
const dialogOp = ref<OperationDef>()
const viewOpen = ref(false)
const viewOp = ref<OperationDef>()
const viewKey = ref(0)
const opTargets = ref<GmTargetRef[]>([])
const runOn = (id: string, list: GmPlayerRow[]) => {
  const op = ctx.operation(id)
  if (!op || !list.length) return
  if (op.target === 'player' && list.length > 1) {
    toOperations(list)
    return
  }
  opTargets.value = list.map(target)
  if (ctx.operationViews[op.id]) {
    viewOp.value = op
    viewKey.value++
    viewOpen.value = true
  } else {
    dialogOp.value = op
    opOpen.value = true
  }
}
const afterRun = () => void pages.load()

/** 带着勾选的玩家去「操作与日志 · 执行操作」（昵称与头像放在 history.state 里，不用再查）。 */
const toOperations = (list: GmPlayerRow[]) =>
  void router.push({ query: { tab: 'operations', pid: list.map((p) => p.pid).join(',') }, state: { players: list.map((p) => ({ pid: p.pid, name: p.name, avatar: p.avatar })) } })

const view = (p: GmPlayerRow) => void router.push(gmPlayerPath(ctx.game.value, ctx.serverId.value, p.pid))

</script>

<style scoped>
.gpl {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
  padding-bottom: 64px;
}
.gpl__online {
  color: var(--m-ok);
}
.gpl__error {
  font-size: 13px;
  color: var(--m-bad);
}
.gpl__who {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}
.gpl__who-text {
  display: flex;
  flex-direction: column;
  min-width: 0;
  flex: 1;
  text-align: left;
}
.gpl__name {
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.gpl__strong {
  font-weight: 600;
}
.gpl__dim {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.gpl__pp {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  max-width: 100%;
  color: var(--m-pInk);
  text-decoration: none;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.gpl__pp-icon {
  flex: none;
  width: 14px;
  height: 14px;
}
.gpl__stack {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.gpl__acts {
  display: flex;
  align-items: center;
  gap: 4px;
}
.gpl__cards {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.gpl__card {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  padding: 12px;
  border-radius: var(--app-radius-lg);
  border: 1px solid var(--el-border-color-light);
  background: var(--el-bg-color);
  color: inherit;
  font: inherit;
  cursor: pointer;
}
.gpl__bar {
  position: sticky;
  bottom: 16px;
  align-self: center;
  z-index: 5;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  max-width: 100%;
  padding: 8px 10px 8px 16px;
  border-radius: 999px;
  background: var(--m-ink);
  color: var(--m-s);
  box-shadow: var(--el-box-shadow);
}
.gpl__bar-n {
  margin-right: 6px;
  font-size: 13px;
  font-weight: 600;
}
.gpl-bar-enter-active,
.gpl-bar-leave-active {
  transition:
    opacity 0.15s,
    transform 0.15s;
}
.gpl-bar-enter-from,
.gpl-bar-leave-to {
  opacity: 0;
  transform: translateY(8px);
}
</style>
