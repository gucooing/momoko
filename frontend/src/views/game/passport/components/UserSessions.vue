<!-- 账号详情 · 登录设备：登录中的设备，一台下线或全部下线（下线后 emit changed，列表里的设备数跟着刷新）。 -->
<template>
  <div class="pus">
    <div class="pus__head">
      <span class="pus__label">{{ t('passportAdmin.sessions.title', { n: items.length }) }}</span>
      <UButton v-if="items.length" size="xs" color="neutral" variant="soft" icon="i-lucide-log-out" :loading="busy === 'all'" @click="confirmAll">
        {{ t('passportAdmin.sessions.revokeAll') }}
      </UButton>
    </div>
    <p v-if="loaded && !items.length" class="pus__hint">{{ t('passportAdmin.sessions.empty') }}</p>
    <div v-for="s in items" :key="s.id" class="pus__row">
      <span class="pus__main">
        <span class="pus__name">{{ s.device || t(`passportAdmin.device.${s.deviceType || 'desktop'}`) }}</span>
        <span class="pus__hint">{{ line(s) }}</span>
      </span>
      <AppIconButton icon="HOutline:ArrowRightOnRectangleIcon" :label="t('passportAdmin.sessions.revoke')" :box="30" :size="16" @click="confirmOne(s)" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { listPassportUserSessions, revokePassportUserSession, revokePassportUserSessions } from '@/api/passportAdmin'
import type { PassportAdminSession } from '@/types/v1/passport_admin'
import { Dialog } from '@/utils/dialog'
import { notifyError, usePassportTime } from '../shared'

const props = defineProps<{ userId: string; name: string }>()
const emit = defineEmits<{ changed: [] }>()

const { t } = useI18n()
const { ago } = usePassportTime()
const items = ref<PassportAdminSession[]>([])
const loaded = ref(false)
const busy = ref('')

const load = async () => {
  try {
    items.value = (await listPassportUserSessions(props.userId)).data.items || []
  } catch (e) {
    notifyError(e)
  } finally {
    loaded.value = true
  }
}
onMounted(load)

const line = (s: PassportAdminSession) =>
  [
    t(`passportAdmin.loginMethod.${s.loginMethod || 'password'}`),
    s.lastIp || s.ip,
    s.lastActiveTime ? t('passportAdmin.sessions.activeAgo', { time: ago(s.lastActiveTime) }) : t('passportAdmin.sessions.signedInAgo', { time: ago(s.createTime) }),
  ]
    .filter(Boolean)
    .join(' · ')

const revoke = async (key: string, fn: () => Promise<unknown>) => {
  busy.value = key
  try {
    await fn()
    feedback.success(t('passportAdmin.sessions.revoked'))
    await load()
    emit('changed')
  } catch (e) {
    notifyError(e)
  } finally {
    busy.value = ''
  }
}

const confirmAll = () =>
  Dialog.confirm({
    title: t('passportAdmin.sessions.revokeAll'),
    content: t('passportAdmin.sessions.revokeAllConfirm', { name: props.name }),
    confirmText: t('passportAdmin.sessions.revokeAll'),
    cancelText: t('passportAdmin.common.cancel'),
    onConfirm: () => revoke('all', () => revokePassportUserSessions(props.userId)),
  })

const confirmOne = (s: PassportAdminSession) =>
  Dialog.confirm({
    title: t('passportAdmin.sessions.revoke'),
    content: t('passportAdmin.sessions.revokeConfirm', { device: s.device || t(`passportAdmin.device.${s.deviceType || 'desktop'}`) }),
    confirmText: t('passportAdmin.sessions.revoke'),
    cancelText: t('passportAdmin.common.cancel'),
    onConfirm: () => revoke(s.id, () => revokePassportUserSession(props.userId, s.id)),
  })

defineExpose({ reload: load })
</script>

<style scoped>
.pus {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.pus__head {
  display: flex;
  align-items: center;
  gap: 8px;
}
.pus__label {
  flex: 1;
  font-size: 12px;
  font-weight: 600;
  color: var(--el-text-color-secondary);
}
.pus__row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border-radius: var(--app-radius);
  border: 1px solid var(--el-border-color-lighter);
}
.pus__main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.pus__name {
  font-size: 13px;
  font-weight: 600;
}
.pus__hint {
  margin: 0;
  font-size: 12px;
  color: var(--el-text-color-secondary);
  overflow-wrap: anywhere;
}
</style>
