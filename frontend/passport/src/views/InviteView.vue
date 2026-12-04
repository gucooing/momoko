<!-- 邀请链接页 /invite/<码>：不用登录也能看邀请的游戏与状态；没登录的先登录或注册（注册时带上邀请码，注册成功即接受），
     登录后接受邀请，就能玩这个游戏。手动输入邀请码在外壳里的弹窗（InviteDialog）。 -->
<template>
  <AuthLayout :title="t('invite.title')">
    <div v-if="state === 'loading'" class="iv__state">{{ t('common.loading') }}</div>

    <p v-else-if="state === 'error'" class="pp-error" role="alert">{{ error || t('invite.badLink') }}</p>

    <div v-else-if="info" class="iv">
      <div class="iv__game" :data-game="info.server?.game">
        <ServerIcon :src="info.server?.appIcon" :size="48" />
        <span class="iv__game-text">
          <span class="iv__server">{{ info.server?.name }}</span>
          <span class="pp-hint">{{ info.server?.gameName || t('game.unnamed') }}</span>
        </span>
      </div>
      <dl class="iv__facts">
        <div>
          <dt>{{ t('invite.kind') }}</dt>
          <dd>{{ t(`invite.kinds.${info.kind}`) }}</dd>
        </div>
        <div v-if="info.kind === 'personal' && info.email">
          <dt>{{ t('invite.for') }}</dt>
          <dd>{{ info.email }}</dd>
        </div>
        <div>
          <dt>{{ t('invite.validity') }}</dt>
          <dd class="pp-num">{{ info.expiresAt ? t('invite.until', { time: fmtTime(info.expiresAt) }) : t('invite.noExpire') }}</dd>
        </div>
      </dl>

      <!-- 已经能玩（刚接受或本来就能） -->
      <div v-if="info.status === 'has_access'" class="iv__result">
        <span class="iv__mark is-ok" aria-hidden="true"><CheckCircleIcon /></span>
        <b>{{ accepted ? t('invite.accepted') : t('invite.hasAccess') }}</b>
        <p>{{ t('invite.nextStep') }}</p>
        <PButton variant="primary" size="lg" block :to="`/games/${info.server?.id}`">{{ t('invite.toGame') }}</PButton>
      </div>

      <!-- 邀请不能用 -->
      <p v-else-if="info.state !== 'active'" class="pp-error" role="alert">{{ t(`invite.state.${info.state}`) }}</p>

      <!-- 没登录 -->
      <div v-else-if="!signedIn" class="iv__acts">
        <p class="pp-note">{{ t('invite.signInFirst') }}</p>
        <PButton variant="primary" size="lg" block :to="{ path: '/login', query: { redirect: route.fullPath } }">{{ t('invite.login') }}</PButton>
        <PButton v-if="canRegister" variant="soft" size="lg" block :to="registerTo">{{ t('invite.register') }}</PButton>
        <p v-else class="pp-hint">{{ t('invite.registerClosed') }}</p>
      </div>

      <!-- 已登录 -->
      <div v-else class="iv__acts">
        <template v-if="info.status === 'not_for_you'">
          <p class="pp-error" role="alert">{{ info.email ? t('invite.notForYouEmail', { email: info.email, name: accountName }) : t('invite.notForYou', { name: accountName }) }}</p>
          <PButton variant="soft" size="lg" block :loading="busy" @click="switchAccount">{{ t('invite.switchAccount') }}</PButton>
        </template>
        <template v-else>
          <p class="pp-note">{{ t('invite.as', { name: accountName }) }}</p>
          <p v-if="error" class="pp-error" role="alert">{{ error }}</p>
          <PButton variant="primary" size="lg" block :loading="busy" @click="accept">{{ t('invite.accept') }}</PButton>
        </template>
      </div>
    </div>

    <RouterLink v-if="signedIn || state === 'error'" to="/" class="pp-link">{{ t('invite.home') }}</RouterLink>
  </AuthLayout>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { CheckCircleIcon } from '@heroicons/vue/24/outline'
import AuthLayout from '@passport/layouts/AuthLayout.vue'
import ServerIcon from '@/components/game/ServerIcon.vue'
import PButton from '@passport/components/PButton.vue'
import * as api from '@passport/api/passport'
import { tokenStore } from '@passport/api/request'
import { useSessionStore } from '@passport/stores/session'
import { errorText, fmtTime } from '@passport/utils/format'
import type { PassportInviteInfo } from '@/types/v1/passport'

type State = 'error' | 'loading' | 'ready'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSessionStore()

const state = ref<State>('loading')
const info = ref<PassportInviteInfo | null>(null)
const error = ref('')
const busy = ref(false)
const accepted = ref(false)

const code = computed(() => (typeof route.params.code === 'string' ? route.params.code.trim() : ''))
const signedIn = computed(() => !!tokenStore.access() && !!session.me)
const accountName = computed(() => {
  const me = session.me
  if (!me) return ''
  return me.name && me.name !== me.username ? `${me.name} (@${me.username})` : `@${me.username}`
})
const canRegister = computed(() => session.config?.registerMode !== 'closed')
const registerTo = computed(() => ({
  path: '/register',
  query: { invite: info.value?.code || code.value, email: info.value?.email || undefined, redirect: route.fullPath },
}))

let seq = 0
const load = async (value: string) => {
  const id = ++seq
  error.value = ''
  info.value = null
  accepted.value = false
  if (!value) {
    state.value = 'error'
    return
  }
  state.value = 'loading'
  try {
    if (tokenStore.access() && !session.me) await session.loadMe().catch(() => undefined)
    const res = signedIn.value ? await api.checkInvite(value) : await api.getInvite(value)
    if (id !== seq) return
    info.value = res
    state.value = 'ready'
  } catch (e) {
    if (id !== seq) return
    error.value = errorText(e)
    state.value = 'error'
  }
}
watch(code, (v) => void load(v), { immediate: true })
if (!session.config) void session.loadConfig().catch(() => undefined)

const accept = async () => {
  if (!info.value) return
  busy.value = true
  error.value = ''
  try {
    info.value = await api.acceptInvite(info.value.code)
    accepted.value = true
    void session.loadMe().catch(() => undefined)
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}

// 不是给当前账号的指定人邀请：退出后用被邀请的账号登录（或注册），再回到这里
const switchAccount = async () => {
  busy.value = true
  try {
    await session.logout()
  } finally {
    busy.value = false
  }
  await router.replace({ path: '/login', query: { redirect: route.fullPath } })
}
</script>

<style scoped>
.iv {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.iv__state {
  padding: 16px 0;
  text-align: center;
  color: var(--m-ink2);
  font-size: 13px;
}
.iv__game {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 14px 16px;
  border-radius: 16px;
  border: 1.5px solid var(--m-line);
}
.iv__game-text {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.iv__server {
  font-size: 16px;
  font-weight: 700;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.iv__facts {
  margin: 0;
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px 16px;
  border-radius: 16px;
  background: var(--m-s2);
}
.iv__facts > div {
  display: flex;
  justify-content: space-between;
  gap: 12px;
}
.iv__facts dt {
  color: var(--m-ink2);
  font-size: 13px;
}
.iv__facts dd {
  margin: 0;
  min-width: 0;
  text-align: right;
  font-size: 13px;
  font-weight: 600;
  word-break: break-all;
}
.iv__acts {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.iv__result {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  padding: 8px 0 4px;
  text-align: center;
}
.iv__result b {
  font-size: 15px;
}
.iv__result p {
  margin: 0 0 6px;
  color: var(--m-ink2);
  font-size: 13px;
  line-height: 1.6;
}
.iv__mark {
  width: 44px;
  height: 44px;
  color: var(--m-ok);
}
.iv__mark svg {
  width: 100%;
  height: 100%;
}
</style>
