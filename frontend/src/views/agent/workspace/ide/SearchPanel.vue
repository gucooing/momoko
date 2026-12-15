<!-- IDE 的搜索：按内容搜（字面匹配，可以区分大小写），结果按文件分组，点了打开到那一行。 -->
<template>
  <div class="sp">
    <div class="sp__bar">
      <input v-model="query" class="ag-input" type="search" :placeholder="t('agentWorkspace.ide.searchPlaceholder')" :aria-label="t('agentWorkspace.ide.search')" @keydown.enter="run" />
      <button type="button" class="ag-icon-btn" :class="{ 'is-on': caseSensitive }" :aria-pressed="caseSensitive" :title="t('agentWorkspace.ide.caseSensitive')" :aria-label="t('agentWorkspace.ide.caseSensitive')" @click="caseSensitive = !caseSensitive">Aa</button>
    </div>
    <p v-if="search.searching.value" class="ag-hint ag-busy">{{ t('agentWorkspace.ide.searching') }}</p>
    <p v-else-if="ran && !groups.length" class="ag-hint">{{ t('agentWorkspace.ide.noHits') }}</p>
    <div v-for="g in groups" :key="g.path" class="sp__group">
      <div class="sp__file ag-mono ag-ellipsis">{{ g.path }}</div>
      <button v-for="h in g.hits" :key="h.line" type="button" class="sp__hit" @click="emit('open', g.path, h.line)">
        <span class="ag-muted ag-mono">{{ h.line }}</span><span class="ag-ellipsis ag-mono">{{ h.text.trim() }}</span>
      </button>
    </div>
    <p v-if="search.truncated.value" class="ag-hint">{{ t('agentWorkspace.ide.truncated') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AgentFileRoot } from '@/types/v1/agent_file'
import { useFileSearch } from './useFileTree'

defineOptions({ name: 'SearchPanel' })

const props = defineProps<{ root: AgentFileRoot }>()
const emit = defineEmits<{ open: [path: string, line: number] }>()

const { t } = useI18n()
const search = useFileSearch(props.root)
const query = ref('')
const caseSensitive = ref(false)
const ran = ref(false)

const run = async () => {
  if (!query.value.trim()) return
  await search.search(query.value, caseSensitive.value)
  ran.value = true
}

const groups = computed(() => {
  const map = new Map<string, { line: number; text: string }[]>()
  for (const h of search.hits.value) map.set(h.path, [...(map.get(h.path) ?? []), { line: h.line, text: h.text }])
  return [...map].map(([path, hits]) => ({ path, hits }))
})
</script>

<style scoped lang="scss">
.sp {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 8px;
  font-size: 12.5px;
}

.sp__bar {
  display: flex;
  gap: 4px;
}

.sp__file {
  margin-top: 6px;
  font-size: 12px;
  font-weight: 600;
}

.sp__hit {
  display: flex;
  gap: 8px;
  width: 100%;
  padding: 2px 4px;
  border: 0;
  border-radius: 6px;
  text-align: left;
  font-size: 12px;
  cursor: pointer;
  background: none;

  &:hover {
    background: var(--m-s2);
  }
}
</style>
