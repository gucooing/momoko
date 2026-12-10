<!-- 封禁一个通行证用户在一台服务器上的使用权限（通行证「游戏」标签与账号详情共用）：到什么时候（或永久）与原因（玩家能看到）。
     已经封禁的再提交就改成这次的截止时间与原因。封禁后拿不到启动票据，正在玩的被踢下线；游戏里的号和数据保留。 -->
<template>
  <FormDialog
    :model-value="modelValue"
    :title="t('passportAdmin.ban.title', { name: userName, server: serverName })"
    :width="480"
    :loading="saving"
    :confirm-text="t('passportAdmin.ban.confirm')"
    @update:model-value="emit('update:modelValue', $event)"
    @confirm="save"
  >
    <div class="pbd">
      <p class="pbd__hint">{{ t('passportAdmin.ban.hint') }}</p>
      <UCheckbox v-model="form.permanent" :label="t('passportAdmin.ban.permanent')" />
      <label v-if="!form.permanent" class="pbd__field">
        <span class="pbd__label">{{ t('passportAdmin.ban.until') }}</span>
        <UInput v-model="form.until" type="datetime-local" />
      </label>
      <label class="pbd__field">
        <span class="pbd__label">{{ t('passportAdmin.ban.reason') }}</span>
        <UInput v-model="form.reason" :maxlength="200" :placeholder="t('passportAdmin.ban.reasonHint')" />
      </label>
    </div>
  </FormDialog>
</template>

<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import dayjs from 'dayjs'
import { banPassportUserGame } from '@/api/passportAdmin'
import type { PassportGameBan } from '@/types/v1/passport_admin'
import { notifyError } from '../shared'

const props = defineProps<{ modelValue: boolean; userId: string; userName: string; serverId: string; serverName: string; current?: PassportGameBan }>()
const emit = defineEmits<{ 'update:modelValue': [open: boolean]; done: [] }>()

const { t } = useI18n()
const saving = ref(false)
const form = reactive({ permanent: false, until: '', reason: '' })

// 打开时按现在的封禁预填（到期的不算）
watch(
  () => props.modelValue,
  (open) => {
    if (!open) return
    const b = props.current?.active ? props.current : undefined
    form.permanent = !!b && !b.until
    form.until = b?.until ? dayjs(b.until).format('YYYY-MM-DDTHH:mm') : ''
    form.reason = b?.reason || ''
  },
  { immediate: true },
)

const save = async () => {
  const until = form.permanent ? undefined : form.until ? dayjs(form.until).toDate() : undefined
  if (!form.permanent && (!until || until.getTime() <= Date.now())) {
    feedback.warning(t('passportAdmin.ban.untilRequired'))
    return
  }
  saving.value = true
  try {
    await banPassportUserGame({ userId: props.userId, serverId: props.serverId, until, reason: form.reason.trim() })
    feedback.success(t('passportAdmin.ban.done', { name: props.userName }))
    emit('update:modelValue', false)
    emit('done')
  } catch (e) {
    notifyError(e)
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.pbd {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.pbd__hint {
  margin: 0;
  font-size: 0.75rem;
  color: var(--el-text-color-secondary);
}
.pbd__field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.pbd__label {
  font-size: 0.8125rem;
  font-weight: 600;
}
</style>
