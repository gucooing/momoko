<!-- 粘贴一段 MCP 配置 JSON 导入（认 mcpServers 的写法，也可以只贴里面那一层）；同名的跳过，导入的新会话默认开启。 -->
<template>
  <FormDialog
    :model-value="true"
    :title="t('agentSettings.mcp.importTitle')"
    :width="560"
    :loading="saving"
    :confirm-text="t('agentSettings.mcp.import')"
    @update:model-value="emit('close')"
    @confirm="submit"
  >
    <div class="ag-field">
      <label :for="uid">{{ t('agentSettings.mcp.importLabel') }}</label>
      <textarea :id="uid" v-model="json" class="ag-textarea ag-mono" rows="10" :placeholder="PLACEHOLDER" spellcheck="false" @input="error = ''" />
    </div>
    <p v-if="error" class="ag-error" role="alert">{{ error }}</p>
  </FormDialog>
</template>

<script setup lang="ts">
import { ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import FormDialog from '@/components/ui/FormDialog.vue'

defineOptions({ name: 'ImportJsonDialog' })

const PLACEHOLDER = '{\n  "mcpServers": {\n    "name": {\n      "command": "npx",\n      "args": ["-y", "package"]\n    }\n  }\n}'

const props = defineProps<{ importJson: (json: string) => Promise<string[]> }>()
const emit = defineEmits<{ close: []; imported: [names: string[]] }>()

const { t } = useI18n()
const uid = useId()
const json = ref('')
const error = ref('')
const saving = ref(false)

const submit = async () => {
  if (!json.value.trim()) {
    error.value = t('agentSettings.mcp.importEmpty')
    return
  }
  saving.value = true
  try {
    emit('imported', await props.importJson(json.value))
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    saving.value = false
  }
}
</script>
