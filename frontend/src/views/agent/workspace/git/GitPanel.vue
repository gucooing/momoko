<!-- Git 面板：分支和同步（获取、拉取、推送），三个视图：更改（进行中的操作、提交、冲突/暂存/改动的文件和它们的 diff）、
     历史（往下翻、点开看改了哪些文件）、储藏。不在仓库里时能建一个。 -->
<template>
  <div class="gp">
    <p v-if="!git.status.value" class="ag-hint ag-busy gp__pad">{{ t('agentWorkspace.common.loading') }}</p>
    <div v-else-if="git.status.value.notRepo" class="gp__pad">
      <p class="ag-hint">{{ t('agentWorkspace.git.notRepo') }}</p>
      <button type="button" class="ag-btn ag-btn--sm" @click="git.init()">{{ t('agentWorkspace.git.init') }}</button>
    </div>
    <template v-else>
      <div class="gp__head">
        <div ref="branchRef" class="gp__pop">
          <button type="button" class="ag-btn ag-btn--sm ag-mono" :aria-expanded="branchOpen" @click="openBranches">
            <UIcon name="i-lucide-git-branch" />{{ s.branch || t('agentWorkspace.git.detached', { hash: s.head.slice(0, 7) }) }}
          </button>
          <div v-if="branchOpen" class="gp__menu" role="dialog" :aria-label="t('agentWorkspace.git.switchBranch')">
            <button
              v-for="b in git.refs.value?.branches ?? []"
              :key="b.name"
              type="button"
              class="gp__item ag-mono"
              :disabled="b.current || b.inWorktree"
              :title="b.inWorktree ? t('agentWorkspace.git.inWorktree', { name: b.name }) : ''"
              @click="checkout(b.name)"
            >
              {{ b.name }}<span class="ag-muted">{{ b.current ? t('agentWorkspace.git.current') : b.inWorktree ? t('agentWorkspace.git.worktree') : '' }}</span>
            </button>
            <div class="gp__new">
              <input v-model="newBranch" class="ag-input ag-mono" :placeholder="t('agentWorkspace.git.newBranch')" @keydown.enter="createBranch" />
              <button type="button" class="ag-btn ag-btn--sm" @click="createBranch">{{ t('agentWorkspace.git.create') }}</button>
            </div>
          </div>
        </div>
        <span v-if="s.upstream" class="ag-muted ag-mono gp__sync">↑{{ s.ahead }} ↓{{ s.behind }}</span>
        <span class="ag-grow" />
        <button type="button" class="ag-icon-btn" :title="t('agentWorkspace.git.fetch')" :aria-label="t('agentWorkspace.git.fetch')" :disabled="!!git.busy.value" @click="sync(AgentGitSyncAction.AGENT_GIT_SYNC_ACTION_FETCH)">
          <UIcon name="i-lucide-refresh-cw" :class="{ 'ag-busy': git.busy.value === 'sync' }" />
        </button>
        <button type="button" class="ag-icon-btn" :title="t('agentWorkspace.git.pull')" :aria-label="t('agentWorkspace.git.pull')" :disabled="!!git.busy.value" @click="sync(AgentGitSyncAction.AGENT_GIT_SYNC_ACTION_PULL)">
          <UIcon name="i-lucide-arrow-down" />
        </button>
        <button type="button" class="ag-icon-btn" :title="t('agentWorkspace.git.push')" :aria-label="t('agentWorkspace.git.push')" :disabled="!!git.busy.value" @click="sync(AgentGitSyncAction.AGENT_GIT_SYNC_ACTION_PUSH)">
          <UIcon name="i-lucide-arrow-up" />
        </button>
      </div>

      <div class="ag-seg gp__tabs" role="tablist">
        <button v-for="v in VIEWS" :key="v" type="button" role="tab" :aria-pressed="view === v" @click="setView(v)">{{ t(`agentWorkspace.git.views.${v}`) }}</button>
      </div>

      <!-- 更改 -->
      <div v-if="view === 'changes'" class="gp__body">
        <div v-if="s.operation" class="ag-note ag-note--warn">
          <span class="ag-grow">{{ t(`agentWorkspace.git.operations.${s.operation}`) }}{{ s.operationTotal ? ` ${s.operationStep}/${s.operationTotal}` : '' }}</span>
          <button type="button" class="ag-link" @click="git.operation(AgentGitOperationAction.AGENT_GIT_OPERATION_ACTION_CONTINUE)">{{ t('agentWorkspace.git.continue') }}</button>
          <button type="button" class="ag-link ag-link--danger" @click="git.operation(AgentGitOperationAction.AGENT_GIT_OPERATION_ACTION_ABORT)">{{ t('agentWorkspace.git.abort') }}</button>
        </div>

        <div class="gp__commit">
          <textarea :value="git.message.value" class="ag-textarea" rows="3" :placeholder="git.busy.value === 'message' ? t('agentWorkspace.git.writing') : t('agentWorkspace.git.messagePlaceholder', { branch: s.branch })" :aria-label="t('agentWorkspace.git.message')" @input="git.setMessage(($event.target as HTMLTextAreaElement).value)" @keydown.ctrl.enter="commit" />
          <div class="gp__commit-bar">
            <button v-if="root.threadId" type="button" class="ag-link" :disabled="!!git.busy.value" :title="t('agentWorkspace.git.writeMessage')" @click="writeMessage">
              <UIcon name="i-lucide-sparkles" :class="{ 'ag-busy': git.busy.value === 'message' }" />{{ t('agentWorkspace.git.agentWrite') }}
            </button>
            <label class="gp__amend"><input v-model="amend" type="checkbox" />{{ t('agentWorkspace.git.amend') }}</label>
            <span class="ag-grow" />
            <button type="button" class="ag-btn ag-btn--primary ag-btn--sm" :disabled="!!git.busy.value" @click="commit">{{ t('agentWorkspace.git.commit') }}</button>
          </div>
        </div>

        <template v-for="sec in sections" :key="sec.key">
          <div v-if="sec.files.length" class="gp__sec">
            <div class="gp__sec-head">
              <span>{{ t(`agentWorkspace.git.sections.${sec.key}`) }} · {{ sec.files.length }}</span>
              <span class="ag-grow" />
              <button v-if="sec.key === 'unstaged'" type="button" class="ag-link" @click="git.files(AgentGitFilesAction.AGENT_GIT_FILES_ACTION_STAGE, [], true)">{{ t('agentWorkspace.git.stageAll') }}</button>
              <button v-if="sec.key === 'staged'" type="button" class="ag-link" @click="git.files(AgentGitFilesAction.AGENT_GIT_FILES_ACTION_UNSTAGE, [], true)">{{ t('agentWorkspace.git.unstageAll') }}</button>
            </div>
            <div v-for="f in sec.files" :key="sec.key + f.path" class="gp__file" :class="{ 'is-on': open?.path === f.path && open.source === sec.source }">
              <button type="button" class="gp__fname ag-ellipsis ag-mono" @click="openDiff(f.path, f.origPath, sec.source)">{{ f.path }}</button>
              <span class="ag-mono gp__stat"><span class="gp__add">+{{ f.added }}</span> <span class="gp__del">−{{ f.deleted }}</span></span>
              <template v-if="sec.key === 'conflicted'">
                <button type="button" class="ag-link" @click="git.files(AgentGitFilesAction.AGENT_GIT_FILES_ACTION_OURS, [f.path])">{{ t('agentWorkspace.git.ours') }}</button>
                <button type="button" class="ag-link" @click="git.files(AgentGitFilesAction.AGENT_GIT_FILES_ACTION_THEIRS, [f.path])">{{ t('agentWorkspace.git.theirs') }}</button>
                <button type="button" class="ag-link" @click="git.files(AgentGitFilesAction.AGENT_GIT_FILES_ACTION_RESOLVE, [f.path])">{{ t('agentWorkspace.git.resolved') }}</button>
              </template>
              <template v-else-if="sec.key === 'staged'">
                <button type="button" class="ag-link" @click="git.files(AgentGitFilesAction.AGENT_GIT_FILES_ACTION_UNSTAGE, [f.path])">{{ t('agentWorkspace.git.unstage') }}</button>
              </template>
              <template v-else>
                <button type="button" class="ag-link" @click="git.files(AgentGitFilesAction.AGENT_GIT_FILES_ACTION_STAGE, [f.path])">{{ t('agentWorkspace.git.stage') }}</button>
                <button type="button" class="ag-link ag-link--danger" @click="discard(f.path)">{{ t('agentWorkspace.git.discard') }}</button>
              </template>
            </div>
          </div>
        </template>
        <p v-if="!s.staged.length && !s.unstaged.length && !s.conflicted.length" class="ag-hint gp__pad">{{ t('agentWorkspace.git.clean') }}</p>
        <DiffView v-if="open" :diff="openDiffData" />
      </div>

      <!-- 历史 -->
      <div v-else-if="view === 'history'" class="gp__body">
        <div v-for="c in git.log.value" :key="c.hash" class="gp__log">
          <button type="button" class="gp__log-head" @click="openCommit(c.hash)">
            <span class="ag-mono ag-muted">{{ c.shortHash }}</span>
            <span class="ag-ellipsis">{{ c.subject }}</span>
          </button>
          <div class="ag-muted gp__log-meta">{{ c.author }} · {{ formatTime(c.date) }}<span v-for="r in c.refs" :key="r" class="ag-tag ag-mono">{{ r }}</span></div>
          <div v-if="detail?.commit?.hash === c.hash" class="gp__detail">
            <p v-if="detail.body" class="gp__body-text">{{ detail.body }}</p>
            <div v-for="f in detail.files" :key="f.path" class="ag-mono gp__dfile">{{ f.path }} <span class="gp__add">+{{ f.added }}</span> <span class="gp__del">−{{ f.deleted }}</span></div>
          </div>
        </div>
        <button v-if="git.logMore.value" type="button" class="ag-link" @click="git.loadLog(false)">{{ t('agentWorkspace.git.more') }}</button>
        <p v-if="!git.log.value.length" class="ag-hint gp__pad">{{ t('agentWorkspace.git.noCommits') }}</p>
      </div>

      <!-- 储藏 -->
      <div v-else class="gp__body">
        <button type="button" class="ag-btn ag-btn--sm" :disabled="!s.unstaged.length && !s.staged.length" @click="git.stash(AgentGitStashAction.AGENT_GIT_STASH_ACTION_PUSH)">{{ t('agentWorkspace.git.stashPush') }}</button>
        <div v-for="st in git.stashes.value" :key="st.hash" class="gp__file">
          <span class="ag-ellipsis">{{ st.message }}</span>
          <span class="ag-muted ag-mono">{{ st.branch }}</span>
          <button type="button" class="ag-link" @click="git.stash(AgentGitStashAction.AGENT_GIT_STASH_ACTION_APPLY, st.hash)">{{ t('agentWorkspace.git.apply') }}</button>
          <button type="button" class="ag-link" @click="git.stash(AgentGitStashAction.AGENT_GIT_STASH_ACTION_POP, st.hash)">{{ t('agentWorkspace.git.pop') }}</button>
          <button type="button" class="ag-link ag-link--danger" @click="dropStash(st.hash)">{{ t('agentWorkspace.git.drop') }}</button>
        </div>
        <p v-if="!git.stashes.value.length" class="ag-hint gp__pad">{{ t('agentWorkspace.git.noStashes') }}</p>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { onClickOutside } from '@vueuse/core'
import { Dialog } from '@/utils/dialog'
import type { AgentFileRoot } from '@/types/v1/agent_file'
import {
  AgentGitDiffSource,
  AgentGitFilesAction,
  AgentGitOperationAction,
  AgentGitRefAction,
  AgentGitStashAction,
  AgentGitSyncAction,
  type AgentGitCommitDetail,
  type AgentGitDiff,
  type AgentGitStatus,
} from '@/types/v1/agent_git'
import { formatTime } from '../../format'
import DiffView from './DiffView.vue'
import type { GitState } from './useGit'

defineOptions({ name: 'GitPanel' })

const VIEWS = ['changes', 'history', 'stash'] as const

const props = defineProps<{ git: GitState; root: AgentFileRoot }>()
const { t } = useI18n()

const view = ref<(typeof VIEWS)[number]>('changes')
const amend = ref(false)
const branchOpen = ref(false)
const newBranch = ref('')
const branchRef = ref<HTMLElement>()
onClickOutside(branchRef, () => (branchOpen.value = false))
const open = ref<{ path: string; source: AgentGitDiffSource } | null>(null)
const openDiffData = ref<AgentGitDiff | null>(null)
const detail = ref<AgentGitCommitDetail | null>(null)

onMounted(() => void props.git.refresh())

const s = computed(() => props.git.status.value as AgentGitStatus)
const sections = computed(() => [
  { key: 'conflicted', files: s.value.conflicted, source: AgentGitDiffSource.AGENT_GIT_DIFF_SOURCE_CONFLICT },
  { key: 'staged', files: s.value.staged, source: AgentGitDiffSource.AGENT_GIT_DIFF_SOURCE_STAGED },
  { key: 'unstaged', files: s.value.unstaged, source: AgentGitDiffSource.AGENT_GIT_DIFF_SOURCE_UNSTAGED },
])

const setView = (v: (typeof VIEWS)[number]) => {
  view.value = v
  if (v === 'history') void props.git.loadLog(true)
  if (v === 'stash') void props.git.loadStashes()
}

const openBranches = async () => {
  branchOpen.value = !branchOpen.value
  if (branchOpen.value) await props.git.loadRefs()
}

const checkout = async (name: string) => {
  branchOpen.value = false
  if (s.value.operation) {
    feedback.warning(t('agentWorkspace.git.busyOperation'))
    return
  }
  await props.git.ref(AgentGitRefAction.AGENT_GIT_REF_ACTION_CHECKOUT, name)
  feedback.success(t('agentWorkspace.git.switched', { name }))
}

const createBranch = async () => {
  const name = newBranch.value.trim()
  if (!name) return
  await props.git.ref(AgentGitRefAction.AGENT_GIT_REF_ACTION_CREATE_BRANCH, name, { checkout: true })
  newBranch.value = ''
  branchOpen.value = false
  feedback.success(t('agentWorkspace.git.switched', { name }))
}

const sync = async (action: AgentGitSyncAction) => {
  const out = await props.git.sync(action)
  feedback.success(out.trim().split('\n').pop() || t(`agentWorkspace.git.synced.${action}`))
}

const openDiff = async (path: string, origPath: string, source: AgentGitDiffSource) => {
  open.value = { path, source }
  openDiffData.value = null
  openDiffData.value = await props.git.diff(path, origPath, source)
}

const writeMessage = async () => {
  await props.git.writeMessage()
  feedback.success(t('agentWorkspace.git.messageWritten'))
}

const commit = async () => {
  if (!props.git.message.value.trim() && !amend.value) {
    feedback.warning(s.value.staged.length || s.value.unstaged.length ? t('agentWorkspace.git.messageEmpty') : t('agentWorkspace.git.nothing'))
    return
  }
  const head = await props.git.commit(amend.value, !s.value.staged.length)
  amend.value = false
  open.value = null
  feedback.success(t('agentWorkspace.git.committed', { hash: head.slice(0, 7) }))
}

const discard = (path: string) => {
  Dialog.confirm({
    title: t('agentWorkspace.git.discardTitle', { name: path }),
    content: t('agentWorkspace.git.discardContent'),
    confirmText: t('agentWorkspace.git.discard'),
    onConfirm: async () => {
      await props.git.files(AgentGitFilesAction.AGENT_GIT_FILES_ACTION_DISCARD, [path])
      if (open.value?.path === path) open.value = null
    },
  })
}

const dropStash = (hash: string) => {
  Dialog.confirm({
    title: t('agentWorkspace.git.dropTitle'),
    content: t('agentWorkspace.git.dropContent'),
    confirmText: t('agentWorkspace.git.drop'),
    onConfirm: async () => {
      await props.git.stash(AgentGitStashAction.AGENT_GIT_STASH_ACTION_DROP, hash)
    },
  })
}

const openCommit = async (hash: string) => {
  detail.value = detail.value?.commit?.hash === hash ? null : await props.git.commitDetail(hash)
}
</script>

<style scoped lang="scss">
.gp {
  display: flex;
  flex-direction: column;
  min-height: 0;
  font-size: 12.5px;
}

.gp__pad {
  padding: 12px;
}

.gp__head {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 8px 10px;
}

.gp__pop {
  position: relative;
}

.gp__menu {
  position: absolute;
  top: calc(100% + 4px);
  left: 0;
  z-index: 20;
  display: flex;
  flex-direction: column;
  width: 300px;
  max-height: 400px;
  overflow-y: auto;
  padding: 4px;
  border: 1px solid var(--m-line);
  border-radius: 12px;
  background: var(--m-s);
  box-shadow: 0 10px 28px rgb(0 0 0 / 14%);
}

.gp__item {
  display: flex;
  justify-content: space-between;
  height: 30px;
  padding: 0 10px;
  border: 0;
  border-radius: 8px;
  align-items: center;
  cursor: pointer;
  background: none;

  &:hover:not(:disabled) {
    background: var(--m-s2);
  }

  &:disabled {
    cursor: default;
  }
}

.gp__new {
  display: flex;
  gap: 6px;
  padding: 6px;
  border-top: 1px solid var(--m-line);
}

.gp__sync {
  font-size: 11.5px;
}

.gp__tabs {
  margin: 0 10px 6px;
}

.gp__body {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-height: 0;
  overflow-y: auto;
  padding: 0 10px 12px;
}

.gp__commit-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 6px;
}

.gp__amend {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--m-ink2);
  cursor: pointer;
}

.gp__sec-head {
  display: flex;
  align-items: center;
  margin-top: 6px;
  font-size: 11.5px;
  font-weight: 600;
  color: var(--m-ink2);
}

.gp__file {
  display: flex;
  align-items: center;
  gap: 6px;
  min-height: 28px;
  padding: 0 4px;
  border-radius: 6px;

  &.is-on {
    background: var(--m-pSoft);
  }
}

.gp__fname {
  flex: 1;
  min-width: 0;
  border: 0;
  text-align: left;
  cursor: pointer;
  background: none;
}

.gp__stat {
  font-size: 11px;
}

.gp__add {
  color: var(--m-ok);
}

.gp__del {
  color: var(--m-bad);
}

.gp__log-head {
  display: flex;
  gap: 8px;
  width: 100%;
  border: 0;
  text-align: left;
  cursor: pointer;
  background: none;
}

.gp__log-meta {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
  font-size: 11.5px;
}

.gp__detail {
  margin: 4px 0 8px;
  padding: 6px 8px;
  border-radius: 8px;
  background: var(--m-s2);
}

.gp__body-text {
  margin: 0 0 6px;
  white-space: pre-wrap;
}

.gp__dfile {
  font-size: 11.5px;
}
</style>
