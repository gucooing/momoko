<!-- 账号列表（与 Momoko 用户列表同一种写法：ListToolbar + DataTable，手机上是卡片）：账号本身的信息；
     搜索与按状态筛选；点一行打开账号详情页。 -->
<template>
  <div class="ppu">
    <ListToolbar v-model:keyword="keyword" :placeholder="t('passportAdmin.users.search')" @search="reload">
      <AppSelect v-model="status" :options="statusOptions" fit :aria-label="t('passportAdmin.users.statusLabel')" @update:model-value="reload" />
    </ListToolbar>

    <DataTable
      v-if="!isMobile"
      :columns="columns"
      :rows="(items as unknown as Record<string, unknown>[])"
      :loading="loading"
      :empty-text="filtered ? t('passportAdmin.users.emptyFiltered') : t('passportAdmin.users.empty')"
      @row-click="(row) => open(String(row.id))"
    >
      <template #cell-user="{ row }">
        <div class="ppu__user">
          <PassportAvatar :avatar="String(row.avatar || '')" :avatar-asset="String(row.avatarAsset || '')" :name="nameOf(asUser(row))" :size="30" />
          <div class="ppu__user-text">
            <span class="ppu__name">{{ nameOf(asUser(row)) }}</span>
            <span class="ppu__sub">
              <span class="m-mono">{{ row.username }}</span>
              <template v-if="row.emailMasked"> · {{ row.emailMasked }}</template>
              <span v-if="row.emailMasked && !row.emailVerified" class="ppu__warn">{{ t('passportAdmin.users.unverified') }}</span>
            </span>
          </div>
        </div>
      </template>
      <template #cell-totp="{ row }">
        <span :class="{ 'ppu__dim': !row.totpEnabled }">{{ row.totpEnabled ? t('passportAdmin.users.totpOn') : t('passportAdmin.users.totpOff') }}</span>
      </template>
      <template #cell-sessionCount="{ row }">
        <span class="tnum">{{ row.sessionCount }}</span>
      </template>
      <template #cell-balance="{ row }">
        <span class="tnum">{{ money(asUser(row).balance) }}</span>
      </template>
      <template #cell-status="{ row }">
        <StatusPill :variant="statusOf(asUser(row)).variant" :label="statusOf(asUser(row)).label" />
      </template>
      <template #cell-lastLoginAt="{ row }">
        <span class="tnum">{{ row.lastLoginAt ? ago(asUser(row).lastLoginAt) : t('passportAdmin.users.never') }}</span>
      </template>
      <template #cell-createTime="{ row }">
        <span class="ppu__dim tnum">{{ date(asUser(row).createTime) }}</span>
      </template>
    </DataTable>

    <template v-else>
      <EmptyState
        v-if="!loading && !items.length"
        icon="HOutline:IdentificationIcon"
        :title="filtered ? t('passportAdmin.users.emptyFiltered') : t('passportAdmin.users.empty')"
      />
      <div v-else class="ppu__cards">
        <button v-for="u in items" :key="u.id" type="button" class="ppu__card" @click="open(u.id)">
          <header class="ppu__card-head">
            <PassportAvatar :avatar="u.avatar" :avatar-asset="u.avatarAsset" :name="nameOf(u)" :size="36" />
            <span class="ppu__user-text">
              <span class="ppu__name">{{ nameOf(u) }}</span>
              <span class="ppu__sub">{{ u.emailMasked || u.username }}</span>
            </span>
            <StatusPill :variant="statusOf(u).variant" :label="statusOf(u).label" />
          </header>
          <dl class="ppu__dl">
            <div>
              <dt>{{ t('passportAdmin.users.cols.lastLogin') }}</dt>
              <dd class="tnum">{{ u.lastLoginAt ? ago(u.lastLoginAt) : t('passportAdmin.users.never') }}</dd>
            </div>
            <div>
              <dt>{{ t('passportAdmin.users.cols.totp') }}</dt>
              <dd>{{ u.totpEnabled ? t('passportAdmin.users.totpOn') : t('passportAdmin.users.totpOff') }}</dd>
            </div>
            <div>
              <dt>{{ t('passportAdmin.balance.label') }}</dt>
              <dd class="tnum">{{ money(u.balance) }}</dd>
            </div>
          </dl>
        </button>
      </div>
    </template>

    <Pagination v-if="total > pageSize" v-model:page="page" v-model:page-size="pageSize" :total="total" @change="load" />

  </div>
</template>

<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { listPassportUsers } from '@/api/passportAdmin'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import type { PassportAdminUser } from '@/types/v1/passport_admin'
import PassportAvatar from './PassportAvatar.vue'
import { passportUserPath } from '../links'
import { notifyError, usePassportTime, withCount } from '../shared'
import { usePassportStatus } from '../status'
import { useMoney } from '@/views/pay/money'

const STATUSES = ['', 'active', 'disabled', 'deleting'] as const
type StatusKey = (typeof STATUSES)[number]

const { t } = useI18n()
const money = useMoney()
const menuStore = useMenuStore()
const isMobile = computed(() => menuStore.isMobile)
const { ago, date } = usePassportTime()
const statusOf = usePassportStatus()

const keyword = ref('')
const status = ref<StatusKey>('')
const page = ref(1)
const pageSize = ref(20)
const items = ref<PassportAdminUser[]>([])
const total = ref(0)
const counts = ref<Record<string, number>>({})
const loading = ref(false)
let seq = 0

const filtered = computed(() => !!status.value || !!keyword.value.trim())
const statusOptions = computed(() =>
  STATUSES.map((s) => ({ value: s, label: withCount(t(`passportAdmin.users.status.${s || 'all'}`), counts.value[s || 'all']) })),
)
const columns = computed<DataTableColumn[]>(() => [
  { key: 'user', title: t('passportAdmin.users.cols.user'), minWidth: 280 },
  { key: 'totp', title: t('passportAdmin.users.cols.totp'), width: 110 },
  { key: 'sessionCount', title: t('passportAdmin.users.cols.sessions'), width: 110 },
  { key: 'balance', title: t('passportAdmin.balance.label'), width: 120 },
  { key: 'status', title: t('passportAdmin.users.cols.status'), width: 110 },
  { key: 'lastLoginAt', title: t('passportAdmin.users.cols.lastLogin'), width: 140 },
  { key: 'createTime', title: t('passportAdmin.users.cols.created'), width: 120 },
])

const asUser = (row: Record<string, unknown>) => row as unknown as PassportAdminUser
const nameOf = (u: PassportAdminUser) => u.name || u.username

const load = async () => {
  const id = ++seq
  loading.value = true
  try {
    const res = await listPassportUsers({ q: keyword.value.trim(), status: status.value, page: page.value, pageSize: pageSize.value })
    if (id !== seq) return
    items.value = res.data.items || []
    total.value = res.data.total || 0
    counts.value = res.data.counts || {}
  } catch (e) {
    if (id === seq) notifyError(e)
  } finally {
    if (id === seq) loading.value = false
  }
}

const reload = () => {
  page.value = 1
  void load()
}

const router = useRouter()
const open = (id: string) => void router.push(passportUserPath(id))

onMounted(load)
// 从账号详情页回来时重新读（那边可能改了账号）
let mounted = false
onActivated(() => {
  if (mounted) void load()
  mounted = true
})
</script>

<style scoped>
.ppu {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.ppu__user {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.ppu__user-text {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 1px;
  text-align: left;
}
.ppu__name {
  font-weight: 600;
  color: var(--el-text-color-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ppu__sub {
  font-size: 0.75rem;
  color: var(--el-text-color-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ppu__sub .m-mono {
  font-size: 0.71875rem;
}
.ppu__warn {
  margin-left: 6px;
  color: var(--m-warn);
}
.ppu__dim {
  color: var(--el-text-color-secondary);
}
.ppu__cards {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.ppu__card {
  display: flex;
  flex-direction: column;
  gap: 10px;
  width: 100%;
  padding: 12px 14px;
  border-radius: var(--app-radius-lg);
  border: 1px solid var(--el-border-color-lighter);
  background: var(--el-bg-color);
  color: var(--el-text-color-primary);
  font: inherit;
  cursor: pointer;
}
.ppu__card-head {
  display: flex;
  align-items: center;
  gap: 10px;
}
.ppu__dl {
  margin: 0;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
  font-size: 13px;
  text-align: left;
}
.ppu__dl dt {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.ppu__dl dd {
  margin: 0;
}
</style>
