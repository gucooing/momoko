<!-- 通行证外壳：顶栏导航（手机上同一排，标签用短名、不带图标；消息在铃铛里）；电脑上右上角头像点开是账号菜单。游戏空间在手机上自带头部。 -->
<template>
  <div class="shell">
    <header v-if="!hideChrome" class="shell__top">
      <RouterLink to="/" class="shell__brand">
        <span class="shell__logo pp-sticker">M</span>
        <span class="shell__name">{{ t('nav.brand') }}</span>
      </RouterLink>
      <nav class="shell__nav pp-scroll-x" :aria-label="t('nav.brand')">
        <RouterLink v-for="n in topNav" :key="n.key" :to="n.to" class="shell__tnav" :class="{ 'is-on': active === n.key }">
          <component :is="n.icon" v-if="!ui.isMobile" class="shell__ico" aria-hidden="true" />
          {{ ui.isMobile ? n.short : n.label }}
        </RouterLink>
      </nav>
      <button type="button" class="shell__ib" :aria-label="t('nav.toggleDark')" @click="ui.toggleDark()">
        <component :is="ui.dark ? SunIcon : MoonIcon" aria-hidden="true" />
      </button>
      <RouterLink to="/messages" class="shell__ib" :aria-label="t('nav.messagesUnread', { n: session.unread })">
        <BellIcon aria-hidden="true" />
        <span v-if="session.unread > 0" class="shell__dot" />
      </RouterLink>
      <div v-if="!ui.isMobile && session.me" ref="meRef" class="shell__mewrap">
        <button type="button" class="shell__me" :aria-expanded="menuOpen" aria-haspopup="menu" @click="menuOpen = !menuOpen">
          <PAvatar :src="session.me.avatar" :asset="session.me.avatarAsset" :name="displayName" :size="28" />
          <span class="shell__me-name">{{ displayName }}</span>
          <ChevronDownIcon class="shell__me-chev" :class="{ 'is-open': menuOpen }" aria-hidden="true" />
        </button>
        <div v-if="menuOpen" class="shell__menu" role="menu">
          <div class="shell__menu-who">
            <PAvatar :src="session.me.avatar" :asset="session.me.avatarAsset" :name="displayName" :size="36" />
            <span class="shell__menu-id">
              <b>{{ displayName }}</b>
              <span>@{{ session.me.username }}</span>
            </span>
          </div>
          <RouterLink v-for="m in menu" :key="m.key" :to="m.to" class="shell__menu-item" role="menuitem" @click="menuOpen = false">
            <component :is="m.icon" aria-hidden="true" />
            {{ m.label }}
          </RouterLink>
          <button type="button" class="shell__menu-item" role="menuitem" @click="openInviteFromMenu">
            <TicketIcon aria-hidden="true" />
            {{ t('home.games.enterCode') }}
          </button>
          <button type="button" class="shell__menu-item is-danger" role="menuitem" :disabled="signingOut" @click="signOut">
            <ArrowRightOnRectangleIcon aria-hidden="true" />
            {{ t('nav.signOut') }}
          </button>
        </div>
      </div>
    </header>

    <div v-if="session.me?.deletionScheduledAt && !hideChrome" class="shell__warn" role="alert">
      <ExclamationTriangleIcon aria-hidden="true" />
      <span>{{ t('nav.deletionBanner', { date: fmtDate(session.me.deletionScheduledAt) }) }}</span>
      <RouterLink :to="{ path: '/account', query: { tab: 'delete' } }">{{ t('nav.deletionCancel') }}</RouterLink>
    </div>

    <main class="shell__main" :class="{ 'shell__main--bare': hideChrome }">
      <RouterView />
    </main>

    <InviteDialog v-model="ui.inviteOpen" />

  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { onClickOutside, onKeyStroke } from '@vueuse/core'
import {
  ArrowRightOnRectangleIcon,
  BellIcon,
  ChevronDownIcon,
  LockClosedIcon,
  ExclamationTriangleIcon,
  HeartIcon,
  HomeIcon,
  MoonIcon,
  PuzzlePieceIcon,
  ShieldCheckIcon,
  WalletIcon,
  SunIcon,
  TicketIcon,
  UserIcon,
} from '@heroicons/vue/24/outline'
import InviteDialog from '@passport/components/InviteDialog.vue'
import PAvatar from '@passport/components/PAvatar.vue'
import { useSessionStore } from '@passport/stores/session'
import { useUiStore } from '@passport/stores/ui'
import { fmtDate } from '@passport/utils/format'

const { t } = useI18n()
const route = useRoute()
const ui = useUiStore()
const session = useSessionStore()

const active = computed(() => String(route.meta.nav || ''))
const hideChrome = computed(() => ui.isMobile && !!route.meta.ownMobileChrome)
const displayName = computed(() => session.me?.name || session.me?.username || '')

// 账号菜单：常用的几处入口和退出登录
const router = useRouter()
const meRef = ref<HTMLElement>()
const menuOpen = ref(false)
const signingOut = ref(false)
const menu = computed(() => [
  { key: 'profile', to: { path: '/account', query: { tab: 'profile' } }, label: t('account.nav.profile'), icon: UserIcon },
  { key: 'security', to: { path: '/account', query: { tab: 'security' } }, label: t('account.nav.security'), icon: LockClosedIcon },
])
onClickOutside(meRef, () => (menuOpen.value = false))
onKeyStroke('Escape', () => (menuOpen.value = false))
watch(() => route.fullPath, () => (menuOpen.value = false))

const openInviteFromMenu = () => {
  menuOpen.value = false
  ui.openInvite()
}

// /invite（启动器打开的）跳到这里时带 ?invite=1：弹出输入邀请码，并把参数去掉
watch(
  () => route.query.invite,
  (v) => {
    if (v === undefined) return
    ui.openInvite()
    const query = { ...route.query }
    delete query.invite
    void router.replace({ query })
  },
  { immediate: true },
)

const signOut = async () => {
  signingOut.value = true
  try {
    await session.logout()
  } finally {
    signingOut.value = false
    menuOpen.value = false
  }
  await router.replace('/login')
}

const topNav = computed(() => [
  { key: 'home', to: '/', label: t('nav.home'), short: t('nav.home'), icon: HomeIcon },
  { key: 'games', to: '/games', label: t('nav.games'), short: t('nav.gamesShort'), icon: PuzzlePieceIcon },
  { key: 'wallet', to: '/wallet', label: t('nav.wallet'), short: t('nav.wallet'), icon: WalletIcon },
  { key: 'account', to: '/account', label: t('nav.account'), short: t('nav.me'), icon: ShieldCheckIcon },
  { key: 'sponsor', to: '/sponsor', label: t('nav.sponsor'), short: t('nav.sponsor'), icon: HeartIcon },
])
</script>

<style scoped>
.shell {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  background: var(--app-surface-page);
  color: var(--m-ink);
}
.shell__top {
  position: sticky;
  top: 0;
  z-index: 50;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 28px;
  background: var(--m-s);
  border-bottom: 1px solid var(--m-line);
}
.shell__brand {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-right: 12px;
  color: var(--m-ink);
  text-decoration: none;
}
.shell__logo {
  width: 32px;
  height: 32px;
  border-radius: 10px;
  background: var(--m-p);
  color: var(--m-pOn);
  font-size: 16px;
  transform: rotate(-6deg);
}
.shell__name {
  font-size: 16px;
  font-weight: 700;
  white-space: nowrap;
}
.shell__nav {
  display: flex;
  gap: 2px;
  flex: 1;
  min-width: 0;
}
.shell__tnav {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex: none;
  min-height: 32px;
  padding: 0 12px;
  border-radius: 999px;
  color: var(--m-ink2);
  text-decoration: none;
  font-size: 13px;
  font-weight: 500;
  white-space: nowrap;
}
.shell__tnav:hover {
  background: var(--m-s2);
  color: var(--m-ink);
}
.shell__tnav.is-on {
  background: var(--m-pSoft);
  color: var(--m-pInk);
  font-weight: 600;
}
.shell__ico {
  width: 16px;
  height: 16px;
}
.shell__ib {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 36px;
  height: 36px;
  border: 0;
  border-radius: 50%;
  background: transparent;
  color: var(--m-ink2);
  cursor: pointer;
}
.shell__ib:hover {
  background: var(--m-s2);
  color: var(--m-ink);
}
.shell__ib svg {
  width: 19px;
  height: 19px;
}
.shell__dot {
  position: absolute;
  top: 7px;
  right: 8px;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--m-p);
  border: 2px solid var(--m-s);
}
.shell__mewrap {
  position: relative;
}
.shell__me {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 36px;
  padding: 4px 10px 4px 4px;
  border: 0;
  border-radius: 999px;
  background: var(--m-s2);
  color: var(--m-ink);
  font: inherit;
  font-size: 13px;
  font-weight: 500;
  cursor: pointer;
}
.shell__me-chev {
  width: 14px;
  height: 14px;
  color: var(--m-ink2);
  transition: transform 0.15s;
}
.shell__me-chev.is-open {
  transform: rotate(180deg);
}
.shell__menu {
  position: absolute;
  top: calc(100% + 8px);
  right: 0;
  z-index: 60;
  width: 240px;
  display: flex;
  flex-direction: column;
  padding: 6px;
  border-radius: 16px;
  border: 1px solid var(--m-line);
  background: var(--m-s);
  box-shadow: var(--app-shadow-lg);
}
.shell__menu-who {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px 12px;
  margin-bottom: 4px;
  border-bottom: 1px solid var(--m-line);
}
.shell__menu-id {
  min-width: 0;
  display: flex;
  flex-direction: column;
  font-size: 12px;
  color: var(--m-ink2);
}
.shell__menu-id b {
  font-size: 14px;
  color: var(--m-ink);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.shell__menu-item {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 36px;
  padding: 0 10px;
  border: 0;
  border-radius: 10px;
  background: transparent;
  color: var(--m-ink);
  font: inherit;
  font-size: 13px;
  text-align: left;
  text-decoration: none;
  cursor: pointer;
}
.shell__menu-item svg {
  width: 18px;
  height: 18px;
  color: var(--m-ink2);
}
.shell__menu-item:hover {
  background: var(--m-s2);
}
.shell__menu-item.is-danger,
.shell__menu-item.is-danger svg {
  color: var(--m-bad);
}
.shell__me-name {
  max-width: 160px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.shell__warn {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 28px;
  background: var(--m-warnSoft);
  color: var(--m-ink);
  font-size: 13px;
}
.shell__warn svg {
  width: 16px;
  height: 16px;
  color: var(--m-warn);
  flex: none;
}
.shell__warn a {
  margin-left: auto;
  font-weight: 600;
  color: var(--m-warn);
  white-space: nowrap;
}
.shell__main {
  flex: 1;
  width: 100%;
  min-width: 0;
  overflow-x: clip;
}
.shell__main {
  padding-bottom: env(safe-area-inset-bottom);
}
@media (max-width: 768px) {
  .shell__top {
    gap: 4px;
    padding: 6px 6px 6px 12px;
    background: var(--m-bg);
  }
  .shell__brand {
    margin-right: 4px;
  }
  .shell__logo {
    width: 30px;
    height: 30px;
    border-radius: 9px;
    font-size: 15px;
  }
  .shell__name {
    display: none;
  }
  .shell__tnav {
    padding: 0 10px;
  }
  .shell__warn {
    padding: 8px 14px;
  }
}
</style>
