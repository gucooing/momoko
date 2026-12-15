<!-- 选服务器上的一个目录（弹窗）：一层一层往下点，双击直接选；Windows 的盘符根目录往上一级是盘符列表。 -->
<template>
  <FormDialog
    :model-value="true"
    :title="t('agentSettings.projects.pickDir')"
    :width="560"
    :confirm-text="t('agentSettings.projects.useThis')"
    @update:model-value="emit('close')"
    @confirm="pickCurrent"
  >
    <div class="dp__bar">
      <button type="button" class="ag-icon-btn" :disabled="!hasParent" :aria-label="t('agentSettings.projects.up')" @click="open(parent)">
        <UIcon name="i-lucide-arrow-up" />
      </button>
      <span class="ag-mono ag-ellipsis">{{ current || t('agentSettings.projects.roots') }}</span>
    </div>
    <div class="dp__list">
      <button v-for="d in dirs" :key="d.path" type="button" class="dp__dir" @click="open(d.path)" @dblclick="emit('pick', d.path)">
        <UIcon :name="d.isGit ? 'i-lucide-git-branch' : 'i-lucide-folder'" />
        <span class="ag-ellipsis">{{ d.name }}</span>
      </button>
      <p v-if="!dirs.length" class="ag-hint">{{ t('agentSettings.projects.noSubdirs') }}</p>
    </div>
  </FormDialog>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import FormDialog from '@/components/ui/FormDialog.vue'
import type { AgentDirEntry, BrowseAgentDirsResponse } from '@/types/v1/agent_setting'

defineOptions({ name: 'DirPicker' })

const props = defineProps<{ start: string; browse: (path: string) => Promise<BrowseAgentDirsResponse> }>()
const emit = defineEmits<{ pick: [path: string]; close: [] }>()

const { t } = useI18n()
const current = ref('')
const parent = ref('')
const hasParent = ref(false)
const dirs = ref<AgentDirEntry[]>([])

const open = async (path: string) => {
  const r = await props.browse(path)
  current.value = r.path
  parent.value = r.parent
  hasParent.value = r.hasParent
  dirs.value = r.dirs
}

// 盘符列表这一层不能选
const pickCurrent = () => {
  if (current.value) emit('pick', current.value)
}

onMounted(() => void open(props.start))
</script>

<style scoped lang="scss">
.dp__bar {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 6px;
}

.dp__list {
  display: flex;
  flex-direction: column;
  height: min(50vh, 420px);
  overflow-y: auto;
}

.dp__dir {
  display: flex;
  flex: none;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 8px;
  border: 0;
  border-radius: 8px;
  text-align: left;
  cursor: pointer;
  background: none;

  &:hover {
    background: var(--m-s2);
  }
}
</style>
