<!-- 设置 · 会话：全部会话按状态筛选、按标题搜；批量归档、取消归档、删除（在跑的跳过），每个会话的 Agent 进程占多少内存、跑了多久。 -->
<template>
  <section>

    <div class="ss__bar">
      <div class="ag-seg" role="group" :aria-label="t('agentSettings.sessions.filter')">
        <button v-for="f in FILTERS" :key="f" type="button" :aria-pressed="filter === f" @click="setFilter(f)">
          {{ t(`agentSettings.sessions.filters.${f}`) }} <span class="ag-muted">{{ counts[f] }}</span>
        </button>
      </div>
      <span class="ag-grow" />
      <input v-model="keyword" type="search" class="ag-input ss__search" :placeholder="t('agentSettings.sessions.search')" :aria-label="t('agentSettings.sessions.searchAria')" />
    </div>

    <div v-if="selected.size" class="ss__bulk" role="toolbar" :aria-label="t('agentSettings.sessions.bulk')">
      <span>{{ t('agentSettings.sessions.selected', { n: selected.size }) }}</span>
      <button type="button" class="ag-link" @click="bulkArchive">
        {{ allArchived ? t('agentSettings.sessions.unarchive') : t('agentSettings.sessions.archive') }}
      </button>
      <button type="button" class="ag-link ag-link--danger" @click="bulkDelete">{{ t('agentSettings.common.delete') }}</button>
      <button type="button" class="ag-link ag-link--plain" @click="selected.clear()">{{ t('agentSettings.sessions.clearSelection') }}</button>
    </div>

    <div class="ag-card">
      <div class="ss__head">
        <input type="checkbox" :checked="shown.length > 0 && shown.every((s) => selected.has(s.id))" :aria-label="t('agentSettings.sessions.selectAll')" @change="toggleAll" />
        <span class="ag-grow">{{ t('agentSettings.sessions.colSession') }}</span>
        <span class="ss__actions" />
      </div>
      <p v-if="!loaded" class="ag-empty ag-busy">{{ t('agentSettings.common.loading') }}</p>
      <p v-else-if="!shown.length" class="ag-empty">{{ t('agentSettings.sessions.empty') }}</p>
      <div v-for="s in shown" :key="s.id" class="ss__row">
        <input type="checkbox" :checked="selected.has(s.id)" :aria-label="t('agentSettings.sessions.selectOne', { title: s.title })" @change="toggle(s.id)" />
        <div class="ag-grow ss__main">
          <div class="ag-row__line">
            <template v-if="inPage">
              <span v-if="s.archived" class="ag-row__name ag-ellipsis">{{ s.title }}</span>
              <button v-else type="button" class="ag-row__name ag-ellipsis ss__open" @click="inPage.openThread(s.id)">{{ s.title }}</button>
            </template>
            <RouterLink v-else class="ag-row__name ag-ellipsis" :to="{ path: '/agent/workspace', query: { session: s.id, workspace: s.projectId || 'home' } }">{{ s.title }}</RouterLink>
            <span class="ag-tag" :class="stateOf(s).tone">{{ stateOf(s).text }}</span>
          </div>
          <div class="ag-muted ss__meta">{{ metaOf(s) }}</div>
        </div>
        <div class="ss__actions">
          <button type="button" class="ag-link" @click="archiveOne(s)">{{ s.archived ? t('agentSettings.sessions.unarchive') : t('agentSettings.sessions.archive') }}</button>
          <button type="button" class="ag-link ag-link--danger" @click="deleteOne(s)">{{ t('agentSettings.common.delete') }}</button>
        </div>
      </div>
    </div>
    <div v-if="archivedCount" class="ss__foot">
      <button type="button" class="ag-btn ag-btn--sm" @click="purge">{{ t('agentSettings.sessions.purge') }}</button>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Dialog } from '@/utils/dialog'
import { AgentRunStatus, type AgentThread } from '@/types/v1/agent'
import { formatTime } from '../../format'
import { useWorkspaceOpen } from '../../workspaceOpen'
import { useSessions } from './useSessions'

defineOptions({ name: 'SessionsSection' })

const FILTERS = ['all', 'running', 'waiting', 'idle', 'archived'] as const
type Filter = (typeof FILTERS)[number]

const { t } = useI18n()
/** 在工作区整页的设置弹窗里：点会话名在这个页面里打开（单独的设置页里是跳到工作区页面的链接；归档的工作区里不显示，不能点） */
const inPage = useWorkspaceOpen()
const { threads, loaded, archive, remove } = useSessions()

const filter = ref<Filter>('all')
const keyword = ref('')
const selected = reactive(new Set<string>())

const busy = (s: AgentThread) => s.status !== AgentRunStatus.AGENT_RUN_STATUS_IDLE && s.status !== AgentRunStatus.AGENT_RUN_STATUS_UNSPECIFIED
const waiting = (s: AgentThread) =>
  s.status === AgentRunStatus.AGENT_RUN_STATUS_WAITING || s.status === AgentRunStatus.AGENT_RUN_STATUS_ASKING
const kindOf = (s: AgentThread): Exclude<Filter, 'all'> => {
  if (s.archived) return 'archived'
  if (waiting(s)) return 'waiting'
  if (s.status === AgentRunStatus.AGENT_RUN_STATUS_RUNNING) return 'running'
  return 'idle'
}

const active = computed(() => threads.value.filter((s) => !s.archived))
const archivedCount = computed(() => threads.value.length - active.value.length)
const counts = computed(() => {
  const c: Record<Filter, number> = { all: active.value.length, running: 0, waiting: 0, idle: 0, archived: 0 }
  for (const s of threads.value) c[kindOf(s)]++
  return c
})
const shown = computed(() => {
  const k = keyword.value.trim().toLowerCase()
  return threads.value.filter(
    (s) => (filter.value === 'all' ? !s.archived : kindOf(s) === filter.value) && (!k || s.title.toLowerCase().includes(k)),
  )
})
const allArchived = computed(() => [...selected].every((id) => threads.value.find((s) => s.id === id)?.archived))

const setFilter = (f: Filter) => {
  filter.value = f
  selected.clear()
}

const toggle = (id: string) => (selected.has(id) ? selected.delete(id) : selected.add(id))
const toggleAll = () => {
  const all = shown.value.every((s) => selected.has(s.id))
  for (const s of shown.value) {
    if (all) selected.delete(s.id)
    else selected.add(s.id)
  }
}

const stateOf = (s: AgentThread) => {
  switch (kindOf(s)) {
    case 'running':
      return { text: t('agentSettings.sessions.filters.running'), tone: 'ag-tag--ok' }
    case 'waiting':
      return { text: t('agentSettings.sessions.filters.waiting'), tone: 'ag-tag--warn' }
    case 'archived':
      return { text: t('agentSettings.sessions.filters.archived'), tone: '' }
    default:
      return { text: t('agentSettings.sessions.filters.idle'), tone: '' }
  }
}

const metaOf = (s: AgentThread) =>
  [s.agentName, s.projectName || t('agentSettings.sessions.home'), formatTime(s.updateTime)].filter(Boolean).join(' · ')

const archiveIds = async (ids: string[], archived: boolean) => {
  const skipped = await archive(ids, archived)
  const n = ids.length - skipped.length
  if (!archived) feedback.success(t('agentSettings.sessions.unarchived', { n }))
  else if (skipped.length) feedback.warning(t('agentSettings.sessions.archivedSome', { n, m: skipped.length }))
  else feedback.success(t('agentSettings.sessions.archived', { n }))
  selected.clear()
}

const bulkArchive = () => archiveIds([...selected], !allArchived.value)

const archiveOne = async (s: AgentThread) => {
  if (!s.archived && busy(s)) {
    feedback.warning(t('agentSettings.sessions.stillRunning'))
    return
  }
  await archiveIds([s.id], !s.archived)
}

const confirmDelete = (ids: string[], title: string, content: string) => {
  Dialog.confirm({
    title,
    content,
    confirmText: t('agentSettings.common.delete'),
    onConfirm: async () => {
      const skipped = await remove(ids)
      selected.clear()
      if (skipped.length) feedback.warning(t('agentSettings.sessions.deletedSome', { n: ids.length - skipped.length, m: skipped.length }))
      else feedback.success(t('agentSettings.sessions.deleted', { n: ids.length }))
    },
  })
}

const deleteOne = (s: AgentThread) =>
  confirmDelete([s.id], t('agentSettings.sessions.deleteTitle'), t('agentSettings.sessions.deleteContent', { title: s.title }))

const bulkDelete = () =>
  confirmDelete([...selected], t('agentSettings.sessions.deleteManyTitle', { n: selected.size }), t('agentSettings.sessions.deleteManyContent'))

const purge = () => {
  const ids = threads.value.filter((s) => s.archived).map((s) => s.id)
  confirmDelete(ids, t('agentSettings.sessions.purgeTitle', { n: ids.length }), t('agentSettings.sessions.purgeContent'))
}
</script>

<style scoped lang="scss">
.ss__bar {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: 16px;
}

.ss__search {
  width: 220px;
}

.ss__bulk {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: 10px;
  padding: 6px 12px;
  border-radius: 10px;
  background: var(--m-pSoft);
}

.ss__head,
.ss__row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 14px;
}

.ss__head {
  font-size: 12px;
  color: var(--m-ink2);
  border-bottom: 1px solid var(--m-line);
}

.ss__row + .ss__row {
  border-top: 1px solid var(--m-line);
}

.ss__main {
  min-width: 0;
}

.ss__open {
  padding: 0;
  border: 0;
  font: inherit;
  color: inherit;
  text-align: left;
  cursor: pointer;
  background: none;

  &:hover {
    text-decoration: underline;
  }
}

.ss__meta {
  font-size: 12px;
}

.ss__actions {
  display: flex;
  flex: none;
  justify-content: flex-end;
  width: 120px;
}

.ss__foot {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: 12px;
}
</style>
