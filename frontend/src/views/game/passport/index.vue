<!-- 用户通行证后台（权限 game:passport）：三个标签（?tab=）：账号（列表，点一行打开账号详情页）、邀请（多人邀请与指定人邀请）、
     游戏（选一个游戏，管理谁能玩它）。
     通行证账号是独立的玩家账号，与 Momoko 用户无关；通行证与游戏之间只有使用权限，封禁在游戏的 GM 里做。 -->
<template>
  <div class="ppa">
    <PageHeader :title="t('passportAdmin.title')">
      <template #actions>
        <UButton color="neutral" variant="outline" icon="i-lucide-settings" @click="settingsOpen = true">{{ t('passportAdmin.actions.settings') }}</UButton>
        <UButton icon="i-lucide-mail-plus" @click="openInvite">{{ t('passportAdmin.actions.invite') }}</UButton>
      </template>
    </PageHeader>

    <nav class="ppa__tabs" role="tablist" :aria-label="t('passportAdmin.title')">
      <button
        v-for="k in TABS"
        :key="k"
        type="button"
        role="tab"
        class="ppa__tab"
        :class="{ 'is-on': tab === k }"
        :aria-selected="tab === k"
        @click="setTab(k)"
      >
        {{ t(`passportAdmin.tabs.${k}`) }}
      </button>
    </nav>

    <UsersTab v-if="tab === 'users'" />
    <GamesTab v-else-if="tab === 'games'" :server-id="routeServer" @server="setServer" />
    <InvitesTab v-else v-model:create-open="inviteOpen" :server-id="routeServer" :settings="settings" @server="setServer" />

    <SettingsDialog v-model="settingsOpen" @saved="loadSettings" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { getPassportSettings } from '@/api/passportAdmin'
import type { GetPassportSettingsResponse } from '@/types/v1/passport_admin'
import UsersTab from './components/UsersTab.vue'
import InvitesTab from './components/InvitesTab.vue'
import GamesTab from './components/GamesTab.vue'
import SettingsDialog from './components/SettingsDialog.vue'
import { notifyError } from './shared'

defineOptions({ name: 'GamePassport' })

const TABS = ['users', 'games', 'invites'] as const
type TabKey = (typeof TABS)[number]

const { t } = useI18n()
const route = useRoute()
const router = useRouter()

const settings = ref<GetPassportSettingsResponse>()
const settingsOpen = ref(false)
const inviteOpen = ref(false)

const tab = computed<TabKey>(() => {
  const v = route.query.tab
  return typeof v === 'string' && (TABS as readonly string[]).includes(v) ? (v as TabKey) : 'users'
})
const routeServer = computed(() => (typeof route.query.server === 'string' ? route.query.server : ''))

const setTab = (k: TabKey) => {
  if (k !== tab.value) void router.replace({ query: { ...route.query, tab: k } })
}
const setServer = (id: string) => {
  const query = { ...route.query }
  if (id) query.server = id
  else delete query.server
  void router.replace({ query })
}

const loadSettings = async () => {
  try {
    settings.value = (await getPassportSettings()).data
  } catch (e) {
    notifyError(e)
  }
}

// 新建邀请在邀请标签里进行（那里知道当前筛选的服务器）
const openInvite = () => {
  setTab('invites')
  inviteOpen.value = true
}

onMounted(() => void loadSettings())
</script>

<style scoped>
.ppa {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.ppa__tabs {
  display: flex;
  gap: 26px;
  overflow-x: auto;
  border-bottom: 1px solid var(--el-border-color-light);
  scrollbar-width: none;
}
.ppa__tabs::-webkit-scrollbar {
  display: none;
}
.ppa__tab {
  flex: none;
  min-height: var(--cmp-subnav-height, 44px);
  padding: 0 2px;
  border: 0;
  border-bottom: 3px solid transparent;
  margin-bottom: -1px;
  background: transparent;
  color: var(--el-text-color-secondary);
  font: inherit;
  font-size: var(--cmp-subnav-font-size, 0.9375rem);
  font-weight: 700;
  white-space: nowrap;
  cursor: pointer;
  transition:
    color 0.15s,
    border-color 0.15s;
}
.ppa__tab:hover {
  color: var(--el-text-color-primary);
}
.ppa__tab.is-on {
  color: var(--el-text-color-primary);
  border-bottom-color: var(--m-p);
}
</style>
