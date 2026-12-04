<!-- 邀请详情：邀请本身与接受了它的人。 -->
<template>
  <FormDialog
    :model-value="modelValue"
    :title="t('passportAdmin.inviteDetail.title')"
    :width="560"
    :show-footer="false"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <div class="pid">
      <p v-if="loading && !invite" class="pid__hint">{{ t('passportAdmin.common.loading') }}</p>
      <template v-else-if="invite">
        <div class="pid__head">
          <span class="m-mono pid__code">{{ invite.code }}</span>
          <StatusPill :variant="inviteVariant(invite.state)" :label="t(`passportAdmin.invite.states.${invite.state}`)" />
        </div>
        <ul class="pid__facts">
          <li>{{ t(`passportAdmin.invite.kinds.${invite.kind}`) }} · {{ invite.server?.name }}</li>
          <li v-if="invite.kind === 'personal'">
            {{ invite.user ? t('passportAdmin.invite.forUser', { name: invite.user.name || invite.user.username }) : t('passportAdmin.invite.forEmail', { email: invite.email }) }}
          </li>
          <li>{{ invite.maxUses > 0 ? t('passportAdmin.invite.uses', { used: invite.used, max: invite.maxUses }) : t('passportAdmin.invite.usesUnlimited', { used: invite.used }) }}</li>
          <li>{{ invite.expiresAt ? t('passportAdmin.invite.expires', { date: dateTime(invite.expiresAt) }) : t('passportAdmin.invite.noExpire') }}</li>
          <li>{{ t('passportAdmin.invite.by', { name: invite.createdByName || '—' }) }} · {{ dateTime(invite.createTime) }}</li>
          <li v-if="invite.emailedAt">{{ t('passportAdmin.invite.emailed', { time: dateTime(invite.emailedAt) }) }}</li>
          <li v-if="invite.note">{{ invite.note }}</li>
          <li v-if="link" class="m-mono pid__url">{{ link }}</li>
        </ul>
        <span class="pid__label">{{ t('passportAdmin.inviteDetail.accepted', { n: uses.length }) }}</span>
        <p v-if="!uses.length" class="pid__hint">{{ t('passportAdmin.inviteDetail.none') }}</p>
        <div v-else class="pid__list">
          <div v-for="g in uses" :key="g.user?.id" class="pid__row">
            <PassportAvatar :avatar="g.user?.avatar" :avatar-asset="g.user?.avatarAsset" :name="g.user?.name || g.user?.username || '?'" :size="30" />
            <span class="pid__who">
              <span class="pid__name">{{ g.user?.name || g.user?.username || t('passportAdmin.inviteDetail.userGone') }}</span>
              <span class="pid__hint">@{{ g.user?.username }} · {{ dateTime(g.time) }}</span>
            </span>
          </div>
        </div>
      </template>
    </div>
  </FormDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getPassportInvite, listPassportInviteUses } from '@/api/passportAdmin'
import type { PassportInvite, PassportInviteUse } from '@/types/v1/passport_admin'
import PassportAvatar from './PassportAvatar.vue'
import { inviteVariant, notifyError, usePassportTime } from '../shared'
import { passportInviteLink } from '../links'

const props = defineProps<{ modelValue: boolean; inviteId: string; passportUrl?: string }>()
const emit = defineEmits<{ 'update:modelValue': [value: boolean] }>()

const { t } = useI18n()
const { dateTime } = usePassportTime()
const invite = ref<PassportInvite>()
const link = computed(() => (invite.value ? passportInviteLink(props.passportUrl, invite.value.code) : ''))
const uses = ref<PassportInviteUse[]>([])
const loading = ref(false)

watch(
  () => props.modelValue,
  async (open) => {
    if (!open || !props.inviteId) return
    invite.value = undefined
    uses.value = []
    loading.value = true
    try {
      const [inv, used] = await Promise.all([getPassportInvite(props.inviteId), listPassportInviteUses(props.inviteId)])
      invite.value = inv.data
      uses.value = used.data.items || []
    } catch (e) {
      notifyError(e)
    } finally {
      loading.value = false
    }
  },
)
</script>

<style scoped>
.pid {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.pid__head {
  display: flex;
  align-items: center;
  gap: 10px;
}
.pid__code {
  font-size: 18px;
  font-weight: 700;
  letter-spacing: 0.06em;
}
.pid__facts {
  margin: 0;
  padding: 12px 14px;
  list-style: none;
  display: flex;
  flex-direction: column;
  gap: 4px;
  border-radius: var(--app-radius);
  background: var(--el-fill-color-light);
  font-size: 13px;
}
.pid__url {
  overflow-wrap: anywhere;
  font-size: 12px;
}
.pid__label {
  font-size: 12px;
  font-weight: 600;
  color: var(--el-text-color-secondary);
}
.pid__hint {
  margin: 0;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.pid__list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 320px;
  overflow-y: auto;
}
.pid__row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 2px;
}
.pid__who {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.pid__name {
  font-size: 13px;
  font-weight: 600;
}
</style>
