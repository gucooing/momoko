<!-- 输入框：写消息、带附件（选、粘贴、拖进来的文件上传，从文件树拖进来的是引用）；Agent 给的 / 命令。
     框里下面一排：左边添加附件、模式，右边模型（推理强度、速度、Ultracode 在它的面板里）、用的地方给的状态（打开的会话是上下文用量）和发送。
     用的地方给的选择（新会话的文件夹、Agent、选项）放在框上面连着的一条里。最右边只有一个按钮，照 Claude 桌面版：
     没在跑时是发送；跑着时框里空着是停止（Esc 也停），写了东西是发送——能插话的 Agent 回车插进这一轮、Ctrl+Enter 排到这一轮之后，
     不能插话的回车就排队（排着的能撤回、能马上发）；跑着时框里的提示写着这几个键。 -->
<template>
  <div class="cp">
    <div v-if="queue.length" class="cp__queue">
      <div v-for="q in queue" :key="q.id" class="cp__queued">
        <UIcon name="i-lucide-clock" :title="t('agentWorkspace.composer.queuedTitle')" />
        <span class="ag-ellipsis">{{ q.text }}</span>
        <span class="ag-grow" />
        <button type="button" class="ag-link" :title="t('agentWorkspace.composer.sendNowTitle')" @click="emit('sendNow', q.id)">{{ t('agentWorkspace.composer.sendNow') }}</button>
        <button type="button" class="ag-icon-btn" :aria-label="t('agentWorkspace.composer.withdraw')" :title="t('agentWorkspace.composer.withdraw')" @click="emit('withdraw', q.id)">
          <UIcon name="i-lucide-x" />
        </button>
      </div>
    </div>

    <div v-if="$slots.context" class="cp__context"><slot name="context" /></div>

    <div class="cp__box" :class="{ 'is-drag': dragging }" @dragover.prevent="dragging = true" @dragleave="dragging = false" @drop.prevent="onDrop">
      <div v-if="attachments.chips.value.length" class="cp__chips">
        <div v-for="c in attachments.chips.value" :key="c.key" class="cp__att" :class="{ 'ag-busy': c.uploading, 'is-bad': c.error }">
          <img v-if="c.preview" :src="c.preview" :alt="c.name" class="cp__thumb" />
          <span v-else class="ag-chip"><UIcon :name="c.attachment?.path ? 'i-lucide-at-sign' : 'i-lucide-paperclip'" />{{ c.name }}</span>
          <button type="button" class="cp__x" :aria-label="t('agentWorkspace.composer.removeAttachment', { name: c.name })" @click="attachments.remove(c.key)">
            <UIcon name="i-lucide-x" />
          </button>
          <span v-if="c.error" class="cp__err">{{ c.error }}</span>
        </div>
      </div>
      <div v-if="slashOpen" class="cp__slash" role="listbox">
        <button
          v-for="(c, i) in slashMatches"
          :key="c.name"
          type="button"
          role="option"
          class="cp__cmd"
          :class="{ 'is-on': i === slashIndex }"
          :aria-selected="i === slashIndex"
          @mouseenter="slashIndex = i"
          @click="pickCommand(c.name)"
        >
          <span class="ag-mono cp__cmdname">{{ c.name }}</span><span class="ag-muted ag-ellipsis">{{ c.description }}</span>
        </button>
      </div>
      <textarea
        ref="input"
        v-model="text"
        class="cp__input"
        rows="2"
        :placeholder="hint"
        :aria-label="hint"
        @keydown="onKey"
        @paste="onPaste"
      />
      <div class="cp__inbar">
        <button type="button" class="ag-icon-btn cp__plus" :aria-label="t('agentWorkspace.composer.attach')" :title="t('agentWorkspace.composer.attach')" @click="fileInput?.click()">
          <UIcon name="i-lucide-plus" />
        </button>
        <input ref="fileInput" type="file" multiple hidden @change="onPicked" />
        <ModeMenu v-if="agent" :agent="agent" :options="options" @update:options="(o) => emit('choose', account, o)" />
        <span class="ag-grow" />
        <ModelPicker
          v-if="agent"
          :agent="agent"
          :accounts="accounts"
          :account="account"
          :options="options"
          @choose="(acc, o) => emit('choose', acc, o)"
        />
        <slot name="status" />
        <button
          v-if="running && !hasInput"
          type="button"
          class="cp__send"
          :aria-label="t('agentWorkspace.composer.stopKey')"
          :title="t('agentWorkspace.composer.stopKey')"
          @click="emit('stop')"
        >
          <UIcon name="i-heroicons-stop-solid" />
        </button>
        <button v-else type="button" class="cp__send" :disabled="!canSend || sending" :aria-label="sendTitle" :title="sendTitle" @click="submit(running && canSteer)">
          <UIcon name="i-lucide-arrow-up" />
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AgentAttachment, AgentQueuedMessage } from '@/types/v1/agent'
import type { AgentAccountChoice, AgentChoice, AgentCommand, AgentOptions } from '@/types/v1/agent_setting'
import { PATH_DRAG_TYPE, useAttachments } from '../useAttachments'
import ModeMenu from './ModeMenu.vue'
import ModelPicker from './ModelPicker.vue'

defineOptions({ name: 'MessageComposer' })

const props = defineProps<{
  placeholder: string
  agent: AgentChoice | undefined
  accounts: AgentAccountChoice[]
  account: string
  options: AgentOptions
  running: boolean
  canSteer: boolean
  queue: AgentQueuedMessage[]
  commands: AgentCommand[]
  /** 发出去时调用；失败时抛错，输入框里的内容留着 */
  onSend: (text: string, attachments: AgentAttachment[], steer: boolean) => Promise<void>
}>()
const emit = defineEmits<{
  stop: []
  withdraw: [id: string]
  sendNow: [id: string]
  /** 换了账号或选项（换账号时模型、推理强度、速度、Ultracode 已经回到默认） */
  choose: [account: string, options: AgentOptions]
}>()

const { t } = useI18n()
const text = ref('')
const sending = ref(false)
const dragging = ref(false)
const input = ref<HTMLTextAreaElement>()
const fileInput = ref<HTMLInputElement>()
const attachments = useAttachments(t('agentWorkspace.composer.uploadFailed'))

/** 放回输入框（不能退回对话的 Agent 用） */
const putBack = (value: string) => {
  text.value = value
  input.value?.focus()
}
defineExpose({ putBack, addPath: attachments.addPath })

/** 框里写了东西（或者带了附件）：跑着时最右边的按钮是发送，不是停止 */
const hasInput = computed(() => !!text.value.trim() || attachments.chips.value.length > 0)
const canSend = computed(() => (!!text.value.trim() || attachments.ready.value.length > 0) && !attachments.busy.value)
/** 跑着时框里提示这几个键 */
const hint = computed(() => {
  if (!props.running) return props.placeholder
  return props.canSteer ? t('agentWorkspace.composer.runningSteer') : t('agentWorkspace.composer.runningQueue')
})
const sendTitle = computed(() => {
  if (!props.running) return t('agentWorkspace.composer.send')
  return props.canSteer ? t('agentWorkspace.composer.steer') : t('agentWorkspace.composer.queue')
})

const submit = async (steer: boolean) => {
  if (!canSend.value || sending.value) return
  sending.value = true
  try {
    await props.onSend(text.value.trim(), attachments.ready.value, steer)
    text.value = ''
    attachments.clear()
  } finally {
    sending.value = false
  }
}

// —— / 命令 ——
// 会话的进程报的命令；还没有进程（新会话、进程结束了）时用检测 Agent 时记下的
const allCommands = computed(() => (props.commands.length ? props.commands : (props.agent?.commands ?? [])))
const slashMatches = computed(() => allCommands.value.filter((c) => c.name.startsWith(text.value)))
const slashOpen = computed(() => /^\/\S*$/.test(text.value) && slashMatches.value.length > 0)
// 列表里选中的那条：一弹出来是第一条，上下键换；回车直接发它，Tab 只补全
const slashIndex = ref(0)
watch(slashMatches, () => (slashIndex.value = 0))
const pickCommand = (name: string) => {
  text.value = `${name} `
  input.value?.focus()
}

const onKey = (e: KeyboardEvent) => {
  if (e.isComposing) return
  if (slashOpen.value) {
    const n = slashMatches.value.length
    const picked = slashMatches.value[slashIndex.value]
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      slashIndex.value = (slashIndex.value + (e.key === 'ArrowDown' ? 1 : n - 1)) % n
      return
    }
    if (e.key === 'Tab' && picked) {
      e.preventDefault()
      pickCommand(picked.name)
      return
    }
    if (e.key === 'Enter' && !e.shiftKey && picked) {
      e.preventDefault()
      text.value = picked.name
      void submit(false)
      return
    }
  }
  // 回车：没在跑时发送；跑着时能插话的插进这一轮，Ctrl+Enter（或者不能插话）排到这一轮之后。Esc：跑着时停下
  if (e.key === 'Enter' && !e.shiftKey) {
    e.preventDefault()
    void submit(props.running && props.canSteer && !(e.ctrlKey || e.metaKey))
    return
  }
  if (e.key === 'Escape' && props.running) {
    e.preventDefault()
    emit('stop')
  }
}

const onPicked = (e: Event) => {
  const el = e.target as HTMLInputElement
  attachments.addFiles([...(el.files ?? [])])
  el.value = ''
}

// 拖进来的：文件树里的路径是引用，电脑上的文件是上传
const onDrop = (e: DragEvent) => {
  dragging.value = false
  const path = e.dataTransfer?.getData(PATH_DRAG_TYPE)
  if (path) attachments.addPath(path)
  else attachments.addFiles([...(e.dataTransfer?.files ?? [])])
}

// 粘贴的图片、文件当附件；只有文字时照常粘贴
const onPaste = (e: ClipboardEvent) => {
  const files = [...(e.clipboardData?.files ?? [])]
  if (!files.length) return
  e.preventDefault()
  attachments.addFiles(files)
}

</script>

<style scoped lang="scss">
.cp {
  width: 100%;
  padding: 0 32px 16px;
}

.cp__queue {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-bottom: 6px;
  opacity: 0.8;
}

.cp__queued {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 10px;
  border-radius: 10px;
  font-size: 12.5px;
  background: var(--m-s2);
}

// 框上面连着的一条（新会话的文件夹、Agent、选项）：垫在框后面，下沿被框盖住
.cp__context {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px;
  margin: 0 14px -14px;
  padding: 4px 8px 18px;
  border: 1px solid var(--m-line);
  border-bottom: 0;
  border-radius: 14px 14px 0 0;
  background: var(--m-s2);
}

.cp__box {
  position: relative;
  z-index: 1;
  border: 1px solid var(--m-line);
  border-radius: 18px;
  background: var(--m-s);

  &.is-drag {
    border-color: var(--m-p);
  }

  &:focus-within {
    border-color: var(--m-p);
  }
}

.cp__chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  padding: 8px 10px 0;
}

.cp__att {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 4px;
  max-width: 260px;

  &.is-bad .cp__thumb,
  &.is-bad .ag-chip {
    outline: 1px solid var(--m-bad);
  }
}

.cp__thumb {
  width: 64px;
  height: 64px;
  border-radius: 10px;
  object-fit: cover;
  background: var(--m-s2);
}

// 移除：右上角的小圆按钮
.cp__x {
  position: absolute;
  top: -6px;
  right: -6px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  padding: 0;
  border: 1px solid var(--m-line);
  border-radius: 50%;
  font-size: 11px;
  color: var(--m-ink2);
  cursor: pointer;
  background: var(--m-s);
}

.cp__err {
  font-size: 11.5px;
  color: var(--m-bad);
  overflow-wrap: anywhere;
}

.cp__input {
  display: block;
  width: 100%;
  min-height: 64px;
  max-height: 260px;
  padding: 10px 12px;
  border: 0;
  font-size: 13.5px;
  line-height: 1.6;
  resize: vertical;
  color: var(--m-ink);
  background: transparent;
  outline: none;
}




.cp__slash {
  position: absolute;
  bottom: 100%;
  left: 0;
  right: 0;
  z-index: 20;
  max-height: 240px;
  overflow-y: auto;
  padding: 4px;
  border: 1px solid var(--m-line);
  border-radius: 12px;
  background: var(--m-s);
  box-shadow: 0 10px 28px rgb(0 0 0 / 14%);
}

.cp__cmd {
  display: flex;
  gap: 10px;
  width: 100%;
  min-height: 30px;
  padding: 0 10px;
  border: 0;
  border-radius: 8px;
  align-items: center;
  text-align: left;
  cursor: pointer;
  background: none;

  &.is-on {
    background: var(--m-s2);
  }
}

.cp__cmdname {
  flex: none;
  white-space: nowrap;
}

.cp__inbar {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 2px 8px 8px;
}

.cp__plus {
  flex: none;
  font-size: 17px;
}

.cp__send {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border: 0;
  border-radius: 50%;
  color: var(--m-pOn);
  cursor: pointer;
  background: var(--m-p);

  &:disabled {
    cursor: default;
    opacity: 0.4;
  }
}

</style>
