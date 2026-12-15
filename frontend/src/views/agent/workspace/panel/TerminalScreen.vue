<!-- 一个终端的屏幕（带 xterm，用到时才下载）：接上给的会话，先显示服务器回放的输出，再收发实时的；卸载时只断开，
     会话由工作区的终端列表开和结束。铺满放它的地方。 -->
<template>
  <div class="ts">
    <div ref="containerRef" class="ts__screen" />
    <p v-if="ended" class="ts__ended">{{ t('agentWorkspace.terminal.ended') }}</p>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { attachTerminal } from '@/api/terminal'
import type { TerminalConnection } from '@/api/terminalSocket'
import { useTerminalTheme } from '@/components/terminal/useTerminalTheme'
import { useTerminalX } from '@/components/terminal/useTerminalX'
import type { TerminalSession } from '@/types/v1/terminal'

defineOptions({ name: 'TerminalScreen' })

const props = defineProps<{ session: TerminalSession }>()
const { t } = useI18n()
const { theme } = useTerminalTheme()

const ended = ref(false)
let conn: TerminalConnection | null = null

const input = (data: string | Uint8Array) => conn?.input(data)
const { containerRef, mount, write, cols, rows } = useTerminalX({
  theme,
  onData: input,
  onBinary: input,
  onResize: (size) => conn?.resize(size.cols, size.rows),
})

onMounted(() => {
  mount()
  conn = attachTerminal(props.session, {
    onOpen: () => undefined,
    onOutput: (text) => write(text),
    onClose: () => {
      conn = null
      ended.value = true
    },
  })
  if (cols.value > 0 && rows.value > 0) conn.resize(cols.value, rows.value)
})

onBeforeUnmount(() => {
  const c = conn
  conn = null
  c?.close()
})
</script>

<style scoped lang="scss">
.ts {
  position: relative;
  flex: 1;
  min-height: 0;
  height: 100%;
  background: #0f0b14;
}

.ts__screen {
  width: 100%;
  height: 100%;
  padding: 6px 10px;
}

.ts__ended {
  position: absolute;
  inset: auto 0 0;
  margin: 0;
  padding: 4px 10px;
  font-size: 12px;
  color: #fff;
  background: rgb(0 0 0 / 60%);
}
</style>
