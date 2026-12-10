<!-- 访问记录：玩家下载 Hook 包、申请版本密钥的每一次请求（成功与失败都有，保留 180 天），从新到旧。
     按游戏、平台、类型、结果筛选；点通行证账号只看这个账号的记录（?user=，换账号即换页面），账号名旁的箭头打开账号详情页。 -->
<template>
  <div class="cha">
    <div class="cha__filters">
      <AppSelect v-model="game" :options="gameOptions" fit :aria-label="t('clientHook.access.filters.game')" @update:model-value="reload" />
      <AppSelect v-model="platform" :options="platformOptions" fit :aria-label="t('clientHook.access.filters.platform')" @update:model-value="reload" />
      <AppSelect v-model="kind" :options="kindOptions" fit :aria-label="t('clientHook.access.filters.kind')" @update:model-value="reload" />
      <AppSelect v-model="result" :options="resultOptions" fit :aria-label="t('clientHook.access.filters.result')" @update:model-value="reload" />
      <span v-if="userId" class="cha__chip">
        {{ t('clientHook.access.onlyUser', { name: userLabel }) }}
        <button type="button" class="cha__chip-x" :aria-label="t('clientHook.access.clearUser')" @click="setUser('')">×</button>
      </span>
    </div>

    <DataTable :columns="columns" :rows="(items as unknown as Record<string, unknown>[])" :loading="loading" :empty-text="t('clientHook.access.empty')">
      <template #cell-time="{ row }">
        <span class="tnum">{{ dateTime(a(row).createdAt) }}</span>
      </template>
      <template #cell-kind="{ row }">
        <span>{{ t(`clientHook.access.kinds.${a(row).kind}`) }}</span>
      </template>
      <template #cell-user="{ row }">
        <span class="cha__stack">
          <span class="cha__user">
            <button type="button" class="cha__link" @click="setUser(a(row).user?.id || '')">{{ userName(a(row)) }}</button>
            <RouterLink v-if="a(row).user?.username" v-prefetch="passportUserPath(a(row).user!.id)" :to="passportUserPath(a(row).user!.id)" class="cha__open" :aria-label="t('clientHook.access.openUser')">↗</RouterLink>
          </span>
          <span class="cha__sub m-mono">{{ a(row).user?.username || t('clientHook.access.userGone') }}</span>
        </span>
      </template>
      <template #cell-target="{ row }">
        <span class="cha__stack">
          <span>{{ a(row).server?.name || a(row).server?.id || '—' }}</span>
          <span class="cha__sub">{{ targetOf(a(row)) }}</span>
        </span>
      </template>
      <template #cell-version="{ row }">
        <span class="cha__stack">
          <span class="m-mono">{{ a(row).version || '—' }}</span>
          <span class="cha__sub m-mono" :title="a(row).hookId">{{ shortId(a(row).hookId) }}</span>
        </span>
      </template>
      <template #cell-result="{ row }">
        <StatusPill v-if="a(row).success" variant="success" :label="t('clientHook.access.ok')" />
        <span v-else class="cha__stack">
          <StatusPill variant="error" :label="t('clientHook.access.fail')" />
          <span class="cha__sub">{{ reasonOf(a(row).errorCode) }}</span>
        </span>
      </template>
      <template #cell-client="{ row }">
        <span class="cha__stack">
          <span class="m-mono">{{ a(row).ip || '—' }}</span>
          <span class="cha__sub cha__ua" :title="a(row).userAgent">{{ a(row).userAgent || '—' }}</span>
        </span>
      </template>
    </DataTable>

    <Pagination v-if="total > pageSize" v-model:page="page" v-model:page-size="pageSize" :total="total" @change="load" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { listClientHookAccesses } from '@/api/clientHook'
import { listGameAdapters } from '@/api/gameServer'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import type { ClientHookAccess } from '@/types/v1/client_hook_admin'
import { passportUserPath } from '@/views/game/passport/links'
import { notifyError, useGameName, usePassportTime } from '@/views/game/passport/shared'

const { t, te } = useI18n()
const route = useRoute()
const router = useRouter()
const { dateTime } = usePassportTime()
const gameNameOf = useGameName()

const a = (row: Record<string, unknown>) => row as unknown as ClientHookAccess

// 只看一个通行证账号：地址里的 ?user=，页面创建时读一次（改它就是新页面，见 router/pageKey.ts）
const userId = typeof route.query.user === 'string' ? route.query.user : ''
const userLabel = ref('')

const game = ref('')
const platform = ref('')
const kind = ref('')
const result = ref('')
const page = ref(1)
const pageSize = ref(20)
const items = ref<ClientHookAccess[]>([])
const total = ref(0)
const loading = ref(false)

// 游戏筛选：能用客户端启动的游戏
const games = ref<string[]>([])
const gameOptions = computed(() => [
  { value: '', label: t('clientHook.access.filters.allGames') },
  ...games.value.map((g) => ({ value: g, label: gameNameOf(g) })),
])
const platformOptions = computed(() => [
  { value: '', label: t('clientHook.access.filters.allPlatforms') },
  { value: 'windows', label: t('clientHook.platforms.windows') },
  { value: 'android', label: t('clientHook.platforms.android') },
])
const kindOptions = computed(() => [
  { value: '', label: t('clientHook.access.filters.allKinds') },
  { value: 'download', label: t('clientHook.access.kinds.download') },
  { value: 'key', label: t('clientHook.access.kinds.key') },
])
const resultOptions = computed(() => [
  { value: '', label: t('clientHook.access.filters.allResults') },
  { value: 'ok', label: t('clientHook.access.ok') },
  { value: 'fail', label: t('clientHook.access.fail') },
])

const columns = computed<DataTableColumn[]>(() => [
  { key: 'time', title: t('clientHook.access.cols.time'), width: 170 },
  { key: 'kind', title: t('clientHook.access.cols.kind'), width: 110 },
  { key: 'user', title: t('clientHook.access.cols.user'), minWidth: 170 },
  { key: 'target', title: t('clientHook.access.cols.target'), minWidth: 190 },
  { key: 'version', title: t('clientHook.access.cols.version'), minWidth: 150 },
  { key: 'result', title: t('clientHook.access.cols.result'), minWidth: 150 },
  { key: 'client', title: t('clientHook.access.cols.client'), minWidth: 200 },
])

const userName = (x: ClientHookAccess) => x.user?.name || x.user?.username || x.user?.id || '—'
const targetOf = (x: ClientHookAccess) => {
  const g = x.game ? gameNameOf(x.game) : ''
  const p = x.platform && te(`clientHook.platforms.${x.platform}`) ? t(`clientHook.platforms.${x.platform}`) : x.platform
  return [g, p].filter(Boolean).join(' · ') || '—'
}
const shortId = (id: string) => (id ? id.slice(0, 8) : '')
const reasonOf = (code: string) => {
  const key = `clientHook.access.reasons.${code}`
  return code && te(key) ? t(key) : code
}

const load = async () => {
  loading.value = true
  try {
    const { data } = await listClientHookAccesses({
      game: game.value,
      platform: platform.value,
      kind: kind.value,
      result: result.value,
      userId,
      page: page.value,
      pageSize: pageSize.value,
    })
    items.value = data.items || []
    total.value = data.total || 0
    if (userId && !userLabel.value) {
      const hit = items.value.find((x) => x.user?.id === userId)
      userLabel.value = hit ? userName(hit) : userId
    }
  } catch (e) {
    notifyError(e)
  } finally {
    loading.value = false
  }
}

const reload = () => {
  page.value = 1
  void load()
}

const setUser = (id: string) => {
  if (id === userId) return
  const query = { ...route.query }
  if (id) query.user = id
  else delete query.user
  void router.replace({ query })
}

const loadGames = async () => {
  try {
    games.value = ((await listGameAdapters()).data.items || []).filter((x) => x.clientEndpoints?.length).map((x) => x.id)
  } catch (e) {
    notifyError(e)
  }
}

onMounted(() => {
  void loadGames()
  void load()
})
</script>

<style scoped>
.cha {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.cha__filters {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}
.cha__chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  border-radius: 999px;
  background: var(--el-fill-color-light);
  font-size: 0.8125rem;
}
.cha__chip-x {
  border: 0;
  background: transparent;
  color: var(--el-text-color-secondary);
  font-size: 1rem;
  line-height: 1;
  cursor: pointer;
}
.cha__stack {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}
.cha__user {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
}
.cha__link {
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--el-text-color-primary);
  font: inherit;
  font-weight: 600;
  text-align: left;
  cursor: pointer;
}
.cha__link:hover {
  color: var(--m-p);
}
.cha__open {
  color: var(--el-text-color-secondary);
  text-decoration: none;
}
.cha__open:hover {
  color: var(--m-p);
}
.cha__sub {
  font-size: 0.75rem;
  color: var(--el-text-color-secondary);
}
.cha__ua {
  max-width: 280px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
