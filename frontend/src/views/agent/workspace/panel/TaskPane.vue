<!-- 侧边栏 · 后台任务：这个会话里转到后台跑的命令，全部列出来；进行中的在上，结束的收在「已完成」下面（能折叠）。
     点开一条看命令、输出和退出码，Agent 给了输出文件的能打开看，进行中的能停下。focus 是一打开就展开的那一条。 -->
<template>
  <div class="tk">
    <p v-if="!thread.tasks.value.length" class="ag-hint tk__empty">{{ t('agentWorkspace.side.noTasks') }}</p>
    <template v-for="g in groups" :key="g.key">
      <button v-if="g.items.length" type="button" class="tk__group" :aria-expanded="!folded.has(g.key)" @click="fold(g.key)">
        {{ t(`agentWorkspace.side.${g.key}`, { n: g.items.length }) }}
        <UIcon :name="folded.has(g.key) ? 'i-lucide-chevron-right' : 'i-lucide-chevron-down'" />
      </button>
      <template v-if="!folded.has(g.key)">
        <div v-for="task in g.items" :key="task.id" class="tk__item">
          <button type="button" class="tk__head" :aria-expanded="open.has(task.id)" @click="toggle(task.id)">
            <span class="ag-ellipsis">{{ task.description || task.command || task.name }}</span>
            <UIcon :name="open.has(task.id) ? 'i-lucide-chevron-down' : 'i-lucide-chevron-right'" class="tk__chev" />
            <span class="ag-grow" />
            <span class="ag-muted tk__state" :class="{ 'ag-busy': running(task) }">{{ stateOf(task) }}</span>
          </button>
          <div v-if="open.has(task.id)" class="tk__body">
            <pre v-if="task.command" class="tk__pre ag-mono">$ {{ task.command }}</pre>
            <pre v-if="outputOf(task)" class="tk__pre tk__out ag-mono">{{ outputOf(task) }}</pre>
            <button v-if="task.outputFile && files" type="button" class="ag-link" @click="files.open({ name: getBaseName(task.outputFile), path: task.outputFile })">
              {{ t('agentWorkspace.tool.viewOutput') }}
            </button>
            <p v-if="task.hasExitCode" class="ag-muted ag-mono tk__exit">{{ t('agentWorkspace.side.exitCode', { code: task.exitCode }) }}</p>
            <button v-if="running(task) && task.taskId" type="button" class="ag-link ag-link--danger" @click="thread.stopTask(task.taskId)">
              {{ t('agentWorkspace.tool.stop') }}
            </button>
          </div>
        </div>
      </template>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive } from 'vue'
import { useI18n } from 'vue-i18n'
import { AgentToolStatus, type AgentToolCall } from '@/types/v1/agent'
import { getBaseName } from '@/utils/file'
import { formatDuration } from '../../format'
import { useMessageFiles } from '../filePreview'
import type { ThreadState } from '../useThread'

defineOptions({ name: 'TaskPane' })

const props = defineProps<{ thread: ThreadState; focus?: string }>()

const { t } = useI18n()
const files = useMessageFiles()
const open = reactive(new Set<string>(props.focus ? [props.focus] : []))
const folded = reactive(new Set<string>())

const running = (task: AgentToolCall) =>
  task.status === AgentToolStatus.AGENT_TOOL_STATUS_BACKGROUND || task.status === AgentToolStatus.AGENT_TOOL_STATUS_RUNNING

const groups = computed(() => [
  { key: 'tasksRunning', items: props.thread.tasks.value.filter(running) },
  { key: 'tasksDone', items: props.thread.tasks.value.filter((x) => !running(x)).reverse() },
])

const stateOf = (task: AgentToolCall) => {
  if (running(task)) return t('agentWorkspace.tool.running')
  if (task.status === AgentToolStatus.AGENT_TOOL_STATUS_STOPPED) return t('agentWorkspace.tool.stopped')
  if (task.status === AgentToolStatus.AGENT_TOOL_STATUS_FAILED) return t('agentWorkspace.tool.failed')
  return task.durationMs ? formatDuration(task.durationMs) : t('agentWorkspace.tool.done')
}

const outputOf = (task: AgentToolCall) => props.thread.toolOutput(task.id) || task.output

const toggle = (id: string) => {
  if (open.has(id)) open.delete(id)
  else open.add(id)
}
const fold = (key: string) => {
  if (folded.has(key)) folded.delete(key)
  else folded.add(key)
}
</script>

<style scoped lang="scss">
.tk {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px;
}

.tk__empty {
  padding: 24px 4px;
}

.tk__group {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  align-self: flex-start;
  padding: 4px 2px;
  border: 0;
  font-size: 12.5px;
  color: var(--m-ink2);
  cursor: pointer;
  background: none;
}

.tk__item {
  border-radius: 12px;
  background: var(--m-s2);
}

.tk__head {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  min-height: 42px;
  padding: 0 14px;
  border: 0;
  text-align: left;
  color: var(--m-ink);
  cursor: pointer;
  background: none;
}

.tk__chev {
  flex: none;
  color: var(--m-ink2);
}

.tk__state {
  flex: none;
  font-size: 12px;
}

.tk__body {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 0 14px 12px;
}

.tk__pre {
  margin: 0;
  font-size: 12px;
  white-space: pre-wrap;
  word-break: break-all;
}

.tk__out {
  max-height: 360px;
  overflow-y: auto;
  padding-top: 8px;
  border-top: 1px solid var(--m-line);
  color: var(--m-ink2);
}

.tk__exit {
  margin: 0;
  font-size: 12px;
}
</style>
