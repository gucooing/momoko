<!-- 举报与订单 · 举报：玩家的举报（逐页翻，点一条看详情：聊天内容、被举报的照片）；照片可以直接审核通过或不通过，
     也可以按照片分享码审核。 -->
<template>
  <div class="ofrp">
    <AppPanel>
      <div class="ofrp__head">
        <p class="ofrp__hint">{{ t('ofGm.reports.hint') }}</p>
        <AppIconButton icon="HOutline:ArrowPathIcon" :label="t('ofGm.common.refresh')" :box="32" @click="pages.load()" />
      </div>
      <p v-if="pages.error.value" class="ofrp__error">{{ t('ofGm.common.loadFailed', { msg: pages.error.value }) }}</p>
      <DataTable :columns="columns" :rows="rows" row-key="id" :loading="pages.loading.value" :empty-text="t('ofGm.reports.empty')" @row-click="open">
        <template #cell-reported="{ row }">
          <span class="ofrp__stack">
            <span>{{ row.roleName || row.reportedPid }}</span>
            <span class="ofrp__dim m-num">{{ row.reportedLine }}</span>
          </span>
        </template>
      </DataTable>
      <CursorPager
        :page="pages.page.value"
        :total="0"
        :has-prev="pages.hasPrev.value"
        :has-next="pages.hasNext.value"
        :loading="pages.loading.value"
        @prev="pages.prev()"
        @next="pages.next()"
      />
    </AppPanel>

    <AppPanel :title="t('ofGm.reports.auditTitle')" :caption="t('ofGm.reports.auditHint')">
      <div class="ofrp__audit">
        <UInput v-model="auditCode" :placeholder="t('ofGm.reports.photoCode')" class="ofrp__audit-input" />
        <UButton color="neutral" variant="soft" :loading="op.running.value === 'photo.audit' && auditing === 'pass'" @click="audit(auditCode, true)">
          {{ t('ofGm.reports.pass') }}
        </UButton>
        <UButton color="error" variant="soft" :loading="op.running.value === 'photo.audit' && auditing === 'reject'" @click="audit(auditCode, false)">
          {{ t('ofGm.reports.reject') }}
        </UButton>
      </div>
      <p v-if="auditError" class="ofrp__error">{{ auditError }}</p>
    </AppPanel>

    <FormDialog v-model="viewing" :title="t('ofGm.reports.detail')" :width="600" :show-footer="false">
      <div v-if="current" class="ofrp__form">
        <DescriptionList :items="detail" :columns="2" />
        <p v-if="current.chatContent" class="ofrp__body">{{ current.chatContent }}</p>
        <div class="ofrp__links">
          <UButton size="sm" color="neutral" variant="soft" :to="playerPath(current.reportedPid)">{{ t('ofGm.reports.viewReported') }}</UButton>
          <UButton size="sm" color="neutral" variant="ghost" :to="playerPath(current.reporterPid)">{{ t('ofGm.reports.viewReporter') }}</UButton>
        </div>
        <template v-if="current.code">
          <span class="ofrp__label">{{ t('ofGm.reports.photo', { code: current.code }) }}</span>
          <div class="ofrp__audit">
            <UButton color="neutral" variant="soft" :loading="op.running.value === 'photo.audit' && auditing === 'pass'" @click="audit(current.code, true)">
              {{ t('ofGm.reports.pass') }}
            </UButton>
            <UButton color="error" variant="soft" :loading="op.running.value === 'photo.audit' && auditing === 'reject'" @click="audit(current.code, false)">
              {{ t('ofGm.reports.reject') }}
            </UButton>
          </div>
          <p v-if="auditError" class="ofrp__error">{{ auditError }}</p>
        </template>
      </div>
    </FormDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import * as api from '@/api/overfield'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import type { Report } from '@/types/v1/overfield/types'
import { feedback } from '@/utils/feedback'
import { gmPlayerPath } from '../../links'
import CursorPager from '../../ui/CursorPager.vue'
import { useCursorPages } from '../../ui/cursorPages'
import { useOverfieldContext } from '../context'
import { useServerOp } from '../serverOp'
import { fmtTime } from '../shared'

const { t } = useI18n()
const ctx = useOverfieldContext()
const op = useServerOp()

// 服务端不给总数：翻页条只显示第几页
const pages = useCursorPages<Report>(async (cursor) => {
  const page = await api.listReports(ctx.serverId.value, cursor, 20)
  return { items: page.items, nextCursor: page.nextCursor, total: 0 }
})

const playerPath = (pid: string) => gmPlayerPath(ctx.game.value, ctx.serverId.value, pid)
const what = (r: Report) => [r.chatContent && t('ofGm.reports.kindChat'), r.code && t('ofGm.reports.kindPhoto')].filter(Boolean).join(' · ') || '—'

const columns = computed<DataTableColumn[]>(() => [
  { key: 'time', title: t('ofGm.reports.cols.time'), width: 150 },
  { key: 'reporterPid', title: t('ofGm.reports.cols.reporter'), width: 140 },
  { key: 'reported', title: t('ofGm.reports.cols.reported'), minWidth: 160 },
  { key: 'reason', title: t('ofGm.reports.cols.reason'), minWidth: 180, ellipsis: true },
  { key: 'what', title: t('ofGm.reports.cols.what'), width: 140 },
])
const rows = computed(() =>
  pages.items.value.map((r) => ({
    ...r,
    time: fmtTime(r.reportedAt),
    reportedLine: [r.reportedPid, r.roleLevel ? `Lv ${r.roleLevel}` : ''].filter(Boolean).join(' · '),
    reason: r.reason || '—',
    what: what(r),
  })),
)

// ---------- 详情 ----------
const viewing = ref(false)
const current = ref<Report>()
const open = (row: Record<string, unknown>) => {
  current.value = pages.items.value.find((r) => r.id === row.id)
  auditError.value = ''
  viewing.value = !!current.value
}

const detail = computed(() => {
  const r = current.value
  if (!r) return []
  const out: { label: string; value?: string | number | null }[] = [
    { label: t('ofGm.reports.cols.time'), value: fmtTime(r.reportedAt) },
    { label: t('ofGm.reports.cols.reporter'), value: r.reporterPid },
    { label: t('ofGm.reports.cols.reported'), value: [r.roleName, r.reportedPid].filter(Boolean).join(' · ') },
    { label: t('ofGm.reports.roleLevel'), value: r.roleLevel || '—' },
    { label: t('ofGm.reports.cols.reason'), value: r.reason || '—' },
  ]
  if (r.chatChannel) out.push({ label: t('ofGm.reports.channel'), value: r.chatChannel })
  return out
})

// ---------- 照片审核 ----------
const auditCode = ref('')
const auditing = ref<'' | 'pass' | 'reject'>('')
const auditError = ref('')
const audit = async (code: string, pass: boolean) => {
  const c = code.trim()
  auditError.value = ''
  if (!c) {
    auditError.value = t('ofGm.form.required', { field: t('ofGm.reports.photoCode') })
    return
  }
  auditing.value = pass ? 'pass' : 'reject'
  const r = await op.run('photo.audit', { code: c, pass }, { code: c })
  auditing.value = ''
  if (!r) {
    auditError.value = op.error.value
    return
  }
  feedback.success(pass ? t('ofGm.reports.passed') : t('ofGm.reports.rejected'))
  if (c === auditCode.value.trim()) auditCode.value = ''
}

void pages.reset()
</script>

<style scoped lang="scss">
.ofrp {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.ofrp__head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}
.ofrp__hint {
  flex: 1;
  margin: 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.ofrp__error {
  margin: 0;
  font-size: 13px;
  color: var(--m-bad);
}
.ofrp__stack {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.ofrp__dim {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.ofrp__audit {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.ofrp__audit-input {
  width: 260px;
  max-width: 100%;
}
.ofrp__form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.ofrp__body {
  margin: 0;
  white-space: pre-wrap;
  word-break: break-word;
  padding: 10px 12px;
  border-radius: var(--app-radius-sm);
  background: var(--el-fill-color-light);
}
.ofrp__links {
  display: flex;
  gap: 8px;
}
.ofrp__label {
  font-size: 13px;
  font-weight: 600;
}
</style>
