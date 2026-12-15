<!-- 侧边栏：分页的一栏。「+」或空白处的列表打开更改（Git）、文件（文件树，点文件到 IDE 里打开，拖到输入框里引用）、
     终端（和 IDE 底部的是同一个终端面板、同一组终端：能开几个、选开哪种）；打开的会话还有后台任务、子智能体
     （点一个在这一页里看它的整段对话）。每种只开一页，只建正在看的那一页；关掉终端那一页、关掉侧边栏只是不看，终端接着跑。
     别处经 open 让这里打开某个子智能体或任务。 -->
<template>
  <aside class="sp">
    <div class="sp__tabs">
      <TabStrip :items="items" :active="active || undefined" :label="t('agentWorkspace.side.tabs')" @select="(id) => (active = id)" @close="closeTab">
        <div
          v-for="tab in tabs"
          :key="tab.id"
          class="sp__tab"
          :class="{ 'is-on': tab.id === active }"
          role="tab"
          tabindex="0"
          :title="titleOf(tab)"
          :aria-selected="tab.id === active"
          @click="active = tab.id"
          @keydown.enter="active = tab.id"
        >
          <UIcon :name="KINDS[tab.kind]" />
          <span class="ag-ellipsis">{{ titleOf(tab) }}</span>
          <button type="button" class="sp__x" :aria-label="t('agentWorkspace.side.closeTab', { name: titleOf(tab) })" @click.stop="closeTab(tab.id)">
            <UIcon name="i-lucide-x" />
          </button>
        </div>
      </TabStrip>
      <div ref="addRef" class="ag-pop">
        <button type="button" class="ag-icon-btn" :aria-expanded="adding" :title="t('agentWorkspace.side.add')" :aria-label="t('agentWorkspace.side.add')" @click="adding = !adding">
          <UIcon name="i-lucide-plus" />
        </button>
        <div v-if="adding" class="ag-pop__menu sp__menu" role="menu">
          <button v-for="k in kinds" :key="k" type="button" role="menuitem" class="ag-pop__item sp__kind" @click="open({ kind: k })">
            <UIcon :name="KINDS[k]" />{{ t(`agentWorkspace.side.${k}`) }}
          </button>
        </div>
      </div>
      <span class="ag-grow" />
      <button type="button" class="ag-icon-btn" :title="t('agentWorkspace.side.close')" :aria-label="t('agentWorkspace.side.close')" @click="emit('close')">
        <UIcon name="i-lucide-x" />
      </button>
    </div>

    <div class="sp__body">
      <template v-if="current">
        <GitPanel v-if="current.kind === 'changes'" :git="git" :root="root" />
        <div v-else-if="current.kind === 'files'" class="sp__scroll">
          <FileTree :tree="tree" active="" @open="(p) => emit('open', p)" @mention="(p) => emit('mention', p)" />
        </div>
        <TerminalPanel v-else-if="current.kind === 'terminal'" :group-key="terminalKey(root)" :cwd="cwd" @collapse="closeTab(current.id)" />
        <div v-else-if="thread" class="sp__scroll">
          <TaskPane v-if="current.kind === 'tasks'" :key="`${current.id}:${current.ref ?? ''}`" :thread="thread" :focus="current.ref" />
          <SubagentPane v-else :key="`${current.id}:${current.ref ?? ''}`" :thread="thread" :open="current.ref" />
        </div>
      </template>
      <div v-else class="sp__empty">
        <button v-for="k in kinds" :key="k" type="button" class="sp__pick" @click="open({ kind: k })">
          <UIcon :name="KINDS[k]" />{{ t(`agentWorkspace.side.${k}`) }}
        </button>
      </div>
    </div>
  </aside>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { onClickOutside } from '@vueuse/core'
import TabStrip from '@/components/ui/TabStrip.vue'
import type { AgentFileRoot } from '@/types/v1/agent_file'
import GitPanel from '../git/GitPanel.vue'
import { useGit } from '../git/useGit'
import FileTree from '../ide/FileTree.vue'
import { useFileTree } from '../ide/useFileTree'
import { terminalKey } from '../useTerminals'
import type { ThreadState } from '../useThread'
import SubagentPane from './SubagentPane.vue'
import TaskPane from './TaskPane.vue'
import TerminalPanel from './TerminalPanel.vue'

defineOptions({ name: 'SidePanel' })

type Kind = 'changes' | 'files' | 'terminal' | 'tasks' | 'subagents'
/** 要打开的一页：子智能体页可以带要进去的那一个，后台任务可以带要展开的那一条 */
export interface SideTarget {
  kind: Kind
  ref?: string
}
interface Tab extends SideTarget {
  id: number
}

const KINDS: Record<Kind, string> = {
  changes: 'i-lucide-git-compare',
  files: 'i-lucide-folder-open',
  terminal: 'i-lucide-terminal',
  tasks: 'i-lucide-list-checks',
  subagents: 'i-lucide-bot',
}

const props = defineProps<{ root: AgentFileRoot; cwd: string; thread: ThreadState | null; canTerminal: boolean }>()
const emit = defineEmits<{ open: [path: string]; mention: [path: string]; close: [] }>()

const { t } = useI18n()
// 只是建好状态，切到那一页时才读
const git = useGit(props.root)
const tree = useFileTree(props.root)

const kinds = computed<Kind[]>(() => [
  'changes',
  'files',
  ...(props.canTerminal ? (['terminal'] as const) : []),
  ...(props.thread ? (['tasks', 'subagents'] as const) : []),
])
const tabs = ref<Tab[]>([])
const active = ref(0)
let nextId = 1
const current = computed(() => tabs.value.find((x) => x.id === active.value))

const adding = ref(false)
const addRef = ref<HTMLElement>()
onClickOutside(addRef, () => (adding.value = false))

const titleOf = (tab: Tab) => t(`agentWorkspace.side.${tab.kind}`)
/** 放不下时「全部标签」列表里的 */
const items = computed(() => tabs.value.map((tab) => ({ key: tab.id, label: titleOf(tab), icon: KINDS[tab.kind] })))

/** 打开一页：已经开了就切过去（换成要进去、要展开的那一个） */
const open = (target: SideTarget) => {
  adding.value = false
  const existing = tabs.value.find((x) => x.kind === target.kind)
  if (existing) {
    existing.ref = target.ref
    active.value = existing.id
    return
  }
  const tab: Tab = { id: nextId++, ...target }
  tabs.value.push(tab)
  active.value = tab.id
}
defineExpose({ open })

const closeTab = (id: number) => {
  const i = tabs.value.findIndex((x) => x.id === id)
  if (i < 0) return
  tabs.value.splice(i, 1)
  if (active.value === id) active.value = (tabs.value[i] ?? tabs.value[i - 1])?.id ?? 0
}
</script>

<style scoped lang="scss">
.sp {
  display: flex;
  flex: none;
  flex-direction: column;
  min-width: 0;
  border-left: 1px solid var(--m-line);
  background: var(--m-s);
}

.sp__tabs {
  display: flex;
  flex: none;
  align-items: center;
  gap: 4px;
  height: 46px;
  padding: 0 8px;
  border-bottom: 1px solid var(--m-line);
}

.sp__tab {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 6px;
  max-width: 180px;
  height: 30px;
  padding: 0 4px 0 10px;
  border: 1px solid transparent;
  border-radius: 9px;
  font-size: 12.5px;
  color: var(--m-ink2);
  cursor: pointer;

  &:hover {
    background: var(--m-s2);
  }

  &.is-on {
    border-color: var(--m-line);
    color: var(--m-ink);
    background: var(--m-s2);
  }
}

.sp__x {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  padding: 0;
  border: 0;
  border-radius: 6px;
  color: var(--m-ink2);
  cursor: pointer;
  background: none;

  &:hover {
    color: var(--m-ink);
    background: var(--m-s);
  }
}

.sp__menu {
  top: calc(100% + 4px);
  bottom: auto;
}

.sp__kind {
  gap: 10px;
}

.sp__body {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
}

.sp__scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}

.sp__empty {
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 4px;
  padding: 0 24px;
}

.sp__pick {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  max-width: 240px;
  height: 40px;
  padding: 0 12px;
  border: 0;
  border-radius: 9px;
  font-size: 14px;
  text-align: left;
  color: var(--m-ink);
  cursor: pointer;
  background: none;

  &:hover {
    background: var(--m-s2);
  }
}
</style>
