<!-- 新建邀请：选服务器；多人邀请（一个码，可自定义、可限次数）或指定人邀请（选已有通行证用户、填邮箱，每人一个码，
     可同时发邀请邮件）；有效天数与备注。建好后列出邀请码与链接，邮件没发出去的单独列出。 -->
<template>
  <FormDialog
    :model-value="modelValue"
    :title="t('passportAdmin.inviteCreate.title')"
    :width="600"
    :loading="saving"
    :confirm-text="result ? t('passportAdmin.inviteCreate.done') : t('passportAdmin.inviteCreate.create')"
    @update:model-value="emit('update:modelValue', $event)"
    @confirm="result ? emit('update:modelValue', false) : create()"
  >
    <div v-if="result" class="pic">
      <p class="pic__ok">{{ t('passportAdmin.inviteCreate.created', { n: result.items.length }) }}</p>
      <div class="pic__results">
        <div v-for="inv in result.items" :key="inv.id" class="pic__result">
          <span class="pic__result-main">
            <span class="m-mono pic__code">{{ inv.code }}</span>
            <span class="pic__hint">{{ resultTarget(inv) }}</span>
          </span>
          <AppIconButton icon="HOutline:ClipboardDocumentIcon" :label="t('passportAdmin.invites.copyLink')" :box="30" :size="16" @click="copy(linkOf(inv) || inv.code)" />
        </div>
      </div>
      <div v-if="errorRows.length" class="pic__errors">
        <span class="pic__label">{{ t('passportAdmin.inviteCreate.emailErrors') }}</span>
        <span v-for="e in errorRows" :key="e.email" class="pic__hint">{{ e.email }}：{{ e.reason }}</span>
      </div>
      <UButton class="pic__copy-all" color="neutral" variant="soft" icon="i-lucide-copy" @click="copyAll">{{ t('passportAdmin.inviteCreate.copyAll') }}</UButton>
    </div>

    <div v-else class="pic">
      <div class="pic__field">
        <span class="pic__label">{{ t('passportAdmin.inviteCreate.server') }}</span>
        <GameServerPicker v-model="serverId" :selected="picked" :search="searchServers" :placeholder="t('passportAdmin.inviteCreate.pickServer')" @select="picked = $event" />
        <small v-if="picked" class="pic__hint">{{ t('passportAdmin.inviteCreate.serverHint') }}</small>
      </div>

      <div class="pic__field">
        <span class="pic__label">{{ t('passportAdmin.inviteCreate.kind') }}</span>
        <div class="pic__seg" role="radiogroup" :aria-label="t('passportAdmin.inviteCreate.kind')">
          <button
            v-for="k in KINDS"
            :key="k"
            type="button"
            role="radio"
            :aria-checked="form.kind === k"
            :class="{ 'is-on': form.kind === k }"
            @click="form.kind = k"
          >
            {{ t(`passportAdmin.invite.kinds.${k}`) }}
          </button>
        </div>
        <small class="pic__hint">{{ t(`passportAdmin.inviteCreate.kindDesc.${form.kind}`) }}</small>
      </div>

      <template v-if="form.kind === 'open'">
        <div class="pic__grid">
          <label class="pic__field">
            <span class="pic__label">{{ t('passportAdmin.inviteCreate.code') }}</span>
            <UInput v-model="form.code" class="m-mono" :placeholder="t('passportAdmin.inviteCreate.codePlaceholder')" maxlength="32" />
          </label>
          <label class="pic__field">
            <span class="pic__label">{{ t('passportAdmin.inviteCreate.maxUses') }}</span>
            <UInput v-model.number="form.maxUses" type="number" min="0" max="1000000" />
            <small class="pic__hint">{{ t('passportAdmin.inviteCreate.maxUsesHint') }}</small>
          </label>
        </div>
      </template>
      <template v-else>
        <div class="pic__field">
          <span class="pic__label">{{ t('passportAdmin.inviteCreate.users') }}</span>
          <PassportUserPicker v-model="users" />
        </div>
        <label class="pic__field">
          <span class="pic__label">{{ t('passportAdmin.inviteCreate.emails') }}</span>
          <UTextarea v-model="form.emails" :rows="3" autoresize :placeholder="t('passportAdmin.inviteCreate.emailsPlaceholder')" />
          <small class="pic__hint">{{ t('passportAdmin.inviteCreate.emailsHint', { n: targetCount }) }}</small>
        </label>
        <UCheckbox v-model="form.sendEmail" :disabled="!canEmail" :label="t('passportAdmin.inviteCreate.sendEmail')" />
        <small v-if="!canEmail" class="pic__warn">{{ emailBlocked }}</small>
      </template>

      <div class="pic__grid">
        <label class="pic__field">
          <span class="pic__label">{{ t('passportAdmin.inviteCreate.expiresDays') }}</span>
          <UInput v-model.number="form.expiresDays" type="number" min="0" max="3650" />
          <small class="pic__hint">{{ t('passportAdmin.inviteCreate.expiresHint') }}</small>
        </label>
        <label class="pic__field">
          <span class="pic__label">{{ t('passportAdmin.inviteCreate.note') }}</span>
          <UInput v-model="form.note" :placeholder="t('passportAdmin.inviteCreate.notePlaceholder')" maxlength="200" />
        </label>
      </div>
      <small v-if="settings && !settings.passportUrl" class="pic__warn">{{ t('passportAdmin.inviteCreate.noUrl') }}</small>
    </div>
  </FormDialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import GameServerPicker from '@/views/game/components/GameServerPicker.vue'
import { createPassportInvites, searchPassportServers } from '@/api/passportAdmin'
import type { GameServerBrief } from '@/types/v1/game_common'
import type { CreatePassportInvitesResponse, GetPassportSettingsResponse, PassportAdminUser, PassportInvite } from '@/types/v1/passport_admin'
import { feedback } from '@/utils/feedback'
import PassportUserPicker from './PassportUserPicker.vue'
import { copyText, notifyError } from '../shared'
import { passportInviteLink } from '../links'

const props = defineProps<{ modelValue: boolean; server?: GameServerBrief; settings?: GetPassportSettingsResponse }>()

const linkOf = (inv: PassportInvite) => passportInviteLink(props.settings?.passportUrl, inv.code)
const emit = defineEmits<{ 'update:modelValue': [value: boolean]; created: [res: CreatePassportInvitesResponse] }>()

const KINDS = ['open', 'personal'] as const

const { t } = useI18n()
const serverId = ref<string>()
const picked = ref<GameServerBrief>()
const users = ref<PassportAdminUser[]>([])
const form = reactive({
  kind: 'open' as (typeof KINDS)[number],
  code: '',
  maxUses: 0,
  emails: '',
  sendEmail: true,
  expiresDays: 7,
  note: '',
})
const saving = ref(false)
const result = ref<CreatePassportInvitesResponse>()

const emailList = computed(() =>
  form.emails
    .split(/[\s,;，；]+/)
    .map((e) => e.trim())
    .filter(Boolean),
)
const targetCount = computed(() => users.value.length + emailList.value.length)
const canEmail = computed(() => !!props.settings?.emailConfigured && !!props.settings?.passportUrl)
const emailBlocked = computed(() =>
  !props.settings?.emailConfigured ? t('passportAdmin.inviteCreate.emailMissing') : t('passportAdmin.inviteCreate.noUrl'),
)
const errorRows = computed(() => Object.entries(result.value?.emailErrors || {}).map(([email, reason]) => ({ email, reason })))

const searchServers = async (q: string) => (await searchPassportServers({ q, limit: 20 })).data

watch(
  () => props.modelValue,
  (open) => {
    if (!open) return
    result.value = undefined
    serverId.value = props.server?.id
    picked.value = props.server
    users.value = []
    Object.assign(form, { kind: 'open', code: '', maxUses: 0, emails: '', sendEmail: canEmail.value, expiresDays: 7, note: '' })
  },
)

const create = async () => {
  if (!serverId.value) {
    feedback.warning(t('passportAdmin.inviteCreate.pickServer'))
    return
  }
  if (form.kind === 'personal' && !targetCount.value) {
    feedback.warning(t('passportAdmin.inviteCreate.pickTargets'))
    return
  }
  saving.value = true
  try {
    const res = await createPassportInvites({
      serverId: serverId.value,
      kind: form.kind,
      code: form.kind === 'open' ? form.code.trim() : '',
      maxUses: form.kind === 'open' ? Math.max(0, Number(form.maxUses) || 0) : 1,
      expiresDays: Math.max(0, Number(form.expiresDays) || 0),
      note: form.note.trim(),
      userIds: form.kind === 'personal' ? users.value.map((u) => u.id) : [],
      emails: form.kind === 'personal' ? emailList.value : [],
      sendEmail: form.kind === 'personal' && form.sendEmail && canEmail.value,
    })
    result.value = res.data
    emit('created', res.data)
  } catch (e) {
    notifyError(e)
  } finally {
    saving.value = false
  }
}

const resultTarget = (inv: PassportInvite) => {
  if (inv.kind === 'open') return linkOf(inv) || t('passportAdmin.invites.noUrl')
  const who = inv.user ? inv.user.name || inv.user.username : inv.email
  return [who, inv.emailedAt ? t('passportAdmin.inviteCreate.emailSent') : ''].filter(Boolean).join(' · ')
}

const copy = async (text: string) => {
  if (await copyText(text)) feedback.success(t('passportAdmin.common.copied'))
  else feedback.error(t('passportAdmin.common.copyFailed'))
}

const copyAll = () => {
  const lines = (result.value?.items || []).map((inv) => {
    const who = inv.kind === 'personal' ? inv.user?.username || inv.email : ''
    return [who, linkOf(inv) || inv.code].filter(Boolean).join('\t')
  })
  void copy(lines.join('\n'))
}
</script>

<style scoped>
.pic {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.pic__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
.pic__field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}
.pic__label {
  font-size: 13px;
  font-weight: 600;
}
.pic__hint {
  font-size: 12px;
  line-height: 1.6;
  color: var(--el-text-color-secondary);
  overflow-wrap: anywhere;
}
.pic__warn {
  font-size: 12px;
  line-height: 1.6;
  color: var(--m-warn);
}
.pic__seg {
  display: inline-flex;
  align-self: flex-start;
  padding: 3px;
  gap: 2px;
  border-radius: 999px;
  background: var(--el-fill-color-light);
}
.pic__seg button {
  min-height: 30px;
  padding: 0 16px;
  border: none;
  border-radius: 999px;
  background: transparent;
  color: var(--el-text-color-secondary);
  font: inherit;
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
}
.pic__seg button.is-on {
  background: var(--el-bg-color);
  color: var(--el-text-color-primary);
  box-shadow: var(--app-shadow-sm);
}
.pic__ok {
  margin: 0;
  font-weight: 600;
  color: var(--m-ok);
}
.pic__results {
  display: flex;
  flex-direction: column;
  max-height: 320px;
  overflow-y: auto;
  border-radius: var(--app-radius);
  border: 1px solid var(--el-border-color-lighter);
}
.pic__result {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
  border-top: 1px solid var(--el-border-color-lighter);
}
.pic__result:first-child {
  border-top: 0;
}
.pic__result-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.pic__code {
  font-size: 14px;
  font-weight: 700;
  letter-spacing: 0.04em;
}
.pic__errors {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 10px 12px;
  border-radius: var(--app-radius);
  background: var(--m-warnSoft);
}
.pic__copy-all {
  align-self: flex-start;
}
@media (width < 640px) {
  .pic__grid {
    grid-template-columns: 1fr;
  }
}
</style>
