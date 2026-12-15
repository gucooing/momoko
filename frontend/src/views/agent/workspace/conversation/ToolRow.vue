<!-- 工具调用：一行标题（读了哪些文件、跑了什么命令、搜了什么、看了哪张图）和结果，点开看命令、改动、输出和图片。
     怎么显示看 toolView（命令按 Agent 自己拆成的几步来）；看的图片展开时才读。后台跑着的能停下，
     输出写在文件里的（Agent 给了输出文件）能打开看。 -->
<template>
  <div class="tr">
    <button type="button" class="tr__head" :aria-expanded="open" @click="toggle">
      <UIcon :name="open ? 'i-lucide-chevron-down' : 'i-lucide-chevron-right'" class="tr__chev" />
      <UIcon :name="icon" />
      <span class="tr__title ag-ellipsis">{{ title }}</span>
      <span class="tr__result ag-mono" :class="[result.tone, { 'ag-busy': running }]">{{ result.text }}</span>
    </button>
    <button v-if="tool.taskId && tool.status === AgentToolStatus.AGENT_TOOL_STATUS_BACKGROUND" type="button" class="ag-link tr__stop" @click="emit('stopTask', tool.taskId)">
      {{ t('agentWorkspace.tool.stop') }}
    </button>
    <div v-if="open" class="tr__body">
      <p v-if="tool.description" class="tr__desc">{{ tool.description }}</p>
      <template v-if="tool.actions.length">
        <div v-for="(a, i) in tool.actions" :key="i" class="tr__line ag-mono">$ {{ a.command }}</div>
        <div class="tr__line tr__raw ag-mono" :title="tool.command">{{ tool.command }}</div>
      </template>
      <div v-else-if="tool.command" class="tr__line ag-mono">$ {{ tool.command }}</div>
      <div v-for="p in tool.paths" :key="p" class="tr__line ag-mono">{{ p }}</div>
      <button v-if="isImage && files && tool.paths[0]" type="button" class="tr__imgbtn" :title="tool.paths[0]" @click="openImage">
        <FileImage :root="files.root()" :path="tool.paths[0]" class="tr__img" />
      </button>
      <div v-if="tool.url" class="tr__line ag-mono">{{ tool.url }}</div>
      <pre v-if="tool.diff" class="ag-pre tr__diff"><span v-for="(l, i) in tool.diff.split('\n')" :key="i" :class="lineClass(l)">{{ l }}
</span></pre>
      <pre v-if="output" class="ag-pre">{{ output }}</pre>
      <button v-if="tool.outputFile && files" type="button" class="ag-link tr__file" @click="openOutput">{{ t('agentWorkspace.tool.viewOutput') }}</button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { AgentToolKind, AgentToolStatus, AgentWebAction, type AgentToolCall } from '@/types/v1/agent'
import { formatDuration } from '../../format'
import FileImage from '../FileImage.vue'
import { useMessageFiles } from '../filePreview'
import { shownCommand, shownKind, shownPaths } from './toolView'

defineOptions({ name: 'ToolRow' })

const props = defineProps<{
  tool: AgentToolCall
  /** 还在流出来的输出（落库前） */
  streamed: string
}>()
const emit = defineEmits<{ stopTask: [taskId: string] }>()

const { t } = useI18n()
const open = ref(false)

const ICONS: Record<string, string> = {
  list: 'i-lucide-folder-open',
  [AgentToolKind.AGENT_TOOL_KIND_IMAGE]: 'i-lucide-image',
  [AgentToolKind.AGENT_TOOL_KIND_READ]: 'i-lucide-file-text',
  [AgentToolKind.AGENT_TOOL_KIND_EDIT]: 'i-lucide-pen-line',
  [AgentToolKind.AGENT_TOOL_KIND_COMMAND]: 'i-lucide-square-terminal',
  [AgentToolKind.AGENT_TOOL_KIND_SEARCH]: 'i-lucide-search',
  [AgentToolKind.AGENT_TOOL_KIND_WEB]: 'i-lucide-globe',
  [AgentToolKind.AGENT_TOOL_KIND_MCP]: 'i-lucide-plug',
}
const kind = computed(() => shownKind(props.tool))
const icon = computed(() => ICONS[kind.value] ?? 'i-lucide-wrench')

const base = (p: string) => p.split(/[\\/]/).pop() ?? p
const names = (paths: string[]) => paths.map(base).join(t('agentWorkspace.common.listSep'))

const title = computed(() => {
  const x = props.tool
  switch (kind.value) {
    case AgentToolKind.AGENT_TOOL_KIND_READ:
      return t('agentWorkspace.tool.read', { names: names(shownPaths(x)) || x.name })
    case AgentToolKind.AGENT_TOOL_KIND_EDIT:
      return t('agentWorkspace.tool.edit', { names: names(x.paths) || x.name })
    case AgentToolKind.AGENT_TOOL_KIND_COMMAND:
      return t('agentWorkspace.tool.run', { command: shownCommand(x) || x.name })
    case 'list':
      return t('agentWorkspace.tool.list', { names: names(shownPaths(x)) || '.' })
    case AgentToolKind.AGENT_TOOL_KIND_IMAGE:
      return x.name === 'imageGeneration'
        ? t('agentWorkspace.tool.imageGenerated', { name: names(x.paths) })
        : t('agentWorkspace.tool.imageView', { name: names(x.paths) || x.name })
    case AgentToolKind.AGENT_TOOL_KIND_SEARCH:
      return t('agentWorkspace.tool.search', { query: x.query || x.actions.map((a) => a.query || a.command).join('; ') || x.name })
    case AgentToolKind.AGENT_TOOL_KIND_WEB:
      if (x.webAction === AgentWebAction.AGENT_WEB_ACTION_OPEN_PAGE) return t('agentWorkspace.tool.openPage', { url: x.url })
      if (x.webAction === AgentWebAction.AGENT_WEB_ACTION_FIND_IN_PAGE) return t('agentWorkspace.tool.findInPage', { query: x.query })
      return t('agentWorkspace.tool.webSearch', { query: x.query || x.url })
    default:
      return x.description ? `${x.name} · ${x.description}` : x.name
  }
})

const running = computed(() => props.tool.status === AgentToolStatus.AGENT_TOOL_STATUS_RUNNING)

const result = computed(() => {
  const x = props.tool
  switch (x.status) {
    case AgentToolStatus.AGENT_TOOL_STATUS_RUNNING:
      return { text: t('agentWorkspace.tool.running'), tone: 'tr--p' }
    case AgentToolStatus.AGENT_TOOL_STATUS_FAILED:
      return { text: x.hasExitCode ? t('agentWorkspace.tool.failedCode', { code: x.exitCode }) : t('agentWorkspace.tool.failed'), tone: 'tr--bad' }
    case AgentToolStatus.AGENT_TOOL_STATUS_DECLINED:
      return { text: t('agentWorkspace.tool.declined'), tone: 'tr--muted' }
    case AgentToolStatus.AGENT_TOOL_STATUS_BACKGROUND:
      return { text: t('agentWorkspace.tool.background'), tone: 'tr--ok' }
    case AgentToolStatus.AGENT_TOOL_STATUS_STOPPED:
      return { text: t('agentWorkspace.tool.stopped'), tone: 'tr--muted' }
    default:
      return {
        text: x.durationMs ? t('agentWorkspace.tool.doneIn', { time: formatDuration(x.durationMs) }) : t('agentWorkspace.tool.done'),
        tone: 'tr--ok',
      }
  }
})

const output = computed(() => props.tool.output || props.streamed)

// —— 看的、生成的图片：展开时下载下来显示，点它看大图 ——
const files = useMessageFiles()
const isImage = computed(() => props.tool.kind === AgentToolKind.AGENT_TOOL_KIND_IMAGE)
/** 后台命令的输出文件：用文件管理的只读查看打开 */
const openOutput = () => files?.open({ name: base(props.tool.outputFile), path: props.tool.outputFile })
const openImage = () => {
  const path = props.tool.paths[0]
  if (files && path) files.open({ name: base(path), path })
}

const toggle = () => {
  open.value = !open.value
}

const lineClass = (l: string) => {
  if (l.startsWith('+') && !l.startsWith('+++')) return 'tr__add'
  if (l.startsWith('-') && !l.startsWith('---')) return 'tr__del'
  if (l.startsWith('@@')) return 'tr__hunk'
  return ''
}
</script>

<style scoped lang="scss">
.tr {
  position: relative;
  border: 1px solid var(--m-line);
  border-radius: 9px;
  background: var(--m-s);
}

.tr__head {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  height: 30px;
  padding: 0 10px;
  border: 0;
  font-size: 12.5px;
  text-align: left;
  color: var(--m-ink);
  cursor: pointer;
  background: none;
}

.tr__chev {
  color: var(--m-ink2);
}

.tr__raw {
  color: var(--m-ink2);
  opacity: 0.7;
}

.tr__imgbtn {
  align-self: flex-start;
  padding: 0;
  border: 0;
  border-radius: 8px;
  cursor: zoom-in;
  background: none;
}

.tr__img {
  display: block;
  max-width: 100%;
  max-height: 320px;
  border-radius: 8px;
}

.tr__title {
  flex: 1;
  min-width: 0;
}

.tr__result {
  flex: none;
  font-size: 11.5px;
}

.tr--p {
  color: var(--m-pInk);
}

.tr--ok {
  color: var(--m-ok);
}

.tr--bad {
  color: var(--m-bad);
}

.tr--muted {
  color: var(--m-ink2);
}

.tr__stop {
  position: absolute;
  top: 3px;
  right: 110px;
}

.tr__body {
  padding: 0 10px 10px;
}

.tr__file {
  margin-top: 6px;
  font-size: 12.5px;
}

.tr__desc {
  margin: 0 0 6px;
  font-size: 12px;
  color: var(--m-ink2);
}

.tr__line {
  font-size: 11.5px;
  color: var(--m-ink2);
  word-break: break-all;
}

.tr__diff {
  max-height: 360px;
  overflow: auto;
}

.tr__add {
  color: var(--m-ok);
}

.tr__del {
  color: var(--m-bad);
}

.tr__hunk {
  color: var(--m-a2);
}
</style>
