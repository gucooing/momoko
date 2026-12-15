<!-- 居中的一行提示：停下了这一轮、还原了文件、复刻、换了账户或模式、压缩好了、开始审查、设了目标、进程结束、出错、重新开了一段对话。 -->
<template>
  <div class="nr"><span class="nr__pill" :class="{ 'is-bad': notice.kind === AgentNoticeKind.AGENT_NOTICE_KIND_ERROR }">{{ text }}</span></div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { AgentNoticeKind, type AgentNotice } from '@/types/v1/agent'

defineOptions({ name: 'NoticeRow' })

const props = defineProps<{ notice: AgentNotice }>()
const { t } = useI18n()
const text = computed(() => t(`agentWorkspace.notice.${props.notice.kind}`, { text: props.notice.text, n: props.notice.count }))
</script>

<style scoped lang="scss">
.nr {
  display: flex;
  justify-content: center;
}

.nr__pill {
  max-width: 90%;
  padding: 4px 12px;
  border-radius: 999px;
  font-size: 12px;
  text-align: center;
  color: var(--m-ink2);
  background: var(--m-s2);

  &.is-bad {
    color: var(--m-bad);
    background: var(--m-badSoft);
  }
}
</style>
