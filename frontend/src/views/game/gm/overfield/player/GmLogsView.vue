<!-- 开放空间玩家详情 · GM 记录：涉及这名玩家的操作（管理端与玩家自助都在内），按页翻；点一行看详情与结果（共用的 LogDetail）。 -->
<template>
  <AppPanel>
    <p v-if="error" class="ofgl__error">{{ error }}</p>
    <DataTable :columns="columns" :rows="rows" row-key="id" :loading="loading" :empty-text="t('ofGm.player.logs.empty')" @row-click="open">
      <template #cell-risk="{ row }">
        <GmRiskPill :risk="String(row.risk)" />
      </template>
      <template #cell-status="{ row }">
        <StatusPill :variant="statusPill(String(row.status))" :label="statusText(String(row.status))" />
      </template>
    </DataTable>
    <div class="ofgl__foot">
      <RouterLink class="ofgl__link" :to="{ path: `/game/gm/${encodeURIComponent(ctx.serverId.value)}`, query: { tab: 'operations', view: 'logs' } }">
        {{ t('ofGm.player.logs.all') }}
      </RouterLink>
      <Pagination v-if="total" v-model:page="page" v-model:page-size="pageSize" :total="total" @change="load" />
    </div>

    <FormDialog v-model="viewing" :title="current ? commandTitle(current) : ''" :width="620" :show-footer="false">
      <LogDetail v-if="current" :id="current.id" :preview="current" />
    </FormDialog>
  </AppPanel>
</template>

<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import dayjs from 'dayjs'
import { listGmExecutions } from '@/api/gameGm'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import type { GmExecution } from '@/types/v1/game_gm'
import { getRequestErrorMessage } from '@/utils/request'
import GmRiskPill from '../../components/GmRiskPill.vue'
import LogDetail from '../../records/LogDetail.vue'
import { useExecText } from '../../records/useExecText'
import { useOverfieldContext } from '../context'

const props = defineProps<{ pid: string }>()

const { t } = useI18n()
const ctx = useOverfieldContext()
const { statusPill, statusText, kindText, commandTitle } = useExecText()

const items = shallowRef<GmExecution[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const loading = ref(false)
const error = ref('')

const load = async () => {
  loading.value = true
  try {
    const { data } = await listGmExecutions({
      serverId: ctx.serverId.value,
      actorKind: '',
      status: '',
      risk: '',
      command: '',
      pid: props.pid,
      q: '',
      since: undefined,
      until: undefined,
      includeDryRun: false,
      page: page.value,
      pageSize: pageSize.value,
      actorId: '',
    })
    items.value = data.items
    total.value = data.total
    error.value = ''
  } catch (e) {
    error.value = getRequestErrorMessage(e)
  } finally {
    loading.value = false
  }
}

const columns = computed<DataTableColumn[]>(() => [
  { key: 'time', title: t('ofGm.player.logs.time'), width: 150 },
  { key: 'title', title: t('ofGm.player.logs.command'), minWidth: 180, ellipsis: true },
  { key: 'actor', title: t('ofGm.player.logs.actor'), width: 170, ellipsis: true },
  { key: 'risk', title: t('ofGm.player.logs.risk'), width: 90 },
  { key: 'status', title: t('ofGm.player.logs.status'), width: 110 },
])
const rows = computed(() =>
  items.value.map((e) => ({
    id: e.id,
    time: e.createTime ? dayjs(e.createTime).format('YYYY-MM-DD HH:mm') : '—',
    title: commandTitle(e),
    actor: `${e.actorName || '—'} · ${kindText(e.actorKind)}`,
    risk: e.risk,
    status: e.status,
  })),
)

const viewing = ref(false)
const current = ref<GmExecution>()
const open = (row: Record<string, unknown>) => {
  current.value = items.value.find((e) => e.id === row.id)
  viewing.value = !!current.value
}

void load()
</script>

<style scoped>
.ofgl__error {
  margin: 0 0 8px;
  font-size: 13px;
  color: var(--m-bad);
}
.ofgl__foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding-top: 12px;
}
.ofgl__link {
  font-size: 13px;
  color: var(--m-pInk);
  text-decoration: none;
}
</style>
