<!-- 新建或修改一个技能：名称、说明（就是 SKILL.md 开头的 name、description）、技能里的文本文件（SKILL.md 正文
     和别的文件，左边列表右边编辑）。修改时按 id 读出来；不是文本的文件原样保留，不在这里显示。 -->
<template>
  <FormDialog
    :model-value="true"
    :title="skillId ? t('agentSettings.skills.editTitle') : t('agentSettings.skills.addTitle')"
    :width="780"
    :loading="saving"
    :confirm-text="skillId ? t('agentSettings.common.save') : t('agentSettings.skills.create')"
    @update:model-value="emit('close')"
    @confirm="submit"
  >
    <p v-if="loading" class="ag-hint ag-busy">{{ t('agentSettings.common.loading') }}</p>
    <template v-else>
      <div class="ag-field">
        <label :for="`${uid}-name`">{{ t('agentSettings.skills.name') }}</label>
        <input :id="`${uid}-name`" v-model="draft.name" class="ag-input ag-mono" :placeholder="t('agentSettings.skills.namePlaceholder')" @input="error = ''" />
      </div>
      <div class="ag-field">
        <label :for="`${uid}-desc`">{{ t('agentSettings.skills.description') }}</label>
        <input :id="`${uid}-desc`" v-model="draft.description" class="ag-input" @input="error = ''" />
      </div>
      <div class="ag-field">
        <span class="ag-field__label">{{ t('agentSettings.skills.files') }}</span>
        <div class="sk__files">
          <div class="sk__list" role="listbox" :aria-label="t('agentSettings.skills.files')">
            <button
              v-for="(f, i) in files"
              :key="i"
              type="button"
              role="option"
              class="sk__file ag-mono ag-ellipsis"
              :aria-selected="i === current"
              @click="current = i"
            >
              {{ f.path || t('agentSettings.skills.noPath') }}
            </button>
            <button type="button" class="ag-link" @click="addFile"><UIcon name="i-lucide-plus" />{{ t('agentSettings.skills.addFile') }}</button>
          </div>
          <div v-if="files[current]" class="sk__edit">
            <div class="sk__path">
              <input v-model="files[current]!.path" class="ag-input ag-mono" :disabled="current === 0" :aria-label="t('agentSettings.skills.filePath')" @input="error = ''" />
              <button v-if="current > 0" type="button" class="ag-icon-btn" :aria-label="t('agentSettings.skills.removeFile')" @click="removeFile">
                <UIcon name="i-lucide-trash-2" />
              </button>
            </div>
            <textarea v-model="files[current]!.content" class="ag-textarea ag-mono sk__content" :aria-label="t('agentSettings.skills.fileContent')" spellcheck="false" />
          </div>
        </div>
      </div>
      <p v-if="error" class="ag-error" role="alert">{{ error }}</p>
    </template>
  </FormDialog>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import FormDialog from '@/components/ui/FormDialog.vue'
import { AgentSkillSource, type AgentSkill, type AgentSkillFile } from '@/types/v1/agent_setting'

defineOptions({ name: 'SkillDialog' })

// 技能的入口文件；第一个总是它，名称、说明写在它开头
const MAIN_FILE = 'SKILL.md'
const NAME_RE = /^[a-z0-9][a-z0-9._-]*$/

const props = defineProps<{
  skillId: string
  detail: (id: string) => Promise<AgentSkill>
  save: (s: AgentSkill) => Promise<AgentSkill>
}>()
const emit = defineEmits<{ close: []; saved: [skill: AgentSkill, added: boolean] }>()

const { t } = useI18n()
const uid = useId()
const loading = ref(!!props.skillId)
const saving = ref(false)
const error = ref('')
const draft = reactive({ name: '', description: '', enabled: true })
const files = ref<AgentSkillFile[]>([{ path: MAIN_FILE, content: t('agentSettings.skills.template') }])
const current = ref(0)

onMounted(async () => {
  if (!props.skillId) return
  const s = await props.detail(props.skillId)
  Object.assign(draft, { name: s.name, description: s.description, enabled: s.enabled })
  files.value = [{ path: MAIN_FILE, content: s.body }, ...s.files.map((f) => ({ ...f }))]
  loading.value = false
})

const addFile = () => {
  let n = 1
  const name = () => (n === 1 ? 'notes.md' : `notes${n}.md`)
  while (files.value.some((f) => f.path === name())) n++
  files.value.push({ path: name(), content: '' })
  current.value = files.value.length - 1
}

const removeFile = () => {
  files.value.splice(current.value, 1)
  current.value = Math.max(0, current.value - 1)
}

const submit = async () => {
  if (saving.value || loading.value) return
  const name = draft.name.trim()
  const paths = files.value.map((f) => f.path.trim())
  if (!name) error.value = t('agentSettings.skills.nameEmpty')
  else if (!NAME_RE.test(name)) error.value = t('agentSettings.skills.nameInvalid')
  else if (!draft.description.trim()) error.value = t('agentSettings.skills.descriptionEmpty')
  else if (paths.some((p) => !p) || new Set(paths).size !== paths.length) error.value = t('agentSettings.skills.pathInvalid')
  if (error.value) return
  saving.value = true
  try {
    const [main, ...rest] = files.value
    const skill: AgentSkill = {
      id: props.skillId,
      name,
      description: draft.description.trim(),
      source: AgentSkillSource.AGENT_SKILL_SOURCE_WRITTEN,
      enabled: draft.enabled,
      body: main?.content ?? '',
      files: rest.map((f) => ({ path: f.path.trim(), content: f.content })),
      fileCount: 0,
    }
    emit('saved', await props.save(skill), !props.skillId)
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    saving.value = false
  }
}
</script>

<style scoped lang="scss">
.sk__files {
  display: grid;
  grid-template-columns: 200px minmax(0, 1fr);
  gap: 10px;
}

.sk__list {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 2px;
}

.sk__file {
  height: 28px;
  padding: 0 8px;
  border: 0;
  border-radius: 8px;
  text-align: left;
  font-size: 12.5px;
  cursor: pointer;
  background: none;

  &[aria-selected='true'] {
    color: var(--m-p);
    background: var(--m-pSoft);
  }
}

.sk__edit {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.sk__path {
  display: flex;
  gap: 6px;
}

.sk__content {
  min-height: 210px;
}
</style>
