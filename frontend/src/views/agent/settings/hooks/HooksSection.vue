<!-- 设置 · 钩子：列表、添加、修改、删除；启用的在启动会话时带进去。 -->
<template>
  <section>
    <div class="ag-section-head">
      <div />
      <button type="button" class="ag-btn ag-btn--primary" @click="editing = ''">
        <UIcon name="i-lucide-plus" />{{ t('agentSettings.hooks.addTitle') }}
      </button>
    </div>
    <div class="ag-card">
      <p v-if="loaded && !hooks.length" class="ag-empty">{{ t('agentSettings.hooks.empty') }}</p>
      <div v-for="h in hooks" :key="h.id" class="ag-row">
        <div class="ag-row__line">
          <UIcon name="i-lucide-anchor" />
          <span class="ag-row__name">{{ t(`agentSettings.hookEvents.${h.event}`) }}</span>
          <span v-if="h.matcher" class="ag-tag ag-tag--line ag-mono" :title="t('agentSettings.hooks.matcherTitle')">{{ h.matcher }}</span>
          <span class="ag-muted">{{ h.timeout ? t('agentSettings.hooks.timeoutIs', { n: h.timeout }) : t('agentSettings.hooks.timeoutDefault') }}</span>
          <span class="ag-grow" />
          <label class="hks__check">
            <input type="checkbox" :checked="h.enabled" :aria-label="t('agentSettings.hooks.enableAria', { event: t(`agentSettings.hookEvents.${h.event}`) })" @change="toggle(h)" />
            {{ t('agentSettings.common.enabled') }}
          </label>
          <button type="button" class="ag-link" @click="editing = h.id">{{ t('agentSettings.common.edit') }}</button>
          <button type="button" class="ag-link ag-link--danger" @click="confirmRemove(h)">{{ t('agentSettings.common.delete') }}</button>
        </div>
        <div class="ag-row__sub ag-mono ag-ellipsis">{{ h.command }}</div>
      </div>
    </div>

    <HookDialog v-if="editing !== null" :hook-id="editing" :detail="detail" :save="save" @close="editing = null" @saved="onSaved" />
  </section>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Dialog } from '@/utils/dialog'
import type { AgentHook } from '@/types/v1/agent_setting'
import HookDialog from './HookDialog.vue'
import { useHooks } from './useHooks'

defineOptions({ name: 'HooksSection' })

const { t } = useI18n()
const { hooks, loaded, detail, save, remove, setEnabled } = useHooks()
const editing = ref<string | null>(null)

const eventName = (h: AgentHook) => t(`agentSettings.hookEvents.${h.event}`)

const toggle = async (h: AgentHook) => {
  const on = !h.enabled
  await setEnabled(h, on)
  feedback.success(on ? t('agentSettings.hooks.enabledToast', { event: eventName(h) }) : t('agentSettings.hooks.disabledToast', { event: eventName(h) }))
}

const onSaved = (h: AgentHook, added: boolean) => {
  editing.value = null
  feedback.success(added ? t('agentSettings.hooks.added', { event: eventName(h) }) : t('agentSettings.hooks.saved', { event: eventName(h) }))
}

const confirmRemove = (h: AgentHook) => {
  Dialog.confirm({
    title: t('agentSettings.hooks.removeTitle'),
    content: t('agentSettings.hooks.removeContent', { event: eventName(h), command: h.command }),
    confirmText: t('agentSettings.common.delete'),
    onConfirm: async () => {
      await remove(h.id)
      feedback.success(t('agentSettings.hooks.removed', { event: eventName(h) }))
    },
  })
}
</script>

<style scoped lang="scss">

.hks__check {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12.5px;
  color: var(--m-ink2);
  cursor: pointer;
}
</style>
