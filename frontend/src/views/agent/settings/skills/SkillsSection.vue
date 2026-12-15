<!-- 设置 · 技能：列表、添加、修改、删除；启用的在启动会话时带进去。 -->
<template>
  <section>
    <div class="ag-section-head">
      <div />
      <div ref="menuRef" class="sks__pop">
        <button type="button" class="ag-btn" aria-haspopup="menu" :aria-expanded="menuOpen" @click="menuOpen = !menuOpen">
          <UIcon name="i-lucide-upload" />{{ t('agentSettings.skills.import') }}
        </button>
        <div v-if="menuOpen" class="sks__menu" role="menu" :aria-label="t('agentSettings.skills.importMenu')" @keydown.esc="menuOpen = false">
          <button v-for="s in SOURCES" :key="s.source" type="button" role="menuitem" @click="openImport(s.source)">
            <UIcon :name="s.icon" />{{ t(`agentSettings.skills.importFrom.${s.source}`) }}
          </button>
        </div>
      </div>
      <button type="button" class="ag-btn ag-btn--primary" @click="editing = ''">
        <UIcon name="i-lucide-plus" />{{ t('agentSettings.skills.addTitle') }}
      </button>
    </div>
    <div class="ag-card">
      <p v-if="loaded && !skills.length" class="ag-empty">{{ t('agentSettings.skills.empty') }}</p>
      <div v-for="s in skills" :key="s.id" class="ag-row">
        <div class="ag-row__line">
          <UIcon name="i-lucide-book-open" />
          <span class="ag-mono ag-row__name">{{ s.name }}</span>
          <span class="ag-muted ag-ellipsis">{{ s.description || t('agentSettings.common.noDescription') }}</span>
          <span class="ag-grow" />
          <label class="sks__check">
            <input type="checkbox" :checked="s.enabled" :aria-label="t('agentSettings.common.enableAria', { name: s.name })" @change="toggle(s)" />
            {{ t('agentSettings.common.enabled') }}
          </label>
          <button type="button" class="ag-link" @click="editing = s.id">{{ t('agentSettings.common.edit') }}</button>
          <button type="button" class="ag-link ag-link--danger" @click="confirmRemove(s)">{{ t('agentSettings.common.delete') }}</button>
        </div>
        <div class="ag-row__sub">{{ t(`agentSettings.skills.sources.${s.source}`) }} · {{ t('agentSettings.skills.fileCount', { n: s.fileCount }) }}</div>
      </div>
    </div>

    <SkillDialog v-if="editing !== null" :skill-id="editing" :detail="detail" :save="save" @close="editing = null" @saved="onSaved" />
    <SkillImportDialog
      v-if="importSource"
      :source="importSource"
      :import-from="importFrom"
      :import-zip="importZip"
      @close="importSource = null"
      @imported="onImported"
    />
  </section>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { onClickOutside } from '@vueuse/core'
import { Dialog } from '@/utils/dialog'
import { AgentSkillSource, type AgentSkill, type ImportAgentSkillsResponse } from '@/types/v1/agent_setting'
import SkillDialog from './SkillDialog.vue'
import SkillImportDialog from './SkillImportDialog.vue'
import { useSkills } from './useSkills'

defineOptions({ name: 'SkillsSection' })

const SOURCES = [
  { source: AgentSkillSource.AGENT_SKILL_SOURCE_ZIP, icon: 'i-lucide-file-archive' },
  { source: AgentSkillSource.AGENT_SKILL_SOURCE_GIT, icon: 'i-lucide-git-branch' },
  { source: AgentSkillSource.AGENT_SKILL_SOURCE_DIR, icon: 'i-lucide-folder' },
]

const { t } = useI18n()
const { skills, loaded, detail, save, remove, setEnabled, importFrom, importZip } = useSkills()

const editing = ref<string | null>(null)
const importSource = ref<AgentSkillSource | null>(null)
const menuOpen = ref(false)
const menuRef = ref<HTMLElement>()
onClickOutside(menuRef, () => (menuOpen.value = false))

const openImport = (source: AgentSkillSource) => {
  menuOpen.value = false
  importSource.value = source
}

const toggle = async (s: AgentSkill) => {
  const on = !s.enabled
  await setEnabled(s, on)
  feedback.success(on ? t('agentSettings.skills.enabledToast', { name: s.name }) : t('agentSettings.skills.disabledToast', { name: s.name }))
}

const onSaved = (s: AgentSkill, added: boolean) => {
  editing.value = null
  feedback.success(added ? t('agentSettings.skills.created', { name: s.name }) : t('agentSettings.skills.saved', { name: s.name }))
}

const onImported = (r: ImportAgentSkillsResponse) => {
  importSource.value = null
  feedback.success(t('agentSettings.skills.imported', { names: r.imported.join(t('agentSettings.common.listSep')) }))
}

const confirmRemove = (s: AgentSkill) => {
  Dialog.confirm({
    title: t('agentSettings.skills.removeTitle', { name: s.name }),
    content: t('agentSettings.skills.removeContent', { name: s.name }),
    confirmText: t('agentSettings.common.delete'),
    onConfirm: async () => {
      await remove(s.id)
      feedback.success(t('agentSettings.skills.removed', { name: s.name }))
    },
  })
}
</script>

<style scoped lang="scss">

.sks__pop {
  position: relative;
}

.sks__menu {
  position: absolute;
  top: calc(100% + 4px);
  right: 0;
  z-index: 10;
  display: flex;
  flex-direction: column;
  min-width: 200px;
  padding: 4px;
  border: 1px solid var(--m-line);
  border-radius: 10px;
  background: var(--m-s);
  box-shadow: 0 8px 24px rgb(0 0 0 / 12%);

  button {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 30px;
    padding: 0 10px;
    border: 0;
    border-radius: 8px;
    text-align: left;
    cursor: pointer;
    background: none;

    &:hover {
      background: var(--m-s2);
    }
  }
}

.sks__check {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12.5px;
  color: var(--m-ink2);
  cursor: pointer;
}
</style>
