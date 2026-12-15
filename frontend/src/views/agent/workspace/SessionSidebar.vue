<!-- 左边栏：顶上收起和 Agent / IDE 切换；新建、搜索；会话按工作区分组（主目录也是一组，能折叠，组上能同步、在这里新建）；
     每个会话的「更多」：置顶、重命名、复刻（Agent 能复刻时）、归档；最底下是设置。 -->
<template>
  <aside class="sb">
    <div class="sb__top">
      <button type="button" class="ag-icon-btn" :title="t('agentWorkspace.sidebar.collapse')" :aria-label="t('agentWorkspace.sidebar.collapse')" @click="emit('collapse')">
        <UIcon name="i-lucide-panel-left-close" />
      </button>
      <RouterLink v-if="standalone" to="/" class="ag-logo" :title="t('agentWorkspace.header.backToPanel')" :aria-label="t('agentWorkspace.header.backToPanel')">M</RouterLink>
      <span class="ag-grow" />
      <ViewSwitch :view="view" @set="(v) => emit('setView', v)" />
    </div>

    <nav class="sb__nav">
      <button type="button" class="sb__nav-item" @click="emit('new', current)">
        <UIcon name="i-lucide-plus" />{{ t('agentWorkspace.sidebar.new') }}
      </button>
      <button v-if="!searching" type="button" class="sb__nav-item" @click="searching = true">
        <UIcon name="i-lucide-search" />{{ t('agentWorkspace.sidebar.search') }}
      </button>
      <div v-else class="sb__search">
        <UIcon name="i-lucide-search" />
        <input
          v-model="keyword"
          v-focus
          class="sb__search-input"
          type="search"
          :placeholder="t('agentWorkspace.sidebar.search')"
          :aria-label="t('agentWorkspace.sidebar.search')"
          @keydown.esc="closeSearch"
          @blur="!keyword && closeSearch()"
        />
      </div>
    </nav>

    <div class="sb__list">
      <section v-for="g in shown" :key="g.id" class="sb__group">
        <div class="sb__group-head">
          <button type="button" class="sb__group-name" :aria-expanded="!collapsed.has(g.id)" @click="toggleGroup(g.id)">
            <span class="ag-ellipsis">{{ g.project?.name ?? t('agentWorkspace.header.home') }}</span>
            <UIcon :name="collapsed.has(g.id) ? 'i-lucide-chevron-right' : 'i-lucide-chevron-down'" />
          </button>
          <span class="ag-grow" />
          <button
            type="button"
            class="ag-icon-btn sb__group-act"
            :class="{ 'is-busy': syncing === g.id }"
            :disabled="syncing !== null"
            :title="t('agentWorkspace.sidebar.sync')"
            :aria-label="t('agentWorkspace.sidebar.sync')"
            @click="emit('sync', g.id)"
          >
            <UIcon name="i-lucide-refresh-cw" :class="{ 'ag-busy': syncing === g.id }" />
          </button>
          <button type="button" class="ag-icon-btn sb__group-act" :title="t('agentWorkspace.sidebar.newHere')" :aria-label="t('agentWorkspace.sidebar.newHere')" @click="emit('new', g.id)">
            <UIcon name="i-lucide-plus" />
          </button>
        </div>
        <template v-if="!collapsed.has(g.id) || keyword">
          <div
            v-for="s in g.threads"
            :key="s.id"
            class="sb__row"
            :class="{ 'is-on': s.id === selectedId }"
            :aria-current="s.id === selectedId ? 'true' : undefined"
            role="button"
            tabindex="0"
            @click="emit('select', s.id)"
            @keydown.enter="emit('select', s.id)"
          >
            <UIcon v-if="s.pinned" name="i-lucide-pin" class="sb__pin" />
            <input
              v-if="renaming === s.id"
              v-model="renameText"
              v-focus
              class="ag-input sb__rename"
              :aria-label="t('agentWorkspace.sidebar.renameAria')"
              @click.stop
              @keydown.enter="finishRename(s)"
              @keydown.esc="renaming = ''"
              @blur="finishRename(s)"
            />
            <span v-else class="sb__title ag-ellipsis">{{ s.title }}</span>
            <span v-if="stateOf(s)" class="sb__dot" :class="stateOf(s)?.tone" :title="stateOf(s)?.text" />
            <div class="sb__more">
              <button type="button" class="ag-icon-btn" :aria-label="t('agentWorkspace.sidebar.more', { title: s.title })" @click.stop="menuFor = menuFor === s.id ? '' : s.id">
                <UIcon name="i-lucide-ellipsis" />
              </button>
              <div v-if="menuFor === s.id" class="ag-pop__menu sb__menu" role="menu" @click.stop>
                <button type="button" role="menuitem" class="ag-pop__item" @click="pin(s)">
                  {{ s.pinned ? t('agentWorkspace.sidebar.unpin') : t('agentWorkspace.sidebar.pin') }}
                </button>
                <button type="button" role="menuitem" class="ag-pop__item" @click="startRename(s)">{{ t('agentWorkspace.sidebar.rename') }}</button>
                <button v-if="canFork(s)" type="button" role="menuitem" class="ag-pop__item" @click="fork(s)">{{ t('agentWorkspace.sidebar.fork') }}</button>
                <button type="button" role="menuitem" class="ag-pop__item is-danger" @click="archive(s)">{{ t('agentWorkspace.sidebar.archive') }}</button>
              </div>
            </div>
          </div>
        </template>
      </section>
      <p v-if="keyword && !shown.length" class="ag-hint sb__empty">{{ t('agentWorkspace.sidebar.noMatch') }}</p>
    </div>

    <footer class="sb__foot">
      <button type="button" class="sb__nav-item" @click="openSettings()">
        <UIcon name="i-lucide-settings" />{{ t('agentWorkspace.sidebar.settings') }}
      </button>
    </footer>
  </aside>
</template>

<script setup lang="ts">
import { computed, reactive, ref, type Directive } from 'vue'
import { useI18n } from 'vue-i18n'
import { useEventListener } from '@vueuse/core'
import { AgentRunStatus, type AgentThread } from '@/types/v1/agent'
import type { AgentChoice } from '@/types/v1/agent_setting'
import { useOpenSettings, useThreadActions, type ThreadGroup, type WorkspaceView } from './useWorkspace'
import ViewSwitch from './ViewSwitch.vue'

defineOptions({ name: 'SessionSidebar' })

const props = defineProps<{
  groups: ThreadGroup[]
  /** 选中的工作区（新建开在这里） */
  current: string
  selectedId: string
  /** 正在同步的那一组；没在同步为 null */
  syncing: string | null
  view: WorkspaceView
  standalone: boolean
  agentOf: (id: string) => AgentChoice | undefined
}>()
const emit = defineEmits<{
  select: [id: string]
  new: [projectId: string]
  sync: [projectId: string]
  archived: [id: string]
  setView: [view: WorkspaceView]
  collapse: []
}>()

const { t } = useI18n()
const openSettings = useOpenSettings()
const actions = useThreadActions()
const vFocus: Directive<HTMLInputElement> = { mounted: (el) => el.focus() }

const searching = ref(false)
const keyword = ref('')
const collapsed = reactive(new Set<string>())
const menuFor = ref('')
const renaming = ref('')
const renameText = ref('')

// 「更多」菜单：点别处就关（按钮和菜单自己的点击不往外传）
useEventListener(document, 'click', () => (menuFor.value = ''))

const closeSearch = () => {
  searching.value = false
  keyword.value = ''
}

// 搜索时只留标题对得上的会话（和有这些会话的组）
const shown = computed(() => {
  const k = keyword.value.trim().toLowerCase()
  if (!k) return props.groups
  return props.groups
    .map((g) => ({ ...g, threads: g.threads.filter((s) => s.title.toLowerCase().includes(k)) }))
    .filter((g) => g.threads.length)
})

const toggleGroup = (id: string) => {
  if (collapsed.has(id)) collapsed.delete(id)
  else collapsed.add(id)
}

const stateOf = (s: AgentThread) => {
  switch (s.status) {
    case AgentRunStatus.AGENT_RUN_STATUS_WAITING:
      return { text: t('agentWorkspace.sidebar.status.waiting'), tone: 'is-warn' }
    case AgentRunStatus.AGENT_RUN_STATUS_ASKING:
      return { text: t('agentWorkspace.sidebar.status.asking'), tone: 'is-warn' }
    case AgentRunStatus.AGENT_RUN_STATUS_RUNNING:
      return { text: t('agentWorkspace.sidebar.status.running'), tone: 'is-run' }
    default:
      return null
  }
}

const canFork = (s: AgentThread) => !!props.agentOf(s.agentId)?.capabilities?.fork

const pin = async (s: AgentThread) => {
  menuFor.value = ''
  await actions.pin(s.id, !s.pinned)
}

const startRename = (s: AgentThread) => {
  menuFor.value = ''
  renaming.value = s.id
  renameText.value = s.title
}

const finishRename = async (s: AgentThread) => {
  if (renaming.value !== s.id) return
  renaming.value = ''
  const title = renameText.value.trim()
  if (title && title !== s.title) await actions.rename(s.id, title)
}

const fork = async (s: AgentThread) => {
  menuFor.value = ''
  const forked = await actions.fork(s.id)
  feedback.success(t('agentWorkspace.fork.done'))
  emit('select', forked.id)
}

const archive = async (s: AgentThread) => {
  menuFor.value = ''
  const skipped = await actions.archive(s.id)
  if (skipped.length) {
    feedback.warning(t('agentWorkspace.sidebar.stillRunning'))
    return
  }
  feedback.success(t('agentWorkspace.sidebar.archived', { title: s.title }))
  emit('archived', s.id)
}
</script>

<style scoped lang="scss">
.sb {
  display: flex;
  flex: none;
  flex-direction: column;
  width: 264px;
  border-right: 1px solid var(--m-line);
  background: var(--m-s);
}

.sb__top {
  display: flex;
  flex: none;
  align-items: center;
  gap: 6px;
  height: 46px;
  padding: 0 10px;
}

.sb__nav {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 4px 8px 10px;
}

.sb__nav-item,
.sb__search {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  height: 34px;
  padding: 0 10px;
  border: 0;
  border-radius: 9px;
  font-size: 13.5px;
  text-align: left;
  color: var(--m-ink);
  background: none;
}

.sb__nav-item {
  cursor: pointer;

  &:hover {
    background: var(--m-s2);
  }
}

.sb__search {
  background: var(--m-s2);
}

.sb__search-input {
  flex: 1;
  min-width: 0;
  border: 0;
  font: inherit;
  color: var(--m-ink);
  background: none;
  outline: none;
}

.sb__list {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 0 8px 12px;
}

.sb__group {
  margin-top: 10px;
}

.sb__group-head {
  display: flex;
  align-items: center;
  gap: 2px;
  height: 30px;
  padding: 0 2px 0 10px;

  &:not(:hover) .sb__group-act:not(.is-busy) {
    visibility: hidden;
  }
}

.sb__group-name {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
  padding: 0;
  border: 0;
  font-size: 12.5px;
  color: var(--m-ink2);
  cursor: pointer;
  background: none;
}

.sb__group-act {
  width: 24px;
  height: 24px;
}

.sb__row {
  position: relative;
  display: flex;
  align-items: center;
  gap: 6px;
  min-height: 34px;
  padding: 0 4px 0 10px;
  border-radius: 9px;
  cursor: pointer;

  &:hover,
  &.is-on {
    background: var(--m-s2);
  }

  &:not(:hover):not(.is-on) .sb__more > .ag-icon-btn {
    visibility: hidden;
  }
}

.sb__pin {
  flex: none;
  font-size: 12px;
  color: var(--m-ink2);
}

.sb__title {
  flex: 1;
  min-width: 0;
  font-size: 13.5px;
}

.sb__rename {
  flex: 1;
  height: 28px;
}

.sb__dot {
  flex: none;
  width: 7px;
  height: 7px;
  border-radius: 50%;

  &.is-run {
    background: var(--m-p);
    animation: ag-pulse 1.2s ease-in-out infinite;
  }

  &.is-warn {
    background: var(--m-warn);
  }
}

.sb__more {
  position: relative;
  flex: none;
}

.sb__menu {
  top: calc(100% + 4px);
  right: 0;
  bottom: auto;
  left: auto;
}

.sb__empty {
  padding: 12px 10px;
}

.sb__foot {
  flex: none;
  padding: 8px;
  border-top: 1px solid var(--m-line);
}
</style>
