<!-- 每月成本：通行证赞助页上列出的每一项与每月合计（人民币），按排序从小到大列出。 -->
<template>
  <div class="sct">
    <div class="sct__bar">
      <span class="sct__total">
        {{ t('sponsorAdmin.costs.total') }}
        <b class="tnum">{{ yuan(total) }}</b>
      </span>
      <UButton icon="i-lucide-plus" @click="openCreate">{{ t('sponsorAdmin.costs.create') }}</UButton>
    </div>

    <DataTable :columns="columns" :rows="(items as unknown as Record<string, unknown>[])" :loading="loading" :empty-text="t('sponsorAdmin.costs.empty')">
      <template #cell-name="{ row }">
        <span class="sct__stack">
          <span class="sct__name">{{ asCost(row).name }}</span>
          <span v-if="asCost(row).description" class="sct__sub">{{ asCost(row).description }}</span>
        </span>
      </template>
      <template #cell-amount="{ row }">
        <span class="tnum">{{ yuan(asCost(row).amount) }}</span>
      </template>
      <template #cell-sort="{ row }">
        <span class="tnum">{{ asCost(row).sort }}</span>
      </template>
      <template #cell-actions="{ row }">
        <span class="sct__actions">
          <UButton size="xs" color="neutral" variant="outline" @click="openEdit(asCost(row))">{{ t('sponsorAdmin.edit') }}</UButton>
          <UButton size="xs" color="error" variant="outline" @click="confirmDelete(asCost(row))">{{ t('sponsorAdmin.delete') }}</UButton>
        </span>
      </template>
    </DataTable>

    <FormDialog
      v-model="formOpen"
      :title="editing ? t('sponsorAdmin.costs.editTitle') : t('sponsorAdmin.costs.createTitle')"
      :width="480"
      :loading="saving"
      @confirm="save"
    >
      <div class="sct__form">
        <span class="sct__label">{{ t('sponsorAdmin.costs.name') }}</span>
        <UInput v-model="name" :maxlength="32" :placeholder="t('sponsorAdmin.costs.namePh')" />
        <span class="sct__label">{{ t('sponsorAdmin.costs.amount') }}</span>
        <UInput v-model="amount" inputmode="decimal" :placeholder="t('sponsorAdmin.costs.amountPh')" />
        <span class="sct__label">{{ t('sponsorAdmin.costs.description') }}</span>
        <UTextarea v-model="description" :rows="2" :maxlength="200" :placeholder="t('sponsorAdmin.costs.descriptionPh')" />
        <span class="sct__label">{{ t('sponsorAdmin.sort') }}</span>
        <UInput v-model="sort" inputmode="numeric" />
        <p class="sct__sub">{{ t('sponsorAdmin.sortHint') }}</p>
      </div>
    </FormDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { createSponsorCost, deleteSponsorCost, listSponsorCosts, updateSponsorCost } from '@/api/sponsor'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import type { SponsorCost } from '@/types/v1/sponsor_admin'
import { Dialog } from '@/utils/dialog'
import { feedback } from '@/utils/feedback'
import { notifyError } from '@/views/game/passport/shared'
import { MINOR_UNITS, parseMoney } from '@/views/pay/money'

const { t, locale } = useI18n()

const items = ref<SponsorCost[]>([])
const total = ref(0)
const loading = ref(false)

/** 人民币金额（分）：整元不带小数 */
const yuan = (v: number | string) => {
  const n = Number(v || 0)
  return (n / MINOR_UNITS).toLocaleString(locale.value, {
    style: 'currency',
    currency: 'CNY',
    minimumFractionDigits: n % MINOR_UNITS ? 2 : 0,
    maximumFractionDigits: 2,
  })
}

const columns = computed<DataTableColumn[]>(() => [
  { key: 'name', title: t('sponsorAdmin.costs.cols.name'), minWidth: 240 },
  { key: 'amount', title: t('sponsorAdmin.costs.cols.amount'), width: 160 },
  { key: 'sort', title: t('sponsorAdmin.cols.sort'), width: 90 },
  { key: 'actions', title: '', width: 150 },
])

const asCost = (row: Record<string, unknown>) => row as unknown as SponsorCost

const load = async () => {
  loading.value = true
  try {
    const res = (await listSponsorCosts()).data
    items.value = res.items || []
    total.value = Number(res.total || 0)
  } catch (e) {
    notifyError(e)
  } finally {
    loading.value = false
  }
}

// —— 添加与编辑 ——
const formOpen = ref(false)
const saving = ref(false)
const editing = ref<SponsorCost>()
const name = ref('')
const amount = ref('')
const description = ref('')
const sort = ref('0')

const openCreate = () => {
  editing.value = undefined
  name.value = ''
  amount.value = ''
  description.value = ''
  // 新加的默认排在最后
  sort.value = String(items.value.reduce((max, c) => Math.max(max, c.sort + 1), 0))
  formOpen.value = true
}

const openEdit = (c: SponsorCost) => {
  editing.value = c
  name.value = c.name
  amount.value = String(Number(c.amount || 0) / MINOR_UNITS)
  description.value = c.description
  sort.value = String(c.sort)
  formOpen.value = true
}

const save = async () => {
  if (!name.value.trim()) {
    feedback.warning(t('sponsorAdmin.nameRequired'))
    return
  }
  const cents = parseMoney(amount.value)
  if (cents === null || cents < 0) {
    feedback.warning(t('sponsorAdmin.costs.amountInvalid'))
    return
  }
  const sortValue = Number(sort.value.trim() || '0')
  if (!Number.isInteger(sortValue)) {
    feedback.warning(t('sponsorAdmin.sortInvalid'))
    return
  }
  const body = { name: name.value.trim(), amount: cents, description: description.value.trim(), sort: sortValue }
  saving.value = true
  try {
    if (editing.value) await updateSponsorCost({ id: editing.value.id, ...body })
    else await createSponsorCost(body)
    feedback.success(t('sponsorAdmin.saved'))
    formOpen.value = false
    await load()
  } catch (e) {
    notifyError(e)
  } finally {
    saving.value = false
  }
}

// —— 删除 ——
const confirmDelete = (c: SponsorCost) => {
  Dialog.confirm({
    title: t('sponsorAdmin.costs.deleteTitle'),
    content: t('sponsorAdmin.costs.deleteConfirm', { name: c.name }),
    confirmText: t('sponsorAdmin.delete'),
    onConfirm: async () => {
      try {
        await deleteSponsorCost(c.id)
        feedback.success(t('sponsorAdmin.deleted'))
        await load()
      } catch (e) {
        notifyError(e)
      }
    },
  })
}

onMounted(load)
</script>

<style scoped>
.sct {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.sct__bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.sct__total {
  display: inline-flex;
  align-items: baseline;
  gap: 8px;
  font-size: 0.875rem;
  color: var(--el-text-color-secondary);
}
.sct__total b {
  font-size: 1.25rem;
  color: var(--el-text-color-primary);
}
.sct__stack {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}
.sct__name {
  font-weight: 600;
}
.sct__sub {
  font-size: 0.75rem;
  color: var(--el-text-color-secondary);
}
.sct__actions {
  display: flex;
  gap: 6px;
}
.sct__form {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.sct__label {
  font-size: 13px;
  font-weight: 600;
}
</style>
