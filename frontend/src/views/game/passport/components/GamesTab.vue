<!-- 游戏标签：选一个游戏（一台游戏服务器，?server=），列出用过它的通行证用户（启动过或进过游戏空间，即他在这台服务器上有记录），
     每人在这台服务器上的状态：能玩、封禁中（到什么时候、原因）、没加入（仅邀请）；按状态筛选。这里列的是通行证用户，
     游戏服务端里的玩家在 GM 运营的「玩家」里看（封禁两边是同一份，都记在通行证上）。
     每行可以封禁、修改封禁、解封；仅邀请的游戏还可以加人（不用邀请码）、移出。与账号详情页的「能玩的服务器」是同一组接口。 -->
<template>
  <div class="pms">
    <ListToolbar v-model:keyword="keyword" :placeholder="t('passportAdmin.serverUsers.search')" @search="reload">
      <GameServerPicker :model-value="serverId || undefined" :selected="server" :search="searchServers" @select="onServer">
        <template #trigger="{ open, current }">
          <button type="button" class="pms__server" :class="{ 'is-on': !!serverId }" :aria-expanded="open">
            <ServerIcon v-if="current" :src="current.appIcon" :size="22" />
            <component :is="menuStore.iconComponents['HOutline:ServerStackIcon']" v-else class="pms__server-icon" />
            <span class="pms__server-text">{{ current?.name || t('passportAdmin.serverUsers.pickServer') }}</span>
            <component :is="menuStore.iconComponents['HOutline:ChevronUpDownIcon']" class="pms__server-icon" />
          </button>
        </template>
      </GameServerPicker>
      <AppSelect
        v-if="serverId"
        v-model="state"
        :options="stateOptions"
        fit
        :aria-label="t('passportAdmin.serverUsers.stateLabel')"
        @update:model-value="reload"
      />
      <UButton v-if="server?.passportAccess === 'invite'" icon="i-lucide-user-plus" @click="openAdd">{{ t('passportAdmin.serverUsers.add') }}</UButton>
    </ListToolbar>

    <EmptyState v-if="!serverId" icon="HOutline:ServerStackIcon" :title="t('passportAdmin.serverUsers.noServer')" :description="t('passportAdmin.serverUsers.noServerDesc')" />
    <template v-else>
      <DataTable
        :columns="columns"
        :rows="(items as unknown as Record<string, unknown>[])"
        :loading="loading"
        :empty-text="filtered ? t('passportAdmin.serverUsers.emptyFiltered') : t('passportAdmin.serverUsers.empty')"
        @row-click="(row) => openUser(asItem(row))"
      >
        <template #cell-user="{ row }">
          <div class="pms__user">
            <PassportAvatar :avatar="asItem(row).user?.avatar || ''" :avatar-asset="asItem(row).user?.avatarAsset || ''" :name="nameOf(asItem(row))" :size="30" />
            <span class="pms__user-text">
              <span class="pms__name">{{ nameOf(asItem(row)) }}</span>
              <span class="pms__sub m-mono">{{ asItem(row).user?.username }}</span>
            </span>
            <StatusPill v-if="asItem(row).user && userStatus(asItem(row).user!).variant !== 'success'" :variant="userStatus(asItem(row).user!).variant" :label="userStatus(asItem(row).user!).label" />
          </div>
        </template>
        <template #cell-state="{ row }">
          <span class="pms__state">
            <StatusPill :variant="stateOf(asItem(row).state, asItem(row).ban).variant" :label="stateOf(asItem(row).state, asItem(row).ban).label" />
            <span v-if="asItem(row).ban?.active && asItem(row).ban?.reason" class="pms__sub">{{ asItem(row).ban?.reason }}</span>
          </span>
        </template>
        <template #cell-joined="{ row }">
          <span class="pms__sub">{{ joinLine(asItem(row)) }}</span>
        </template>
        <template #cell-account="{ row }">
          <span class="pms__sub">{{ accountLine(asItem(row)) }}</span>
        </template>
        <template #cell-launched="{ row }">
          <span class="pms__sub tnum">{{ asItem(row).lastLaunchAt ? ago(asItem(row).lastLaunchAt) : t('passportAdmin.games.neverLaunched') }}</span>
        </template>
        <template #cell-actions="{ row }">
          <ActionMenu :items="menuOf(asItem(row))" :label="t('passportAdmin.common.more')" @select="(key) => onMenu(key, asItem(row))" @click.stop />
        </template>
      </DataTable>
      <Pagination v-if="total > pageSize" v-model:page="page" v-model:page-size="pageSize" :total="total" @change="load" />
    </template>

    <PassportBanDialog
      v-model="banOpen"
      :user-id="banTarget?.user?.id || ''"
      :user-name="banTarget ? nameOf(banTarget) : ''"
      :server-id="server?.id || ''"
      :server-name="server?.name || ''"
      :current="banTarget?.ban"
      @done="load"
    />

    <FormDialog v-model="addOpen" :title="t('passportAdmin.serverUsers.addTitle', { server: server?.name || '' })" :width="520" :loading="adding" @confirm="add">
      <div class="pms__form">
        <p class="pms__sub">{{ t('passportAdmin.serverUsers.addHint') }}</p>
        <PassportUserPicker v-model="addUsers" />
      </div>
    </FormDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { addPassportUserGame, listPassportServerUsers, removePassportUserGame, searchPassportServers, unbanPassportUserGame } from '@/api/passportAdmin'
import ServerIcon from '@/components/game/ServerIcon.vue'
import type { ActionMenuItem } from '@/components/ui/ActionMenu.vue'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import type { GameServerBrief } from '@/types/v1/game_common'
import type { PassportAdminUser, PassportServerUser } from '@/types/v1/passport_admin'
import { Dialog } from '@/utils/dialog'
import GameServerPicker from '@/views/game/components/GameServerPicker.vue'
import { gmPlayerPath } from '@/views/game/gm/links'
import PassportAvatar from './PassportAvatar.vue'
import PassportBanDialog from './PassportBanDialog.vue'
import PassportUserPicker from './PassportUserPicker.vue'
import { passportUserPath } from '../links'
import { notifyError, usePassportTime, withCount } from '../shared'
import { usePassportGameState, usePassportStatus } from '../status'

const props = defineProps<{ serverId: string }>()
const emit = defineEmits<{ server: [id: string] }>()

const { t } = useI18n()
const router = useRouter()
const menuStore = useMenuStore()
const { ago, date } = usePassportTime()
const stateOf = usePassportGameState()
const userStatus = usePassportStatus()

const STATES = ['', 'ok', 'banned', 'no_access'] as const
type StateKey = (typeof STATES)[number]

const server = ref<GameServerBrief>()
const keyword = ref('')
const state = ref<StateKey>('')
const page = ref(1)
const pageSize = ref(20)
const items = ref<PassportServerUser[]>([])
const total = ref(0)
const counts = ref<Record<string, number>>({})
const loading = ref(false)
let seq = 0

const filtered = computed(() => !!state.value || !!keyword.value.trim())
// 公开的游戏没有「没加入」
const stateOptions = computed(() =>
  STATES.filter((s) => s !== 'no_access' || server.value?.passportAccess === 'invite').map((s) => ({
    value: s,
    label: withCount(t(`passportAdmin.serverUsers.state.${s || 'all'}`), counts.value[s || 'all']),
  })),
)

const searchServers = async (q: string) => (await searchPassportServers({ q, limit: 20 })).data

const columns = computed<DataTableColumn[]>(() => [
  { key: 'user', title: t('passportAdmin.serverUsers.cols.user'), minWidth: 220 },
  { key: 'state', title: t('passportAdmin.serverUsers.cols.state'), minWidth: 200 },
  { key: 'joined', title: t('passportAdmin.serverUsers.cols.joined'), minWidth: 180 },
  { key: 'account', title: t('passportAdmin.serverUsers.cols.account'), minWidth: 180 },
  { key: 'launched', title: t('passportAdmin.serverUsers.cols.launched'), width: 130 },
  { key: 'actions', title: '', width: 60 },
])

const asItem = (row: Record<string, unknown>) => row as unknown as PassportServerUser
const nameOf = (m: PassportServerUser) => m.user?.name || m.user?.username || ''

const joinLine = (m: PassportServerUser) => {
  if (server.value?.passportAccess !== 'invite') return t('passportAdmin.games.public')
  if (!m.joinedAt) return t('passportAdmin.games.notJoined')
  return m.inviteCode
    ? t('passportAdmin.games.joinedByCode', { code: m.inviteCode, date: date(m.joinedAt) })
    : t('passportAdmin.games.joinedByAdmin', { date: date(m.joinedAt) })
}

const accountLine = (m: PassportServerUser) => {
  const a = m.account
  if (!a) return t('passportAdmin.serverUsers.noAccount')
  return [a.nickname || t('passportAdmin.games.noName'), a.level ? `Lv ${a.level}` : '', a.displayId ? `ID ${a.displayId}` : ''].filter(Boolean).join(' · ')
}

const load = async () => {
  const sid = props.serverId
  if (!sid) return
  const my = ++seq
  loading.value = true
  try {
    const res = await listPassportServerUsers({ serverId: sid, q: keyword.value.trim(), state: state.value, page: page.value, pageSize: pageSize.value })
    if (my !== seq) return
    items.value = res.data.items || []
    total.value = res.data.total || 0
    counts.value = res.data.counts || {}
  } catch (e) {
    if (my === seq) notifyError(e)
  } finally {
    if (my === seq) loading.value = false
  }
}
const reload = () => {
  page.value = 1
  void load()
}

// 地址上的服务器（?server=）：按 id 搜出它的摘要（要知道它是不是仅邀请）
watch(
  () => props.serverId,
  async (sid) => {
    items.value = []
    total.value = 0
    counts.value = {}
    state.value = ''
    if (!sid) {
      server.value = undefined
      return
    }
    if (server.value?.id !== sid) {
      try {
        // 服务器搜索也按 id 精确匹配
        server.value = (await searchServers(sid)).items.find((s) => s.id === sid)
      } catch (e) {
        notifyError(e)
      }
    }
    reload()
  },
  { immediate: true },
)

const onServer = (s: GameServerBrief | undefined) => {
  server.value = s
  emit('server', s?.id || '')
}

const openUser = (m: PassportServerUser) => {
  if (m.user?.id) void router.push(passportUserPath(m.user.id))
}

const menuOf = (m: PassportServerUser): ActionMenuItem[] => {
  const invite = server.value?.passportAccess === 'invite'
  const banned = !!m.ban?.active
  return [
    { key: 'user', label: t('passportAdmin.serverUsers.toUser'), icon: 'i-lucide-id-card' },
    { key: 'gm', label: t('passportAdmin.games.toGm'), icon: 'i-lucide-sparkles', hidden: !m.account?.playerId },
    { key: 'ban', label: banned ? t('passportAdmin.ban.edit') : t('passportAdmin.ban.action'), icon: 'i-lucide-ban', danger: !banned },
    { key: 'unban', label: t('passportAdmin.ban.unban'), icon: 'i-lucide-circle-check', hidden: !banned },
    { key: 'join', label: t('passportAdmin.serverUsers.join'), icon: 'i-lucide-user-plus', hidden: !invite || !!m.joinedAt },
    { key: 'remove', label: t('passportAdmin.games.remove'), icon: 'i-lucide-log-out', danger: true, hidden: !invite || !m.joinedAt },
  ].filter((it) => !it.hidden)
}

const onMenu = (key: string, m: PassportServerUser) => {
  const s = server.value
  const user = m.user
  if (!s || !user) return
  if (key === 'user') openUser(m)
  else if (key === 'gm' && m.account?.playerId) void router.push(gmPlayerPath(s.game, s.id, m.account.playerId))
  else if (key === 'ban') {
    banTarget.value = m
    banOpen.value = true
  } else if (key === 'unban') confirmUnban(s, user)
  else if (key === 'join') void join(s, user)
  else if (key === 'remove') confirmRemove(s, user)
}

// 封禁 / 修改封禁
const banOpen = ref(false)
const banTarget = ref<PassportServerUser>()

const confirmUnban = (s: GameServerBrief, user: PassportAdminUser) =>
  Dialog.confirm({
    title: t('passportAdmin.ban.unban'),
    content: t('passportAdmin.ban.unbanConfirm', { name: user.name || user.username, server: s.name }),
    confirmText: t('passportAdmin.ban.unban'),
    cancelText: t('passportAdmin.common.cancel'),
    onConfirm: async () => {
      try {
        await unbanPassportUserGame(user.id, s.id)
        feedback.success(t('passportAdmin.ban.unbanned', { name: user.name || user.username }))
        void load()
      } catch (e) {
        notifyError(e)
      }
    },
  })

const join = async (s: GameServerBrief, user: PassportAdminUser) => {
  try {
    await addPassportUserGame(user.id, s.id)
    feedback.success(t('passportAdmin.serverUsers.added', { n: 1 }))
    void load()
  } catch (e) {
    notifyError(e)
  }
}

const confirmRemove = (s: GameServerBrief, user: PassportAdminUser) =>
  Dialog.confirm({
    title: t('passportAdmin.games.remove'),
    content: t('passportAdmin.games.removeConfirm', { name: user.name || user.username, server: s.name }),
    confirmText: t('passportAdmin.games.remove'),
    cancelText: t('passportAdmin.common.cancel'),
    onConfirm: async () => {
      try {
        await removePassportUserGame(user.id, s.id)
        feedback.success(t('passportAdmin.games.removedUser', { name: user.name || user.username }))
        void load()
      } catch (e) {
        notifyError(e)
      }
    },
  })

// 加人（仅邀请）：选一个或多个通行证账号，逐个加入（已经在里面的跳过）
const addOpen = ref(false)
const adding = ref(false)
const addUsers = ref<PassportAdminUser[]>([])
const openAdd = () => {
  addUsers.value = []
  addOpen.value = true
}
const add = async () => {
  const s = server.value
  if (!s || !addUsers.value.length) {
    feedback.warning(t('passportAdmin.serverUsers.pickUser'))
    return
  }
  adding.value = true
  let done = 0
  try {
    for (const u of addUsers.value) {
      try {
        await addPassportUserGame(u.id, s.id)
        done++
      } catch (e) {
        notifyError(e)
      }
    }
    if (done) feedback.success(t('passportAdmin.serverUsers.added', { n: done }))
    addOpen.value = false
    reload()
  } finally {
    adding.value = false
  }
}
</script>

<style scoped>
.pms {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.pms__server {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  max-width: 320px;
  min-height: 36px;
  padding: 0 12px;
  border-radius: 999px;
  border: 1px solid var(--el-border-color-light);
  background: var(--el-bg-color);
  color: var(--el-text-color-regular);
  font: inherit;
  font-size: 0.8125rem;
  cursor: pointer;
}
.pms__server.is-on {
  border-color: var(--m-p);
  color: var(--m-pInk);
}
.pms__server-icon {
  flex: none;
  width: 16px;
  height: 16px;
}
.pms__server-text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pms__state {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
}
.pms__user {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.pms__user-text {
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.pms__name {
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pms__sub {
  font-size: 0.75rem;
  color: var(--el-text-color-secondary);
}
.pms__form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
</style>
