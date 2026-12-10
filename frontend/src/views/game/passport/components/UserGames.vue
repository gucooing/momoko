<!-- 账号详情 · 能玩的服务器：加入过（接受邀请或管理员添加）或用过的服务器，他在每台上的状态（能玩、封禁中、没加入）、游戏里的号。
     可以把他加进一台仅邀请的服务器（不用邀请码）或移出；可以封禁、修改封禁、解封（封禁记在他在这台服务器上的记录里，
     与 GM 玩家页的封禁是同一份）。移出、封禁后打不开这台服务器，正在玩的被踢下线，游戏里的号和数据保留。 -->
<template>
  <div class="pug">
    <header class="pug__head">
      <h2 class="pug__title">{{ t('passportAdmin.games.title') }} <span class="pug__count m-num">{{ items.length }}</span></h2>
      <UButton size="sm" color="neutral" variant="soft" icon="i-lucide-plus" @click="openAdd">{{ t('passportAdmin.games.add') }}</UButton>
    </header>
    <p v-if="loaded && !items.length" class="pug__hint">{{ t('passportAdmin.games.empty') }}</p>
    <div v-for="g in items" :key="g.server?.id" class="pug__row">
      <ServerIcon :src="g.server?.appIcon" :size="36" />
      <span class="pug__main">
        <span class="pug__line">
          <span class="pug__name">{{ g.server?.name || t('game.unnamed') }}</span>
          <StatusPill :variant="stateOf(g.state, g.ban).variant" :label="stateOf(g.state, g.ban).label" />
        </span>
        <span class="pug__hint">{{ joinLine(g) }}</span>
        <span v-if="g.ban?.active" class="pug__hint">{{ banLine(g.ban) }}</span>
        <span v-if="g.account" class="pug__hint">{{ accountLine(g) }}</span>
      </span>
      <ActionMenu v-if="menuOf(g).length" :items="menuOf(g)" :label="t('passportAdmin.common.more')" @select="(key) => onMenu(key, g)" />
    </div>

    <PassportBanDialog
      v-model="banOpen"
      :user-id="userId"
      :user-name="name"
      :server-id="banTarget?.server?.id || ''"
      :server-name="banTarget?.server?.name || ''"
      :current="banTarget?.ban"
      @done="load"
    />

    <FormDialog v-model="addOpen" :title="t('passportAdmin.games.addTitle', { name })" :width="460" :loading="adding" @confirm="add">
      <div class="pug__form">
        <p class="pug__hint">{{ t('passportAdmin.games.addHint') }}</p>
        <GameServerPicker v-model="pickedId" :selected="picked" :search="searchServers" :placeholder="t('passportAdmin.games.pickServer')" @select="picked = $event" />
      </div>
    </FormDialog>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { addPassportUserGame, listPassportUserGames, removePassportUserGame, searchPassportServers, unbanPassportUserGame } from '@/api/passportAdmin'
import ServerIcon from '@/components/game/ServerIcon.vue'
import type { ActionMenuItem } from '@/components/ui/ActionMenu.vue'
import type { GameServerBrief } from '@/types/v1/game_common'
import type { PassportGameBan, PassportUserGame } from '@/types/v1/passport_admin'
import { Dialog } from '@/utils/dialog'
import GameServerPicker from '@/views/game/components/GameServerPicker.vue'
import { gmPlayerPath } from '@/views/game/gm/links'
import { passportGamePath } from '../links'
import { notifyError, usePassportTime } from '../shared'
import { usePassportGameState } from '../status'
import PassportBanDialog from './PassportBanDialog.vue'

const props = defineProps<{ userId: string; name: string }>()

const { t } = useI18n()
const router = useRouter()
const { ago, date } = usePassportTime()
const stateOf = usePassportGameState()
const items = ref<PassportUserGame[]>([])
const loaded = ref(false)

const load = async () => {
  try {
    items.value = (await listPassportUserGames(props.userId)).data.items || []
  } catch (e) {
    notifyError(e)
  } finally {
    loaded.value = true
  }
}
onMounted(load)

const joinLine = (g: PassportUserGame) => {
  const parts: string[] = []
  if (g.serverAccess === 'public') parts.push(t('passportAdmin.games.public'))
  else if (g.joinedAt) {
    parts.push(
      g.inviteCode
        ? t('passportAdmin.games.joinedByCode', { code: g.inviteCode, date: date(g.joinedAt) })
        : t('passportAdmin.games.joinedByAdmin', { date: date(g.joinedAt) }),
    )
  } else parts.push(t('passportAdmin.games.notJoined'))
  parts.push(g.lastLaunchAt ? t('passportAdmin.games.launched', { time: ago(g.lastLaunchAt) }) : t('passportAdmin.games.neverLaunched'))
  return parts.join(' · ')
}

const accountLine = (g: PassportUserGame) => {
  const a = g.account
  if (!a) return ''
  return [a.nickname || t('passportAdmin.games.noName'), a.level ? `Lv ${a.level}` : '', a.displayId ? `ID ${a.displayId}` : ''].filter(Boolean).join(' · ')
}

const banLine = (b: PassportGameBan) =>
  [b.reason ? t('passportAdmin.ban.reasonLine', { reason: b.reason }) : '', b.operator ? t('passportAdmin.ban.byLine', { name: b.operator, date: date(b.bannedAt) }) : '']
    .filter(Boolean)
    .join(' · ')

// 每台服务器一个「⋯」菜单：去 GM 看他的号、看这台服务器的用户、封禁 / 修改封禁 / 解封、把他移出（只有仅邀请且加入了的才能移出）
const menuOf = (g: PassportUserGame): ActionMenuItem[] => {
  const s = g.server
  if (!s?.id || !g.state) return []
  const banned = !!g.ban?.active
  return [
    { key: 'gm', label: t('passportAdmin.games.toGm'), icon: 'i-lucide-sparkles', hidden: !g.account?.playerId },
    { key: 'users', label: t('passportAdmin.games.toUsers'), icon: 'i-lucide-users' },
    { key: 'ban', label: banned ? t('passportAdmin.ban.edit') : t('passportAdmin.ban.action'), icon: 'i-lucide-ban', danger: !banned },
    { key: 'unban', label: t('passportAdmin.ban.unban'), icon: 'i-lucide-circle-check', hidden: !banned },
    { key: 'remove', label: t('passportAdmin.games.remove'), icon: 'i-lucide-log-out', danger: true, hidden: g.serverAccess !== 'invite' || !g.joinedAt },
  ].filter((it) => !it.hidden)
}

const onMenu = (key: string, g: PassportUserGame) => {
  const s = g.server
  if (!s) return
  if (key === 'gm' && g.account?.playerId) void router.push(gmPlayerPath(s.game, s.id, g.account.playerId))
  else if (key === 'users') void router.push(passportGamePath(s.id))
  else if (key === 'ban') openBan(g)
  else if (key === 'unban') confirmUnban(s)
  else if (key === 'remove') confirmRemove(s)
}

// 封禁 / 修改封禁
const banOpen = ref(false)
const banTarget = ref<PassportUserGame>()
const openBan = (g: PassportUserGame) => {
  banTarget.value = g
  banOpen.value = true
}

const confirmUnban = (s: GameServerBrief) =>
  Dialog.confirm({
    title: t('passportAdmin.ban.unban'),
    content: t('passportAdmin.ban.unbanConfirm', { name: props.name, server: s.name }),
    confirmText: t('passportAdmin.ban.unban'),
    cancelText: t('passportAdmin.common.cancel'),
    onConfirm: async () => {
      try {
        await unbanPassportUserGame(props.userId, s.id)
        feedback.success(t('passportAdmin.ban.unbanned', { name: props.name }))
        void load()
      } catch (e) {
        notifyError(e)
      }
    },
  })

const confirmRemove = (s: GameServerBrief) =>
  Dialog.confirm({
    title: t('passportAdmin.games.remove'),
    content: t('passportAdmin.games.removeConfirm', { name: props.name, server: s.name }),
    confirmText: t('passportAdmin.games.remove'),
    cancelText: t('passportAdmin.common.cancel'),
    onConfirm: async () => {
      try {
        await removePassportUserGame(props.userId, s.id)
        feedback.success(t('passportAdmin.games.removed', { server: s.name }))
        void load()
      } catch (e) {
        notifyError(e)
      }
    },
  })

// 加进一台仅邀请的服务器
const addOpen = ref(false)
const adding = ref(false)
const pickedId = ref<string>()
const picked = ref<GameServerBrief>()
const searchServers = async (q: string) => (await searchPassportServers({ q, limit: 20 })).data

const openAdd = () => {
  pickedId.value = undefined
  picked.value = undefined
  addOpen.value = true
}
const add = async () => {
  const s = picked.value
  if (!s) {
    feedback.warning(t('passportAdmin.games.pickServer'))
    return
  }
  adding.value = true
  try {
    await addPassportUserGame(props.userId, s.id)
    feedback.success(t('passportAdmin.games.added', { server: s.name }))
    addOpen.value = false
    void load()
  } catch (e) {
    notifyError(e)
  } finally {
    adding.value = false
  }
}
</script>

<style scoped>
.pug {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.pug__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.pug__title {
  margin: 0;
  font-size: 0.9375rem;
  font-weight: 700;
}
.pug__count {
  margin-left: 4px;
  color: var(--el-text-color-secondary);
  font-weight: 600;
}
.pug__row {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 12px;
  border-radius: var(--app-radius);
  border: 1px solid var(--el-border-color-lighter);
}
.pug__main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.pug__line {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.pug__name {
  min-width: 0;
  font-size: 0.875rem;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pug__hint {
  margin: 0;
  font-size: 0.75rem;
  color: var(--el-text-color-secondary);
  overflow-wrap: anywhere;
}
.pug__form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
</style>
