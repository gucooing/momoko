<!-- 开放空间 对玩家的操作的参数表单（GmGame.paramsForm）：邮件（含附件）、获取物品（ItemGrantForm）、增益效果、限制与解除、玩家标签、时间偏移、
     上报任务与成就进度、记为已提交问卷；参数字段与服务端（pkg/mgp/overfield）的操作参数相同。没填好时给出原因（共用面板据此禁止执行）。
     预填的参数（玩家详情里点某一项限制的「解除」时的种类）不能再改。 -->
<template>
  <div class="ofp">
    <p v-if="needOnline" class="ofp__hint">{{ t('ofGm.form.needOnline') }}</p>
    <template v-if="operation.id === 'player.mail'">
      <GmField :label="t('ofGm.form.title')" required>
        <UInput v-model="mail.title" :maxlength="64" :disabled="disabled" />
      </GmField>
      <GmField :label="t('ofGm.form.sender')">
        <UInput v-model="mail.sender" :maxlength="32" :disabled="disabled" />
      </GmField>
      <GmField :label="t('ofGm.form.content')">
        <UTextarea v-model="mail.content" :rows="4" :disabled="disabled" />
      </GmField>
      <GmField :label="t('ofGm.form.items')">
        <ItemEditor v-model="mail.items" :disabled="disabled" />
      </GmField>
      <GmField :label="t('ofGm.form.days')" short>
        <UInput v-model.number="mail.days" type="number" :min="0" :max="3650" :disabled="disabled" />
      </GmField>
    </template>

    <ItemGrantForm v-else-if="grantTypes.length" v-model="grant" :types="grantTypes" :disabled="disabled" />

    <template v-else-if="operation.id === 'player.buff'">
      <GmField :label="t('ofGm.form.buffSystem')" short>
        <AppSelect v-model="buff.system" :options="buffSystems" :disabled="disabled" />
      </GmField>
      <GmField :label="t('ofGm.form.buffId')" required short>
        <UInput v-model.number="buff.id" type="number" :min="1" :disabled="disabled" />
      </GmField>
      <GmField :label="t('ofGm.form.buffMinutes')" required short>
        <UInput v-model.number="buff.minutes" type="number" :min="1" :disabled="disabled" />
      </GmField>
    </template>

    <template v-else-if="operation.id === 'player.forbid' || operation.id === 'player.unforbid'">
      <GmField :label="t('ofGm.form.forbidType')" :hint="forbidHint" short>
        <AppSelect v-model="limit.type" :options="forbidTypes" :disabled="disabled || locked.includes('type')" />
      </GmField>
      <template v-if="operation.id === 'player.forbid'">
        <UCheckbox v-model="limit.permanent" :label="t('ofGm.form.forbidPermanent')" :disabled="disabled" />
        <GmField v-if="!limit.permanent" :label="t('ofGm.form.forbidUntil')" required short>
          <UInput v-model="limit.until" type="datetime-local" :disabled="disabled" />
        </GmField>
        <GmField :label="t('ofGm.form.forbidReason')">
          <UInput v-model="limit.reason" :maxlength="256" :disabled="disabled" />
        </GmField>
      </template>
    </template>

    <GmField v-else-if="operation.id === 'player.tags'" :label="t('ofGm.form.tags')" :hint="t('ofGm.form.tagsHint')" required short>
      <UInput v-model="tags" inputmode="numeric" :disabled="disabled" />
    </GmField>

    <GmField v-else-if="operation.id === 'player.timeOffset'" :label="t('ofGm.form.timeOffset')" :hint="offsetHint" short>
      <UInput v-model.number="offset" type="number" step="1" :disabled="disabled" />
    </GmField>

    <template v-else-if="operation.id === 'player.conditions'">
      <p class="ofp__hint">{{ t('ofGm.form.conditionsHint') }}</p>
      <div v-for="(ev, i) in events" :key="i" class="ofp__event">
        <div class="ofp__event-head">
          <span>{{ t('ofGm.form.conditionN', { n: i + 1 }) }}</span>
          <AppIconButton
            v-if="events.length > 1"
            icon="HOutline:XMarkIcon"
            :label="t('ofGm.form.removeCondition')"
            :box="26"
            :disabled="disabled"
            @click="events.splice(i, 1)"
          />
        </div>
        <div class="ofp__row">
          <GmField :label="t('ofGm.form.cond')" required>
            <UInput v-model.number="ev.cond" type="number" :min="1" :disabled="disabled" />
          </GmField>
          <GmField :label="t('ofGm.form.condParams')" :hint="t('ofGm.form.condParamsHint')">
            <UInput v-model="ev.params" :disabled="disabled" />
          </GmField>
          <GmField :label="t('ofGm.form.condValue')">
            <UInput v-model.number="ev.value" type="number" :min="0" :disabled="disabled" />
          </GmField>
        </div>
        <UCheckbox v-model="ev.set" :label="t('ofGm.form.condSet')" :disabled="disabled" />
      </div>
      <UButton size="sm" color="neutral" variant="soft" icon="i-lucide-plus" class="ofp__add" :disabled="disabled" @click="addEvent">
        {{ t('ofGm.form.addCondition') }}
      </UButton>
    </template>

    <template v-else-if="operation.id === 'player.questionnaire.submit'">
      <GmField :label="t('ofGm.form.questionnaireId')" required short>
        <UInput v-model.number="questionnaire.id" type="number" :min="1" :disabled="disabled" />
      </GmField>
      <UCheckbox v-model="questionnaire.valid" :label="t('ofGm.form.questionnaireValid')" :disabled="disabled" />
    </template>

    <p v-else-if="operation.id === 'player.freeze'" class="ofp__hint">{{ t('ofGm.form.freezeHint') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { OperationDef } from '@/games/mgp'
import { itemTypesOf } from '@/games/overfield/grant'
import type { ItemNum } from '@/types/v1/overfield/types'
import type { GmTargetRef } from '../operations/types'
import GmField from '../ui/GmField.vue'
import ItemEditor from './ItemEditor.vue'
import ItemGrantForm from './ItemGrantForm.vue'
import { FORBID_TYPES, forbidName, fromInput, parseIds } from './shared'

const props = defineProps<{ operation: OperationDef; modelValue: Record<string, unknown>; targets: GmTargetRef[]; locked: string[]; disabled: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [value: Record<string, unknown>]; 'update:invalid': [reason: string] }>()

const { t } = useI18n()

// 要求玩家在线的操作（游戏服务端规则）
const ONLINE = ['player.buff', 'player.freeze', 'player.tags', 'player.timeOffset', 'player.conditions']
const grantTypes = itemTypesOf(props.operation.id)
const needOnline = computed(() => grantTypes.length > 0 || ONLINE.includes(props.operation.id))

const initial = props.modelValue
const num = (v: unknown, fallback = 0) => (typeof v === 'number' && Number.isFinite(v) ? v : fallback)

const mail = reactive({ title: '', sender: '', content: '', items: [] as ItemNum[], days: 30 })
const grant = ref<{ params: Record<string, unknown>; empty: boolean }>({ params: {}, empty: true })
const buff = reactive({ system: 1, id: 0, minutes: 60 })
const limit = reactive({ type: num(initial.type), permanent: false, until: '', reason: '' })
const tags = ref('')
const offset = ref(0)
type EventForm = { cond: number; params: string; value: number; set: boolean }
const newEvent = (): EventForm => ({ cond: 0, params: '', value: 1, set: false })
const events = ref<EventForm[]>([newEvent()])
const addEvent = () => {
  events.value.push(newEvent())
}
const questionnaire = reactive({ id: 0, valid: true })

const buffSystems = computed(() => [
  { label: t('ofGm.form.buffGlobal'), value: 1 },
  { label: t('ofGm.form.buffLife'), value: 2 },
])
const forbidTypes = computed(() => FORBID_TYPES.map((_, i) => ({ label: forbidName(i), value: i })))
const forbidHint = computed(() => (limit.type === 3 ? t('ofGm.form.silentHint') : ''))

const offsetHint = computed(() => {
  const s = Math.trunc(offset.value || 0)
  if (!s) return t('ofGm.form.timeOffsetHint')
  const abs = Math.abs(s)
  const d = Math.floor(abs / 86400)
  const h = Math.floor((abs % 86400) / 3600)
  const m = Math.floor((abs % 3600) / 60)
  return t(s > 0 ? 'ofGm.form.timeOffsetLater' : 'ofGm.form.timeOffsetEarlier', { d, h, m })
})

const required = (field: string) => t('ofGm.form.required', { field })
const onePlayer = computed(() => (props.operation.target === 'player' && props.targets.length > 1 ? t('ofGm.form.onePlayer') : ''))

/** 参数与没填好的原因。 */
const state = computed((): { params: Record<string, unknown>; invalid: string } => {
  if (grantTypes.length) return { params: grant.value.params, invalid: grant.value.empty ? t('ofGm.grant.pickFirst') : '' }
  switch (props.operation.id) {
    case 'player.mail':
      return {
        params: {
          mail: {
            sender: mail.sender.trim(),
            title: mail.title.trim(),
            content: mail.content,
            days: Math.max(0, Math.floor(mail.days || 0)),
            items: mail.items,
          },
        },
        invalid: mail.title.trim() ? '' : required(t('ofGm.form.title')),
      }
    case 'player.buff': {
      const id = Math.floor(buff.id || 0)
      const seconds = Math.floor(buff.minutes || 0) * 60
      const invalid = id <= 0 ? required(t('ofGm.form.buffId')) : seconds <= 0 ? required(t('ofGm.form.buffMinutes')) : ''
      return { params: { system: buff.system, id, seconds }, invalid }
    }
    case 'player.forbid': {
      const until = limit.permanent ? 0 : fromInput(limit.until)
      return {
        params: { type: limit.type, until, reason: limit.reason.trim() },
        invalid: limit.permanent || until > Date.now() ? '' : required(t('ofGm.form.forbidUntil')),
      }
    }
    case 'player.unforbid':
      return { params: { type: limit.type }, invalid: '' }
    case 'player.tags': {
      const v = tags.value.trim()
      const n = Number(v)
      const ok = /^\d+$/.test(v) && n <= 0xffffffff
      return { params: { tags: ok ? n : undefined }, invalid: onePlayer.value || (ok ? '' : required(t('ofGm.form.tags'))) }
    }
    case 'player.timeOffset':
      return { params: { offset: Math.trunc(offset.value || 0) }, invalid: onePlayer.value }
    case 'player.conditions': {
      const list = events.value.map((e) => ({ cond: Math.floor(e.cond || 0), params: parseIds(e.params), value: Math.max(0, Math.floor(e.value || 0)), set: e.set }))
      const bad = list.some((e) => e.cond <= 0)
      return { params: { events: list }, invalid: onePlayer.value || (bad ? required(t('ofGm.form.cond')) : '') }
    }
    case 'player.questionnaire.submit': {
      const id = Math.floor(questionnaire.id || 0)
      return { params: { id, valid: questionnaire.valid }, invalid: id > 0 ? '' : required(t('ofGm.form.questionnaireId')) }
    }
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
.ofp {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
}
.ofp:empty {
  display: none;
}
.ofp__hint {
  margin: 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.ofp__row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 12px;
}
.ofp__event {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border-radius: var(--app-radius-sm);
  background: var(--el-fill-color-light);
}
.ofp__event-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 13px;
  font-weight: 600;
}
.ofp__add {
  align-self: flex-start;
}
</style>
