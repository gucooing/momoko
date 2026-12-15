<!-- 输入框里的模式按钮，照 Codex 桌面版：点开先问操作要怎么批准，每种模式一行图标、名称和说明；会放开限制的用警示色，
     切过去前确认一次。有哪些模式由 Agent 给（ACP Agent 的是它自己报的）；会话没选时显示 Agent 自己设置里的那种。 -->
<template>
  <div v-if="items.length" ref="root" class="mm">
    <button type="button" class="mm__btn" :class="{ 'is-danger': current?.danger }" :aria-expanded="open" @click="open = !open">
      {{ current?.title ?? t('agentWorkspace.composer.agentMode') }}
    </button>
    <div v-if="open" class="mm__menu" role="menu" :aria-label="t('agentWorkspace.composer.modeQuestion', { agent: agent.name })">
      <div class="mm__head">{{ t('agentWorkspace.composer.modeQuestion', { agent: agent.name }) }}</div>
      <button
        v-for="m in items"
        :key="m.key"
        type="button"
        role="menuitemradio"
        :aria-checked="m === current"
        class="mm__item"
        :class="{ 'is-danger': m.danger }"
        @click="pick(m)"
      >
        <UIcon :name="m.icon" class="mm__icon" />
        <span class="mm__text">
          <strong>{{ m.title }}</strong>
          <span v-if="m.desc">{{ m.desc }}</span>
        </span>
        <UIcon v-if="m === current" name="i-lucide-check" class="mm__check" />
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { onClickOutside } from '@vueuse/core'
import { Dialog } from '@/utils/dialog'
import type { AgentChoice, AgentOptions } from '@/types/v1/agent_setting'
import { isMode, modeIcon, withMode } from '../../format'

defineOptions({ name: 'ModeMenu' })

const props = defineProps<{ agent: AgentChoice; options: AgentOptions }>()
const emit = defineEmits<{ 'update:options': [options: AgentOptions] }>()

const { t } = useI18n()
const open = ref(false)
const root = ref<HTMLElement>()
onClickOutside(root, () => (open.value = false))

interface ModeItem {
  key: string
  title: string
  desc: string
  icon: string
  danger: boolean
  /** 这种模式是不是对得上这组选项 */
  matches: (o: AgentOptions) => boolean
  apply: () => AgentOptions
}

const items = computed<ModeItem[]>(() => {
  const own = (props.agent.capabilities?.modes ?? []).map((m) => ({
    key: m.id,
    title: t(`agentCommon.modes.${m.id}.title`),
    desc: t(`agentCommon.modes.${m.id}.desc`),
    icon: modeIcon(m.id),
    danger: m.danger,
    matches: (o: AgentOptions) => isMode(m, o),
    apply: () => withMode(props.options, m),
  }))
  const reported = props.agent.modes.map((m) => ({
    key: m.id,
    title: m.name,
    desc: m.description,
    icon: modeIcon(m.id),
    danger: false,
    matches: (o: AgentOptions) => o.acpMode === m.id,
    apply: () => ({ ...props.options, acpMode: m.id }),
  }))
  return [...own, ...reported]
})
/** 在用的模式：会话选了的，否则 Agent 自己设置里的 */
const current = computed(
  () =>
    items.value.find((m) => m.matches(props.options)) ??
    (props.agent.configured ? items.value.find((m) => m.matches(props.agent.configured!)) : undefined),
)

const pick = (m: ModeItem) => {
  open.value = false
  if (m === current.value) return
  if (!m.danger) {
    emit('update:options', m.apply())
    return
  }
  Dialog.confirm({
    title: t('agentWorkspace.composer.dangerTitle', { mode: m.title }),
    content: m.desc,
    confirmText: t('agentWorkspace.composer.dangerConfirm', { mode: m.title }),
    onConfirm: () => emit('update:options', m.apply()),
  })
}
</script>

<style scoped lang="scss">
.mm {
  position: relative;
  flex: 0 1 auto;
  min-width: 0;
}

.mm__btn {
  max-width: min(220px, 100%);
  height: 28px;
  padding: 0 10px;
  overflow: hidden;
  border: 0;
  border-radius: 14px;
  font-size: 12.5px;
  white-space: nowrap;
  text-overflow: ellipsis;
  color: var(--m-ink2);
  cursor: pointer;
  background: var(--m-s2);

  &:hover {
    color: var(--m-ink);
  }

  &.is-danger {
    color: var(--m-warn);
  }
}

.mm__menu {
  position: absolute;
  bottom: calc(100% + 8px);
  left: 0;
  z-index: 30;
  display: flex;
  flex-direction: column;
  width: 300px;
  padding: 6px;
  border: 1px solid var(--m-line);
  border-radius: 16px;
  background: var(--m-s);
  box-shadow: 0 12px 32px rgb(0 0 0 / 16%);
}

.mm__head {
  padding: 6px 8px 4px;
  font-size: 12px;
  color: var(--m-ink2);
}

.mm__item {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 7px 8px;
  border: 0;
  border-radius: 10px;
  text-align: left;
  color: var(--m-ink);
  cursor: pointer;
  background: none;

  &:hover {
    background: var(--m-s2);
  }

  &.is-danger {
    color: var(--m-warn);

    .mm__text span {
      color: var(--m-warn);
    }
  }
}

.mm__icon {
  flex: none;
  margin-top: 2px;
  font-size: 15px;
}

.mm__text {
  display: flex;
  flex: 1;
  min-width: 0;
  flex-direction: column;
  gap: 1px;

  strong {
    font-size: 13px;
    font-weight: 600;
  }

  span {
    font-size: 11.5px;
    line-height: 1.4;
    color: var(--m-ink2);
  }
}

.mm__check {
  flex: none;
  margin-top: 2px;
}
</style>
