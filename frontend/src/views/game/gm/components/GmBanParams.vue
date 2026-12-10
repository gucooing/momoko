<!-- 封禁、解封的参数表单（所有游戏共用，见 ../passportBan.ts）：封禁到什么时候（或永久）与原因（玩家能看到）；解封没有参数。
     props 与 emits 和游戏的参数表单（GmGame.paramsForm）相同。 -->
<template>
  <div v-if="operation.id === 'player.ban'" class="gbp">
    <p class="gbp__hint">{{ t('gm.ban.hint') }}</p>
    <UCheckbox v-model="form.permanent" :label="t('gm.ban.permanent')" :disabled="disabled" />
    <GmField v-if="!form.permanent" :label="t('gm.ban.untilField')" required short>
      <UInput v-model="form.until" type="datetime-local" :disabled="disabled" />
    </GmField>
    <GmField :label="t('gm.ban.reason')">
      <UInput v-model="form.reason" :maxlength="BAN_REASON_MAX" :disabled="disabled" />
    </GmField>
  </div>
  <p v-else class="gbp__hint">{{ t('gm.ban.unbanHint') }}</p>
</template>

<script setup lang="ts">
import { computed, reactive, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import dayjs from 'dayjs'
import type { OperationDef } from '@/games/mgp'
import type { GmTargetRef } from '../operations/types'
import GmField from '../ui/GmField.vue'
import { BAN_REASON_MAX } from '../passportBan'

const props = defineProps<{ operation: OperationDef; modelValue: Record<string, unknown>; targets: GmTargetRef[]; locked: string[]; disabled: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [value: Record<string, unknown>]; 'update:invalid': [reason: string] }>()

const { t } = useI18n()

const form = reactive({ permanent: false, until: '', reason: '' })

const state = computed((): { params: Record<string, unknown>; invalid: string } => {
  if (props.operation.id !== 'player.ban') return { params: {}, invalid: '' }
  const until = form.permanent ? 0 : form.until ? dayjs(form.until).valueOf() : 0
  const invalid = form.permanent || until > Date.now() ? '' : t('gm.ban.untilRequired')
  return { params: { until, reason: form.reason.trim() }, invalid }
})

watch(
  state,
  (s) => {
    emit('update:modelValue', s.params)
    emit('update:invalid', s.invalid)
  },
  { immediate: true },
)
</script>

<style scoped>
.gbp {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
}
.gbp__hint {
  margin: 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
</style>
