<!-- 单个 SSH 会话：TerminalConsole 加上这个标签的连接（节点上的 SSH 终端会话，见 useSshConnection）和主机信息。
     顶栏工具按原型：复制 / 粘贴 / 字号 / 明暗 / 全屏，最右是「断开 / 重连」药丸；底栏：状态 · 地址 · 终端类型 · 列×行 · 会话时长 · 认证方式。
     手机：顶栏由 #lead 放主机与状态（插槽参数 cols / rows），无底栏，终端满屏、下方按键条。
     同一页面可同时开多个会话（由 index.vue 用 v-show 切换）。暴露 sendCommand(cmd) 给「快捷命令」。 -->
<template>
  <TerminalConsole
    ref="term"
    class="ssh-session"
    :title="connInfo.name || connInfo.username"
    :subtitle="addr"
    :status="socketStatus"
    :status-label="statusLabel"
    :actions="actions"
    actions-end
    compact-action-labels
    :compact-footer="false"
    @data="onData"
    @resize="onResize"
    @action="onAction"
  >
    <template v-if="$slots.lead" #lead>
      <slot name="lead" :cols="term?.cols || 0" :rows="term?.rows || 0" />
    </template>

    <template #overlay>
      <div v-if="showOverlay" class="ssh-session__overlay">
        <div class="ssh-session__overlay-box">
          <span class="ssh-session__overlay-title">
            {{ socketStatus === 'error' ? t('ssh.common.connectionFailed') : t('ssh.term.closedTitle') }}
          </span>
          <span class="ssh-session__overlay-desc">{{ t('ssh.term.closedDesc') }}</span>
          <UButton color="primary" icon="i-lucide-rotate-cw" @click="reconnect">
            {{ t('ssh.term.reconnectNow') }}
          </UButton>
        </div>
      </div>
    </template>

    <template #footer-right>
      <span class="ssh-session__foot">
        <span v-if="startedAt" class="m-num">{{ t('ssh.term.sessionDuration', { time: durationText }) }}</span>
        <span v-if="authLabel">{{ authLabel }}</span>
      </span>
    </template>
  </TerminalConsole>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useIntervalFn } from '@vueuse/core'
import { SSHAuthType, type SSHHostInfo } from '@/types/v1/openssh'
import type { TerminalAction } from '@/components/terminal/TerminalShell.vue'
import TerminalConsole from '@/components/terminal/TerminalConsole.vue'
import type { ConsoleSocketStatus } from '@/stores/instance/types'
import { useSshConnection } from './useSshConnection'
import { useSshHostInfo } from './useSshHostInfo'

defineOptions({ name: 'SshSession' })

const props = defineProps<{ hostId: string }>()
const emit = defineEmits<{
  info: [info: SSHHostInfo]
  status: [status: ConsoleSocketStatus]
}>()

const { t } = useI18n()
const term = ref<InstanceType<typeof TerminalConsole>>()
const everConnected = ref(false)
const now = ref(Date.now())

const { info, load } = useSshHostInfo(props.hostId)
const conn = useSshConnection(props.hostId, {
  output: (text) => term.value?.write(text),
  closed: () => notifyClosed(),
})
const socketStatus = conn.status

const notifyClosed = () => {
  emit('status', socketStatus.value)
  term.value?.writeln('')
  term.value?.writeln(`\x1b[31m${t('ssh.common.disconnectedNotice')}\x1b[0m`)
}

const connInfo = computed(() => ({
  host: info.value?.host ?? '-',
  port: String(info.value?.port ?? 22),
  username: info.value?.username ?? '',
  name: info.value?.name ?? '',
}))
const addr = computed(() => `${connInfo.value.username}@${connInfo.value.host}:${connInfo.value.port}`)

const authLabel = computed(() => {
  const i = info.value
  if (i?.authType === SSHAuthType.SSH_AUTH_TYPE_KEY) {
    return i.keyType ? `${t('ssh.term.authKey')} · ${i.keyType}` : t('ssh.term.authKey')
  }
  if (i?.authType === SSHAuthType.SSH_AUTH_TYPE_PASSWORD) return t('ssh.term.authPassword')
  return ''
})

useIntervalFn(() => {
  now.value = Date.now()
}, 1000)

const startedAt = conn.startedAt
const durationText = computed(() => {
  const total = Math.max(0, Math.floor((now.value - startedAt.value) / 1000))
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${pad(Math.floor(total / 3600))}:${pad(Math.floor((total % 3600) / 60))}:${pad(total % 60)}`
})

const showOverlay = computed(
  () => (everConnected.value && socketStatus.value === 'disconnected') || socketStatus.value === 'error',
)

const onData = (data: string | Uint8Array) => conn.input(data)
const onResize = ({ cols, rows }: { cols: number; rows: number }) => conn.resize(cols, rows)

const statusLabel = computed(() => {
  switch (socketStatus.value) {
    case 'connected':
      return t('ssh.common.connected')
    case 'connecting':
      return t('ssh.common.connecting')
    case 'error':
      return t('ssh.common.connectionFailed')
    default:
      return t('ssh.term.closed')
  }
})

const actions = computed<TerminalAction[]>(() => {
  const live = socketStatus.value === 'connected' || socketStatus.value === 'connecting'
  return [
    live
      ? { key: 'disconnect', icon: 'HOutline:PowerIcon', label: t('ssh.term.disconnectShort'), tone: 'danger' }
      : { key: 'reconnect', icon: 'HOutline:ArrowPathIcon', label: t('ssh.term.reconnectShort'), tone: 'primary' },
  ]
})

/** 重新读主机信息（快捷命令等改了之后），不影响连接 */
const reloadInfo = async () => {
  const i = await load()
  if (i) emit('info', i)
  return i
}

const connect = async () => {
  emit('status', 'connecting')
  await reloadInfo()
  await conn.connect(term.value?.cols ?? 0, term.value?.rows ?? 0)
  emit('status', socketStatus.value)
  if (socketStatus.value === 'error') feedback.warning(t('ssh.common.connectionFailed'))
}

const disconnect = () => {
  if (conn.disconnect()) notifyClosed()
  else emit('status', socketStatus.value)
}

const reconnect = () => {
  disconnect()
  void connect()
}

const onAction = (key: string) => {
  if (key === 'reconnect') reconnect()
  else if (key === 'disconnect') disconnect()
}

/** 快捷命令：整行发送并回车 */
const sendCommand = (cmd: string) => {
  if (!conn.connected()) {
    feedback.warning(t('ssh.term.notConnected'))
    return
  }
  conn.input(`${cmd}\r`)
  term.value?.focus()
}

const focus = () => term.value?.focus()
const fit = () => term.value?.fit()

// 连上时记下「连过」（断开后才显示重连遮罩）、聚焦终端、告诉页面
watch(socketStatus, (s) => {
  if (s !== 'connected') return
  everConnected.value = true
  emit('status', s)
  term.value?.focus()
})

onMounted(() => void connect())

defineExpose({ reconnect, disconnect, focus, fit, sendCommand, reloadInfo })
</script>

<style scoped lang="scss">
.ssh-session__overlay {
  position: absolute;
  inset: 0;
  z-index: 5;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 0 16px;
  background: rgba(15, 11, 20, 0.78);
}
.ssh-session__overlay-box {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
  text-align: center;
}
.ssh-session__overlay-title {
  font-family: var(--app-font-display);
  font-size: 1rem;
  font-weight: 600;
  color: #e8e3ee;
}
.ssh-session__overlay-desc {
  font-size: 0.8125rem;
  color: #b8b0c2;
}
.ssh-session__meta {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 0.75rem;
  font-weight: 600;
  color: var(--el-text-color-secondary);
  white-space: nowrap;
}
.ssh-session__meta :deep(.iconify) {
  width: 14px;
  height: 14px;
}
.ssh-session__foot {
  display: inline-flex;
  align-items: center;
  gap: 14px;
}

/* 手机（按原型）：终端满屏 —— 顶栏实底 + 下边线，屏幕无圆角，按键条实底 + 上边线 */
@media (width <= 768px) {
  .ssh-session.term-shell {
    gap: 0;
    padding: 0;
    border: 0;
    border-radius: 0;
  }
  .ssh-session :deep(.term-shell__bar) {
    min-height: 60px;
    padding: 6px 10px 6px 6px;
    background: var(--el-bg-color);
    border-bottom: 1px solid var(--el-border-color-light);
  }
  .ssh-session :deep(.term-shell__lead) {
    gap: 2px;
  }
  .ssh-session :deep(.term-shell__screen) {
    border-radius: 0;
  }
  .ssh-session :deep(.term-shell__keysrow) {
    margin: 0;
    padding: 8px 0 8px 8px;
    gap: 0;
    background: var(--el-bg-color);
    border-top: 1px solid var(--el-border-color-light);
  }
  .ssh-session :deep(.term-shell__keys) {
    padding-right: 8px;
  }
  .ssh-session :deep(.term-shell__kbd) {
    width: 52px;
    height: 44px;
    margin: -8px 0;
  }
}
</style>
