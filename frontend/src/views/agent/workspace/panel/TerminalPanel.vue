<!-- 终端面板，照 JetBrains 的终端窗口：上面一排是开着的终端（标题是哪种 shell 或哪台 SSH 主机，同名的带编号，每个能关），
     「+」开一个默认的本机终端，「⌄」选开哪种（本机能开的几种 shell、SSH 主机，和悬浮终端用同一个选择列表），右边「—」收起；
     下面是正在看的那个。IDE 底部和 Agent 模式侧边栏都是它，看的是同一组终端（工作区的终端列表，按会话分开）。
     打开时一个都没有就先开一个默认的；收起、切走只断开，关掉最后一个也收起。 -->
<template>
  <div class="tp">
    <div class="tp__bar">
      <TabStrip :items="items" :active="group.active || undefined" :label="t('agentWorkspace.terminal.tabs')" @select="select" @close="closeTab">
        <div
          v-for="tab in group.tabs"
          :key="tab.id"
          class="tp__tab"
          :class="{ 'is-on': tab.id === group.active }"
          role="tab"
          tabindex="0"
          :title="titleOf(tab)"
          :aria-selected="tab.id === group.active"
          @click="select(tab.id)"
          @keydown.enter="select(tab.id)"
        >
          <UIcon :name="iconOf(tab)" />
          <span class="ag-ellipsis">{{ titleOf(tab) }}</span>
          <button type="button" class="tp__x" :aria-label="t('agentWorkspace.terminal.close', { name: titleOf(tab) })" @click.stop="closeTab(tab.id)">
            <UIcon name="i-lucide-x" />
          </button>
        </div>
      </TabStrip>
      <button type="button" class="ag-icon-btn tp__btn" :title="t('agentWorkspace.terminal.add')" :aria-label="t('agentWorkspace.terminal.add')" @click="open()">
        <UIcon name="i-lucide-plus" />
      </button>
      <button
        ref="pickBtn"
        type="button"
        class="ag-icon-btn tp__btn"
        :aria-expanded="picking"
        :title="t('agentWorkspace.terminal.pick')"
        :aria-label="t('agentWorkspace.terminal.pick')"
        @click="togglePick"
      >
        <UIcon name="i-lucide-chevron-down" />
      </button>
      <Teleport to="body">
        <div v-if="picking" ref="pickMenu" class="tp__menu" :style="pickStyle" @keydown.esc="picking = false">
          <TerminalPicker @shell="(shell) => open({ shell })" @ssh="(host) => open({ host })" @done="picking = false" />
        </div>
      </Teleport>
      <span class="ag-grow" />
      <button type="button" class="ag-icon-btn tp__btn" :title="t('agentWorkspace.terminal.collapse')" :aria-label="t('agentWorkspace.terminal.collapse')" @click="emit('collapse')">
        <UIcon name="i-lucide-minus" />
      </button>
    </div>
    <div class="tp__body">
      <TerminalScreen v-if="current?.session" :key="current.id" :session="current.session" />
      <p v-else-if="current" class="ag-hint ag-busy tp__opening">{{ t('agentWorkspace.terminal.opening') }}</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { onClickOutside } from '@vueuse/core'
import TerminalPicker from '@/components/terminal/TerminalPicker.vue'
import TabStrip from '@/components/ui/TabStrip.vue'
import { usePopupPosition } from '@/composables/usePopupPosition'
import { TerminalKind } from '@/types/v1/terminal'
import { useTerminals, type TerminalTab, type TerminalTarget } from '../useTerminals'

defineOptions({ name: 'TerminalPanel' })

// 带 xterm，有终端要显示时才下载
const TerminalScreen = defineAsyncComponent(() => import('./TerminalScreen.vue'))

const props = defineProps<{
  /** 哪一组终端（terminalKey）和新开的从哪个目录起 */
  groupKey: string
  cwd: string
}>()
const emit = defineEmits<{ collapse: [] }>()

const { t } = useI18n()
const { group, add, close, select } = useTerminals(props.groupKey, props.cwd)
const current = computed(() => group.tabs.find((x) => x.id === group.active))

// 选开哪种的列表：浮在最上层，下面放不下就往上弹
const picking = ref(false)
const pickBtn = ref<HTMLElement>()
const pickMenu = ref<HTMLElement>()
const { place, style: pickStyle } = usePopupPosition('start')
const togglePick = () => {
  place(pickBtn.value)
  picking.value = !picking.value
}
onClickOutside(pickMenu, () => (picking.value = false), { ignore: [pickBtn] })

const open = (target: TerminalTarget = {}) => {
  picking.value = false
  void add(target)
}

/** 标题：哪种 shell 或哪台主机（还不知道时是「终端」），前面有同名的就带编号，「Git Bash (2)」 */
const titleOf = (tab: TerminalTab) => {
  const label = tab.label || t('agentWorkspace.terminal.title')
  const k = group.tabs.filter((x) => x.id <= tab.id && (x.label || t('agentWorkspace.terminal.title')) === label).length
  return k > 1 ? t('agentWorkspace.terminal.numbered', { name: label, n: k }) : label
}
const iconOf = (tab: TerminalTab) => (tab.session?.kind === TerminalKind.TERMINAL_KIND_SSH ? 'i-lucide-server' : 'i-lucide-square-terminal')
/** 放不下时「全部标签」列表里的 */
const items = computed(() => group.tabs.map((tab) => ({ key: tab.id, label: titleOf(tab), icon: iconOf(tab) })))

const closeTab = (id: number) => {
  close(id)
  if (!group.tabs.length) emit('collapse')
}

onMounted(() => {
  if (!group.tabs.length) open()
})
</script>

<style scoped lang="scss">
.tp {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  background: var(--m-s);
}

.tp__bar {
  display: flex;
  flex: none;
  align-items: center;
  gap: 4px;
  height: 36px;
  padding: 0 6px 0 8px;
  border-bottom: 1px solid var(--m-line);
}

.tp__tab {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 6px;
  max-width: 200px;
  height: 26px;
  padding: 0 2px 0 8px;
  border: 1px solid transparent;
  border-radius: 7px;
  font-size: 12.5px;
  color: var(--m-ink2);
  cursor: pointer;

  &:hover {
    background: var(--m-s2);
  }

  &.is-on {
    border-color: var(--m-p);
    color: var(--m-ink);
    background: var(--m-s2);
  }
}

.tp__x {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  padding: 0;
  border: 0;
  border-radius: 5px;
  color: var(--m-ink2);
  cursor: pointer;
  background: none;

  &:hover {
    color: var(--m-ink);
    background: var(--m-s);
  }
}

.tp__btn {
  width: 26px;
  height: 26px;
}

// 选开哪种的列表（放在 body 上，位置见 usePopupPosition）
.tp__menu {
  z-index: 3000;
  width: 280px;
  padding: 6px;
  border: 1px solid var(--m-line);
  border-radius: 12px;
  background: var(--m-s);
  box-shadow: 0 16px 40px -16px rgb(20 10 30 / 40%);
}

.tp__body {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
  background: #0f0b14;
}

.tp__opening {
  margin: 0;
  padding: 8px 10px;
  color: #cbd5e1;
}
</style>
