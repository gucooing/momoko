<template>
  <FormDialog v-model="open" :title="t('payAdmin.adjust.title')" :width="480" :loading="busy" @confirm="save">
    <div class="pad">
      <p class="pad__muted">{{ summary }}</p>
      <p v-if="all || userIds.length > 1" class="pad__muted">{{ t('payAdmin.adjust.atomic') }}</p>
      <label class="pad__field">
        <span>{{ t('payAdmin.adjust.amount') }}</span>
        <UInput v-model="amount" inputmode="decimal" :placeholder="t('payAdmin.adjust.amountHint')" />
      </label>
      <label class="pad__field">
        <span>{{ t('payAdmin.adjust.note') }}</span>
        <UInput v-model="note" :maxlength="200" :placeholder="t('payAdmin.adjust.noteHint')" />
      </label>
    </div>
  </FormDialog>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adjustPayWallets } from '@/api/pay'
import { feedback } from '@/utils/feedback'
import { notifyError } from '@/views/game/passport/shared'
import { parseMoney } from '../money'

// 调整对象：all 为 false 时是 userIds（勾选的用户或单个用户），为 true 时是符合 q 的全部用户（由后端按条件处理）
const props = defineProps<{ userIds: string[]; all: boolean; q: string; summary: string }>()
const emit = defineEmits<{ done: [count: number] }>()
const open = defineModel<boolean>({ required: true })

const { t } = useI18n()
const amount = ref('')
const note = ref('')
const busy = ref(false)

watch(open, (v) => {
  if (!v) return
  amount.value = ''
  note.value = ''
})

const save = async () => {
  const value = parseMoney(amount.value)
  if (value === null || value === 0) {
    feedback.warning(t('payAdmin.adjust.badAmount'))
    return
  }
  busy.value = true
  try {
    const { count } = (
      await adjustPayWallets({
        userIds: props.all ? [] : props.userIds,
        all: props.all,
        q: props.all ? props.q : '',
        amount: value,
        note: note.value.trim(),
      })
    ).data
    feedback.success(t('payAdmin.adjust.done', { n: count }))
    open.value = false
    emit('done', count)
  } catch (e) {
    notifyError(e)
  } finally {
    busy.value = false
  }
}
</script>

<style scoped>
.pad {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.pad__muted {
  margin: 0;
  font-size: 0.8125rem;
  color: var(--el-text-color-secondary);
  overflow-wrap: anywhere;
}
.pad__field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  font-size: 13px;
  font-weight: 600;
}
</style>
