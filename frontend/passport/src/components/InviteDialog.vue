<!-- 输入邀请码（弹窗，在哪里点就在哪里弹）：输入码 → 看是哪个游戏、能不能接受 → 接受。
     邀请链接 /invite/<码> 另有页面（没登录的人也要能打开）。 -->
<template>
  <PDialog :model-value="modelValue" :title="t('invite.dialogTitle')" :width="440" @update:model-value="emit('update:modelValue', $event)">
    <form v-if="!info" class="pp-form" @submit.prevent="lookup">
      <p v-if="error" class="pp-error" role="alert">{{ error }}</p>
      <PField :label="t('invite.code')" :hint="t('invite.codeHint')">
        <input ref="inputRef" v-model="code" class="pp-num ivd__input" autocomplete="off" autocapitalize="characters" spellcheck="false" maxlength="32" required />
      </PField>
      <PButton type="submit" variant="primary" size="lg" block :loading="busy">{{ t('invite.next') }}</PButton>
    </form>

    <div v-else class="ivd">
      <div class="ivd__game">
        <ServerIcon :src="info.server?.appIcon" :size="44" />
        <span class="ivd__game-text">
          <b>{{ info.server?.name }}</b>
          <span class="pp-hint">{{ info.server?.gameName || t('game.unnamed') }}</span>
        </span>
      </div>
      <p class="pp-hint">
        {{ t(`invite.kinds.${info.kind}`) }} ·
        {{ info.expiresAt ? t('invite.until', { time: fmtTime(info.expiresAt) }) : t('invite.noExpire') }}
      </p>

      <template v-if="info.status === 'has_access'">
        <p class="ivd__ok"><CheckCircleIcon aria-hidden="true" />{{ accepted ? t('invite.accepted') : t('invite.hasAccess') }}</p>
        <p class="pp-hint">{{ t('invite.nextStep') }}</p>
        <PButton variant="primary" size="lg" block @click="toGame">{{ t('invite.toGame') }}</PButton>
      </template>
      <template v-else>
        <p v-if="info.state !== 'active'" class="pp-error" role="alert">{{ t(`invite.state.${info.state}`) }}</p>
        <p v-else-if="info.status === 'not_for_you'" class="pp-error" role="alert">
          {{ info.email ? t('invite.notForYouEmail', { email: info.email, name: accountName }) : t('invite.notForYou', { name: accountName }) }}
        </p>
        <p v-if="error" class="pp-error" role="alert">{{ error }}</p>
        <PButton v-if="info.status === 'can_accept'" variant="primary" size="lg" block :loading="busy" @click="accept">{{ t('invite.accept') }}</PButton>
        <PButton variant="ghost" block @click="reset">{{ t('invite.another') }}</PButton>
      </template>
    </div>
  </PDialog>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { CheckCircleIcon } from '@heroicons/vue/24/outline'
import ServerIcon from '@/components/game/ServerIcon.vue'
import PButton from '@passport/components/PButton.vue'
import PDialog from '@passport/components/PDialog.vue'
import PField from '@passport/components/PField.vue'
import * as api from '@passport/api/passport'
import { useSessionStore } from '@passport/stores/session'
import { useUiStore } from '@passport/stores/ui'
import { errorText, fmtTime } from '@passport/utils/format'
import type { PassportInviteInfo } from '@/types/v1/passport'

const props = defineProps<{ modelValue: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [value: boolean] }>()

const { t } = useI18n()
const router = useRouter()
const session = useSessionStore()
const ui = useUiStore()

const code = ref('')
const info = ref<PassportInviteInfo | null>(null)
const error = ref('')
const busy = ref(false)
const accepted = ref(false)
const inputRef = ref<HTMLInputElement>()

const accountName = computed(() => {
  const me = session.me
  if (!me) return ''
  return me.name && me.name !== me.username ? `${me.name} (@${me.username})` : `@${me.username}`
})

const reset = async () => {
  info.value = null
  error.value = ''
  accepted.value = false
  await nextTick()
  inputRef.value?.focus()
}

watch(
  () => props.modelValue,
  (open) => {
    if (!open) return
    code.value = ''
    void reset()
  },
)

const lookup = async () => {
  const value = code.value.trim().toUpperCase()
  if (!value) return
  busy.value = true
  error.value = ''
  try {
    info.value = await api.checkInvite(value)
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}

const accept = async () => {
  if (!info.value) return
  busy.value = true
  error.value = ''
  try {
    info.value = await api.acceptInvite(info.value.code)
    accepted.value = true
    ui.inviteAccepted++
    void session.loadMe().catch(() => undefined)
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}

const toGame = () => {
  const id = info.value?.server?.id
  emit('update:modelValue', false)
  if (id) void router.push(`/games/${id}`)
}
</script>

<style scoped>
.ivd {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.ivd__input {
  font-family: var(--app-font-mono, ui-monospace, monospace);
  letter-spacing: 0.08em;
  text-transform: uppercase;
}
.ivd__game {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 14px;
  border-radius: 16px;
  border: 1.5px solid var(--m-line);
}
.ivd__game-text {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.ivd__game-text b {
  font-size: 15px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ivd__ok {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  font-weight: 600;
  color: var(--m-ok);
}
.ivd__ok svg {
  width: 20px;
  height: 20px;
}
.pp-hint {
  margin: 0;
}
</style>
