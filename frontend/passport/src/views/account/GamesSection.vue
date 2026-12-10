<!-- 游戏：我玩过的、现在还能用的服务器，以及我在游戏里的号（游戏给出）；进入游戏空间。
     通行证与游戏之间只有使用权限：游戏里的号由游戏管，不能再用时号和数据都保留。 -->
<template>
  <section class="pp-card pp-section">
    <div class="pp-section__head">
      <h1 class="pp-section__title">{{ t('account.games.title') }}</h1>
      <PButton size="sm" variant="primary" :icon="TicketIcon" @click="ui.openInvite()">{{ t('home.games.enterCode') }}</PButton>
    </div>
    <p class="pp-section__desc">{{ t('account.games.desc') }}</p>
    <p v-if="error" class="pp-error">{{ error }}</p>
    <PEmpty v-else-if="loaded && !items.length" compact :icon="PuzzlePieceIcon" :title="t('account.games.empty')" />
    <div v-for="x in items" :key="x.server?.id" class="pp-frow pp-frow--icon">
      <ServerIcon :src="x.server?.appIcon" :size="34" />
      <span class="body">
        <span class="name">
          {{ serverLabel(x.server) }}
          <span v-if="x.access === 'invite'" class="pp-tag pp-tag--p">{{ t('home.games.invited') }}</span>
        </span>
        <span class="pp-hint">{{ x.ban ? banText(x.ban) : line(x) }}</span>
      </span>
      <div class="pp-frow__actions">
        <span v-if="x.ban" class="pp-tag">{{ t('game.ban.banned') }}</span>
        <PButton v-else size="sm" variant="soft" :to="`/games/${x.server?.id}`">{{ t('common.enter') }}</PButton>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { PuzzlePieceIcon, TicketIcon } from '@heroicons/vue/24/outline'
import ServerIcon from '@/components/game/ServerIcon.vue'
import PButton from '@passport/components/PButton.vue'
import PEmpty from '@passport/components/PEmpty.vue'
import * as api from '@passport/api/passport'
import { errorText, fmtDate } from '@passport/utils/format'
import { serverLabel } from '@passport/utils/messages'
import { banText } from '@passport/utils/ban'
import { useUiStore } from '@passport/stores/ui'
import type { PassportGame } from '@/types/v1/passport'

const { t } = useI18n()
const ui = useUiStore()

const items = ref<PassportGame[]>([])
const loaded = ref(false)
const error = ref('')

const line = (x: PassportGame) => {
  const a = x.account
  const who = a ? [a.nickname || a.account, a.displayId ? `ID ${a.displayId}` : ''].filter(Boolean).join(' · ') : t('home.games.noAccount')
  return x.lastLaunchAt ? `${who} · ${t('account.games.lastLaunch', { date: fmtDate(x.lastLaunchAt) })}` : who
}

const load = async () => {
  try {
    items.value = (await api.listGames({ played: true, page: 1, pageSize: 100 })).items || []
    error.value = ''
  } catch (e) {
    error.value = errorText(e)
  } finally {
    loaded.value = true
  }
}
onMounted(load)
watch(() => ui.inviteAccepted, () => void load())
</script>

<style scoped>
.body {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.name {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  font-weight: 600;
}
</style>
