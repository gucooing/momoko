<!-- 邀请标签：多人邀请与指定人邀请（每个邀请对应一台服务器）；复制链接或邀请码、重发邮件、作废、查看谁接受了它。 -->
<template>
  <div class="piv">
    <section class="piv__card">
      <ListToolbar
        v-model:keyword="keyword"
        :placeholder="t('passportAdmin.invites.search')"
        class="piv__toolbar"
        @search="onFilter"
      >
        <GameServerPicker :model-value="serverId || undefined" :selected="server" :search="searchServers" allow-all @select="onServer">
          <template #trigger="{ open, current }">
            <button type="button" class="piv__server" :class="{ 'is-on': !!serverId }" :aria-expanded="open">
              <component :is="menuStore.iconComponents['HOutline:ServerStackIcon']" class="piv__server-icon" />
              <span class="piv__server-text">{{ current?.name ? t('passportAdmin.invites.server', { name: current.name }) : t('passportAdmin.invites.serverAll') }}</span>
              <component :is="menuStore.iconComponents['HOutline:ChevronUpDownIcon']" class="piv__server-icon" />
            </button>
          </template>
        </GameServerPicker>
        <AppSelect v-model="kind" :options="kindOptions" fit :aria-label="t('passportAdmin.invites.kindLabel')" @update:model-value="onFilter" />
        <AppSelect v-model="state" :options="stateOptions" fit :aria-label="t('passportAdmin.invites.stateLabel')" @update:model-value="onFilter" />
        <UButton icon="i-lucide-plus" @click="emit('update:createOpen', true)">{{ t('passportAdmin.actions.invite') }}</UButton>
      </ListToolbar>

      <div v-if="!isMobile && items.length" class="piv__row piv__row--head" aria-hidden="true">
        <span>{{ t('passportAdmin.invites.table.code') }}</span>
        <span>{{ t('passportAdmin.invites.table.server') }}</span>
        <span>{{ t('passportAdmin.invites.table.target') }}</span>
        <span>{{ t('passportAdmin.invites.table.expires') }}</span>
        <span />
      </div>

      <div v-if="loading && !items.length" class="piv__loading">{{ t('passportAdmin.common.loading') }}</div>
      <EmptyState
        v-else-if="!items.length"
        icon="HOutline:TicketIcon"
        :title="filtered ? t('passportAdmin.invites.emptyFiltered') : t('passportAdmin.invites.empty')"
        :description="filtered ? '' : t('passportAdmin.invites.emptyDesc')"
      />
      <div v-else class="piv__rows" :class="{ 'is-loading': loading }">
        <div v-for="inv in items" :key="inv.id" class="piv__row" :class="{ 'is-card': isMobile }">
          <span class="piv__code-cell">
            <span class="piv__code-line">
              <span class="m-mono piv__code">{{ inv.code }}</span>
              <StatusPill :variant="inviteVariant(inv.state)" :label="t(`passportAdmin.invite.states.${inv.state}`)" />
            </span>
            <span class="piv__sub">{{ t(`passportAdmin.invite.kinds.${inv.kind}`) }}<template v-if="inv.note"> · {{ inv.note }}</template></span>
          </span>
          <span class="piv__cell">{{ inv.server?.name || t('game.unnamed') }}</span>
          <span class="piv__cell">
            <span>{{ targetText(inv) }}</span>
            <span class="piv__sub">{{ usesText(inv) }}<template v-if="inv.emailedAt"> · {{ t('passportAdmin.invite.emailed', { time: ago(inv.emailedAt) }) }}</template></span>
          </span>
          <span class="piv__cell">
            <span>{{ inv.expiresAt ? dateTime(inv.expiresAt) : t('passportAdmin.invite.noExpire') }}</span>
            <span class="piv__sub">{{ t('passportAdmin.invite.by', { name: inv.createdByName || '—' }) }}</span>
          </span>
          <span class="piv__ops">
            <AppIconButton icon="HOutline:LinkIcon" :label="t('passportAdmin.invites.copyLink')" :box="30" :size="16" @click="copyLink(inv)" />
            <ActionMenu :items="actions(inv)" :label="t('passportAdmin.common.more')" @select="(k) => onAction(k, inv)" />
          </span>
        </div>
      </div>

      <Pagination v-if="total > pageSize" v-model:page="page" v-model:page-size="pageSize" :total="total" class="piv__pager" @change="load" />
    </section>

    <InviteDetailDialog v-model="detailOpen" :invite-id="detailId" :passport-url="settings?.passportUrl" />
    <InviteCreateDialog
      :model-value="createOpen"
      :server="server"
      :settings="settings"
      @update:model-value="emit('update:createOpen', $event)"
      @created="onCreated"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import GameServerPicker from '@/views/game/components/GameServerPicker.vue'
import { listPassportInvites, revokePassportInvite, searchPassportServers, sendPassportInvite } from '@/api/passportAdmin'
import type { ActionMenuItem } from '@/components/ui/ActionMenu.vue'
import type { GameServerBrief } from '@/types/v1/game_common'
import type { GetPassportSettingsResponse, PassportInvite } from '@/types/v1/passport_admin'
import { feedback } from '@/utils/feedback'
import { Dialog } from '@/utils/dialog'
import InviteDetailDialog from './InviteDetailDialog.vue'
import InviteCreateDialog from './InviteCreateDialog.vue'
import { copyText, inviteVariant, notifyError, usePassportTime } from '../shared'
import { passportInviteLink } from '../links'

const props = defineProps<{ serverId: string; createOpen: boolean; settings?: GetPassportSettingsResponse }>()
const emit = defineEmits<{ 'update:createOpen': [value: boolean]; server: [id: string] }>()

const KINDS = ['all', 'open', 'personal'] as const
type KindKey = (typeof KINDS)[number]
const STATES = ['', 'active', 'used_up', 'expired', 'revoked'] as const

const { t } = useI18n()
const menuStore = useMenuStore()
const isMobile = computed(() => menuStore.isMobile)
const { ago, dateTime } = usePassportTime()

const kind = ref<KindKey>('all')
const state = ref<string>('')
const keyword = ref('')
const server = ref<GameServerBrief>()
const page = ref(1)
const pageSize = ref(20)
const items = ref<PassportInvite[]>([])
const total = ref(0)
const loading = ref(false)
const detailOpen = ref(false)
const detailId = ref('')
let seq = 0

const filtered = computed(() => kind.value !== 'all' || !!state.value || !!keyword.value.trim() || !!props.serverId)
const kindOptions = computed(() => KINDS.map((k) => ({ value: k, label: t(`passportAdmin.invites.kinds.${k}`) })))
const stateOptions = computed(() => STATES.map((s) => ({ value: s, label: s ? t(`passportAdmin.invite.states.${s}`) : t('passportAdmin.invites.stateAll') })))

const searchServers = async (q: string) => (await searchPassportServers({ q, limit: 20 })).data

const load = async () => {
  const id = ++seq
  loading.value = true
  try {
    const res = await listPassportInvites({
      serverId: props.serverId,
      kind: kind.value === 'all' ? '' : kind.value,
      state: state.value,
      q: keyword.value.trim(),
      page: page.value,
      pageSize: pageSize.value,
    })
    if (id !== seq) return
    items.value = res.data.items || []
    total.value = res.data.total || 0
    if (props.serverId && !server.value) server.value = items.value.find((i) => i.server?.id === props.serverId)?.server
  } catch (e) {
    if (id === seq) notifyError(e)
  } finally {
    if (id === seq) loading.value = false
  }
}

const onFilter = () => {
  page.value = 1
  void load()
}

const onServer = (s: GameServerBrief | undefined) => {
  server.value = s
  emit('server', s?.id || '')
}

watch(
  () => props.serverId,
  (id) => {
    if (!id) server.value = undefined
    onFilter()
  },
  { immediate: true },
)

const targetText = (inv: PassportInvite) => {
  if (inv.kind === 'open') return t('passportAdmin.invite.anyone')
  if (inv.user) return t('passportAdmin.invite.forUser', { name: inv.user.name || inv.user.username })
  return inv.email ? t('passportAdmin.invite.forEmail', { email: inv.email }) : '—'
}

const usesText = (inv: PassportInvite) =>
  inv.maxUses > 0 ? t('passportAdmin.invite.uses', { used: inv.used, max: inv.maxUses }) : t('passportAdmin.invite.usesUnlimited', { used: inv.used })

const copy = async (text: string) => {
  if (await copyText(text)) feedback.success(t('passportAdmin.common.copied'))
  else feedback.error(t('passportAdmin.common.copyFailed'))
}

const copyLink = (inv: PassportInvite) => {
  const link = passportInviteLink(props.settings?.passportUrl, inv.code)
  if (!link) {
    feedback.warning(t('passportAdmin.invites.noUrl'))
    return
  }
  void copy(link)
}

const actions = (inv: PassportInvite): ActionMenuItem[] => [
  { key: 'detail', label: t('passportAdmin.invites.detail'), icon: 'i-lucide-list' },
  { key: 'code', label: t('passportAdmin.invites.copyCode'), icon: 'i-lucide-copy' },
  { key: 'send', label: t('passportAdmin.invites.send'), icon: 'i-lucide-send', hidden: inv.kind !== 'personal' || !inv.email || inv.state !== 'active' },
  { key: 'revoke', label: t('passportAdmin.invites.revoke'), icon: 'i-lucide-ban', danger: true, hidden: inv.state === 'revoked' },
]

const onAction = (key: string, inv: PassportInvite) => {
  switch (key) {
    case 'detail':
      detailId.value = inv.id
      detailOpen.value = true
      break
    case 'code':
      void copy(inv.code)
      break
    case 'send':
      void (async () => {
        try {
          await sendPassportInvite(inv.id)
          feedback.success(t('passportAdmin.invites.sent', { email: inv.email }))
          await load()
        } catch (e) {
          notifyError(e)
        }
      })()
      break
    case 'revoke':
      Dialog.confirm({
        title: t('passportAdmin.invites.revokeTitle'),
        content: t('passportAdmin.invites.revokeConfirm', { code: inv.code }),
        confirmText: t('passportAdmin.invites.revoke'),
        cancelText: t('passportAdmin.common.cancel'),
        onConfirm: async () => {
          try {
            await revokePassportInvite(inv.id)
            feedback.success(t('passportAdmin.invites.revoked'))
            await load()
          } catch (e) {
            notifyError(e)
          }
        },
      })
      break
  }
}

const onCreated = () => onFilter()
</script>

<style scoped>
.piv__card {
  display: flex;
  flex-direction: column;
  padding: 14px 0 10px;
  border-radius: var(--app-radius-lg);
  border: 1px solid var(--el-border-color-lighter);
  background: var(--el-bg-color);
}
.piv__toolbar {
  padding: 0 16px 12px;
}
.piv__server {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  max-width: 280px;
  min-height: 40px;
  padding: 0 14px;
  border-radius: 999px;
  border: 1.5px solid var(--el-border-color-light);
  background: var(--el-bg-color);
  color: var(--el-text-color-secondary);
  font: inherit;
  font-size: 0.8125rem;
  font-weight: 600;
  cursor: pointer;
}
.piv__server.is-on {
  border-color: var(--m-p);
  background: var(--m-pSoft);
  color: var(--m-pInk);
}
.piv__server-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.piv__server-icon {
  flex: none;
  width: 16px;
  height: 16px;
}
.piv__rows {
  display: flex;
  flex-direction: column;
  transition: opacity 0.15s;
}
.piv__rows.is-loading {
  opacity: 0.6;
}
.piv__row {
  display: grid;
  grid-template-columns: minmax(0, 1.3fr) minmax(0, 1fr) minmax(0, 1.3fr) minmax(0, 1fr) 76px;
  gap: 14px;
  align-items: center;
  min-height: 56px;
  padding: 8px 16px;
  border-top: 1px solid var(--el-border-color-lighter);
  font-size: 13px;
}
.piv__row--head {
  min-height: 36px;
  font-size: 12px;
  font-weight: 600;
  color: var(--el-text-color-secondary);
}
.piv__row.is-card {
  grid-template-columns: 1fr;
  gap: 6px;
  padding: 12px 16px;
}
.piv__code-cell,
.piv__cell {
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.piv__code-line {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.piv__code {
  font-size: 14px;
  font-weight: 600;
  letter-spacing: 0.04em;
}
.piv__sub {
  font-size: 12px;
  color: var(--el-text-color-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.piv__ops {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 2px;
}
.piv__loading {
  padding: 30px 16px;
  text-align: center;
  color: var(--el-text-color-secondary);
}
.piv__pager {
  padding: 12px 16px 2px;
}
</style>
