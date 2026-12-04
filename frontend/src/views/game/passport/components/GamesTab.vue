<!-- 游戏标签：选一个游戏（一台游戏服务器，?server=），管理谁能玩它。公开的游戏所有通行证用户都能玩，只给出说明；
     仅邀请的游戏列出加入了的人（接受邀请或管理员添加），可以添加（不用邀请码）、移出（之后打不开，正在玩的被踢下线，
     游戏里的号和数据保留）。加人、移出与账号详情页的「能玩的游戏」是同一个接口。 -->
<template>
  <div class="pms">
    <ListToolbar v-model:keyword="keyword" :placeholder="t('passportAdmin.members.search')" @search="reload">
      <GameServerPicker :model-value="serverId || undefined" :selected="server" :search="searchServers" @select="onServer">
        <template #trigger="{ open, current }">
          <button type="button" class="pms__server" :class="{ 'is-on': !!serverId }" :aria-expanded="open">
            <ServerIcon v-if="current" :src="current.appIcon" :size="22" />
            <component :is="menuStore.iconComponents['HOutline:ServerStackIcon']" v-else class="pms__server-icon" />
            <span class="pms__server-text">{{ current?.name || t('passportAdmin.members.pickServer') }}</span>
            <component :is="menuStore.iconComponents['HOutline:ChevronUpDownIcon']" class="pms__server-icon" />
          </button>
        </template>
      </GameServerPicker>
      <UButton v-if="server?.passportAccess === 'invite'" icon="i-lucide-user-plus" @click="openAdd">{{ t('passportAdmin.members.add') }}</UButton>
    </ListToolbar>

    <EmptyState v-if="!serverId" icon="HOutline:ServerStackIcon" :title="t('passportAdmin.members.noServer')" :description="t('passportAdmin.members.noServerDesc')" />
    <EmptyState
      v-else-if="server && server.passportAccess !== 'invite'"
      icon="HOutline:GlobeAltIcon"
      :title="t('passportAdmin.members.publicTitle')"
      :description="t('passportAdmin.members.publicDesc')"
    />
    <template v-else>
      <DataTable
        :columns="columns"
        :rows="(items as unknown as Record<string, unknown>[])"
        :loading="loading"
        :empty-text="keyword.trim() ? t('passportAdmin.members.emptyFiltered') : t('passportAdmin.members.empty')"
        @row-click="(row) => openUser(asMember(row))"
      >
        <template #cell-user="{ row }">
          <div class="pms__user">
            <PassportAvatar
              :avatar="asMember(row).user?.avatar || ''"
              :avatar-asset="asMember(row).user?.avatarAsset || ''"
              :name="nameOf(asMember(row))"
              :size="30"
            />
            <span class="pms__user-text">
              <span class="pms__name">{{ nameOf(asMember(row)) }}</span>
              <span class="pms__sub m-mono">{{ asMember(row).user?.username || t('passportAdmin.members.deleted') }}</span>
            </span>
          </div>
        </template>
        <template #cell-joined="{ row }">
          <span class="pms__sub">{{ joinLine(asMember(row)) }}</span>
        </template>
        <template #cell-account="{ row }">
          <span class="pms__sub">{{ accountLine(asMember(row)) }}</span>
        </template>
        <template #cell-launched="{ row }">
          <span class="pms__sub tnum">{{ asMember(row).lastLaunchAt ? ago(asMember(row).lastLaunchAt) : t('passportAdmin.games.neverLaunched') }}</span>
        </template>
        <template #cell-actions="{ row }">
          <ActionMenu :items="menuOf(asMember(row))" :label="t('passportAdmin.common.more')" @select="(key) => onMenu(key, asMember(row))" @click.stop />
        </template>
      </DataTable>
      <Pagination v-if="total > pageSize" v-model:page="page" v-model:page-size="pageSize" :total="total" @change="load" />
    </template>

    <FormDialog v-model="addOpen" :title="t('passportAdmin.members.addTitle', { server: server?.name || '' })" :width="520" :loading="adding" @confirm="add">
      <div class="pms__form">
        <p class="pms__sub">{{ t('passportAdmin.members.addHint') }}</p>
        <PassportUserPicker v-model="addUsers" />
      </div>
    </FormDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { addPassportUserGame, listPassportServerMembers, removePassportUserGame, searchPassportServers } from '@/api/passportAdmin'
import ServerIcon from '@/components/game/ServerIcon.vue'
import type { ActionMenuItem } from '@/components/ui/ActionMenu.vue'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import type { GameServerBrief } from '@/types/v1/game_common'
import type { PassportAdminUser, PassportServerMember } from '@/types/v1/passport_admin'
import { Dialog } from '@/utils/dialog'
import GameServerPicker from '@/views/game/components/GameServerPicker.vue'
import { gmPlayerPath } from '@/views/game/gm/links'
import PassportAvatar from './PassportAvatar.vue'
import PassportUserPicker from './PassportUserPicker.vue'
import { passportUserPath } from '../links'
import { notifyError, usePassportTime } from '../shared'

const props = defineProps<{ serverId: string }>()
const emit = defineEmits<{ server: [id: string] }>()

const { t } = useI18n()
const router = useRouter()
const menuStore = useMenuStore()
const { ago, date } = usePassportTime()

const server = ref<GameServerBrief>()
const keyword = ref('')
const page = ref(1)
const pageSize = ref(20)
const items = ref<PassportServerMember[]>([])
const total = ref(0)
const loading = ref(false)
let seq = 0

const searchServers = async (q: string) => (await searchPassportServers({ q, limit: 20 })).data

const columns = computed<DataTableColumn[]>(() => [
  { key: 'user', title: t('passportAdmin.members.cols.user'), minWidth: 220 },
  { key: 'joined', title: t('passportAdmin.members.cols.joined'), minWidth: 200 },
  { key: 'account', title: t('passportAdmin.members.cols.account'), minWidth: 180 },
  { key: 'launched', title: t('passportAdmin.members.cols.launched'), width: 130 },
  { key: 'actions', title: '', width: 60 },
])

const asMember = (row: Record<string, unknown>) => row as unknown as PassportServerMember
const nameOf = (m: PassportServerMember) => m.user?.name || m.user?.username || t('passportAdmin.members.deleted')

const joinLine = (m: PassportServerMember) =>
  m.inviteCode
    ? t('passportAdmin.games.joinedByCode', { code: m.inviteCode, date: date(m.joinedAt) })
    : t('passportAdmin.games.joinedByAdmin', { date: date(m.joinedAt) })

const accountLine = (m: PassportServerMember) => {
  const a = m.account
  if (!a) return t('passportAdmin.members.noAccount')
  return [a.nickname || t('passportAdmin.games.noName'), a.level ? `Lv ${a.level}` : '', a.displayId ? `ID ${a.displayId}` : ''].filter(Boolean).join(' · ')
}

const load = async () => {
  const sid = props.serverId
  if (!sid || server.value?.passportAccess !== 'invite') return
  const my = ++seq
  loading.value = true
  try {
    const res = await listPassportServerMembers({ serverId: sid, q: keyword.value.trim(), page: page.value, pageSize: pageSize.value })
    if (my !== seq) return
    items.value = res.data.items || []
    total.value = res.data.total || 0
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

const openUser = (m: PassportServerMember) => {
  if (m.user?.id) void router.push(passportUserPath(m.user.id))
}

const menuOf = (m: PassportServerMember): ActionMenuItem[] =>
  [
    { key: 'user', label: t('passportAdmin.members.toUser'), icon: 'i-lucide-id-card', hidden: !m.user?.id },
    { key: 'gm', label: t('passportAdmin.games.toGm'), icon: 'i-lucide-sparkles', hidden: !m.account?.playerId },
    { key: 'remove', label: t('passportAdmin.games.remove'), icon: 'i-lucide-log-out', danger: true, hidden: !m.user?.id },
  ].filter((it) => !it.hidden)

const onMenu = (key: string, m: PassportServerMember) => {
  const s = server.value
  if (key === 'user') openUser(m)
  else if (key === 'gm' && s && m.account?.playerId) void router.push(gmPlayerPath(s.game, s.id, m.account.playerId))
  else if (key === 'remove' && s && m.user) {
    const user = m.user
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
  }
}

// 添加：选一个或多个通行证账号，逐个加入（已经在里面的跳过）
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
    feedback.warning(t('passportAdmin.members.pickUser'))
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
    if (done) feedback.success(t('passportAdmin.members.added', { n: done }))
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
