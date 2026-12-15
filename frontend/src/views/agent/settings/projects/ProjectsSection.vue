<!-- 设置 · 工作区：项目（服务器上的目录）的列表；新建（已有目录或从 Git 克隆）、编辑默认值、移除（只移除记录）。 -->
<template>
  <section>
    <div class="ag-section-head">
      <div />
      <button type="button" class="ag-btn ag-btn--primary" @click="editing = ''">
        <UIcon name="i-lucide-plus" />{{ t('agentSettings.projects.addTitle') }}
      </button>
    </div>
    <div class="ag-card">
      <p v-if="!loaded" class="ag-empty ag-busy">{{ t('agentSettings.common.loading') }}</p>
      <p v-else-if="!projects.length" class="ag-empty">{{ t('agentSettings.projects.empty') }}</p>
      <div v-for="p in projects" :key="p.id" class="ag-row">
        <div class="ag-row__line">
          <UIcon name="i-lucide-folder" />
          <span class="ag-row__name">{{ p.name }}</span>
          <span class="ag-tag" :class="stateOf(p).tone">{{ stateOf(p).text }}</span>
          <span class="ag-grow" />
          <button v-if="usable(p) && inPage" type="button" class="ag-link" :aria-label="t('agentSettings.projects.viewFilesAria', { name: p.name })" @click="inPage.viewFiles(p.id)">
            {{ t('agentSettings.projects.viewFiles') }}
          </button>
          <RouterLink
            v-else-if="usable(p)"
            v-prefetch="'/agent/workspace'"
            class="ag-link"
            :to="{ path: '/agent/workspace', query: { workspace: p.id, view: 'ide' } }"
            :aria-label="t('agentSettings.projects.viewFilesAria', { name: p.name })"
          >
            {{ t('agentSettings.projects.viewFiles') }}
          </RouterLink>
          <button type="button" class="ag-link" :aria-label="t('agentSettings.common.editAria', { name: p.name })" @click="editing = p.id">
            {{ t('agentSettings.common.edit') }}
          </button>
          <button type="button" class="ag-link ag-link--danger" :aria-label="t('agentSettings.projects.removeAria', { name: p.name })" @click="confirmRemove(p)">
            {{ t('agentSettings.projects.remove') }}
          </button>
        </div>
        <div class="ag-row__sub ag-mono ag-ellipsis">{{ p.path }}</div>
        <div class="ag-row__sub">
          <span v-if="p.state === AgentProjectState.AGENT_PROJECT_STATE_CLONE_FAILED" class="ag-error">{{ p.error }}</span>
          <template v-else-if="p.state !== AgentProjectState.AGENT_PROJECT_STATE_CLONING && p.sessionCount">{{ t('agentSettings.common.sessionsCount', { n: p.sessionCount }) }}</template>
        </div>
      </div>
    </div>

    <ProjectDialog
      v-if="editing !== null"
      :project-id="editing"
      :detail="detail"
      :save="save"
      :choices="choices"
      :browse="browse"
      @close="editing = null"
      @saved="onSaved"
    />
  </section>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Dialog } from '@/utils/dialog'
import { AgentProjectState, type AgentProject } from '@/types/v1/agent_setting'
import { useWorkspaceOpen } from '../../workspaceOpen'
import ProjectDialog from './ProjectDialog.vue'
import { useProjects } from './useProjects'

defineOptions({ name: 'ProjectsSection' })

const { t } = useI18n()
/** 在工作区整页的设置弹窗里：「查看文件」在这个页面里打开（单独的设置页里是跳到工作区页面的链接） */
const inPage = useWorkspaceOpen()
const { projects, loaded, detail, save, remove, choices, browse } = useProjects()
const editing = ref<string | null>(null)

const usable = (p: AgentProject) => p.state === AgentProjectState.AGENT_PROJECT_STATE_READY

const stateOf = (p: AgentProject) => {
  switch (p.state) {
    case AgentProjectState.AGENT_PROJECT_STATE_CLONING:
      return { text: t('agentSettings.projects.cloning'), tone: 'ag-tag--warn ag-busy' }
    case AgentProjectState.AGENT_PROJECT_STATE_CLONE_FAILED:
      return { text: t('agentSettings.projects.cloneFailed'), tone: 'ag-tag--bad' }
    case AgentProjectState.AGENT_PROJECT_STATE_MISSING:
      return { text: t('agentSettings.projects.missing'), tone: 'ag-tag--bad' }
    default:
      return p.isGit
        ? { text: t('agentSettings.projects.branchIs', { branch: p.branch }), tone: '' }
        : { text: t('agentSettings.projects.notGit'), tone: '' }
  }
}

const onSaved = (p: AgentProject, added: boolean) => {
  editing.value = null
  feedback.success(added ? t('agentSettings.projects.created', { name: p.name }) : t('agentSettings.projects.saved', { name: p.name }))
}

const confirmRemove = (p: AgentProject) => {
  Dialog.confirm({
    title: t('agentSettings.projects.removeTitle', { name: p.name }),
    content: t('agentSettings.projects.removeContent', { dir: p.path }),
    confirmText: t('agentSettings.projects.remove'),
    onConfirm: async () => {
      await remove(p.id)
      feedback.success(t('agentSettings.projects.removed', { name: p.name }))
    },
  })
}
</script>
