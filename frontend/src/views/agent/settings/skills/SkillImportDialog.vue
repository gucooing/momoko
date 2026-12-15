<!-- 导入技能：上传压缩包、从 Git 地址、或服务器上已有的目录。每个带 SKILL.md 的目录算一个技能，同名的跳过。 -->
<template>
  <FormDialog
    :model-value="true"
    :title="t(`agentSettings.skills.importTitles.${source}`)"
    :width="540"
    :loading="saving"
    :confirm-text="t('agentSettings.skills.import')"
    @update:model-value="emit('close')"
    @confirm="submit"
  >
    <template v-if="source === AgentSkillSource.AGENT_SKILL_SOURCE_ZIP">
      <div class="si__pick">
        <button type="button" class="ag-btn" @click="fileInput?.click()"><UIcon name="i-lucide-upload" />{{ t('agentSettings.skills.pickZip') }}</button>
        <span class="ag-mono ag-muted">{{ file ? `${file.name} · ${formatFileSize(file.size)}` : t('agentSettings.skills.notPicked') }}</span>
        <input ref="fileInput" type="file" accept=".zip,application/zip" hidden @change="onPicked" />
      </div>
    </template>
    <div v-else class="ag-field">
      <label :for="uid">{{ source === AgentSkillSource.AGENT_SKILL_SOURCE_GIT ? t('agentSettings.skills.gitUrl') : t('agentSettings.skills.dir') }}</label>
      <input
        :id="uid"
        v-model="location"
        class="ag-input ag-mono"
        :placeholder="source === AgentSkillSource.AGENT_SKILL_SOURCE_GIT ? t('agentSettings.skills.gitPlaceholder') : t('agentSettings.skills.dirPlaceholder')"
        spellcheck="false"
        @input="error = ''"
        @keydown.enter="submit"
      />
    </div>
    <p v-if="error" class="ag-error" role="alert">{{ error }}</p>
  </FormDialog>
</template>

<script setup lang="ts">
import { ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import FormDialog from '@/components/ui/FormDialog.vue'
import { formatFileSize } from '@/utils/file'
import { AgentSkillSource, type ImportAgentSkillsResponse } from '@/types/v1/agent_setting'

defineOptions({ name: 'SkillImportDialog' })

const props = defineProps<{
  source: AgentSkillSource
  importFrom: (source: AgentSkillSource, location: string) => Promise<ImportAgentSkillsResponse>
  importZip: (file: File, fallback: string) => Promise<ImportAgentSkillsResponse>
}>()
const emit = defineEmits<{ close: []; imported: [result: ImportAgentSkillsResponse] }>()

const { t } = useI18n()
const uid = useId()
const fileInput = ref<HTMLInputElement>()
const file = ref<File>()
const location = ref('')
const error = ref('')
const saving = ref(false)

const onPicked = (e: Event) => {
  const input = e.target as HTMLInputElement
  file.value = input.files?.[0]
  input.value = ''
  error.value = ''
}

const check = () => {
  if (props.source === AgentSkillSource.AGENT_SKILL_SOURCE_ZIP) return file.value ? '' : t('agentSettings.skills.zipEmpty')
  const v = location.value.trim()
  if (props.source === AgentSkillSource.AGENT_SKILL_SOURCE_GIT) {
    if (!v) return t('agentSettings.skills.gitEmpty')
    if (!/^(https:\/\/|git@)/.test(v)) return t('agentSettings.skills.gitScheme')
    return ''
  }
  return v ? '' : t('agentSettings.skills.dirEmpty')
}

const submit = async () => {
  error.value = check()
  if (error.value || saving.value) return
  saving.value = true
  try {
    const r =
      props.source === AgentSkillSource.AGENT_SKILL_SOURCE_ZIP && file.value
        ? await props.importZip(file.value, t('agentSettings.skills.uploadFailed'))
        : await props.importFrom(props.source, location.value.trim())
    if (!r.imported.length) {
      error.value = t('agentSettings.skills.nothingImported')
      return
    }
    emit('imported', r)
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    saving.value = false
  }
}
</script>

<style scoped lang="scss">
.si__pick {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: 12px;
}
</style>
