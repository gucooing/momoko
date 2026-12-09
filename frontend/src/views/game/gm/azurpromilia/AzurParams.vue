<!-- 蓝色星原 操作的参数表单（GmGame.paramsForm）：邮件（含附件）、调整道具与货币、封禁、重置密码、改昵称、GM 命令权限；
     参数字段与服务端（pkg/mgp/azurpromilia）的操作参数相同。没填好时给出原因（共用面板据此禁止执行）。 -->
<template>
  <div v-if="hasFields" class="azp">
    <template v-if="operation.id === 'player.mail'">
      <GmField :label="t('azurGm.form.title')" required>
        <UInput v-model="mail.title" :maxlength="64" :disabled="disabled" />
      </GmField>
      <GmField :label="t('azurGm.form.sender')">
        <UInput v-model="mail.sender" :maxlength="32" :disabled="disabled" />
      </GmField>
      <GmField :label="t('azurGm.form.content')">
        <UTextarea v-model="mail.content" :rows="4" :disabled="disabled" />
      </GmField>
      <GmField :label="t('azurGm.form.rewards')">
        <RewardEditor v-model="mail.rewards" />
      </GmField>
      <GmField :label="t('azurGm.form.effectDays')" short>
        <UInput v-model.number="mail.days" type="number" :min="0" :max="3650" :disabled="disabled" />
      </GmField>
    </template>
    <template v-else-if="operation.id === 'item.adjust'">
      <GmField :label="t('azurGm.form.grant')">
        <RewardEditor v-model="grant" />
      </GmField>
      <GmField :label="t('azurGm.form.take')">
        <RewardEditor v-model="take" :types="takeTypes" />
      </GmField>
    </template>
    <template v-else-if="operation.id === 'player.ban'">
      <UCheckbox v-model="ban.permanent" :label="t('azurGm.form.permanent')" :disabled="disabled" />
      <GmField v-if="!ban.permanent" :label="t('azurGm.form.until')" required short>
        <UInput v-model="ban.until" type="datetime-local" :disabled="disabled" />
      </GmField>
      <GmField :label="t('azurGm.form.reason')">
        <UInput v-model="ban.reason" :maxlength="256" :disabled="disabled" />
      </GmField>
    </template>
    <GmField v-else-if="operation.id === 'player.password'" :label="t('azurGm.form.password')" required short>
      <UInput v-model="password" type="password" autocomplete="new-password" :maxlength="64" :disabled="disabled" />
    </GmField>
    <GmField v-else-if="operation.id === 'player.rename'" :label="t('azurGm.form.name')" required short>
      <UInput v-model="name" :maxlength="32" :disabled="disabled" />
    </GmField>
    <UCheckbox v-else-if="operation.id === 'player.gm'" v-model="gm" :label="t('azurGm.form.gm')" :disabled="disabled" />
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { REWARD_KINDS } from '@/games/azurpromilia/names'
import type { OperationDef } from '@/games/mgp'
import type { Reward } from '@/types/v1/azurpromilia/types'
import type { GmTargetRef } from '../operations/types'
import GmField from '../ui/GmField.vue'
import RewardEditor from './RewardEditor.vue'
import { canTake, fromInput } from './shared'

const props = defineProps<{ operation: OperationDef; modelValue: Record<string, unknown>; targets: GmTargetRef[]; locked: string[]; disabled: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [value: Record<string, unknown>]; 'update:invalid': [reason: string] }>()

const { t } = useI18n()

const FIELDS = ['player.mail', 'item.adjust', 'player.ban', 'player.password', 'player.rename', 'player.gm']
const hasFields = computed(() => FIELDS.includes(props.operation.id))
const takeTypes = REWARD_KINDS.filter((k) => canTake(k.type)).map((k) => k.type)

const mail = reactive({ title: '', sender: '', content: '', rewards: [] as Reward[], days: 30 })
const grant = ref<Reward[]>([])
const take = ref<Reward[]>([])
const ban = reactive({ permanent: false, until: '', reason: '' })
const password = ref('')
const name = ref('')
const gm = ref(true)

// 换操作（共用面板换操作或重新打开）时清空
watch(
  () => props.operation.id,
  () => {
    Object.assign(mail, { title: '', sender: '', content: '', rewards: [], days: 30 })
    grant.value = []
    take.value = []
    Object.assign(ban, { permanent: false, until: '', reason: '' })
    password.value = ''
    name.value = ''
    gm.value = true
  },
)

const required = (field: string) => t('azurGm.form.required', { field })

/** 参数与没填好的原因。 */
const state = computed((): { params: Record<string, unknown>; invalid: string } => {
  switch (props.operation.id) {
    case 'player.mail':
      return {
        params: {
          mail: {
            sender: mail.sender.trim(),
            title: mail.title.trim(),
            content: mail.content,
            rewards: mail.rewards,
            effect: Math.max(0, Math.floor(mail.days || 0)) * 86400,
          },
        },
        invalid: mail.title.trim() ? '' : required(t('azurGm.form.title')),
      }
    case 'item.adjust':
      return { params: { grant: grant.value, take: take.value }, invalid: grant.value.length + take.value.length ? '' : required(t('azurGm.form.rewards')) }
    case 'player.ban': {
      const until = ban.permanent ? 0 : fromInput(ban.until)
      return { params: { until, reason: ban.reason.trim() }, invalid: ban.permanent || until > Date.now() ? '' : required(t('azurGm.form.until')) }
    }
    case 'player.password':
      return { params: { password: password.value }, invalid: password.value.length >= 6 ? '' : required(t('azurGm.form.password')) }
    case 'player.rename': {
      const one = props.targets.length > 1 ? t('azurGm.ops.onePlayer') : ''
      return { params: { name: name.value.trim() }, invalid: one || (name.value.trim() ? '' : required(t('azurGm.form.name'))) }
    }
    case 'player.gm':
      return { params: { enabled: gm.value }, invalid: '' }
  }
  return { params: {}, invalid: '' }
})

watch(
  state,
  (s) => {
    emit('update:modelValue', s.params)
    emit('update:invalid', s.invalid)
  },
  { immediate: true, deep: true },
)
</script>

<style scoped>
.azp {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
}
</style>
