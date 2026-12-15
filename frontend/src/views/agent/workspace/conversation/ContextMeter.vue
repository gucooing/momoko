<!-- 输入框里的上下文用量，照 Claude 桌面版：模型旁边一个小横条，悬停显示已用 / 窗口和百分比；点开是一块面板，
     Agent 给明细的（Claude Code 的 /context）按类别分色列出，记忆文件和 MCP 服务器能展开；不给明细的（Codex）只有已用和窗口。
     横条跟着 Agent 随回复报的已用走；明细只在用户点开、点刷新时读（读的时候 Agent 没在跑会先启动它），
     读过以后 Agent 报了新的已用，下次点开时再读。 -->
<template>
  <div v-if="shown || read" ref="root" class="cm" @keydown.esc="open = false">
    <button type="button" class="cm__btn" :aria-expanded="open" :aria-label="summary" @click="toggle">
      <span class="cm__pill" :class="`is-${usageTone(shown?.percent ?? 0)}`">
        <span v-if="shown?.percent" :style="{ width: `max(8px, ${shown.percent}%)` }" />
      </span>
    </button>
    <span v-if="!open" class="cm__tip" role="tooltip">{{ summary }}</span>

    <div v-if="open" class="cm__panel" role="dialog" :aria-label="t('agentWorkspace.context.title')">
      <div class="cm__head">
        <span>{{ t('agentWorkspace.context.title') }}</span>
        <span class="ag-grow" />
        <button
          v-if="read"
          type="button"
          class="ag-icon-btn"
          :disabled="loading"
          :aria-label="t('agentWorkspace.common.refresh')"
          :title="t('agentWorkspace.common.refresh')"
          @click="load"
        >
          <UIcon name="i-lucide-refresh-cw" :class="{ 'ag-busy': loading }" />
        </button>
      </div>

      <template v-if="shown">
        <div class="cm__line cm__total">
          <span>{{ t('agentWorkspace.context.used', { n: shown.percent }) }}</span>
          <span class="ag-muted">{{ num(shown.used) }} / {{ num(shown.window) }}</span>
        </div>
        <div class="cm__meter">
          <template v-if="usage">
            <span v-for="c in usedParts" :key="c.name" :style="{ width: share(c.tokens), background: colorOf(c.name) }" />
          </template>
          <span v-else class="cm__level" :class="`is-${usageTone(shown.percent)}`" :style="{ width: `${shown.percent}%` }" />
        </div>
      </template>

      <template v-if="read">
        <p v-if="error" class="ag-hint cm__error">{{ error }}</p>
        <p v-else-if="!usage" class="ag-hint ag-busy">{{ t('agentWorkspace.common.loading') }}</p>
        <template v-else>
          <div class="cm__list">
            <div v-for="c in categories" :key="c.name" class="cm__line">
              <span class="cm__square" :style="{ background: colorOf(c.name) }" />
              <span class="ag-ellipsis cm__name">{{ labelOf(c.name) }}</span>
              <span class="cm__num">{{ num(c.tokens) }}</span>
              <span class="cm__pct">{{ c.deferred ? '—' : pct(c.tokens) }}</span>
            </div>
          </div>

          <div v-if="usage.memoryFiles.length || usage.servers.length" class="cm__list">
            <template v-if="usage.memoryFiles.length">
              <button type="button" class="cm__fold" :aria-expanded="folds.has('memory')" @click="fold('memory')">
                <UIcon :name="folds.has('memory') ? 'i-lucide-chevron-down' : 'i-lucide-chevron-right'" />
                <span class="ag-grow">{{ t('agentWorkspace.context.memory') }}</span>
                <span class="cm__num">{{ usage.memoryFiles.length }}</span>
              </button>
              <template v-if="folds.has('memory')">
                <div v-for="f in usage.memoryFiles" :key="f.path" class="cm__line cm__child">
                  <span class="ag-mono ag-ellipsis cm__name" :title="f.path">{{ f.path }}</span>
                  <span class="cm__num">{{ num(f.tokens) }}</span>
                </div>
              </template>
            </template>
            <template v-if="usage.servers.length">
              <button type="button" class="cm__fold" :aria-expanded="folds.has('servers')" @click="fold('servers')">
                <UIcon :name="folds.has('servers') ? 'i-lucide-chevron-down' : 'i-lucide-chevron-right'" />
                <span class="ag-grow">{{ t('agentWorkspace.context.servers') }}</span>
                <span class="cm__num">{{ usage.servers.length }}</span>
              </button>
              <template v-if="folds.has('servers')">
                <div v-for="sv in usage.servers" :key="sv.name" class="cm__line cm__child">
                  <span class="ag-ellipsis cm__name">{{ sv.name }} · {{ t('agentWorkspace.context.tools', { n: sv.tools }) }}</span>
                  <span class="cm__num">{{ num(sv.tokens) }}</span>
                </div>
              </template>
            </template>
          </div>

          <p v-if="readAt" class="cm__foot">
            {{ t('agentWorkspace.context.updated', { ago: updatedAgo }) }}
          </p>
        </template>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { onClickOutside, useNow } from '@vueuse/core'
import type { AgentContextCategory, AgentContextLevel, AgentContextUsage } from '@/types/v1/agent'
import { formatAgo, usageTone } from '../../format'

defineOptions({ name: 'ContextMeter' })

const props = defineProps<{
  /** Agent 报的已用和窗口（还没报时没有） */
  level: AgentContextLevel | undefined
  /** 读上下文明细；Agent 不给明细时没有 */
  read?: () => Promise<AgentContextUsage>
}>()

const { t, locale } = useI18n()
const open = ref(false)
const root = ref<HTMLElement>()
onClickOutside(root, () => (open.value = false))

const usage = ref<AgentContextUsage | null>(null)
const readAt = ref<Date>()
const loading = ref(false)
const error = ref('')
/** 读过的明细落后于 Agent 报的已用了 */
let stale = true

/** 横条和面板最上面一行：读到的明细，没读时 Agent 报的已用 */
const shown = computed(() => {
  if (usage.value?.window) return { used: usage.value.used, window: usage.value.window, percent: Math.min(100, usage.value.percent) }
  const l = props.level
  if (!l?.window) return undefined
  return { used: l.used, window: l.window, percent: Math.min(100, Math.round((l.used / l.window) * 100)) }
})

// 数字用简写（中文是「万」）
const num = (n: number) => new Intl.NumberFormat(locale.value, { notation: 'compact', maximumFractionDigits: 1 }).format(n)
const summary = computed(() =>
  shown.value
    ? t('agentWorkspace.context.summary', { used: num(shown.value.used), window: num(shown.value.window), n: shown.value.percent })
    : t('agentWorkspace.context.title'),
)

// Agent 报的上下文类别名（Claude Code 的 /context）：认得的翻译、配色，认不出的照原样、灰色
const CATEGORIES: Record<string, { key: string; color: string }> = {
  messages: { key: 'messages', color: '#3b82f6' },
  'system tools': { key: 'systemTools', color: '#f97316' },
  'mcp tools': { key: 'mcpTools', color: '#10b981' },
  'system prompt': { key: 'systemPrompt', color: '#eab308' },
  'memory files': { key: 'memoryFiles', color: '#a855f7' },
  'custom agents': { key: 'customAgents', color: '#ec4899' },
  skills: { key: 'skills', color: '#94a3b8' },
  'system tools (deferred)': { key: 'systemToolsDeferred', color: '#64748b' },
  'mcp tools (deferred)': { key: 'mcpToolsDeferred', color: '#64748b' },
  'autocompact buffer': { key: 'autocompactBuffer', color: '#475569' },
  'free space': { key: 'freeSpace', color: '#2a303b' },
}
const known = (name: string) => CATEGORIES[name.trim().toLowerCase()]
const labelOf = (name: string) => {
  const c = known(name)
  return c ? t(`agentWorkspace.context.categories.${c.key}`) : name
}
const colorOf = (name: string) => known(name)?.color ?? '#64748b'
const share = (n: number) => `${usage.value?.window ? (n / usage.value.window) * 100 : 0}%`
const pct = (n: number) => (usage.value?.window ? `${((n / usage.value.window) * 100).toFixed(1)}%` : '')

/** 排在后面的：自动压缩缓冲区、可用空间，最后是延迟加载的（不算在已用里） */
const rank = (c: AgentContextCategory) => {
  if (c.deferred) return 3
  const key = known(c.name)?.key
  if (key === 'freeSpace') return 2
  if (key === 'autocompactBuffer') return 1
  return 0
}
/** 列表：占用的按多少排，再是缓冲区、可用空间、延迟加载的 */
const categories = computed(() =>
  [...(usage.value?.categories ?? [])].sort((a, b) => rank(a) - rank(b) || b.tokens - a.tokens),
)
/** 进度条里的各段：算在已用里的类别（不含延迟加载、可用空间） */
const usedParts = computed(() => categories.value.filter((c) => rank(c) < 2))

const folds = ref(new Set<string>())
const fold = (key: string) => {
  const next = new Set(folds.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  folds.value = next
}

// 「更新于 N 分钟前」：面板开着时每半分钟走一次
const { now, pause, resume } = useNow({ interval: 30_000, controls: true, immediate: false })
const updatedAgo = computed(() => {
  void now.value
  return formatAgo(readAt.value)
})
watch(open, (v) => (v ? resume() : pause()))

const load = async () => {
  if (!props.read || loading.value) return
  loading.value = true
  error.value = ''
  try {
    usage.value = await props.read()
    readAt.value = new Date()
    stale = false
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}

const toggle = () => {
  open.value = !open.value
  if (open.value && stale) void load()
}

// Agent 报了新的已用：读过的明细过时了，下次点开时再读
watch(
  () => [props.level?.used, props.level?.window],
  () => (stale = true),
)
</script>

<style scoped lang="scss">
.cm {
  position: relative;
  flex: none;
}

.cm__btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 28px;
  padding: 0 6px;
  border: 0;
  border-radius: 14px;
  cursor: pointer;
  background: none;

  &:hover,
  &[aria-expanded='true'] {
    background: var(--m-s2);
  }
}

// 横条：浅色的槽，已用的部分从左边填上，用得少时也至少是一个圆点
.cm__pill {
  display: flex;
  width: 30px;
  height: 10px;
  border: 1px solid var(--m-line);
  border-radius: 5px;
  overflow: hidden;
  background: var(--m-s2);

  > span {
    height: 100%;
    border-radius: 5px;
    background: var(--m-p);
    transition: width 0.3s ease;
  }

  &.is-warn > span {
    background: var(--m-warn);
  }

  &.is-bad > span {
    background: var(--m-bad);
  }
}

// 悬停的提示：在横条上面，右边和横条对齐
.cm__tip {
  position: absolute;
  right: 0;
  bottom: calc(100% + 6px);
  z-index: 30;
  padding: 5px 10px;
  border: 1px solid var(--m-line);
  border-radius: 8px;
  font-size: 12px;
  white-space: nowrap;
  color: var(--m-ink);
  background: var(--m-s);
  box-shadow: 0 6px 18px rgb(0 0 0 / 14%);
  opacity: 0;
  visibility: hidden;
  pointer-events: none;
  transition:
    opacity 0.12s ease,
    visibility 0.12s;
}

.cm__btn:hover + .cm__tip,
.cm__btn:focus-visible + .cm__tip {
  opacity: 1;
  visibility: visible;
  transition-delay: 0.3s;
}

.cm__panel {
  position: absolute;
  right: 0;
  bottom: calc(100% + 8px);
  z-index: 30;
  display: flex;
  flex-direction: column;
  gap: 10px;
  width: min(380px, calc(100vw - 48px));
  max-height: min(70vh, 600px);
  overflow-y: auto;
  padding: 12px 16px 14px;
  border: 1px solid var(--m-line);
  border-radius: 16px;
  font-size: 13px;
  background: var(--m-s);
  box-shadow: 0 12px 32px rgb(0 0 0 / 18%);
}

.cm__head {
  display: flex;
  align-items: center;
  height: 28px;
  font-weight: 600;
}

.cm__line {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 24px;
}

.cm__total > :first-child {
  flex: 1;
  font-weight: 600;
}

.cm__meter {
  display: flex;
  height: 6px;
  border-radius: 3px;
  overflow: hidden;
  background: var(--m-s2);

  span {
    height: 100%;
  }
}

.cm__level {
  background: var(--m-p);

  &.is-warn {
    background: var(--m-warn);
  }

  &.is-bad {
    background: var(--m-bad);
  }
}

.cm__list {
  display: flex;
  flex-direction: column;
  gap: 2px;

  & + & {
    padding-top: 8px;
    border-top: 1px solid var(--m-line);
  }
}

.cm__square {
  flex: none;
  width: 10px;
  height: 10px;
  border-radius: 2px;
}

.cm__name {
  flex: 1;
  min-width: 0;
}

.cm__num {
  flex: none;
  text-align: right;
  color: var(--m-ink2);
  font-variant-numeric: tabular-nums;
}

.cm__pct {
  flex: none;
  width: 48px;
  text-align: right;
  font-variant-numeric: tabular-nums;
}

.cm__fold {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 28px;
  padding: 0;
  border: 0;
  text-align: left;
  color: var(--m-ink);
  cursor: pointer;
  background: none;
}

.cm__child {
  padding-left: 22px;
  font-size: 12.5px;
}

.cm__error {
  overflow-wrap: anywhere;
}

.cm__foot {
  margin: 0;
  padding-top: 8px;
  border-top: 1px solid var(--m-line);
  font-size: 12px;
  color: var(--m-ink2);
}
</style>
