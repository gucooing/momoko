<!-- 公告与消息 · 问卷：在设定时段内显示给还没提交的玩家（奖励用邮件补发）；发布（新建或修改）、撤下。
     玩家在问卷外提交过的，可以在玩家操作里「记为已提交问卷」。 -->
<template>
  <AppPanel>
    <div class="ofq__head">
      <p class="ofq__hint">{{ t('ofGm.notices.questionnaires.hint') }}</p>
      <AppIconButton icon="HOutline:ArrowPathIcon" :label="t('ofGm.common.refresh')" :box="32" @click="load" />
      <UButton size="sm" icon="i-lucide-plus" @click="edit()">{{ t('ofGm.notices.questionnaires.add') }}</UButton>
    </div>
    <p v-if="loadError" class="ofq__error">{{ t('ofGm.common.loadFailed', { msg: loadError }) }}</p>
    <DataTable :columns="columns" :rows="rows" row-key="id" :loading="loading" :empty-text="t('ofGm.notices.questionnaires.empty')">
      <template #cell-url="{ row }">
        <a :href="String(row.url)" target="_blank" rel="noopener noreferrer" class="ofq__link">{{ row.url }}</a>
      </template>
      <template #cell-op="{ row }">
        <div class="ofq__acts">
          <AppIconButton icon="HOutline:PencilSquareIcon" :label="t('ofGm.common.edit')" :box="28" @click="edit(byId(row.id))" />
          <AppIconButton icon="HOutline:TrashIcon" :label="t('ofGm.notices.questionnaires.delete')" :box="28" @click="remove(byId(row.id))" />
        </div>
      </template>
    </DataTable>
  </AppPanel>

  <FormDialog
    v-model="editing"
    :title="isNew ? t('ofGm.notices.questionnaires.add') : t('ofGm.notices.questionnaires.edit')"
    :width="560"
    :show-footer="false"
  >
    <div class="ofq__form">
      <GmField :label="t('ofGm.notices.questionnaires.id')" required short>
        <UInput v-model.number="form.id" type="number" :min="1" :disabled="!isNew" />
      </GmField>
      <GmField :label="t('ofGm.notices.questionnaires.name')">
        <UInput v-model="form.name" :maxlength="64" />
      </GmField>
      <GmField :label="t('ofGm.notices.questionnaires.url')" required>
        <UInput v-model="form.url" type="url" />
      </GmField>
      <div class="ofq__row">
        <GmField :label="t('ofGm.notices.questionnaires.startAt')">
          <UInput v-model="form.startAt" type="datetime-local" />
        </GmField>
        <GmField :label="t('ofGm.notices.questionnaires.endAt')">
          <UInput v-model="form.endAt" type="datetime-local" />
        </GmField>
      </div>
      <p v-if="op.error.value" class="ofq__error">{{ op.error.value }}</p>
      <div class="ofq__actions">
        <UButton :loading="!!op.running.value" @click="save">{{ t('ofGm.notices.questionnaires.publish') }}</UButton>
      </div>
    </div>
  </FormDialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import * as api from '@/api/overfield'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import type { Questionnaire } from '@/types/v1/overfield/types'
import { feedback } from '@/utils/feedback'
import GmField from '../../ui/GmField.vue'
import { useOverfieldContext } from '../context'
import { useServerOp } from '../serverOp'
import { errorMessage, fmtTime, fromInput, toInput } from '../shared'

const { t } = useI18n()
const ctx = useOverfieldContext()
const op = useServerOp()

const items = shallowRef<Questionnaire[]>([])
const loading = ref(false)
const loadError = ref('')

const load = async () => {
  loading.value = true
  try {
    items.value = (await api.listQuestionnaires(ctx.serverId.value)).items
    loadError.value = ''
  } catch (e) {
    loadError.value = errorMessage(e)
  } finally {
    loading.value = false
  }
}

const byId = (id: unknown) => items.value.find((q) => q.id === id)
const range = (q: Questionnaire) => (q.startAt || q.endAt ? `${fmtTime(q.startAt)} ~ ${fmtTime(q.endAt)}` : t('ofGm.common.anyTime'))

const columns = computed<DataTableColumn[]>(() => [
  { key: 'id', title: t('ofGm.notices.questionnaires.id'), width: 80 },
  { key: 'name', title: t('ofGm.notices.questionnaires.name'), minWidth: 160, ellipsis: true },
  { key: 'url', title: t('ofGm.notices.questionnaires.url'), minWidth: 200, ellipsis: true },
  { key: 'time', title: t('ofGm.notices.questionnaires.time'), minWidth: 240 },
  { key: 'op', title: t('ofGm.common.actions'), width: 90 },
])
const rows = computed(() => items.value.map((q) => ({ id: q.id, name: q.name || '—', url: q.url, time: range(q) })))

const editing = ref(false)
const isNew = ref(true)
const form = reactive({ id: 0, name: '', url: '', startAt: '', endAt: '' })

const edit = (q?: Questionnaire) => {
  isNew.value = !q
  const next = Math.max(0, ...items.value.map((x) => x.id)) + 1
  Object.assign(form, q
    ? { id: q.id, name: q.name, url: q.url, startAt: toInput(q.startAt), endAt: toInput(q.endAt) }
    : { id: next, name: '', url: '', startAt: '', endAt: '' })
  op.error.value = ''
  editing.value = true
}

const save = async () => {
  const id = Math.floor(form.id || 0)
  if (id <= 0) {
    op.error.value = t('ofGm.form.required', { field: t('ofGm.notices.questionnaires.id') })
    return
  }
  if (!form.url.trim()) {
    op.error.value = t('ofGm.form.required', { field: t('ofGm.notices.questionnaires.url') })
    return
  }
  if (isNew.value && byId(id)) {
    op.error.value = t('ofGm.notices.questionnaires.idTaken', { id })
    return
  }
  const startAt = fromInput(form.startAt)
  const endAt = fromInput(form.endAt)
  if (startAt && endAt && endAt <= startAt) {
    op.error.value = t('ofGm.common.badRange')
    return
  }
  const r = await op.run('questionnaire.set', { id, name: form.name.trim(), url: form.url.trim(), startAt, endAt }, { id: String(id), name: form.name.trim() })
  if (!r) return
  feedback.success(t('ofGm.common.saved'))
  editing.value = false
  void load()
}

const remove = async (q?: Questionnaire) => {
  if (!q) return
  const r = await op.confirmRun('questionnaire.delete', t('ofGm.notices.questionnaires.deleteConfirm', { name: q.name || q.id }), { id: q.id }, { id: String(q.id) })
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
.ofq__head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}
.ofq__hint {
  flex: 1;
  margin: 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.ofq__error {
  margin: 0 0 8px;
  font-size: 13px;
  color: var(--m-bad);
}
.ofq__link {
  color: var(--m-link);
  text-decoration: none;
}
.ofq__acts {
  display: flex;
  gap: 4px;
}
.ofq__form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.ofq__row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
  gap: 12px;
}
.ofq__actions {
  display: flex;
  gap: 8px;
}
</style>
