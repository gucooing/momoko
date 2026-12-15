<!-- 侧边栏 · 子智能体：这个会话里所有的子智能体（进行中的在上，完成、失败、停下的在下面）。点一个就在这里看它自己的整段对话
     （打开时读一次它的那份记录，跑着时推过来的接在后面），能返回列表。open 是一打开就进去的那一个。 -->
<template>
  <div v-if="current" class="sa">
    <div class="sa__bar">
      <button type="button" class="ag-icon-btn" :title="t('agentWorkspace.side.back')" :aria-label="t('agentWorkspace.side.back')" @click="current = ''">
        <UIcon name="i-lucide-arrow-left" />
      </button>
      <strong class="ag-ellipsis">{{ run?.title || run?.definition }}</strong>
      <span class="ag-grow" />
      <button v-if="run && running(run) && run.taskId" type="button" class="ag-link ag-link--danger" @click="thread.stopTask(run.taskId)">
        {{ t('agentWorkspace.tool.stop') }}
      </button>
    </div>
    <p v-if="loading" class="ag-hint ag-busy">{{ t('agentWorkspace.common.loading') }}</p>
    <div class="sa__items">
      <ItemRow
        v-for="item in thread.childrenOf(current)"
        :key="item.key"
        :item="item"
        :agent-name="run?.definition || run?.title || ''"
        :caps="undefined"
        :tool-output="thread.toolOutput"
        @respond="(r) => thread.respond(r)"
        @stop-task="(taskId) => thread.stopTask(taskId)"
        @copy="copyTextToClipboard"
        @open-subagent="enter"
      />
    </div>
  </div>

  <div v-else class="sa">
    <p v-if="!thread.subagents.value.length" class="ag-hint sa__empty">{{ t('agentWorkspace.side.noSubagents') }}</p>
    <template v-for="g in groups" :key="g.key">
      <div v-if="g.items.length" class="sa__group">{{ t(`agentWorkspace.side.${g.key}`, { n: g.items.length }) }}</div>
      <div v-for="r in g.items" :key="r.id" class="sa__row">
        <button type="button" class="sa__enter" @click="enter(r.id)">
          <span class="sa__dot" :class="toneOf(r)" />
          <span class="ag-ellipsis">{{ r.title || r.definition }}</span>
          <span class="ag-grow" />
          <span class="ag-muted sa__state">{{ t(`agentWorkspace.subagent.status.${r.status}`) }}</span>
          <UIcon name="i-lucide-chevron-right" class="sa__chev" />
        </button>
        <button v-if="running(r) && r.taskId" type="button" class="ag-link ag-link--danger sa__stop" @click="thread.stopTask(r.taskId)">
          {{ t('agentWorkspace.tool.stop') }}
        </button>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { copyTextToClipboard } from '@/utils/file'
import { AgentSubagentStatus, type AgentSubagentRun } from '@/types/v1/agent'
import ItemRow from '../conversation/ItemRow.vue'
import type { ThreadState } from '../useThread'

defineOptions({ name: 'SubagentPane' })

const props = defineProps<{ thread: ThreadState; open?: string }>()

const { t } = useI18n()
const current = ref('')
const loading = ref(false)

const running = (r: AgentSubagentRun) => r.status === AgentSubagentStatus.AGENT_SUBAGENT_STATUS_RUNNING
const toneOf = (r: AgentSubagentRun) =>
  running(r) ? 'is-run' : r.status === AgentSubagentStatus.AGENT_SUBAGENT_STATUS_COMPLETED ? 'is-ok' : 'is-bad'

const groups = computed(() => [
  { key: 'subagentsRunning', items: props.thread.subagents.value.filter(running) },
  { key: 'subagentsEnded', items: props.thread.subagents.value.filter((r) => !running(r)).reverse() },
])

const run = computed(() => props.thread.subagents.value.find((r) => r.id === current.value))

/** 进到一个子智能体：读它自己的那份对话 */
const enter = async (id: string) => {
  current.value = id
  loading.value = true
  try {
    await props.thread.loadSubagent(id)
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  if (props.open) void enter(props.open)
})
</script>

<style scoped lang="scss">
.sa {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 12px;
}

.sa__empty {
  padding: 24px 4px;
}

.sa__bar {
  position: sticky;
  top: -12px;
  z-index: 1;
  display: flex;
  align-items: center;
  gap: 6px;
  margin: -12px -12px 6px;
  padding: 8px 12px 8px 6px;
  border-bottom: 1px solid var(--m-line);
  background: var(--m-s);
}

.sa__state {
  flex: none;
  font-size: 12px;
}

.sa__items {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.sa__group {
  margin-top: 6px;
  padding: 0 2px;
  font-size: 12.5px;
  color: var(--m-ink2);
}

.sa__row {
  display: flex;
  align-items: center;
  border-radius: 12px;
  background: var(--m-s2);

  &:hover {
    filter: brightness(1.08);
  }
}

.sa__enter {
  display: flex;
  flex: 1;
  min-width: 0;
  align-items: center;
  gap: 8px;
  min-height: 42px;
  padding: 0 12px;
  border: 0;
  text-align: left;
  color: var(--m-ink);
  cursor: pointer;
  background: none;
}

.sa__stop {
  flex: none;
  margin-right: 12px;
}

.sa__chev {
  flex: none;
  color: var(--m-ink2);
}

.sa__dot {
  flex: none;
  width: 7px;
  height: 7px;
  border-radius: 50%;

  &.is-run {
    background: var(--m-p);
    animation: ag-pulse 1.2s ease-in-out infinite;
  }

  &.is-ok {
    background: var(--m-ok);
  }

  &.is-bad {
    background: var(--m-bad);
  }
}
</style>
