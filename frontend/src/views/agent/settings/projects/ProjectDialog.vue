<!-- 添加或修改一个工作区（项目）：目录从哪来（已有的目录，或从 Git 克隆到一个新目录；建好后目录不能改）、名称，
     新会话默认用的 Agent、账户、模型、推理强度和模式。修改时按 id 读出来。 -->
<template>
  <FormDialog
    :model-value="true"
    :title="projectId ? t('agentSettings.projects.editTitle') : t('agentSettings.projects.addTitle')"
    :width="660"
    :loading="saving"
    :confirm-text="projectId ? t('agentSettings.common.save') : t('agentSettings.projects.create')"
    @update:model-value="emit('close')"
    @confirm="submit"
  >
    <p v-if="loading" class="ag-hint ag-busy">{{ t('agentSettings.common.loading') }}</p>
    <template v-else>
      <div v-if="!projectId" class="ag-field">
        <span class="ag-field__label">{{ t('agentSettings.projects.source') }}</span>
        <div class="ag-seg" role="group" :aria-label="t('agentSettings.projects.source')">
          <button type="button" :aria-pressed="!clone" @click="clone = false">{{ t('agentSettings.projects.fromDir') }}</button>
          <button type="button" :aria-pressed="clone" @click="clone = true">{{ t('agentSettings.projects.fromGit') }}</button>
        </div>
      </div>

      <template v-if="clone">
        <div class="ag-field">
          <label :for="`${uid}-url`">{{ t('agentSettings.projects.repoUrl') }}</label>
          <input :id="`${uid}-url`" v-model="draft.cloneUrl" class="ag-input ag-mono" placeholder="https://…/….git" spellcheck="false" @input="error = ''" />
        </div>
        <div class="pd__three">
          <div class="ag-field">
            <label :for="`${uid}-branch`">{{ t('agentSettings.projects.branch') }}</label>
            <input :id="`${uid}-branch`" v-model="draft.cloneBranch" class="ag-input ag-mono" :placeholder="t('agentSettings.projects.defaultBranch')" />
          </div>
          <div class="ag-field">
            <label :for="`${uid}-parent`">{{ t('agentSettings.projects.cloneTo') }}</label>
            <input :id="`${uid}-parent`" v-model="draft.parent" class="ag-input ag-mono" placeholder="/srv" @input="error = ''" />
          </div>
          <div class="ag-field">
            <label :for="`${uid}-repo`">{{ t('agentSettings.projects.repoName') }}</label>
            <input :id="`${uid}-repo`" v-model="draft.repoName" class="ag-input ag-mono" :placeholder="repoFromUrl || 'new-site'" />
          </div>
        </div>
      </template>
      <template v-else>
        <div class="ag-field">
          <label :for="`${uid}-name`">{{ t('agentSettings.projects.name') }}</label>
          <input :id="`${uid}-name`" v-model="draft.name" class="ag-input" :placeholder="t('agentSettings.projects.namePlaceholder')" @input="error = ''" />
        </div>
        <div class="ag-field">
          <label :for="`${uid}-path`">{{ t('agentSettings.projects.dir') }}</label>
          <span v-if="projectId" class="ag-mono">{{ draft.path }}</span>
          <template v-else>
            <div class="pd__inline">
              <input :id="`${uid}-path`" v-model="draft.path" class="ag-input ag-mono" placeholder="/srv/…" spellcheck="false" @input="error = ''" />
              <button type="button" class="ag-btn ag-btn--sm" @click="browsing = true">{{ t('agentSettings.projects.browse') }}</button>
            </div>
            <DirPicker v-if="browsing" :start="draft.path" :browse="browse" @pick="pickDir" @close="browsing = false" />
          </template>
        </div>
      </template>

      <h3 class="ag-h2">{{ t('agentSettings.projects.defaultsTitle') }}</h3>
      <div class="ag-field">
        <span class="ag-field__label">{{ t('agentSettings.projects.defaultAgent') }}</span>
        <div class="ag-seg" role="group" :aria-label="t('agentSettings.projects.defaultAgent')">
          <button type="button" :aria-pressed="!draft.agentId" @click="pickAgent('')">{{ t('agentSettings.projects.notSet') }}</button>
          <button v-for="a in agents" :key="a.id" type="button" :aria-pressed="draft.agentId === a.id" @click="pickAgent(a.id)">{{ a.name }}</button>
        </div>
      </div>
      <template v-if="agent">
        <div class="ag-field">
          <span class="ag-field__label">{{ t('agentSettings.projects.account') }}</span>
          <div class="ag-seg" role="group" :aria-label="t('agentSettings.projects.account')">
            <button type="button" :aria-pressed="!draft.accountId" @click="pickAccount('')">{{ t('agentSettings.providers.local') }}</button>
            <button v-for="a in accountsFor" :key="a.id" type="button" :aria-pressed="draft.accountId === a.id" @click="pickAccount(a.id)">{{ a.name }}</button>
          </div>
        </div>
        <div v-if="models.length" class="ag-field">
          <span class="ag-field__label">{{ t('agentSettings.projects.model') }}</span>
          <div class="ag-seg ag-mono" role="group" :aria-label="t('agentSettings.projects.model')">
            <button type="button" :aria-pressed="!draft.options.model" @click="pickModel('')">{{ t('agentSettings.projects.agentDefault') }}</button>
            <button v-for="m in models" :key="m.id" type="button" :aria-pressed="draft.options.model === m.id" @click="pickModel(m.id)">{{ m.name || m.id }}</button>
          </div>
        </div>
        <div v-if="efforts.length" class="ag-field">
          <span class="ag-field__label">{{ t('agentSettings.projects.effort') }}</span>
          <div class="ag-seg" role="group" :aria-label="t('agentSettings.projects.effort')">
            <button type="button" :aria-pressed="!draft.options.effort" @click="draft.options.effort = ''">{{ t('agentSettings.projects.agentDefault') }}</button>
            <button v-for="e in efforts" :key="e" type="button" :aria-pressed="draft.options.effort === e" @click="draft.options.effort = e">{{ e }}</button>
          </div>
        </div>
        <div v-if="agent.capabilities?.modes.length" class="ag-field">
          <span class="ag-field__label">{{ t('agentSettings.rules.mode') }}</span>
          <div class="ag-seg" role="group" :aria-label="t('agentSettings.rules.mode')">
            <button type="button" :aria-pressed="!agent.capabilities.modes.some((m) => isMode(m, draft.options))" @click="draft.options = withoutMode(draft.options)">
              {{ t('agentSettings.projects.followAgent') }}
            </button>
            <button v-for="m in agent.capabilities.modes" :key="m.id" type="button" :aria-pressed="isMode(m, draft.options)" @click="pickMode(m)">
              {{ t(`agentCommon.modes.${m.id}.title`) }}
            </button>
          </div>
        </div>
        <div v-if="agent.check?.modes.length" class="ag-field">
          <span class="ag-field__label">{{ t('agentSettings.rules.acpMode') }}</span>
          <div class="ag-seg" role="group" :aria-label="t('agentSettings.rules.acpMode')">
            <button type="button" :aria-pressed="!draft.options.acpMode" @click="draft.options.acpMode = ''">{{ t('agentSettings.projects.followAgent') }}</button>
            <button v-for="m in agent.check.modes" :key="m.id" type="button" :aria-pressed="draft.options.acpMode === m.id" @click="draft.options.acpMode = m.id">{{ m.name }}</button>
          </div>
        </div>
      </template>
      <p v-if="error" class="ag-error" role="alert">{{ error }}</p>
    </template>
  </FormDialog>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import FormDialog from '@/components/ui/FormDialog.vue'
import { Dialog } from '@/utils/dialog'
import {
  AgentLoginState,
  AgentOptions,
  AgentProjectState,
  type Agent,
  type AgentAccount,
  type AgentModeChoice,
  type AgentProject,
  type BrowseAgentDirsResponse,
  type SaveAgentProjectRequest,
} from '@/types/v1/agent_setting'
import { isMode, withMode, withoutMode } from '../../format'
import DirPicker from './DirPicker.vue'

defineOptions({ name: 'ProjectDialog' })

const props = defineProps<{
  projectId: string
  detail: (id: string) => Promise<AgentProject>
  save: (req: SaveAgentProjectRequest) => Promise<AgentProject>
  choices: () => Promise<{ agents: Agent[]; accounts: AgentAccount[] }>
  browse: (path: string) => Promise<BrowseAgentDirsResponse>
}>()
const emit = defineEmits<{ close: []; saved: [project: AgentProject, added: boolean] }>()

const { t } = useI18n()
const uid = useId()
const loading = ref(true)
const saving = ref(false)
const error = ref('')
const clone = ref(false)
const browsing = ref(false)
const agents = ref<Agent[]>([])
const accounts = ref<AgentAccount[]>([])
const draft = reactive({
  name: '',
  path: '',
  cloneUrl: '',
  cloneBranch: '',
  parent: '/srv',
  repoName: '',
  agentId: '',
  accountId: '',
  options: AgentOptions.fromJSON({}),
})

onMounted(async () => {
  const c = await props.choices()
  agents.value = c.agents
  accounts.value = c.accounts
  if (props.projectId) {
    const p = await props.detail(props.projectId)
    Object.assign(draft, {
      name: p.name,
      path: p.path,
      agentId: p.defaultAgentId,
      accountId: p.defaultAccount?.accountId ?? '',
      options: p.defaults ?? AgentOptions.fromJSON({}),
    })
  }
  loading.value = false
})

const repoFromUrl = computed(() =>
  draft.cloneUrl.trim().replace(/\/+$/, '').replace(/\.git$/, '').split(/[/:]/).pop() ?? '',
)
const clonePath = computed(() => {
  const parent = draft.parent.trim().replace(/[\\/]+$/, '')
  const repo = draft.repoName.trim() || repoFromUrl.value
  return parent && repo ? `${parent}/${repo}` : ''
})

const agent = computed(() => agents.value.find((a) => a.id === draft.agentId))
const accountsFor = computed(() =>
  accounts.value.filter((acc) => agent.value?.capabilities?.protocols.some((p) => acc.protocols.includes(p))),
)
// 用官方账号时是 Agent 检测到的模型，用第三方接口时是接口的模型目录
const models = computed(() => {
  if (!agent.value) return []
  const account = accounts.value.find((a) => a.id === draft.accountId)
  if (account) return account.models.map((m) => ({ id: m.id, name: m.id, efforts: m.levels.map((lv) => lv.name) }))
  return agent.value.check?.models ?? []
})
const efforts = computed(() => models.value.find((m) => m.id === draft.options.model)?.efforts ?? [])

const pickAgent = (id: string) => {
  draft.agentId = id
  draft.accountId = ''
  draft.options = AgentOptions.fromJSON({})
  const a = agents.value.find((x) => x.id === id)
  // 没登录的官方账号用不了，有能用的第三方接口时先选它
  if (a && a.check?.loginState !== AgentLoginState.AGENT_LOGIN_STATE_LOGGED_IN && accountsFor.value[0]) {
    draft.accountId = accountsFor.value[0].id
  }
}

const pickAccount = (id: string) => {
  draft.accountId = id
  draft.options.model = ''
  draft.options.effort = ''
}

const pickModel = (id: string) => {
  draft.options.model = id
  draft.options.effort = ''
}

const confirmThen = (title: string, content: string, pick: () => void) =>
  Dialog.confirm({ title, content, confirmText: t('agentSettings.rules.pickAnyway'), onConfirm: pick })

// 会放开限制的模式当新会话默认前确认一次
const pickMode = (m: AgentModeChoice) => {
  if (isMode(m, draft.options)) return
  if (!m.danger) {
    draft.options = withMode(draft.options, m)
    return
  }
  const title = t(`agentCommon.modes.${m.id}.title`)
  confirmThen(t('agentSettings.rules.dangerTitle', { mode: title }), t(`agentCommon.modes.${m.id}.desc`), () => {
    draft.options = withMode(draft.options, m)
  })
}

const pickDir = (path: string) => {
  draft.path = path
  browsing.value = false
  error.value = ''
}

const submit = async () => {
  if (saving.value || loading.value) return
  error.value = ''
  if (clone.value) {
    if (!draft.cloneUrl.trim()) error.value = t('agentSettings.projects.urlEmpty')
    else if (!/^(https?:\/\/|git@)/.test(draft.cloneUrl.trim())) error.value = t('agentSettings.projects.urlScheme')
    else if (!clonePath.value) error.value = t('agentSettings.projects.clonePathEmpty')
  } else if (!props.projectId && !draft.path.trim()) {
    error.value = t('agentSettings.projects.dirEmpty')
  }
  if (error.value) return
  const path = clone.value ? clonePath.value : draft.path.trim().replace(/[\\/]+$/, '')
  saving.value = true
  try {
    const req: SaveAgentProjectRequest = {
      project: {
        id: props.projectId,
        name: clone.value ? (draft.repoName.trim() || repoFromUrl.value) : draft.name.trim(),
        path,
        state: AgentProjectState.AGENT_PROJECT_STATE_UNSPECIFIED,
        error: '',
        branch: '',
        isGit: false,
        defaultAgentId: draft.agentId,
        defaultAccount: { accountId: draft.agentId ? draft.accountId : '' },
        defaults: draft.agentId ? { ...draft.options } : AgentOptions.fromJSON({}),
        sessionCount: 0,
      },
      cloneUrl: clone.value ? draft.cloneUrl.trim() : '',
      cloneBranch: clone.value ? draft.cloneBranch.trim() : '',
    }
    emit('saved', await props.save(req), !props.projectId)
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    saving.value = false
  }
}
</script>

<style scoped lang="scss">
.pd__three {
  display: grid;
  grid-template-columns: 1fr 1fr 1fr;
  gap: 10px;
}

.pd__inline {
  display: flex;
  gap: 6px;
}
</style>
