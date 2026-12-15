<!-- 设置 · Agent：Claude Code、Codex 用服务器上装的，别的 Agent 经 ACP 接，填名称和启动命令添加。
     「登录」「安装」在悬浮终端里打开这个 Agent 环境里的终端、敲入命令，之后都在终端里做。
     下面是沙箱（只有 Linux）。打开时只读记下的结果，不启动任何 Agent；点「检测」才找命令、启动它。 -->
<template>
  <section>
    <div class="ag-section-head">
      <div />
      <button type="button" class="ag-btn" :disabled="checking.size > 0" @click="checkAll">
        <UIcon name="i-lucide-refresh-cw" :class="{ 'ag-busy': checking.size > 0 }" />{{
          t('agentSettings.agents.checkAll')
        }}
      </button>
      <button
        type="button"
        class="ag-btn ag-btn--primary"
        aria-haspopup="dialog"
        @click="editing = ''"
      >
        <UIcon name="i-lucide-plus" />{{ t('agentSettings.agents.add') }}
      </button>
    </div>

    <div class="ag-card">
      <p v-if="!loaded" class="ag-empty ag-busy">{{ t('agentSettings.common.loading') }}</p>
      <div v-for="a in agents" :key="a.id" class="ag-row">
        <div class="ag-row__line">
          <span class="ag-avatar" :title="a.name"><UIcon :name="adapterIcon(a.adapter)" /></span>
          <span class="ag-row__name">{{ a.name }}</span>
          <span class="ag-tag" :class="statusOf(a).tone">{{ statusOf(a).text }}</span>
          <span
            v-if="a.proxySummary"
            class="ag-tag ag-tag--p ag-mono"
            :title="t('agentSettings.common.viaProxy', { label: proxyLabel(a) })"
          >
            <UIcon name="i-lucide-shield" />{{ proxyLabel(a) }}
          </span>
          <span class="ag-grow" />
          <button
            v-if="canLogin(a)"
            type="button"
            class="ag-btn ag-btn--primary ag-btn--sm"
            :aria-label="t('agentSettings.agents.loginAria', { name: a.name })"
            @click="openTerminal(a.id, AgentTerminalAction.AGENT_TERMINAL_ACTION_LOGIN)"
          >
            <UIcon name="i-lucide-square-terminal" />{{ t('agentSettings.agents.login') }}
          </button>
        </div>
        <div v-if="lineOf(a)" class="ag-row__sub ag-mono ag-ellipsis">{{ lineOf(a) }}</div>
        <div class="ag-row__sub">
          <span v-for="c in chipsOf(a)" :key="c.key" class="ag-chip" :class="{ 'is-off': !c.on }">{{
            c.label
          }}</span>
        </div>
        <p v-if="a.check?.error" class="ag-row__sub ag-error">{{ a.check.error }}</p>
        <div class="ag-row__sub">
          <span>{{ checkedText(a) }}</span>
          <span v-if="a.sessionCount">{{
            t('agentSettings.common.sessionsUsing', { n: a.sessionCount })
          }}</span>
          <span class="ag-grow" />
          <button type="button" class="ag-link" :disabled="checking.has(a.id)" @click="runCheck(a)">
            <UIcon name="i-lucide-refresh-cw" :class="{ 'ag-busy': checking.has(a.id) }" />{{
              t('agentSettings.agents.check')
            }}
          </button>
          <button
            v-if="can(a, setupOf(a))"
            type="button"
            class="ag-link"
            @click="openTerminal(a.id, setupOf(a))"
          >
            <UIcon name="i-lucide-download" />{{
              setupOf(a) === AgentTerminalAction.AGENT_TERMINAL_ACTION_UPDATE
                ? t('agentSettings.agents.update')
                : t('agentSettings.agents.install')
            }}
          </button>
          <button
            v-if="a.capabilities?.importConfig && a.check?.path"
            type="button"
            class="ag-link"
            aria-haspopup="dialog"
            @click="importing = a"
          >
            {{ t('agentSettings.agents.import') }}
          </button>
          <button
            v-if="acp(a) || sandbox.supported.value"
            type="button"
            class="ag-link"
            aria-haspopup="dialog"
            @click="editing = a.id"
          >
            {{ t('agentSettings.agents.edit') }}
          </button>
          <button
            v-if="acp(a)"
            type="button"
            class="ag-link ag-link--danger"
            @click="confirmRemove(a)"
          >
            {{ t('agentSettings.agents.remove') }}
          </button>
        </div>
      </div>
    </div>

    <template v-if="sandbox.supported.value && sandbox.sandbox.value">
      <h2 class="ag-h2">{{ t('agentSettings.sandbox.title') }}</h2>
      <div class="ag-card">
        <div class="ag-row">
          <div class="ag-row__line">
            <span class="ag-row__name">sing-box</span>
            <span class="ag-tag ag-mono" :class="sandboxTag.tone">{{ sandboxTag.text }}</span>
            <span class="ag-grow" />
            <button
              v-if="
                sandbox.sandbox.value.state !== AgentSandboxState.AGENT_SANDBOX_STATE_UNAVAILABLE
              "
              type="button"
              class="ag-btn ag-btn--sm"
              :disabled="sandboxInstalling"
              @click="sandbox.install()"
            >
              <UIcon name="i-lucide-download" :class="{ 'ag-busy': sandboxInstalling }" />
              {{
                sandbox.sandbox.value.state === AgentSandboxState.AGENT_SANDBOX_STATE_READY
                  ? t('agentSettings.sandbox.update')
                  : t('agentSettings.sandbox.download')
              }}
            </button>
          </div>
          <p v-if="sandbox.sandbox.value.reason" class="ag-row__sub">
            {{ sandbox.sandbox.value.reason }}
          </p>
        </div>
      </div>
    </template>

    <AgentDialog
      v-if="editing !== null"
      :agent-id="editing"
      :detail="detail"
      :save="save"
      @close="editing = null"
      @saved="onSaved"
    />
    <ImportDialog v-if="importing" :agent="importing" @close="importing = null" />
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Dialog } from '@/utils/dialog'
import { PERM } from '@/config/permission'
import {
  AgentAdapter,
  AgentLoginState,
  AgentSandboxState,
  AgentTerminalAction,
  type Agent,
} from '@/types/v1/agent_setting'
import { adapterIcon, formatAgo } from '../../format'
import { useSandbox } from '../common/useSandbox'
import AgentDialog from './AgentDialog.vue'
import ImportDialog from './ImportDialog.vue'
import { openTerminal, useAgents } from './useAgents'

defineOptions({ name: 'AgentsSection' })

const { t } = useI18n()
const menuStore = useMenuStore()
const { agents, loaded, checking, detail, save, remove, check } = useAgents()
const sandbox = useSandbox()
onMounted(sandbox.load)

/** 正在改的 Agent（'' 为添加 ACP Agent，null 为没开对话框） */
const editing = ref<string | null>(null)
const importing = ref<Agent | null>(null)
const sandboxInstalling = computed(
  () => sandbox.sandbox.value?.state === AgentSandboxState.AGENT_SANDBOX_STATE_INSTALLING,
)

const acp = (a: Agent) => a.adapter === AgentAdapter.AGENT_ADAPTER_ACP
const loggedIn = (a: Agent) => a.check?.loginState === AgentLoginState.AGENT_LOGIN_STATE_LOGGED_IN
// 登录、安装在悬浮终端里做，要能用本机终端
const can = (a: Agent, action: AgentTerminalAction) =>
  menuStore.hasButtonPermission(PERM.SHELL_USE) &&
  !!a.capabilities?.terminalActions.includes(action)
// 检测到装好的是更新，没装的是安装
const setupOf = (a: Agent) =>
  a.check?.path
    ? AgentTerminalAction.AGENT_TERMINAL_ACTION_UPDATE
    : AgentTerminalAction.AGENT_TERMINAL_ACTION_INSTALL
const canLogin = (a: Agent) =>
  can(a, AgentTerminalAction.AGENT_TERMINAL_ACTION_LOGIN) && !!a.check?.path && !loggedIn(a)

const statusOf = (a: Agent) => {
  if (a.check?.missing)
    return { text: t('agentSettings.agents.status.missing'), tone: 'ag-tag--warn' }
  if (a.check?.error) return { text: t('agentSettings.agents.status.failed'), tone: 'ag-tag--bad' }
  switch (a.check?.loginState) {
    case AgentLoginState.AGENT_LOGIN_STATE_LOGGED_IN:
      return { text: t('agentSettings.agents.status.loggedIn'), tone: 'ag-tag--ok' }
    case AgentLoginState.AGENT_LOGIN_STATE_LOGGED_OUT:
      return { text: t('agentSettings.agents.status.loggedOut'), tone: 'ag-tag--warn' }
    case AgentLoginState.AGENT_LOGIN_STATE_NOT_REQUIRED:
      return { text: t('agentSettings.agents.status.ready'), tone: 'ag-tag--ok' }
    default:
      return { text: t('agentSettings.agents.status.unchecked'), tone: '' }
  }
}

/** 命令（找到的位置，ACP Agent 是添加时填的）、版本、账户 */
const lineOf = (a: Agent) =>
  [a.check?.path || a.command, a.check?.version, a.check?.identity].filter(Boolean).join(' · ')

const checkedText = (a: Agent) => {
  if (checking.has(a.id)) return t('agentSettings.agents.checking')
  return a.check?.checkedAt
    ? t('agentSettings.agents.checkedAt', { time: formatAgo(a.check.checkedAt) })
    : t('agentSettings.agents.neverChecked')
}

const proxyLabel = (a: Agent) =>
  a.proxySummary?.server
    ? `${a.proxySummary.protocol}://${a.proxySummary.server}`
    : (a.proxySummary?.protocol ?? '')

// 能力标签：这个 Agent 做得到的实心，做不到的空心
const CHIPS = [
  'resume',
  'fork',
  'rewindConversation',
  'rewindFiles',
  'steer',
  'images',
  'lineMentions',
  'subagents',
  'review',
  'goals',
  'budget',
] as const
const chipsOf = (a: Agent) =>
  CHIPS.map((key) => ({
    key,
    on: !!a.capabilities?.[key],
    label: t(`agentSettings.agents.chips.${key}`),
  }))

const sandboxTag = computed(() => {
  const s = sandbox.sandbox.value
  switch (s?.state) {
    case AgentSandboxState.AGENT_SANDBOX_STATE_INSTALLING:
      return { text: t('agentSettings.sandbox.installing'), tone: 'ag-tag--warn' }
    case AgentSandboxState.AGENT_SANDBOX_STATE_UNAVAILABLE:
      return { text: t('agentSettings.sandbox.unavailable'), tone: 'ag-tag--bad' }
    case AgentSandboxState.AGENT_SANDBOX_STATE_READY:
      return { text: s.version, tone: 'ag-tag--ok' }
    default:
      return { text: t('agentSettings.sandbox.notDownloaded'), tone: 'ag-tag--warn' }
  }
})

const runCheck = async (a: Agent) => {
  const after = await check(a.id)
  if (after.check?.missing)
    feedback.warning(t('agentSettings.agents.checkMissing', { name: a.name }))
  else if (after.check?.error)
    feedback.error(t('agentSettings.agents.checkFailed', { name: a.name }))
  else if (after.check?.loginState === AgentLoginState.AGENT_LOGIN_STATE_LOGGED_OUT)
    feedback.warning(t('agentSettings.agents.checkLoggedOut', { name: a.name }))
  else feedback.success(t('agentSettings.agents.checkOk', { name: a.name }))
}

const checkAll = async () => {
  await Promise.all(agents.value.map((a) => check(a.id)))
}

const onSaved = (a: Agent, added: boolean) => {
  editing.value = null
  if (added) void runCheck(a)
  else feedback.success(t('agentSettings.agents.saved', { name: a.name }))
}

const confirmRemove = (a: Agent) => {
  Dialog.confirm({
    title: t('agentSettings.agents.removeTitle', { name: a.name }),
    content: t('agentSettings.agents.removeContent'),
    confirmText: t('agentSettings.agents.remove'),
    onConfirm: async () => {
      await remove(a.id)
      feedback.success(t('agentSettings.agents.removed', { name: a.name }))
    },
  })
}
</script>
