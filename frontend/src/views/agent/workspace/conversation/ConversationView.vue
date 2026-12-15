<!-- 一个会话的对话：从旧到新，停在最底下（往上翻看旧的时不跟着跳，下面中间浮出一个按钮，点了回到最新）；
     翻到顶上时读更早的一页放在前面（看着的地方不动），读到头了最上面写从哪复刻（复刻出来的）；正在流出来的文字接在最后。
     两段回复之间连着的过程（思考、工具、子智能体、钩子）合成一组，上面一行概要、下面左边一道线：做完了（后面有回复了，
     或者这一轮结束了）折叠起来，点开看过程；还在进行的那组展开着（概要跟着更新，也能收起）。 -->
<template>
  <div class="cv">
    <div ref="scroller" class="cv__scroll" @scroll="onScroll">
      <div class="cv__inner">
        <button v-if="thread.older.value" type="button" class="cv__older ag-link" :class="{ 'ag-busy': thread.loadingOlder.value }" @click="loadOlder">
          {{ thread.loadingOlder.value ? t('agentWorkspace.conversation.loadingOlder') : t('agentWorkspace.conversation.older') }}
        </button>
        <NoticeRow v-else-if="forkedFrom" :notice="{ kind: AgentNoticeKind.AGENT_NOTICE_KIND_FORKED, text: forkedFrom, count: 0 }" />
        <p v-if="!thread.loaded.value" class="ag-hint ag-busy">{{ t('agentWorkspace.common.loading') }}</p>
        <template v-for="b in blocks" :key="b.key">
          <button v-if="b.group" type="button" class="cv__fold" :class="{ 'ag-busy': !b.done }" :aria-expanded="expanded(b)" @click="toggleGroup(b)">
            {{ summaryOf(b.items) }}<UIcon :name="expanded(b) ? 'i-lucide-chevron-down' : 'i-lucide-chevron-right'" />
          </button>
          <div v-if="!b.group || expanded(b)" :class="{ cv__steps: b.group }">
            <ItemRow
              v-for="item in b.items"
              :key="item.key"
              :item="item"
              :agent-name="agentName"
              :caps="caps"
              :tool-output="thread.toolOutput"
              @respond="respond"
              @stop-task="(id) => thread.stopTask(id)"
              @copy="copy"
              @edit="(m) => emit('edit', m)"
              @fork="(id) => emit('fork', id)"
              @open-subagent="(id) => emit('openSubagent', id)"
            />
          </div>
        </template>
        <div v-for="s in thread.pendingText.value" :key="s.itemId" class="cv__stream">
          <template v-if="s.kind === AgentDeltaKind.AGENT_DELTA_KIND_THOUGHT">
            <button type="button" class="cv__fold ag-busy" :aria-expanded="opened.has(s.itemId)" @click="toggle(s.itemId)">
              {{ t('agentWorkspace.conversation.thinking') }}<UIcon :name="opened.has(s.itemId) ? 'i-lucide-chevron-down' : 'i-lucide-chevron-right'" />
            </button>
            <p v-if="opened.has(s.itemId)" class="ag-muted cv__thought">{{ s.text }}</p>
          </template>
          <MarkdownText v-else :text="s.text" :preview="false" />
        </div>
        <p v-if="busy" class="cv__working ag-busy">{{ t('agentWorkspace.conversation.working', { agent: agentName }) }}</p>
      </div>
    </div>
    <Transition name="cv-jump">
      <button
        v-if="!atBottom"
        type="button"
        class="cv__jump"
        :aria-label="t('agentWorkspace.conversation.toLatest')"
        :title="t('agentWorkspace.conversation.toLatest')"
        @click="toLatest"
      >
        <UIcon name="i-lucide-arrow-down" />
      </button>
    </Transition>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { copyTextToClipboard } from '@/utils/file'
import {
  AgentDeltaKind,
  AgentNoticeKind,
  AgentRunStatus,
  AgentToolKind,
  type AgentUserMessage,
  type RespondAgentRequestRequest,
} from '@/types/v1/agent'
import type { AgentCapabilities } from '@/types/v1/agent_setting'
import type { ConvItem, ThreadState } from '../useThread'
import ItemRow from './ItemRow.vue'
import { shownKind, shownPaths, type ShownKind } from './toolView'
import MarkdownText from './MarkdownText.vue'
import NoticeRow from './NoticeRow.vue'

defineOptions({ name: 'ConversationView' })

// 离底部这么近就算停在底部，新内容来了跟着往下
const STICK_PX = 80
// 离顶上这么近时读更早的一页
const OLDER_PX = 200

const props = defineProps<{
  thread: ThreadState
  agentName: string
  caps: AgentCapabilities | undefined
  /** 复刻来源的标题 */
  forkedFrom: string
}>()
const emit = defineEmits<{ edit: [message: AgentUserMessage]; fork: [messageId: string]; openSubagent: [id: string] }>()

const { t } = useI18n()
const scroller = ref<HTMLElement>()
/** 停在底部：新内容来了跟着往下；不在底部时显示回到最新的按钮 */
const atBottom = ref(true)

const busy = computed(() => props.thread.live.value?.status === AgentRunStatus.AGENT_RUN_STATUS_RUNNING)

// —— 过程分组 ——
const isStep = (i: ConvItem) => !!(i.event.thought || i.event.tool || i.event.subagent || i.event.hook)
interface Block {
  key: string
  items: ConvItem[]
  group: boolean
  done: boolean
}
const blocks = computed<Block[]>(() => {
  const out: Block[] = []
  for (const item of props.thread.mainItems.value) {
    const last = out[out.length - 1]
    if (isStep(item) && last?.group) last.items.push(item)
    else out.push({ key: isStep(item) ? `g:${item.key}` : item.key, items: [item], group: isStep(item), done: true })
  }
  // 最后一组如果这一轮还在跑，就还没做完
  const tail = out[out.length - 1]
  if (tail?.group && busy.value) tail.done = false
  return out
})

// 做完的组点开了的、进行中的组收起了的
const opened = ref(new Set<string>())
const closed = ref(new Set<string>())
const flip = (set: typeof opened, key: string) => {
  const next = new Set(set.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  set.value = next
}
const toggle = (key: string) => flip(opened, key)
const expanded = (b: Block) => (b.done ? opened.value.has(b.key) : !closed.value.has(b.key))
const toggleGroup = (b: Block) => flip(b.done ? opened : closed, b.key)

/** 一组过程的概要：跑了几个命令、改了几个文件、读了几个文件、搜索、列目录、上网、看图、别的工具、子智能体，只有思考时是「思考」
 *（工具按 toolView 显示成的样子算：只读文件的命令算读文件） */
const summaryOf = (items: ConvItem[]) => {
  const tools = items.flatMap((i) => (i.event.tool ? [i.event.tool] : []))
  const paths = (kind: ShownKind) => new Set(tools.filter((x) => shownKind(x) === kind).flatMap(shownPaths)).size
  const count = (kinds: ShownKind[]) => tools.filter((x) => kinds.includes(shownKind(x))).length
  const parts = [
    { n: count([AgentToolKind.AGENT_TOOL_KIND_COMMAND]), key: 'commands' },
    { n: paths(AgentToolKind.AGENT_TOOL_KIND_EDIT), key: 'edited' },
    { n: paths(AgentToolKind.AGENT_TOOL_KIND_READ), key: 'read' },
    { n: count([AgentToolKind.AGENT_TOOL_KIND_SEARCH]), key: 'searched' },
    { n: count(['list']), key: 'listed' },
    { n: count([AgentToolKind.AGENT_TOOL_KIND_WEB]), key: 'web' },
    { n: count([AgentToolKind.AGENT_TOOL_KIND_IMAGE]), key: 'images' },
    {
      n: count([AgentToolKind.AGENT_TOOL_KIND_MCP, AgentToolKind.AGENT_TOOL_KIND_OTHER, AgentToolKind.AGENT_TOOL_KIND_UNSPECIFIED]),
      key: 'tools',
    },
    { n: items.filter((i) => i.event.subagent).length, key: 'subagents' },
  ]
    .filter((p) => p.n > 0)
    .map((p) => t(`agentWorkspace.conversation.steps.${p.key}`, { n: p.n }))
  return parts.length ? parts.join(t('agentWorkspace.conversation.steps.sep')) : t('agentWorkspace.conversation.steps.thought')
}

const onScroll = () => {
  const el = scroller.value
  if (!el) return
  atBottom.value = el.scrollHeight - el.scrollTop - el.clientHeight < STICK_PX
  if (el.scrollTop < OLDER_PX) void loadOlder()
}

/** 读更早的一页放在前面：看着的地方不动（离底部的距离不变） */
const loadOlder = async () => {
  const el = scroller.value
  if (!el) return
  const fromBottom = el.scrollHeight - el.scrollTop
  if (!(await props.thread.loadOlder())) return
  await nextTick()
  el.scrollTop = el.scrollHeight - fromBottom
  // 还没填满（滚不起来）时接着读
  if (el.scrollHeight <= el.clientHeight) void loadOlder()
}

// 最新一页填不满时滚不起来：直接接着读更早的
watch(
  () => props.thread.older.value,
  async (cursor) => {
    await nextTick()
    const el = scroller.value
    if (cursor && el && el.scrollHeight <= el.clientHeight) void loadOlder()
  },
)

const toBottom = async () => {
  await nextTick()
  const el = scroller.value
  if (el && atBottom.value) el.scrollTop = el.scrollHeight
}

/** 点了回到最新：平滑滚到最底下，之后新内容来了接着跟 */
const toLatest = () => {
  const el = scroller.value
  if (!el) return
  atBottom.value = true
  el.scrollTo({ top: el.scrollHeight, behavior: 'smooth' })
}

watch(
  () => [props.thread.mainItems.value.length, props.thread.pendingText.value.map((s) => s.text.length).join()],
  toBottom,
  { immediate: true },
)

const respond = async (r: Omit<RespondAgentRequestRequest, 'id'>) => {
  await props.thread.respond(r)
}

const copy = async (text: string) => {
  await copyTextToClipboard(text)
  feedback.success(t('agentWorkspace.common.copied'))
}
</script>

<style scoped lang="scss">
.cv {
  position: relative;
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
}

.cv__scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}

// 回到最新：浮在对话下方正中，输入框上面
.cv__jump {
  position: absolute;
  bottom: 12px;
  left: 50%;
  z-index: 5;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 36px;
  height: 36px;
  padding: 0;
  border: 1px solid var(--m-line);
  border-radius: 50%;
  font-size: 17px;
  color: var(--m-ink);
  cursor: pointer;
  background: var(--m-s);
  box-shadow: 0 6px 18px rgb(0 0 0 / 16%);
  transform: translateX(-50%);
  transition:
    opacity 0.15s ease,
    transform 0.15s ease;

  &:hover {
    background: var(--m-s2);
  }
}

.cv-jump-enter-from,
.cv-jump-leave-to {
  opacity: 0;
  transform: translate(-50%, 6px);
}

.cv__inner {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 18px 32px 10px;
}

.cv__older {
  align-self: center;
  font-size: 12.5px;
}

.cv__fold {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  align-self: flex-start;
  padding: 2px 0;
  border: 0;
  font-size: 13px;
  color: var(--m-ink2);
  cursor: pointer;
  background: none;

  &:hover {
    color: var(--m-ink);
  }
}

.cv__thought {
  margin: 4px 0 0;
  padding-left: 12px;
  border-left: 2px solid var(--m-line);
  white-space: pre-wrap;
}

.cv__steps {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding-left: 12px;
  border-left: 2px solid var(--m-line);
}

.cv__working {
  font-size: 12px;
  color: var(--m-pInk);
}
</style>
