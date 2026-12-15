<!-- 设置 · 模型供应商：官方账号（Agent 自己的登录、用量限额、登录和退出）、第三方接口（测试、编辑、删除）。
     新会话用哪个账号在新会话的输入框里选，Momoko 记住上次的选择。账户信息和限额是上一次检测、登录或「刷新用量」时记下的，
     打开页面不启动 Agent。 -->
<template>
  <section>

    <template v-if="loaded && loginAgents.length">
      <h2 class="ag-h2">{{ t('agentSettings.providers.localTitle') }}</h2>
      <div class="ag-card">
        <div v-for="a in loginAgents" :key="a.id" class="ag-row">
          <div class="ag-row__line">
            <span class="ag-avatar" :title="a.name"><UIcon :name="adapterIcon(a.adapter)" /></span>
            <span class="ag-row__name">{{ a.name }}</span>
            <span class="ag-tag" :class="loggedIn(a) ? 'ag-tag--ok' : 'ag-tag--warn'">
              {{
                loggedIn(a)
                  ? t('agentSettings.providers.usable')
                  : t('agentSettings.agents.status.loggedOut')
              }}
            </span>
            <span v-if="loggedIn(a) && a.check?.models.length" class="ag-muted">
              {{ t('agentSettings.providers.localUsing', { n: a.check.models.length }) }}
            </span>
            <span class="ag-grow" />
            <button
              type="button"
              :class="loggedIn(a) ? 'ag-link' : 'ag-btn ag-btn--sm'"
              :aria-label="t('agentSettings.agents.loginAria', { name: a.name })"
              @click="openTerminal(a.id, AgentTerminalAction.AGENT_TERMINAL_ACTION_LOGIN)"
            >
              {{
                loggedIn(a) ? t('agentSettings.providers.relogin') : t('agentSettings.agents.login')
              }}
            </button>
          </div>
          <div
            v-if="loggedIn(a)"
            class="ag-row__sub"
            :aria-label="t('agentSettings.providers.accountAria', { name: a.name })"
          >
            <span v-if="a.check?.identity">{{ a.check.identity }}</span>
            <span v-if="a.check?.organization">{{
              t('agentSettings.providers.org', { org: a.check.organization })
            }}</span>
            <span v-if="a.check?.plan">{{
              t('agentSettings.providers.plan', { plan: a.check.plan })
            }}</span>
            <span v-if="limitsSummary(a)" class="ag-mono">{{ limitsSummary(a) }}</span>
            <span class="ag-grow" />
            <button
              v-if="a.capabilities?.contextLimit || a.capabilities?.outputLimit"
              type="button"
              class="ag-link"
              @click="limitsOf = a"
            >
              {{ t('agentSettings.limits.open') }}
            </button>
            <button
              v-if="a.capabilities?.limits"
              type="button"
              class="ag-link"
              :disabled="busy.has(a.id)"
              @click="refreshLimits(a)"
            >
              <UIcon name="i-lucide-refresh-cw" :class="{ 'ag-busy': busy.has(a.id) }" />{{
                t('agentSettings.providers.refreshLimits')
              }}
            </button>
            <button
              v-if="can(a, AgentTerminalAction.AGENT_TERMINAL_ACTION_LOGOUT)"
              type="button"
              class="ag-link ag-link--danger"
              :aria-label="t('agentSettings.providers.logoutAria', { name: a.name })"
              @click="openTerminal(a.id, AgentTerminalAction.AGENT_TERMINAL_ACTION_LOGOUT)"
            >
              {{ t('agentSettings.providers.logout') }}
            </button>
          </div>
          <LimitsView v-if="loggedIn(a) && a.check?.limits" :limits="a.check.limits" class="pv__limits" />
        </div>
      </div>
    </template>

    <div class="ag-section-head ag-h2">
      <div>
        <h2 class="ag-h2 pv__flat">{{ t('agentSettings.providers.thirdTitle') }}</h2>
      </div>
      <button type="button" class="ag-btn ag-btn--primary" @click="editing = ''">
        <UIcon name="i-lucide-plus" />{{ t('agentSettings.providers.add') }}
      </button>
    </div>
    <div class="ag-card">
      <p v-if="loaded && !accounts.length" class="ag-empty">
        {{ t('agentSettings.providers.thirdEmpty') }}
      </p>
      <div v-for="a in accounts" :key="a.id" class="ag-row">
        <div class="ag-row__line">
          <span class="ag-avatar"><UIcon :name="vendorIcon(a.vendor)" /></span>
          <span class="ag-row__name">{{ a.name }}</span>
          <span class="ag-tag ag-tag--line">{{ t(`agentSettings.vendors.${a.vendor}`) }}</span>
          <span class="ag-muted">{{
            t('agentSettings.wizard.forAgents', { agents: agentsFor(a) })
          }}</span>
          <span
            v-if="a.proxySummary"
            class="ag-tag ag-tag--p"
            :title="
              t('agentSettings.common.viaProxy', {
                label: a.proxySummary.server || a.proxySummary.protocol,
              })
            "
          >
            <UIcon name="i-lucide-shield" />{{ t('agentSettings.providers.proxy') }}
          </span>
          <span class="ag-grow" />
          <span class="pv__status" :class="statusOf(a).tone">{{ statusOf(a).text }}</span>
          <button type="button" class="ag-link" :disabled="busy.has(a.id)" @click="test(a)">
            {{ t('agentSettings.providers.test') }}
          </button>
          <button type="button" class="ag-link" aria-haspopup="dialog" @click="editing = a.id">
            {{ t('agentSettings.common.edit') }}
          </button>
          <button type="button" class="ag-link ag-link--danger" @click="confirmRemove(a)">
            {{ t('agentSettings.common.delete') }}
          </button>
        </div>
        <div class="ag-row__sub">
          <span v-if="a.baseUrl" class="ag-mono ag-ellipsis">{{ a.baseUrl }}</span>
          <span class="ag-mono">{{
            t('agentSettings.providers.key', { last4: a.apiKeyLast4 })
          }}</span>
          <span v-if="a.models.length">{{ modelsText(a.models.map((m) => m.id)) }}</span>
          <span v-if="a.balance">{{
            t('agentSettings.providers.balance', { balance: a.balance })
          }}</span>
          <span v-if="a.sessionCount">{{
            t('agentSettings.common.sessionsUsing', { n: a.sessionCount })
          }}</span>
        </div>
      </div>
    </div>

    <ModelLimitsDialog v-if="limitsOf" :agent="limitsOf" :save="(l) => setModelLimits(limitsOf!, l)" @close="limitsOf = null" />

    <AccountWizard
      v-if="editing !== null"
      :account-id="editing"
      :agents="agents"
      :names="accounts.filter((a) => a.id !== editing).map((a) => a.name)"
      @close="editing = null"
      @saved="onSaved"
    />
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Dialog } from '@/utils/dialog'
import { PERM } from '@/config/permission'
import {
  AgentLoginState,
  AgentTerminalAction,
  type Agent,
  type AgentAccount,
} from '@/types/v1/agent_setting'
import { adapterIcon, vendorIcon } from '../../format'
import LimitsView from '../../LimitsView.vue'
import { openTerminal } from '../agents/useAgents'
import { tokensText } from '../common/tokens'
import AccountWizard from './AccountWizard.vue'
import ModelLimitsDialog from './ModelLimitsDialog.vue'
import { useProviders } from './useProviders'

defineOptions({ name: 'ProvidersSection' })

const { t } = useI18n()
const menuStore = useMenuStore()
const {
  agents,
  accounts,
  loaded,
  busy,
  putAccount,
  testAccount,
  removeAccount,
  refreshLimits,
  setModelLimits,
} = useProviders()

/** 正在改的接口（'' 为添加，null 为没开向导） */
const editing = ref<string | null>(null)
/** 正在改官方账号模型长度的 Agent */
const limitsOf = ref<Agent | null>(null)
/** 官方账号设了长度的模型：「GPT-6.3-Astra 上下文 1.05m」 */
const limitsSummary = (a: Agent) =>
  a.modelLimits
    .map((l) => {
      const name = a.check?.models.find((m) => m.id === l.model)?.name || l.model
      const parts = [
        l.contextWindow ? t('agentSettings.wizard.contextShort', { n: tokensText(l.contextWindow) }) : '',
        l.maxOutput ? t('agentSettings.wizard.outputShort', { n: tokensText(l.maxOutput) }) : '',
      ].filter(Boolean)
      return `${name} ${parts.join(' · ')}`
    })
    .join(t('agentSettings.common.listSep'))

const loggedIn = (a: Agent) => a.check?.loginState === AgentLoginState.AGENT_LOGIN_STATE_LOGGED_IN
// 登录、退出登录在悬浮终端里做，要能用本机终端
const can = (a: Agent, action: AgentTerminalAction) =>
  menuStore.hasButtonPermission(PERM.SHELL_USE) &&
  !!a.capabilities?.terminalActions.includes(action)
// 有官方账号的 Agent（服务器上没装的不列）
const loginAgents = computed(() =>
  agents.value.filter(
    (a) =>
      a.capabilities?.terminalActions.includes(AgentTerminalAction.AGENT_TERMINAL_ACTION_LOGIN) &&
      !a.check?.missing,
  ),
)

const agentsFor = (account: AgentAccount) => {
  const names = agents.value
    .filter((a) => a.capabilities?.protocols.some((p) => account.protocols.includes(p)))
    .map((a) => a.name)
  return names.length
    ? names.join(t('agentSettings.common.listSep'))
    : t('agentSettings.wizard.noAgentFits')
}

const statusOf = (a: AgentAccount) => {
  if (busy.has(a.id)) return { text: t('agentSettings.providers.testing'), tone: 'ag-busy' }
  if (!a.testedAt) return { text: t('agentSettings.providers.untested'), tone: 'ag-muted' }
  if (a.testError) return { text: t('agentSettings.providers.testFailed'), tone: 'pv__bad' }
  return { text: t('agentSettings.providers.testOk', { ms: a.latencyMs }), tone: 'pv__ok' }
}

const modelsText = (models: string[]) =>
  models.length > 1
    ? t('agentSettings.providers.modelsMore', { model: models[0], n: models.length })
    : t('agentSettings.providers.modelsOne', { model: models[0] })

const test = async (a: AgentAccount) => {
  const after = await testAccount(a.id)
  if (after.testError) feedback.error(after.testError)
}

const onSaved = (a: AgentAccount, added: boolean) => {
  editing.value = null
  putAccount(a)
  feedback.success(
    added
      ? t('agentSettings.providers.added', { name: a.name })
      : t('agentSettings.providers.saved', { name: a.name }),
  )
}

const confirmRemove = (a: AgentAccount) => {
  Dialog.confirm({
    title: t('agentSettings.providers.removeTitle', { name: a.name }),
    content: a.sessionCount
      ? t('agentSettings.providers.removeInUse', { n: a.sessionCount })
      : t('agentSettings.providers.removeContent'),
    confirmText: t('agentSettings.common.delete'),
    onConfirm: async () => {
      await removeAccount(a.id)
      feedback.success(t('agentSettings.providers.removed', { name: a.name }))
    },
  })
}
</script>

<style scoped lang="scss">
// 官方账号的额度：在账号那一行下面，和账号信息对齐
.pv__limits {
  max-width: 440px;
  margin-top: 8px;
  padding-left: 38px;
  font-size: 12.5px;
}

.pv__flat {
  margin: 0;
}

.pv__name {
  width: 130px;
}

.pv__status {
  font-size: 12px;
}

.pv__ok {
  color: var(--m-ok);
}

.pv__bad {
  color: var(--m-bad);
}
</style>
