<!-- 通行证账号详情页：/game/passport/users/:id（账号列表点一行、GM 玩家页的「通行证」进来）。
     上面是账号信息与账号操作（停用 / 启用、重置密码、修改邮箱、关闭两步验证、撤销注销、删除）；
     下面是能玩的服务器（加进 / 移出仅邀请的服务器）、登录设备、最近登录，各自取各自的数据。 -->
<template>
  <div class="pup">
    <RouterLink to="/game/passport" class="pup__back"><UIcon name="i-lucide-chevron-left" />{{ t('passportAdmin.title') }}</RouterLink>

    <EmptyState v-if="error && !detail" icon="HOutline:ExclamationTriangleIcon" :title="t('passportAdmin.detail.loadFailed')" :description="error">
      <template #action>
        <UButton color="neutral" variant="soft" @click="load">{{ t('passportAdmin.common.retry') }}</UButton>
      </template>
    </EmptyState>
    <div v-else-if="!detail" class="pup__loading" aria-busy="true" />

    <template v-else>
      <section class="pup__card pup__hero">
        <div class="pup__id">
          <PassportAvatar :avatar="user.avatar" :avatar-asset="user.avatarAsset" :name="displayName" :size="64" />
          <span class="pup__id-text">
            <span class="pup__title">
              <h1 class="pup__name">{{ displayName }}</h1>
              <StatusPill :variant="statusOf(user).variant" :label="statusOf(user).label" />
            </span>
            <span class="pup__sub">@{{ user.username }} · <span class="m-mono">{{ user.id }}</span></span>
          </span>
        </div>
        <div class="pup__actions">
          <UButton v-if="user.status === 'disabled'" color="success" variant="soft" icon="i-lucide-circle-check" :loading="busy === 'enable'" @click="confirmEnable">
            {{ t('passportAdmin.detail.enable') }}
          </UButton>
          <UButton v-else color="error" variant="soft" icon="i-lucide-ban" :loading="busy === 'disable'" @click="confirmDisable">
            {{ t('passportAdmin.detail.disable') }}
          </UButton>
          <UButton color="neutral" variant="soft" icon="i-lucide-key-round" :loading="busy === 'password'" @click="confirmReset">
            {{ t('passportAdmin.detail.resetPassword') }}
          </UButton>
          <UButton color="neutral" variant="soft" icon="i-lucide-mail" @click="openEmail">{{ t('passportAdmin.detail.changeEmail') }}</UButton>
          <UButton v-if="canAdjust" color="neutral" variant="soft" icon="i-lucide-wallet" @click="openAdjust">{{ t('passportAdmin.balance.adjust') }}</UButton>
          <ActionMenu :items="moreActions" :label="t('passportAdmin.common.more')" @select="onMore" />
        </div>
        <dl class="pup__facts">
          <div>
            <dt>{{ t('passportAdmin.balance.label') }}</dt>
            <dd>
              <span class="tnum">{{ money(user.balance) }}</span>
              <RouterLink class="pup__link" :to="{ path: '/pay/wallets', query: { user: user.id } }">{{ t('passportAdmin.balance.transactions') }}</RouterLink>
            </dd>
          </div>
          <div>
            <dt>{{ t('passportAdmin.detail.email') }}</dt>
            <dd>
              <template v-if="detail.email">
                {{ detail.email }}
                <span v-if="!user.emailVerified" class="pup__warn">{{ t('passportAdmin.detail.unverified') }}</span>
              </template>
              <span v-else class="pup__muted">{{ t('passportAdmin.detail.noEmail') }}</span>
            </dd>
          </div>
          <div>
            <dt>{{ t('passportAdmin.detail.totp') }}</dt>
            <dd>{{ user.totpEnabled ? t('passportAdmin.detail.totpOn', { n: detail.recoveryCodesLeft }) : t('passportAdmin.detail.totpOff') }}</dd>
          </div>
          <div>
            <dt>{{ t('passportAdmin.detail.password') }}</dt>
            <dd>{{ detail.passwordUpdatedAt ? t('passportAdmin.detail.passwordAt', { time: dateTime(detail.passwordUpdatedAt) }) : t('passportAdmin.detail.passwordNever') }}</dd>
          </div>
          <div>
            <dt>{{ t('passportAdmin.detail.registered') }}</dt>
            <dd>{{ registerLine }}</dd>
          </div>
          <div>
            <dt>{{ t('passportAdmin.detail.lastLogin') }}</dt>
            <dd>{{ lastLoginLine }}</dd>
          </div>
          <div v-if="user.status === 'disabled'">
            <dt>{{ t('passportAdmin.detail.disabled') }}</dt>
            <dd class="pup__bad">{{ disabledLine }}</dd>
          </div>
          <div v-if="user.deletionScheduledAt">
            <dt>{{ t('passportAdmin.detail.deletion') }}</dt>
            <dd class="pup__warn">{{ t('passportAdmin.detail.deletionAt', { time: dateTime(user.deletionScheduledAt) }) }}</dd>
          </div>
        </dl>
      </section>

      <section class="pup__card">
        <UserGames :key="user.id" :user-id="user.id" :name="displayName" />
      </section>

      <div class="pup__grid">
        <section class="pup__card">
          <UserSessions :key="user.id" :user-id="user.id" :name="displayName" @changed="load" />
        </section>
        <section class="pup__card">
          <UserLoginLogs :key="user.id" :user-id="user.id" :name="displayName" />
        </section>
      </div>
    </template>

    <FormDialog v-model="emailOpen" :title="t('passportAdmin.detail.changeEmail')" :width="440" :loading="busy === 'email'" @confirm="saveEmail">
      <div class="pup__form">
        <label class="pup__field">
          <span>{{ t('passportAdmin.detail.email') }}</span>
          <UInput v-model="emailForm.email" type="email" :placeholder="t('passportAdmin.detail.emailPlaceholder')" />
        </label>
        <UCheckbox v-model="emailForm.verified" :disabled="!emailForm.email.trim()" :label="t('passportAdmin.detail.markVerified')" />
      </div>
    </FormDialog>

    <AdjustDialog
      v-model="adjustOpen"
      :user-ids="[userId]"
      :all="false"
      q=""
      :summary="t('payAdmin.adjust.one', { name: displayName, balance: money(user.balance) })"
      @done="load"
    />

    <FormDialog v-model="passwordOpen" :title="t('passportAdmin.detail.resetDone')" :width="440" :show-footer="false">
      <div class="pup__form">
        <p class="pup__muted">{{ t('passportAdmin.detail.resetDoneHint', { name: displayName }) }}</p>
        <div class="pup__secret">
          <span class="m-mono">{{ tempPassword }}</span>
          <AppIconButton icon="HOutline:ClipboardDocumentIcon" :label="t('passportAdmin.common.copy')" :box="32" :size="16" @click="copy(tempPassword)" />
        </div>
      </div>
    </FormDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import {
  cancelPassportUserDeletion,
  deletePassportUser,
  disablePassportUser,
  disablePassportUserTotp,
  enablePassportUser,
  getPassportUser,
  resetPassportUserPassword,
  setPassportUserEmail,
} from '@/api/passportAdmin'
import { useMenuStore } from '@/stores/menu'
import { useMoney } from '@/views/pay/money'
import AdjustDialog from '@/views/pay/components/AdjustDialog.vue'
import type { ActionMenuItem } from '@/components/ui/ActionMenu.vue'
import type { PassportUserDetail } from '@/types/v1/passport_admin'
import { Dialog } from '@/utils/dialog'
import { getRequestErrorMessage } from '@/utils/request'
import PassportAvatar from '../components/PassportAvatar.vue'
import UserGames from '../components/UserGames.vue'
import UserLoginLogs from '../components/UserLoginLogs.vue'
import UserSessions from '../components/UserSessions.vue'
import { copyText, notifyError, usePassportTime } from '../shared'
import { usePassportStatus } from '../status'

defineOptions({ name: 'GamePassportUserView' })

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { date, dateTime, ago } = usePassportTime()
const statusOf = usePassportStatus()

const userId = computed(() => String(route.params.id || ''))
const detail = ref<PassportUserDetail>()
const error = ref('')
const busy = ref('')
const emailOpen = ref(false)
const emailForm = reactive({ email: '', verified: true })
const passwordOpen = ref(false)
const tempPassword = ref('')
const money = useMoney()
const menuStore = useMenuStore()
const canAdjust = computed(() => menuStore.hasButtonPermission('pay:wallet'))
const adjustOpen = ref(false)

// 模板只在 detail 有值时用到 user
const user = computed(() => detail.value!.user!)
const displayName = computed(() => user.value.name || user.value.username)

const registerLine = computed(() => {
  const d = detail.value!
  const parts = [date(user.value.createTime), d.registerIp]
  if (d.registerInviteCode) {
    parts.push(t('passportAdmin.detail.registerInvite', { code: d.registerInviteCode, server: d.registerInviteServer?.name || '' }))
  }
  return parts.filter(Boolean).join(' · ')
})
const lastLoginLine = computed(() => {
  const d = detail.value!
  if (!user.value.lastLoginAt) return t('passportAdmin.detail.never')
  return [ago(user.value.lastLoginAt), d.lastLoginDevice, d.lastLoginIp].filter(Boolean).join(' · ')
})
const disabledLine = computed(() => {
  const d = detail.value!
  return d.disabledByName
    ? t('passportAdmin.detail.disabledBy', { time: dateTime(d.disabledAt), name: d.disabledByName })
    : t('passportAdmin.detail.disabledAt', { time: dateTime(d.disabledAt) })
})

const moreActions = computed<ActionMenuItem[]>(() => [
  { key: 'totp', label: t('passportAdmin.detail.disableTotp'), icon: 'i-lucide-shield-off', hidden: !user.value.totpEnabled },
  { key: 'cancelDeletion', label: t('passportAdmin.detail.cancelDeletion'), icon: 'i-lucide-undo-2', hidden: !user.value.deletionScheduledAt },
  { key: 'delete', label: t('passportAdmin.detail.delete'), icon: 'i-lucide-trash-2', danger: true },
])

let seq = 0
const load = async () => {
  const id = userId.value
  if (!id) return
  const my = ++seq
  error.value = ''
  try {
    const data = (await getPassportUser(id)).data
    if (my === seq) detail.value = data
  } catch (e) {
    if (my === seq) error.value = getRequestErrorMessage(e)
  }
}
// 换了账号（页面保活，路由参数变了）时重新读
watch(
  userId,
  () => {
    detail.value = undefined
    void load()
  },
  { immediate: true },
)

/** 执行一个账号操作：成功后提示并重新读详情。 */
const run = async (key: string, fn: () => Promise<unknown>, doneText: string) => {
  busy.value = key
  try {
    await fn()
    feedback.success(doneText)
    void load()
  } catch (e) {
    notifyError(e)
  } finally {
    busy.value = ''
  }
}

const confirm = (title: string, content: string, confirmText: string, onConfirm: () => Promise<void>) =>
  Dialog.confirm({ title, content, confirmText, cancelText: t('passportAdmin.common.cancel'), onConfirm })

const confirmDisable = () =>
  confirm(t('passportAdmin.detail.disable'), t('passportAdmin.detail.disableConfirm', { name: displayName.value }), t('passportAdmin.detail.disable'), () =>
    run('disable', () => disablePassportUser(userId.value), t('passportAdmin.detail.disableDone')),
  )
const confirmEnable = () =>
  confirm(t('passportAdmin.detail.enable'), t('passportAdmin.detail.enableConfirm', { name: displayName.value }), t('passportAdmin.detail.enable'), () =>
    run('enable', () => enablePassportUser(userId.value), t('passportAdmin.detail.enableDone')),
  )
const confirmReset = () =>
  confirm(t('passportAdmin.detail.resetPassword'), t('passportAdmin.detail.resetConfirm', { name: displayName.value }), t('passportAdmin.detail.resetPassword'), async () => {
    busy.value = 'password'
    try {
      tempPassword.value = (await resetPassportUserPassword(userId.value)).data.password
      passwordOpen.value = true
      void load()
    } catch (e) {
      notifyError(e)
    } finally {
      busy.value = ''
    }
  })

const openEmail = () => {
  emailForm.email = detail.value?.email || ''
  emailForm.verified = true
  emailOpen.value = true
}
const saveEmail = async () => {
  const email = emailForm.email.trim()
  await run('email', () => setPassportUserEmail(userId.value, email, !!email && emailForm.verified), t('passportAdmin.detail.emailSaved'))
  emailOpen.value = false
}

const openAdjust = () => {
  adjustOpen.value = true
}

const onMore = (key: string) => {
  switch (key) {
    case 'totp':
      confirm(t('passportAdmin.detail.disableTotp'), t('passportAdmin.detail.disableTotpConfirm', { name: displayName.value }), t('passportAdmin.detail.disableTotp'), () =>
        run('totp', () => disablePassportUserTotp(userId.value), t('passportAdmin.detail.disableTotpDone')),
      )
      break
    case 'cancelDeletion':
      confirm(
        t('passportAdmin.detail.cancelDeletion'),
        t('passportAdmin.detail.cancelDeletionConfirm', { name: displayName.value }),
        t('passportAdmin.detail.cancelDeletion'),
        () => run('deletion', () => cancelPassportUserDeletion(userId.value), t('passportAdmin.detail.cancelDeletionDone')),
      )
      break
    case 'delete':
      confirm(t('passportAdmin.detail.delete'), t('passportAdmin.detail.deleteConfirm', { name: displayName.value }), t('passportAdmin.detail.delete'), async () => {
        busy.value = 'delete'
        try {
          await deletePassportUser(userId.value)
          feedback.success(t('passportAdmin.detail.deleteDone'))
          void router.replace('/game/passport')
        } catch (e) {
          notifyError(e)
        } finally {
          busy.value = ''
        }
      })
      break
  }
}

const copy = async (text: string) => {
  if (await copyText(text)) feedback.success(t('passportAdmin.common.copied'))
  else feedback.error(t('passportAdmin.common.copyFailed'))
}
</script>

<style scoped>
.pup {
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-width: 0;
}
.pup__back {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  align-self: flex-start;
  min-height: 40px;
  font-size: 0.8125rem;
  font-weight: 600;
  color: var(--el-text-color-secondary);
  text-decoration: none;
}
.pup__back:hover {
  color: var(--el-text-color-primary);
}
.pup__loading {
  min-height: 240px;
  border-radius: var(--app-radius-lg);
  background: var(--el-fill-color-light);
  opacity: 0.6;
}
.pup__card {
  min-width: 0;
  padding: 20px;
  border-radius: var(--app-radius-lg);
  border: 1px solid var(--el-border-color-light);
  background: var(--el-bg-color);
}
.pup__hero {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 18px 24px;
  align-items: center;
}
.pup__id {
  display: flex;
  align-items: center;
  gap: 16px;
  min-width: 0;
}
.pup__id-text {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.pup__title {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.pup__name {
  margin: 0;
  min-width: 0;
  font-family: var(--app-font-display);
  font-size: 1.5rem;
  font-weight: 700;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pup__sub,
.pup__muted {
  font-size: 0.8125rem;
  color: var(--el-text-color-secondary);
  overflow-wrap: anywhere;
}
.pup__muted {
  margin: 0;
}
.pup__actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  align-items: center;
  gap: 8px;
}
.pup__facts {
  grid-column: 1 / -1;
  margin: 0;
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
  gap: 12px 24px;
  padding: 14px 16px;
  border-radius: var(--app-radius);
  background: var(--el-fill-color-light);
  font-size: 0.8125rem;
}
.pup__facts > div {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.pup__facts dt {
  color: var(--el-text-color-secondary);
}
.pup__facts dd {
  margin: 0;
  overflow-wrap: anywhere;
}
.pup__warn {
  color: var(--m-warn);
}
.pup__bad {
  color: var(--m-bad);
}
.pup__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
  align-items: start;
}
.pup__form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.pup__link {
  margin-left: 8px;
  font-size: 0.8125rem;
  color: var(--m-p);
}
.pup__field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  font-size: 13px;
  font-weight: 600;
}
.pup__secret {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 14px;
  border-radius: var(--app-radius);
  background: var(--el-fill-color-light);
  font-size: 18px;
  font-weight: 600;
  letter-spacing: 0.04em;
}
@media (width <= 1100px) {
  .pup__grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
@media (width <= 768px) {
  .pup__hero {
    grid-template-columns: minmax(0, 1fr);
  }
  .pup__actions {
    justify-content: flex-start;
  }
  .pup__card {
    padding: 16px;
  }
}
</style>
