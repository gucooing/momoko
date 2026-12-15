<!-- 悬浮窗里当前标签的终端视图：接入节点上的终端会话，节点先回放最近的输出，再收发实时输入输出。
     切走、最小化、关窗口时卸载，只断开视图，程序在节点上继续运行。
     连接断了通知窗口去节点上核对：会话还在就盖一层「重新连接」，已经结束的由窗口移走。 -->
<template>
  <div class="tds" :class="{ 'is-clear': dock.look.opacity < 1 }" :style="{ '--tds-bg': screen.background, '--tds-fg': screen.foreground }">
    <div ref="containerRef" class="tds__screen" />
    <div v-if="status === 'disconnected'" class="tds__over">
      <span class="tds__over-t">{{ t('termDock.disconnected') }}</span>
      <button type="button" class="td-btn td-btn--p" @click="attach">
        <UIcon name="i-lucide-rotate-cw" />{{ t('termDock.reconnect') }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, toRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { terminalThemeFor, useTerminalX } from '@/components/terminal/useTerminalX'
import { useTerminalTheme } from '@/components/terminal/useTerminalTheme'
import type { TerminalSession } from '@/types/v1/terminal'
import { dock } from './state'
import { useDockConnection } from './useDockConnection'

defineOptions({ name: 'DockSession' })

const props = defineProps<{ session: TerminalSession }>()
const emit = defineEmits<{ dropped: [] }>()

const { t } = useI18n()
const themeStore = useThemeStore()
const { theme } = useTerminalTheme()

const { status, connect, input, resize } = useDockConnection(props.session, {
  output: (text) => write(text),
  dropped: () => emit('dropped'),
})

const { containerRef, mount, write, reset, focus, fit, cols, rows } = useTerminalX({
  theme,
  onData: input,
  onBinary: input,
  onResize: (size) => resize(size.cols, size.rows),
  fontSizeRef: toRef(dock.look, 'fontSize'),
})

// 屏幕留白、断开时的提示和终端同色
const screen = computed(() => terminalThemeFor(theme.value, themeStore.hasTerminalTokens ? themeStore.tokens : null))

/** 接上（重连时节点从头回放保留的输出，所以先清屏） */
const attach = () => {
  reset()
  connect(cols.value, rows.value)
}

watch(status, (s) => {
  if (s === 'connected') focus()
})

onMounted(() => {
  mount()
  attach()
})

defineExpose({ fit, focus })
</script>

<style scoped lang="scss">
.tds {
  position: absolute;
  inset: 0;
  padding: 6px 4px 4px 10px;
  // --td-alpha 由窗口给（不透明度设置），文字不受影响
  background: color-mix(in srgb, var(--tds-bg) var(--td-alpha, 100%), transparent);
}
// 半透明：xterm 自己的底色去掉，露出上面那层
.tds.is-clear :deep(.xterm),
.tds.is-clear :deep(.xterm-viewport),
.tds.is-clear :deep(.xterm-scrollable-element) {
  background-color: transparent !important;
}
.tds__screen {
  width: 100%;
  height: 100%;
}
.tds__over {
  position: absolute;
  inset: 0;
  z-index: 2;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  background: color-mix(in srgb, var(--tds-bg) 78%, transparent);
}
.tds__over-t {
  font-size: 13px;
  font-weight: 600;
  color: var(--tds-fg);
}
</style>
