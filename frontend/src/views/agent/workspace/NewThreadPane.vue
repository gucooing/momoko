<!-- 新会话：中间空着，输入框上面连着的一条选文件夹（一个工作区，或者不用工作区在主目录里跑）、Agent（会话开始后不能换；
     服务器上没装的不列）、选项（MCP 服务器、花费上限）；账号和模型、模式在输入框里。发出第一条消息就建好会话。 -->
<template>
  <div class="np">
    <div class="np__space">
      <p v-if="!agents.some(usable)" class="ag-note">
        <UIcon name="i-lucide-info" />
        <span
          >{{ t('agentWorkspace.new.noAgent') }}
          <button type="button" class="ag-link" @click="openSettings('agents')">{{ t('agentWorkspace.new.goSettings') }}</button></span
        >
      </p>
    </div>

    <MessageComposer
      ref="composer"
      :placeholder="agent ? t('agentWorkspace.new.placeholder') : t('agentWorkspace.new.pickFirst')"
      :agent="agent"
      :accounts="accounts"
      :account="draft.accountId"
      :options="draft.options"
      :running="false"
      :can-steer="false"
      :queue="[]"
      :commands="[]"
      :on-send="create"
      @choose="choose"
    >
      <template #context>
        <div ref="folderRef" class="ag-pop">
          <button type="button" class="ag-pop__btn" :aria-expanded="menu === 'folder'" @click="toggle('folder')">
            <UIcon :name="project ? 'i-lucide-folder' : 'i-lucide-house'" />
            <span class="ag-ellipsis">{{ place }}</span>
          </button>
          <div v-if="menu === 'folder'" class="ag-pop__menu" role="menu">
            <button type="button" role="menuitemradio" class="ag-pop__item np__folder" :aria-checked="!project" @click="chooseFolder('')">
              <span>{{ t('agentWorkspace.header.home') }}</span>
            </button>
            <button
              v-for="p in projects"
              :key="p.id"
              type="button"
              role="menuitemradio"
              class="ag-pop__item np__folder"
              :aria-checked="project?.id === p.id"
              @click="chooseFolder(p.id)"
            >
              <span>{{ p.name }}</span>
              <span class="ag-muted ag-mono ag-ellipsis np__path">{{ p.path }}</span>
            </button>
            <button type="button" class="ag-pop__item np__add" @click="addFolder">{{ t('agentWorkspace.header.addProject') }}</button>
          </div>
        </div>

        <div ref="agentRef" class="ag-pop">
          <button type="button" class="ag-pop__btn" :aria-expanded="menu === 'agent'" @click="toggle('agent')">
            <UIcon v-if="agent" :name="adapterIcon(agent.adapter)" />
            <span class="ag-ellipsis">{{ agent?.name ?? t('agentWorkspace.new.agent') }}</span>
          </button>
          <div v-if="menu === 'agent'" class="ag-pop__menu" role="menu">
            <button
              v-for="a in agents"
              :key="a.id"
              type="button"
              role="menuitemradio"
              class="ag-pop__item np__agent"
              :aria-checked="draft.agentId === a.id"
              :disabled="!usable(a)"
              @click="chooseAgent(a.id)"
            >
              <UIcon :name="adapterIcon(a.adapter)" />
              <span class="ag-ellipsis">{{ a.name }}</span>
            </button>
          </div>
        </div>

        <div v-if="showMore" ref="moreRef" class="ag-pop">
          <button type="button" class="ag-pop__btn" :aria-expanded="menu === 'more'" :aria-label="t('agentWorkspace.new.more')" :title="t('agentWorkspace.new.more')" @click="toggle('more')">
            <UIcon name="i-lucide-sliders-horizontal" />
            <span v-if="moreLabel" class="ag-ellipsis">{{ moreLabel }}</span>
          </button>
          <div v-if="menu === 'more'" class="ag-pop__menu" role="menu">
            <template v-if="showServers">
              <div class="ag-pop__group">{{ t('agentWorkspace.new.servers') }}</div>
              <label v-for="s in servers" :key="s.id" class="ag-pop__item np__check">
                <input type="checkbox" :checked="draft.servers.includes(s.id)" @change="toggleServer(s.id)" />
                <span class="ag-mono ag-ellipsis">{{ s.name }}</span>
              </label>
            </template>
            <template v-if="agent?.capabilities?.budget">
              <div class="ag-pop__group">{{ t('agentWorkspace.new.budget') }}</div>
              <div class="np__budget">
                <input
                  v-model="budget"
                  class="ag-input"
                  inputmode="decimal"
                  :aria-label="t('agentWorkspace.new.budget')"
                  :placeholder="t('agentWorkspace.new.noLimit')"
                />
                <span class="ag-muted">USD</span>
              </div>
            </template>
          </div>
        </div>
      </template>
    </MessageComposer>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { onClickOutside } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import type { AgentAttachment, AgentThread } from '@/types/v1/agent'
import {
  AgentLoginState,
  AgentOptions,
  type AgentChoice,
  type AgentProject,
  type AgentSessionChoices,
} from '@/types/v1/agent_setting'
import { saveAgentChoice } from '@/api/agentSetting'
import { adapterIcon } from '../format'
import MessageComposer from './conversation/MessageComposer.vue'
import { useNewThread, useOpenSettings } from './useWorkspace'

defineOptions({ name: 'NewThreadPane' })

const props = defineProps<{
  project: AgentProject | undefined
  /** 能选的工作区 */
  projects: AgentProject[]
  choices: AgentSessionChoices | null
}>()
const emit = defineEmits<{ created: [thread: AgentThread]; selectProject: [id: string] }>()

const { t } = useI18n()
const openSettings = useOpenSettings()
const newThread = useNewThread()
const composer = ref<InstanceType<typeof MessageComposer>>()

const agents = computed(() => (props.choices?.agents ?? []).filter((a) => !a.missing))
/** 在哪：工作区的名字，或者主目录 */
const place = computed(() => props.project?.name ?? t('agentWorkspace.header.home'))
const accounts = computed(() => props.choices?.accounts ?? [])
const servers = computed(() => props.choices?.servers ?? [])

const draft = reactive({
  agentId: '',
  accountId: '',
  options: AgentOptions.fromJSON({}),
  servers: [] as string[],
})
// 花费上限（美元）；空为不限
const budget = ref('')

// 输入框上面那一条的菜单：文件夹、Agent、选项（MCP 服务器、花费上限）
type Menu = 'folder' | 'agent' | 'more'
const menu = ref<Menu | ''>('')
const folderRef = ref<HTMLElement>()
const agentRef = ref<HTMLElement>()
const moreRef = ref<HTMLElement>()
onClickOutside(folderRef, () => menu.value === 'folder' && (menu.value = ''))
onClickOutside(agentRef, () => menu.value === 'agent' && (menu.value = ''))
onClickOutside(moreRef, () => menu.value === 'more' && (menu.value = ''))
const toggle = (m: Menu) => (menu.value = menu.value === m ? '' : m)

const chooseFolder = (id: string) => {
  menu.value = ''
  emit('selectProject', id)
}
const addFolder = () => {
  menu.value = ''
  openSettings('projects')
}

const agent = computed(() => agents.value.find((a) => a.id === draft.agentId))

/** 把工作目录里的文件（或其中几行，Agent 认这种写法时）引用到消息里 */
defineExpose({
  mention: (path: string, from = 0, to = 0) => composer.value?.addPath(path, from, to),
  lineMentions: computed(() => !!agent.value?.capabilities?.lineMentions),
})
const loggedIn = (a: AgentChoice) =>
  a.loginState === AgentLoginState.AGENT_LOGIN_STATE_LOGGED_IN ||
  a.loginState === AgentLoginState.AGENT_LOGIN_STATE_NOT_REQUIRED
const accountsFor = (a: AgentChoice) =>
  accounts.value.filter((acc) => a.capabilities?.protocols.some((p) => acc.protocols.includes(p)))
const unchecked = (a: AgentChoice) =>
  a.loginState === AgentLoginState.AGENT_LOGIN_STATE_UNSPECIFIED ||
  a.loginState === AgentLoginState.AGENT_LOGIN_STATE_UNKNOWN
// 能用：自己登录好了（还没检测过的先当能用，启动时才知道），或者有能给它用的第三方接口
const usable = (a: AgentChoice) => loggedIn(a) || unchecked(a) || accountsFor(a).length > 0
// 一个 Agent 开始时的选择：工作区给它设了默认的用工作区的，否则是上次在新会话里给它选的；
// 官方账号没登录、又没选过第三方接口的，用第一个能给它用的第三方接口
const pickAgent = (id: string) => {
  const a = agents.value.find((x) => x.id === id)
  if (!a) return
  draft.agentId = id
  const fromProject = props.project?.defaultAgentId === id
  const accountId = (fromProject ? props.project?.defaultAccount?.accountId : a.lastAccount?.accountId) ?? ''
  draft.accountId = loggedIn(a) || accountId ? accountId : (accountsFor(a)[0]?.id ?? '')
  draft.options = { ...AgentOptions.fromJSON({}), ...(fromProject ? props.project?.defaults : a.lastOptions) }
  draft.servers = servers.value.filter((s) => s.defaultOn).map((s) => s.id)
}

// 一打开：工作区默认的 Agent，否则上次在新会话里用的，再否则第一个能用的
const first =
  agents.value.find((a) => a.id === props.project?.defaultAgentId) ??
  agents.value.find((a) => a.id === props.choices?.lastAgentId && usable(a)) ??
  agents.value.find(usable)
if (first) pickAgent(first.id)

/** 记下这次的选择，下次新会话（刷新之后也是）照这个开始；没存上时请求那边已经提示过了 */
const remember = () => saveAgentChoice(draft.agentId, { accountId: draft.accountId }, draft.options).catch(() => undefined)

const choose = (accountId: string, options: AgentOptions) => {
  draft.accountId = accountId
  draft.options = options
  void remember()
}

const showServers = computed(() => !!agent.value?.capabilities?.mcp && servers.value.length > 0)
const showMore = computed(() => showServers.value || !!agent.value?.capabilities?.budget)
const moreLabel = computed(() =>
  [
    showServers.value && draft.servers.length ? `MCP ${draft.servers.length}` : '',
    budget.value.trim() ? `${budget.value.trim()} USD` : '',
  ]
    .filter(Boolean)
    .join(' · '),
)

const chooseAgent = (id: string) => {
  menu.value = ''
  pickAgent(id)
  void remember()
}

const toggleServer = (id: string) => {
  draft.servers = draft.servers.includes(id)
    ? draft.servers.filter((x) => x !== id)
    : [...draft.servers, id]
}

const create = async (text: string, attachments: AgentAttachment[]) => {
  if (!agent.value) {
    feedback.warning(t('agentWorkspace.new.pickFirst'))
    throw new Error('no agent')
  }
  const limit = budget.value.trim() ? Number(budget.value) : 0
  if (budget.value.trim() && !(limit > 0)) {
    feedback.warning(t('agentWorkspace.new.budgetInvalid'))
    throw new Error('bad budget')
  }
  const thread = await newThread.create({
    agentId: agent.value.id,
    projectId: props.project?.id ?? '',
    account: { accountId: draft.accountId },
    options: draft.options,
    servers: draft.servers,
    budgetUsd: limit,
    text,
    attachments,
  })
  emit('created', thread)
}
</script>

<style scoped lang="scss">
.np {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
}

.np__space {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  width: 100%;
  padding: 28px 32px 12px;
}

.np__folder {
  flex-direction: column;
  align-items: flex-start;
  justify-content: center;
  padding: 4px 10px;
}

.np__path {
  max-width: 100%;
  font-size: 11.5px;
}

.np__add {
  color: var(--m-p);
}

.np__agent {
  gap: 8px;
}

.np__check {
  gap: 8px;
}

.np__budget {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 2px 10px 8px;

  .ag-input {
    width: 120px;
  }
}
</style>
