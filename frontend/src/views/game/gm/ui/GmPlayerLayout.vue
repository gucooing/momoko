<!-- 玩家详情页的框架（所有游戏共用）：返回「玩家」→ 玩家卡（头像、昵称、状态、ID、通行证、游戏给的要点与常用操作、「⋯」其余操作）
     → 分页标签（?tab=）→ 当前分页的内容（默认插槽，游戏自己渲染）。操作用共用的操作对话框，游戏给了自己界面的操作用它；
     执行完 emit done（页面重读玩家）。游戏可以换头像（avatar 插槽）、在卡里加要点（meta 插槽）与右侧内容（aside 插槽）。 -->
<template>
  <div class="gpd" :data-game="ctx.game.value || undefined">
    <div class="gpd__top">
      <RouterLink class="gpd__back" :to="{ path: `/game/gm/${encodeURIComponent(ctx.serverId.value)}`, query: { tab: 'players' } }">
        <component :is="menuStore.iconComponents['HOutline:ChevronLeftIcon']" class="gpd__back-icon" />
        {{ t('gm.playerPage.back') }}
      </RouterLink>
      <span v-if="ctx.server.value" class="gpd__server">{{ ctx.server.value.name }}</span>
      <span class="gpd__spacer" />
      <AppIconButton icon="HOutline:ArrowPathIcon" :label="t('gm.shell.refresh')" :box="32" @click="emit('refresh')" />
    </div>

    <EmptyState v-if="error && !player" icon="HOutline:UserIcon" :title="t('gm.playerPage.loadFailed')" :description="error">
      <template #action>
        <UButton color="neutral" variant="outline" @click="emit('refresh')">{{ t('gm.playerPage.retry') }}</UButton>
      </template>
    </EmptyState>
    <div v-else-if="!player" class="gpd__skeleton" aria-busy="true" />

    <template v-else>
      <section class="gpd__card">
        <div class="gpd__main">
          <div class="gpd__id">
            <slot name="avatar">
              <GmPlayerAvatar :src="player.avatar" :name="player.name" :size="80" />
            </slot>
            <div class="gpd__text">
              <div class="gpd__name-row">
                <h1 class="gpd__name">{{ player.name || t('gm.player.noName') }}</h1>
                <StatusPill :variant="status.variant" :label="status.label" :dot="!player.banned" />
              </div>
              <div class="gpd__meta">
                <span v-if="player.displayId" class="m-num">ID {{ player.displayId }}</span>
                <span v-if="player.account">{{ t('gm.playerPage.account', { account: player.account }) }}</span>
                <RouterLink v-if="player.passport" class="gpd__link" :to="passportUserPath(player.passport.passportUserId)">
                  <component :is="menuStore.iconComponents['HOutline:IdentificationIcon']" />
                  {{ t('gm.playerPage.passport', { name: player.passport.name || player.passport.username }) }}
                </RouterLink>
                <span v-else class="gpd__dim">{{ t('gm.playerPage.noPassport') }}</span>
                <slot name="meta" />
              </div>
            </div>
          </div>
          <slot name="facts" />
          <div class="gpd__actions">
            <template v-for="op in quickOps" :key="op.id">
              <UButton
                :color="op.id === primary ? 'primary' : 'neutral'"
                :variant="op.id === primary ? 'solid' : 'outline'"
                :disabled="(op.id === 'player.kick' && !player.online) || (op.id === 'player.unban' && !player.banned) || (op.id === 'player.ban' && player.banned)"
                @click="run(op.id)"
              >
                {{ ctx.commandTitle(op.id, op.title) }}
              </UButton>
            </template>
            <ActionMenu v-if="moreItems.length" :items="moreItems" :label="t('gm.playerPage.more')" @select="onMore" />
          </div>
        </div>
        <slot name="aside" />
      </section>

      <nav class="gpd__tabs" role="tablist" :aria-label="t('gm.playerPage.tabsLabel')">
        <RouterLink
          v-for="tab in tabs"
          :key="tab.key"
          :to="{ query: { ...route.query, tab: tab.key } }"
          replace
          role="tab"
          class="gpd__tab"
          :class="{ 'is-on': tab.key === current }"
          :aria-selected="tab.key === current"
        >
          {{ tab.label }}
          <span v-if="tab.count" class="gpd__count m-num">{{ tab.count }}</span>
        </RouterLink>
      </nav>

      <slot />
    </template>

    <GmOperationDialog v-model="opOpen" :operation="dialogOp" :targets="targets" :initial-params="initialParams" :summary="summary" @done="emit('done')" />
    <FormDialog v-model="viewOpen" :title="viewOp?.title" :width="640" :show-footer="false">
      <component :is="ctx.operationViews[viewOp.id]" v-if="viewOp" :players="targets" fixed-targets :reset-key="viewKey" @done="emit('done')" />
    </FormDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import type { ActionMenuItem } from '@/components/ui/ActionMenu.vue'
import type { OperationDef } from '@/games/mgp'
import { passportUserPath } from '@/views/game/passport/links'
import { useGmContext, type GmPlayerRow } from '../context'
import GmOperationDialog from '../operations/GmOperationDialog.vue'
import type { GmTargetRef } from '../operations/types'
import GmPlayerAvatar from './GmPlayerAvatar.vue'

export interface GmPlayerTab {
  key: string
  label: string
  count?: number
}

const props = withDefaults(
  defineProps<{
    /** 玩家（还没读到为空） */
    player?: GmPlayerRow
    /** 封禁时状态里显示的文字（例如封禁到什么时候；不给时为「封禁中」） */
    banLabel?: string
    error?: string
    tabs: GmPlayerTab[]
    current: string
    /** 卡上直接显示的操作（第一个为主按钮）；其余对单个玩家的操作在「⋯」里 */
    quick?: string[]
    /** 只在玩家详情里执行、也放进「⋯」的操作（例如存档备份与回档） */
    extra?: string[]
  }>(),
  { player: undefined, banLabel: '', error: '', quick: () => [], extra: () => [] },
)
const emit = defineEmits<{ refresh: []; done: [] }>()

const { t } = useI18n()
const route = useRoute()
const menuStore = useMenuStore()
const ctx = useGmContext()

const status = computed((): { variant: 'success' | 'error' | 'neutral'; label: string } => {
  const p = props.player
  if (p?.banned) return { variant: 'error', label: props.banLabel || t('gm.list.banned') }
  return p?.online ? { variant: 'success', label: t('gm.list.online') } : { variant: 'neutral', label: t('gm.list.offline') }
})

const playerOps = computed(() => ctx.operations.filter((op) => (op.target === 'player' || op.target === 'players') && !ctx.hiddenFromRun.includes(op.id)))
const quickOps = computed(() => props.quick.map((id) => ctx.operation(id)).filter((op): op is OperationDef => !!op))
const primary = computed(() => quickOps.value[0]?.id)
const moreItems = computed<ActionMenuItem[]>(() => [
  ...playerOps.value.filter((op) => !props.quick.includes(op.id)).map((op) => ({ key: op.id, label: ctx.commandTitle(op.id, op.title) })),
  ...props.extra
    .map((id) => ctx.operation(id))
    .filter((op): op is OperationDef => !!op)
    .map((op) => ({ key: op.id, label: ctx.commandTitle(op.id, op.title), danger: op.risk === 'danger' })),
])

const targets = computed<GmTargetRef[]>(() => (props.player ? [{ pid: props.player.pid, name: props.player.name, avatar: props.player.avatar }] : []))
const opOpen = ref(false)
const dialogOp = ref<OperationDef>()
const initialParams = ref<Record<string, unknown>>({})
const summary = ref<Record<string, string>>({})
const viewOpen = ref(false)
const viewOp = ref<OperationDef>()
const viewKey = ref(0)

/** 对这名玩家执行一个操作（params 为预填、不能改的参数，summary 写进 GM 记录）。页面里的分页也用它（defineExpose）。 */
const run = (id: string, params: Record<string, unknown> = {}, notes: Record<string, string> = {}) => {
  const op = ctx.operation(id)
  if (!op || !props.player) return
  if (ctx.operationViews[op.id]) {
    viewOp.value = op
    viewKey.value++
    viewOpen.value = true
    return
  }
  dialogOp.value = op
  initialParams.value = params
  summary.value = notes
  opOpen.value = true
}
const onMore = (key: string) => run(key)
defineExpose({ run })
</script>

<style scoped>
.gpd {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
}
.gpd__top {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.gpd__back {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-height: 36px;
  font-size: 0.8125rem;
  font-weight: 600;
  color: var(--el-text-color-secondary);
  text-decoration: none;
}
.gpd__back:hover {
  color: var(--el-text-color-primary);
}
.gpd__back-icon {
  width: 16px;
  height: 16px;
}
.gpd__server {
  font-size: 0.8125rem;
  color: var(--el-text-color-secondary);
}
.gpd__spacer {
  flex: 1;
}
.gpd__skeleton {
  min-height: 220px;
  border-radius: var(--app-radius-xl);
  background: var(--el-fill-color-light);
  opacity: 0.6;
}
.gpd__card {
  display: flex;
  gap: 20px;
  min-width: 0;
  padding: 20px;
  border-radius: var(--app-radius-xl);
  border: 1px solid var(--el-border-color-light);
  background: var(--el-bg-color);
  overflow: hidden;
}
.gpd__main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.gpd__id {
  display: flex;
  align-items: center;
  gap: 16px;
  min-width: 0;
}
.gpd__text {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.gpd__name-row {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.gpd__name {
  margin: 0;
  min-width: 0;
  font-family: var(--app-font-display);
  font-size: 1.5rem;
  font-weight: 700;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.gpd__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 14px;
  font-size: 0.8125rem;
  color: var(--el-text-color-secondary);
}
.gpd__link {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--m-link);
  text-decoration: none;
}
.gpd__link svg {
  width: 14px;
  height: 14px;
}
.gpd__dim {
  color: var(--el-text-color-secondary);
}
.gpd__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.gpd__tabs {
  display: flex;
  gap: 6px;
  overflow-x: auto;
  padding: 6px;
  border-radius: 999px;
  background: var(--el-bg-color);
  border: 1px solid var(--el-border-color-light);
  align-self: flex-start;
  max-width: 100%;
  scrollbar-width: none;
}
.gpd__tabs::-webkit-scrollbar {
  display: none;
}
.gpd__tab {
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 32px;
  padding: 0 14px;
  border-radius: 999px;
  color: var(--el-text-color-secondary);
  font-size: 13px;
  font-weight: 500;
  text-decoration: none;
  white-space: nowrap;
}
.gpd__tab:hover {
  color: var(--el-text-color-primary);
}
.gpd__tab.is-on {
  background: var(--m-g, var(--m-p));
  color: var(--m-gOn, var(--m-pOn));
}
.gpd__count {
  padding: 0 7px;
  border-radius: 999px;
  background: var(--el-fill-color);
  font-size: 11px;
}
.gpd__tab.is-on .gpd__count {
  background: color-mix(in srgb, currentColor 20%, transparent);
}
@media (width <= 768px) {
  .gpd__card {
    flex-direction: column;
    padding: 16px;
  }
}
</style>
