<!-- 游戏：我现在能用的全部服务器（公开的、我接受过邀请的），玩过的在前；搜索、按游戏筛选、分页。
     没有的游戏要拿到邀请：右上角「输入邀请码」。 -->
<template>
  <div class="page">
    <div class="page__head">
      <div class="page__titles">
        <h1 class="pp-title page__title">{{ t('nav.games') }}</h1>
        <span v-if="loaded && total" class="pp-hint">{{ t('home.games.total', { n: total }) }}</span>
      </div>
      <PButton size="sm" variant="primary" :icon="TicketIcon" @click="ui.openInvite()">{{ t('home.games.enterCode') }}</PButton>
    </div>
    <label class="search">
      <MagnifyingGlassIcon aria-hidden="true" />
      <input v-model="q" type="search" :placeholder="t('home.games.search')" :aria-label="t('home.games.search')" />
    </label>
    <div v-if="kinds.length > 1" class="pp-scroll-x" role="tablist" :aria-label="t('home.games.byGame')">
      <button type="button" role="tab" class="pp-chip" :class="{ 'is-on': !game }" :aria-selected="!game" @click="game = ''">
        {{ t('home.games.allGames') }}
      </button>
      <button
        v-for="g in kinds"
        :key="g.id"
        type="button"
        role="tab"
        class="pp-chip"
        :class="{ 'is-on': game === g.id }"
        :aria-selected="game === g.id"
        @click="game = g.id"
      >
        {{ g.name || t('game.unnamed') }} <span class="pp-chip__n">{{ g.servers }}</span>
      </button>
    </div>
    <p v-if="error" class="pp-error">{{ error }}</p>
    <section v-else-if="loaded && !games.length" class="pp-card">
      <PEmpty
        :icon="PuzzlePieceIcon"
        :title="q.trim() || game ? t('home.games.noResults') : t('home.games.emptyTitle')"
        :description="q.trim() || game ? '' : t('home.games.emptyDesc')"
      >
        <PButton v-if="!q.trim() && !game" variant="primary" :icon="TicketIcon" @click="ui.openInvite()">{{ t('home.games.enterCode') }}</PButton>
      </PEmpty>
    </section>
    <MyGames v-else-if="loaded" :games="games" :compact="ui.isMobile" />
    <p v-else class="pp-hint">{{ t('common.loading') }}</p>
    <PPager v-if="total > pageSize" v-model:page="page" :total="total" :page-size="pageSize" />
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useDebounceFn } from '@vueuse/core'
import { MagnifyingGlassIcon, PuzzlePieceIcon, TicketIcon } from '@heroicons/vue/24/outline'
import MyGames from '@passport/components/MyGames.vue'
import PButton from '@passport/components/PButton.vue'
import PEmpty from '@passport/components/PEmpty.vue'
import PPager from '@passport/components/PPager.vue'
import * as api from '@passport/api/passport'
import { useUiStore } from '@passport/stores/ui'
import { errorText } from '@passport/utils/format'
import type { PassportGame, PassportGameKind } from '@/types/v1/passport'

const { t } = useI18n()
const ui = useUiStore()

const q = ref('')
const game = ref('')
const page = ref(1)
const pageSize = 24
const games = ref<PassportGame[]>([])
const kinds = ref<PassportGameKind[]>([])
const total = ref(0)
const loaded = ref(false)
const error = ref('')
let seq = 0

// 接受了邀请后刷新
watch(() => ui.inviteAccepted, () => void load())

const load = async () => {
  const id = ++seq
  error.value = ''
  try {
    const res = await api.listGames({ q: q.value.trim(), game: game.value, page: page.value, pageSize })
    if (id !== seq) return
    games.value = res.items || []
    kinds.value = res.games || []
    total.value = res.total || 0
  } catch (e) {
    if (id === seq) error.value = errorText(e)
  } finally {
    if (id === seq) loaded.value = true
  }
}

const reload = () => {
  page.value = 1
  void load()
}
const debounced = useDebounceFn(reload, 300)
watch(q, () => void debounced())
watch(game, reload)
watch(page, () => void load())
onMounted(() => void load())
</script>

<style scoped>
.page {
  width: 100%;
  max-width: 1200px;
  margin: 0 auto;
  padding: 18px 20px 42px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.page__head {
  display: flex;
  align-items: flex-end;
  gap: 12px;
}
.page__titles {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.page__title {
  font-size: 22px;
}
.search {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 36px;
  padding: 0 14px;
  border-radius: 14px;
  border: 1.5px solid var(--m-line);
  background: var(--m-s);
}
.search:focus-within {
  border-color: var(--m-p);
}
.search svg {
  width: 18px;
  height: 18px;
  color: var(--m-ink2);
  flex: none;
}
.search input {
  flex: 1;
  min-width: 0;
  border: 0;
  outline: 0;
  background: transparent;
  color: var(--m-ink);
  font: inherit;
  font-size: 14px;
}
@media (max-width: 768px) {
  .page {
    padding: 16px 16px 16px;
  }
  .page__title {
    font-size: 18px;
  }
}
</style>
