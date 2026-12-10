<!-- 公告与消息 · 立即发送：滚动公告（立即推送给在线玩家）与系统消息（发到系统频道，之后登录的玩家也能在近期记录里看到）。 -->
<template>
  <div class="ofs">
    <AppPanel v-for="k in KINDS" :key="k" :title="t(`ofGm.notices.send.${k}`)" :caption="t(`ofGm.notices.send.${k}Hint`)">
      <div class="ofs__form">
        <UTextarea v-model="text[k]" :rows="3" :maxlength="500" :placeholder="t('ofGm.notices.send.placeholder')" />
        <p v-if="error[k]" class="ofs__error">{{ error[k] }}</p>
        <div class="ofs__actions">
          <UButton :loading="op.running.value === COMMANDS[k]" :disabled="!text[k].trim() || !!op.running.value" @click="send(k)">
            {{ t('ofGm.notices.send.send') }}
          </UButton>
        </div>
      </div>
    </AppPanel>
  </div>
</template>

<script setup lang="ts">
import { reactive } from 'vue'
import { useI18n } from 'vue-i18n'
import { feedback } from '@/utils/feedback'
import { useServerOp } from '../serverOp'

const KINDS = ['roll', 'system'] as const
type Kind = (typeof KINDS)[number]
const COMMANDS: Record<Kind, string> = { roll: 'notice.roll.send', system: 'chat.system' }

const { t } = useI18n()
const op = useServerOp()
const text = reactive<Record<Kind, string>>({ roll: '', system: '' })
const error = reactive<Record<Kind, string>>({ roll: '', system: '' })

const send = async (k: Kind) => {
  const value = text[k].trim()
  if (!value) return
  error[k] = ''
  const r = await op.run(COMMANDS[k], { text: value }, { text: value.slice(0, 60) })
  if (!r) {
    error[k] = op.error.value
    return
  }
  text[k] = ''
  feedback.success(t('ofGm.notices.send.sent'))
}
</script>

<style scoped>
.ofs {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(320px, 1fr));
  gap: 14px;
}
.ofs__form {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.ofs__error {
  margin: 0;
  font-size: 13px;
  color: var(--m-bad);
}
.ofs__actions {
  display: flex;
  justify-content: flex-end;
}
</style>
