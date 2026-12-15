<!-- 设置 · MCP 服务器：列表、添加、修改、删除；启用的在启动会话时带进去。 -->
<template>
  <section>
    <div class="ag-section-head">
      <div />
      <button type="button" class="ag-btn" @click="importing = true">{{ t('agentSettings.mcp.importTitle') }}</button>
      <button type="button" class="ag-btn ag-btn--primary" @click="editing = ''">
        <UIcon name="i-lucide-plus" />{{ t('agentSettings.mcp.addTitle') }}
      </button>
    </div>
    <div class="ag-card">
      <p v-if="loaded && !servers.length" class="ag-empty">{{ t('agentSettings.mcp.empty') }}</p>
      <div v-for="s in servers" :key="s.id" class="ag-row">
        <div class="ag-row__line">
          <UIcon name="i-lucide-plug" />
          <span class="ag-mono ag-row__name">{{ s.name }}</span>
          <span class="ag-tag">{{ t(`agentSettings.mcp.transportShort.${s.transport}`) }}</span>
          <span class="ag-muted">{{ s.description || t('agentSettings.common.noDescription') }}</span>
          <span class="ag-grow" />
          <label class="mc__check">
            <input type="checkbox" :checked="s.defaultOn" :aria-label="t('agentSettings.mcp.defaultOnAria', { name: s.name })" @change="toggleDefault(s)" />
            {{ t('agentSettings.mcp.defaultOn') }}
          </label>
          <button type="button" class="ag-link" :aria-label="t('agentSettings.common.editAria', { name: s.name })" @click="editing = s.id">
            {{ t('agentSettings.common.edit') }}
          </button>
          <button type="button" class="ag-link ag-link--danger" :aria-label="t('agentSettings.common.deleteAria', { name: s.name })" @click="confirmRemove(s)">
            {{ t('agentSettings.common.delete') }}
          </button>
        </div>
        <div class="ag-row__sub ag-mono ag-ellipsis">{{ targetOf(s) }}</div>
      </div>
    </div>

    <ServerDialog v-if="editing !== null" :server-id="editing" :detail="detail" :save="save" @close="editing = null" @saved="onSaved" />
    <ImportJsonDialog v-if="importing" :import-json="importJson" @close="importing = false" @imported="onImported" />
  </section>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Dialog } from '@/utils/dialog'
import { AgentMcpTransport, type AgentServer } from '@/types/v1/agent_setting'
import ImportJsonDialog from './ImportJsonDialog.vue'
import ServerDialog from './ServerDialog.vue'
import { joinArgs, useServers } from './useServers'

defineOptions({ name: 'McpSection' })

const { t } = useI18n()
const { servers, loaded, detail, save, remove, setDefault, importJson } = useServers()

const editing = ref<string | null>(null)
const importing = ref(false)

const targetOf = (s: AgentServer) => {
  if (s.transport === AgentMcpTransport.AGENT_MCP_TRANSPORT_HTTP) {
    const names = s.headers.map((h) => h.name)
    return names.length ? `${s.url} · ${t('agentSettings.mcp.headerNames', { names: names.join(t('agentSettings.common.listSep')) })}` : s.url
  }
  const env = s.env.map((e) => `${e.name}=…${e.valueLast4}`).join(' ')
  return [s.command, joinArgs(s.args)].filter(Boolean).join(' ') + (env ? ` · ${env}` : '')
}

const toggleDefault = async (s: AgentServer) => {
  const on = !s.defaultOn
  await setDefault(s, on)
  feedback.success(on ? t('agentSettings.mcp.defaultOnToast', { name: s.name }) : t('agentSettings.mcp.defaultOffToast', { name: s.name }))
}

const onSaved = (s: AgentServer, added: boolean) => {
  editing.value = null
  feedback.success(added ? t('agentSettings.common.addedName', { name: s.name }) : t('agentSettings.common.savedName', { name: s.name }))
}

const onImported = (names: string[]) => {
  importing.value = false
  feedback.success(t('agentSettings.mcp.imported', { n: names.length }))
}

const confirmRemove = (s: AgentServer) => {
  Dialog.confirm({
    title: t('agentSettings.mcp.removeTitle', { name: s.name }),
    content: t('agentSettings.mcp.removeContent', { name: s.name }),
    confirmText: t('agentSettings.common.delete'),
    onConfirm: async () => {
      await remove(s.id)
      feedback.success(t('agentSettings.common.deletedName', { name: s.name }))
    },
  })
}
</script>

<style scoped lang="scss">

.mc__check {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12.5px;
  color: var(--m-ink2);
  cursor: pointer;
}
</style>
