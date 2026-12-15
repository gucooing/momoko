<!-- 添加 ACP Agent（名称、启动命令），或修改：ACP Agent 的名称、启动命令和代理，Claude Code、Codex 只有代理。
     修改时按 id 读完整的设置。 -->
<template>
  <FormDialog
    :model-value="true"
    :title="agentId ? t('agentSettings.agents.editTitle', { name: draft.name }) : t('agentSettings.agents.addTitle')"
    :width="560"
    :loading="saving"
    :confirm-text="agentId ? t('agentSettings.common.save') : t('agentSettings.common.add')"
    @update:model-value="emit('close')"
    @confirm="submit"
  >
    <p v-if="loading" class="ag-hint ag-busy">{{ t('agentSettings.common.loading') }}</p>
    <template v-else>
      <template v-if="acp">
        <div class="ag-field">
          <label :for="`${uid}-name`">{{ t('agentSettings.agents.name') }}</label>
          <input :id="`${uid}-name`" v-model="draft.name" class="ag-input" @input="error = ''" @keydown.enter="submit" />
        </div>
        <div class="ag-field">
          <label :for="`${uid}-cmd`">{{ t('agentSettings.agents.command') }}</label>
          <input :id="`${uid}-cmd`" v-model="draft.command" class="ag-input ag-mono" spellcheck="false" @input="error = ''" @keydown.enter="submit" />
        </div>
      </template>

      <template v-if="agentId && sandbox.supported.value">
        <h3 class="ag-h2">{{ t('agentSettings.agents.proxyTitle') }}</h3>
        <ProxyEditor
          v-model="draft.proxy"
          :testing="proxyTest.testing.value"
          :result="proxyTest.result.value"
          :sandbox-missing="sandbox.missing.value"
          @changed="onProxyChanged"
          @test="testProxy"
        />
      </template>

      <p v-if="error" class="ag-error" role="alert">{{ error }}</p>
    </template>
  </FormDialog>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import FormDialog from '@/components/ui/FormDialog.vue'
import { AgentAdapter, type Agent } from '@/types/v1/agent_setting'
import ProxyEditor from '../common/ProxyEditor.vue'
import { cleanProxy, emptyProxy, proxyValid, useProxyTest, useSandbox } from '../common/useSandbox'

defineOptions({ name: 'AgentDialog' })

const props = defineProps<{
  /** 修改哪个 Agent；空为添加 ACP Agent */
  agentId: string
  detail: (id: string) => Promise<Agent>
  save: (a: Agent) => Promise<Agent>
}>()
const emit = defineEmits<{ close: []; saved: [agent: Agent, added: boolean] }>()

const { t } = useI18n()
const uid = useId()
const sandbox = useSandbox()
const proxyTest = useProxyTest()

const loading = ref(!!props.agentId)
const saving = ref(false)
const error = ref('')
/** 名称和启动命令只有 ACP Agent 有 */
const acp = ref(!props.agentId)
const draft = reactive({ name: '', command: '', proxy: emptyProxy() })
let base: Agent | null = null

onMounted(async () => {
  if (!props.agentId) return
  await sandbox.load()
  base = await props.detail(props.agentId)
  acp.value = base.adapter === AgentAdapter.AGENT_ADAPTER_ACP
  draft.name = base.name
  draft.command = base.command
  draft.proxy = { ...emptyProxy(), ...base.proxy }
  loading.value = false
})

const onProxyChanged = () => {
  proxyTest.clear()
  error.value = ''
}

const testProxy = () => {
  if (props.agentId) void proxyTest.test(cleanProxy(draft.proxy), { agentId: props.agentId })
}

const submit = async () => {
  if (saving.value || loading.value) return
  if (acp.value && !draft.name.trim()) {
    error.value = t('agentSettings.agents.nameEmpty')
    return
  }
  if (acp.value && !draft.command.trim()) {
    error.value = t('agentSettings.agents.commandEmpty')
    return
  }
  if (!proxyValid(draft.proxy)) {
    error.value = t('agentSettings.proxy.invalid')
    return
  }
  saving.value = true
  try {
    const agent: Agent = {
      id: props.agentId,
      name: acp.value ? draft.name.trim() : '',
      adapter: base?.adapter ?? AgentAdapter.AGENT_ADAPTER_ACP,
      command: acp.value ? draft.command.trim() : '',
      proxy: cleanProxy(draft.proxy),
      proxySummary: undefined,
      check: undefined,
      capabilities: undefined,
      sessionCount: 0,
      // 模型长度另外设（模型供应商里），保存 Agent 时不动它
      modelLimits: base?.modelLimits ?? [],
    }
    emit('saved', await props.save(agent), !props.agentId)
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    saving.value = false
  }
}
</script>
