<!-- 公告与消息 · 定时滚动公告：在设定时段内按间隔推送给在线玩家（不填开始时间的一条是烟火大会公告的文本）；新建、修改、删除。 -->
<template>
  <AppPanel>
    <div class="ofr__head">
      <p class="ofr__hint">{{ t('ofGm.notices.roll.hint') }}</p>
      <AppIconButton icon="HOutline:ArrowPathIcon" :label="t('ofGm.common.refresh')" :box="32" @click="load" />
      <UButton size="sm" icon="i-lucide-plus" @click="edit()">{{ t('ofGm.notices.roll.add') }}</UButton>
    </div>
    <p v-if="loadError" class="ofr__error">{{ t('ofGm.common.loadFailed', { msg: loadError }) }}</p>
    <DataTable :columns="columns" :rows="rows" row-key="id" :loading="loading" :empty-text="t('ofGm.notices.roll.empty')">
      <template #cell-op="{ row }">
        <div class="ofr__acts">
          <AppIconButton icon="HOutline:PencilSquareIcon" :label="t('ofGm.common.edit')" :box="28" @click="edit(byId(row.id))" />
          <AppIconButton icon="HOutline:TrashIcon" :label="t('ofGm.common.delete')" :box="28" @click="remove(byId(row.id))" />
        </div>
      </template>
    </DataTable>
  </AppPanel>

  <FormDialog v-model="editing" :title="isNew ? t('ofGm.notices.roll.add') : t('ofGm.notices.roll.edit')" :width="560" :show-footer="false">
    <div class="ofr__form">
      <GmField :label="t('ofGm.notices.roll.id')" :hint="isNew ? t('ofGm.notices.roll.idHint') : ''" required short>
        <UInput v-model.number="form.id" type="number" :min="1" :disabled="!isNew" />
      </GmField>
      <GmField :label="t('ofGm.notices.roll.text')" required>
        <UTextarea v-model="form.text" :rows="3" />
      </GmField>
      <div class="ofr__row">
        <GmField :label="t('ofGm.notices.roll.startAt')" :hint="t('ofGm.notices.roll.startHint')">
          <UInput v-model="form.startAt" type="datetime-local" />
        </GmField>
        <GmField :label="t('ofGm.notices.roll.endAt')">
          <UInput v-model="form.endAt" type="datetime-local" />
        </GmField>
        <GmField :label="t('ofGm.notices.roll.interval')" :hint="t('ofGm.notices.roll.intervalHint')">
          <UInput v-model.number="form.interval" type="number" :min="0" />
        </GmField>
      </div>
      <p v-if="op.error.value" class="ofr__error">{{ op.error.value }}</p>
      <div class="ofr__actions">
        <UButton :loading="!!op.running.value" @click="save">{{ t('ofGm.common.save') }}</UButton>
      </div>
    </div>
  </FormDialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import * as api from '@/api/overfield'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import type { RollNotice } from '@/types/v1/overfield/types'
import { feedback } from '@/utils/feedback'
import GmField from '../../ui/GmField.vue'
import { useOverfieldContext } from '../context'
import { useServerOp } from '../serverOp'
import { errorMessage, fmtTime, fromInput, toInput } from '../shared'

const { t } = useI18n()
const ctx = useOverfieldContext()
const op = useServerOp()

const items = shallowRef<RollNotice[]>([])
const loading = ref(false)
const loadError = ref('')

const load = async () => {
  loading.value = true
  try {
    items.value = (await api.listRollNotices(ctx.serverId.value)).items
    loadError.value = ''
  } catch (e) {
    loadError.value = errorMessage(e)
  } finally {
    loading.value = false
  }
}

const byId = (id: unknown) => items.value.find((n) => n.id === id)
const timeText = (n: RollNotice) => (n.startAt ? `${fmtTime(n.startAt)} ~ ${fmtTime(n.endAt)}` : t('ofGm.notices.roll.fireworks'))
const intervalText = (n: RollNotice) => (n.intervalSeconds ? t('ofGm.notices.roll.every', { n: n.intervalSeconds }) : t('ofGm.notices.roll.once'))

const columns = computed<DataTableColumn[]>(() => [
  { key: 'id', title: t('ofGm.notices.roll.id'), width: 80 },
  { key: 'text', title: t('ofGm.notices.roll.text'), minWidth: 240, ellipsis: true },
  { key: 'time', title: t('ofGm.notices.roll.time'), minWidth: 240 },
  { key: 'interval', title: t('ofGm.notices.roll.interval'), width: 140 },
  { key: 'op', title: t('ofGm.common.actions'), width: 90 },
])
const rows = computed(() => items.value.map((n) => ({ id: n.id, text: n.text, time: timeText(n), interval: intervalText(n) })))

// ---------- 新建与修改 ----------
const editing = ref(false)
const isNew = ref(true)
const form = reactive({ id: 0, text: '', startAt: '', endAt: '', interval: 300 })

const edit = (n?: RollNotice) => {
  isNew.value = !n
  const next = Math.max(0, ...items.value.map((x) => x.id)) + 1
  Object.assign(form, n
    ? { id: n.id, text: n.text, startAt: toInput(n.startAt), endAt: toInput(n.endAt), interval: n.intervalSeconds }
    : { id: next, text: '', startAt: '', endAt: '', interval: 300 })
  op.error.value = ''
  editing.value = true
}

const save = async () => {
  const id = Math.floor(form.id || 0)
  if (id <= 0) {
    op.error.value = t('ofGm.form.required', { field: t('ofGm.notices.roll.id') })
    return
  }
  if (!form.text.trim()) {
    op.error.value = t('ofGm.form.required', { field: t('ofGm.notices.roll.text') })
    return
  }
  if (isNew.value && byId(id)) {
    op.error.value = t('ofGm.notices.roll.idTaken', { id })
    return
  }
  const startAt = fromInput(form.startAt)
  const endAt = fromInput(form.endAt)
  if (startAt && endAt && endAt <= startAt) {
    op.error.value = t('ofGm.common.badRange')
    return
  }
  const r = await op.run(
    'notice.roll.set',
    { id, text: form.text.trim(), startAt, endAt, intervalSeconds: Math.max(0, Math.floor(form.interval || 0)) },
    { id: String(id) },
  )
  if (!r) return
  feedback.success(t('ofGm.common.saved'))
  editing.value = false
  void load()
}

const remove = async (n?: RollNotice) => {
  if (!n) return
  const r = await op.confirmRun('notice.roll.delete', t('ofGm.notices.roll.deleteConfirm', { text: n.text }), { id: n.id }, { id: String(n.id) })
  if (r) {
    feedback.success(t('ofGm.common.deleted'))
    void load()
  } else if (op.error.value) {
    feedback.error(op.error.value)
  }
}

void load()
</script>

<style scoped lang="scss">
.ofr__head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}
.ofr__hint {
  flex: 1;
  margin: 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.ofr__error {
  margin: 0 0 8px;
  font-size: 13px;
  color: var(--m-bad);
}
.ofr__acts {
  display: flex;
  gap: 4px;
}
.ofr__form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.ofr__row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
  gap: 12px;
}
.ofr__actions {
  display: flex;
  gap: 8px;
}
</style>
