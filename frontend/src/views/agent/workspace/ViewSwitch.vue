<!-- Agent / IDE 模式切换：放在左边栏最上面一行（Agent 模式的会话栏、IDE 模式的侧栏）；IDE 的侧栏关着时竖着放在活动栏顶上。 -->
<template>
  <div class="vs" :class="{ 'is-vertical': vertical }" role="group" :aria-label="t('agentWorkspace.header.mode')">
    <button type="button" :aria-pressed="view === 'agent'" title="Agent" aria-label="Agent" @click="emit('set', 'agent')">
      <UIcon name="i-lucide-message-square-text" />
    </button>
    <button type="button" :aria-pressed="view === 'ide'" title="IDE" aria-label="IDE" @click="emit('set', 'ide')">
      <UIcon name="i-lucide-square-code" />
    </button>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { WorkspaceView } from './useWorkspace'

defineOptions({ name: 'ViewSwitch' })

defineProps<{ view: WorkspaceView; vertical?: boolean }>()
const emit = defineEmits<{ set: [view: WorkspaceView] }>()

const { t } = useI18n()
</script>

<style scoped lang="scss">
.vs {
  display: inline-flex;
  flex: none;
  padding: 2px;
  border-radius: 9px;
  background: var(--m-s2);

  &.is-vertical {
    flex-direction: column;
    gap: 2px;
  }

  button {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 32px;
    height: 26px;
    border: 0;
    border-radius: 7px;
    color: var(--m-ink2);
    cursor: pointer;
    background: none;

    &[aria-pressed='true'] {
      color: var(--m-ink);
      background: var(--m-s);
      box-shadow: 0 1px 2px rgb(0 0 0 / 12%);
    }
  }
}
</style>
