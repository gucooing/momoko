<!-- 添加或修改一个 MCP 服务器：名称、说明、传输方式（命令或 HTTP）、命令和参数或地址、
     环境变量或请求头（值加密保存，留空不改）、新会话默认开不开。修改时按 id 读出来。 -->
<template>
  <FormDialog
    :model-value="true"
    :title="serverId ? t('agentSettings.mcp.editTitle') : t('agentSettings.mcp.addTitle')"
    :width="620"
    :loading="saving"
    :confirm-text="serverId ? t('agentSettings.common.save') : t('agentSettings.common.add')"
    @update:model-value="emit('close')"
    @confirm="submit"
  >
    <p v-if="loading" class="ag-hint ag-busy">{{ t('agentSettings.common.loading') }}</p>
    <template v-else>
      <div class="ag-field">
        <label :for="`${uid}-name`">{{ t('agentSettings.mcp.name') }}</label>
        <input :id="`${uid}-name`" v-model="draft.name" class="ag-input ag-mono" :placeholder="t('agentSettings.mcp.namePlaceholder')" @input="error = ''" />
      </div>
      <div class="ag-field">
        <label :for="`${uid}-desc`">{{ t('agentSettings.mcp.description') }}</label>
        <input :id="`${uid}-desc`" v-model="draft.description" class="ag-input" />
      </div>
      <div class="ag-field">
        <span class="ag-field__label">{{ t('agentSettings.mcp.transport') }}</span>
        <div class="ag-seg" role="group" :aria-label="t('agentSettings.mcp.transport')">
          <button
            v-for="tr in TRANSPORTS"
            :key="tr"
            type="button"
            :aria-pressed="draft.transport === tr"
            @click="draft.transport = tr"
          >
            {{ t(`agentSettings.mcp.transports.${tr}`) }}
          </button>
        </div>
      </div>
      <template v-if="draft.transport === AgentMcpTransport.AGENT_MCP_TRANSPORT_STDIO">
        <div class="ag-field">
          <label :for="`${uid}-cmd`">{{ t('agentSettings.mcp.command') }}</label>
          <input :id="`${uid}-cmd`" v-model="draft.command" class="ag-input ag-mono" :placeholder="t('agentSettings.mcp.commandPlaceholder')" spellcheck="false" @input="error = ''" />
        </div>
        <div class="ag-field">
          <label :for="`${uid}-args`">{{ t('agentSettings.mcp.args') }}</label>
          <input :id="`${uid}-args`" v-model="draft.args" class="ag-input ag-mono" :placeholder="t('agentSettings.mcp.argsPlaceholder')" spellcheck="false" />
        </div>
        <div class="ag-field">
          <span class="ag-field__label">{{ t('agentSettings.mcp.env') }}</span>
          <SecretRows v-model="draft.env" :name-placeholder="t('agentSettings.mcp.envName')" :value-placeholder="t('agentSettings.mcp.envValue')" />
        </div>
      </template>
      <template v-else>
        <div class="ag-field">
          <label :for="`${uid}-url`">{{ t('agentSettings.mcp.url') }}</label>
          <input :id="`${uid}-url`" v-model="draft.url" class="ag-input ag-mono" placeholder="https://…/mcp" spellcheck="false" @input="error = ''" />
        </div>
        <div class="ag-field">
          <span class="ag-field__label">{{ t('agentSettings.mcp.headers') }}</span>
          <SecretRows v-model="draft.headers" :name-placeholder="t('agentSettings.mcp.headerName')" :value-placeholder="t('agentSettings.mcp.headerValue')" />
        </div>
      </template>
      <label class="ag-field sd__check">
        <span><input v-model="draft.defaultOn" type="checkbox" /> {{ t('agentSettings.mcp.defaultOn') }}</span>
      </label>
      <p v-if="error" class="ag-error" role="alert">{{ error }}</p>
    </template>
  </FormDialog>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import FormDialog from '@/components/ui/FormDialog.vue'
import { AgentMcpTransport, type AgentSecretEntry, type AgentServer } from '@/types/v1/agent_setting'
import SecretRows from '../common/SecretRows.vue'
import { joinArgs, splitArgs } from './useServers'

defineOptions({ name: 'ServerDialog' })

const TRANSPORTS = [AgentMcpTransport.AGENT_MCP_TRANSPORT_STDIO, AgentMcpTransport.AGENT_MCP_TRANSPORT_HTTP]

const props = defineProps<{
  serverId: string
  detail: (id: string) => Promise<AgentServer>
  save: (s: AgentServer) => Promise<AgentServer>
}>()
const emit = defineEmits<{ close: []; saved: [server: AgentServer, added: boolean] }>()

const { t } = useI18n()
const uid = useId()
const loading = ref(!!props.serverId)
const saving = ref(false)
const error = ref('')
const draft = reactive({
  name: '',
  description: '',
  transport: AgentMcpTransport.AGENT_MCP_TRANSPORT_STDIO as AgentMcpTransport,
  command: '',
  args: '',
  url: '',
  env: [] as AgentSecretEntry[],
  headers: [] as AgentSecretEntry[],
  defaultOn: true,
})

onMounted(async () => {
  if (!props.serverId) return
  const s = await props.detail(props.serverId)
  Object.assign(draft, {
    name: s.name,
    description: s.description,
    transport: s.transport,
    command: s.command,
    args: joinArgs(s.args),
    url: s.url,
    env: s.env.map((e) => ({ ...e })),
    headers: s.headers.map((e) => ({ ...e })),
    defaultOn: s.defaultOn,
  })
  loading.value = false
})

const entries = (rows: AgentSecretEntry[]) =>
  rows.filter((r) => r.name.trim()).map((r) => ({ name: r.name.trim(), value: r.value, valueLast4: '' }))

const submit = async () => {
  if (saving.value || loading.value) return
  const stdio = draft.transport === AgentMcpTransport.AGENT_MCP_TRANSPORT_STDIO
  if (!draft.name.trim()) error.value = t('agentSettings.mcp.nameEmpty')
  else if (stdio && !draft.command.trim()) error.value = t('agentSettings.mcp.commandEmpty')
  else if (!stdio && !draft.url.trim()) error.value = t('agentSettings.mcp.urlEmpty')
  else if (!stdio && !/^https?:\/\//.test(draft.url.trim())) error.value = t('agentSettings.mcp.urlScheme')
  if (error.value) return
  saving.value = true
  try {
    const server: AgentServer = {
      id: props.serverId,
      name: draft.name.trim(),
      description: draft.description.trim(),
      transport: draft.transport,
      command: stdio ? draft.command.trim() : '',
      args: stdio ? splitArgs(draft.args) : [],
      url: stdio ? '' : draft.url.trim(),
      env: stdio ? entries(draft.env) : [],
      headers: stdio ? [] : entries(draft.headers),
      defaultOn: draft.defaultOn,
    }
    emit('saved', await props.save(server), !props.serverId)
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    saving.value = false
  }
}
</script>

<style scoped lang="scss">
.sd__check {
  cursor: pointer;
}
</style>
