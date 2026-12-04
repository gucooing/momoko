<template>
  <div class="gpp">
    <p class="gpp__hint">{{ t('gmPay.hint') }}</p>

    <DataTable :columns="columns" :rows="(items as unknown as Record<string, unknown>[])" :loading="loading" :empty-text="t('gmPay.empty')">
      <template #cell-name="{ row }">
        <span class="gpp__stack">
          <span class="gpp__name">{{ asPrice(row).name || asPrice(row).sub }}</span>
          <span class="gpp__sub m-mono">{{ asPrice(row).id }} · {{ asPrice(row).sub }}</span>
        </span>
      </template>
      <template #cell-original="{ row }">
        <span class="tnum gpp__sub">{{ asPrice(row).original || '—' }}</span>
      </template>
      <template #cell-default="{ row }">
        <span class="tnum">{{ asPrice(row).defaultPrice ? money(asPrice(row).defaultPrice) : '—' }}</span>
      </template>
      <template #cell-price="{ row }">
        <span class="gpp__stack">
          <span class="tnum gpp__name">{{ asPrice(row).price ? money(asPrice(row).price) : t('gmPay.unset') }}</span>
          <span v-if="asPrice(row).price && asPrice(row).operator" class="gpp__sub">{{ asPrice(row).operator }}</span>
        </span>
      </template>
      <template #cell-effective="{ row }">
        <StatusPill v-if="!effective(asPrice(row))" variant="warning" :label="t('gmPay.unpriced')" />
        <span v-else class="tnum gpp__name">{{ money(effective(asPrice(row))) }}</span>
      </template>
      <template #cell-actions="{ row }">
        <span class="gpp__actions">
          <UButton size="xs" color="neutral" variant="outline" @click="openSet(asPrice(row))">{{ t('gmPay.set') }}</UButton>
          <UButton v-if="asPrice(row).price" size="xs" color="neutral" variant="ghost" :loading="busy === asPrice(row).id" @click="emit('clear', asPrice(row))">{{ t('gmPay.clear') }}</UButton>
        </span>
      </template>
    </DataTable>

    <FormDialog v-model="open" :title="t('gmPay.setTitle')" :width="460" :loading="!!busy" @confirm="confirm">
      <div class="gpp__form">
        <p class="gpp__sub">{{ target ? target.name || target.sub : '' }}</p>
        <UInput v-model="text" inputmode="decimal" :placeholder="t('gmPay.priceHint')" />
      </div>
    </FormDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import { feedback } from '@/utils/feedback'
import { parseMoney, useMoney } from '@/views/pay/money'

export interface PayPriceRow {
  id: string
  name: string
  sub: string
  original: string
  defaultPrice: number
  price: number
  operator: string
}

defineProps<{ items: PayPriceRow[]; loading: boolean; busy: string }>()
const emit = defineEmits<{ set: [row: PayPriceRow, price: number]; clear: [row: PayPriceRow] }>()

const { t } = useI18n()
const money = useMoney()

const columns = computed<DataTableColumn[]>(() => [
  { key: 'name', title: t('gmPay.cols.name'), minWidth: 220 },
  { key: 'original', title: t('gmPay.cols.original'), width: 130 },
  { key: 'default', title: t('gmPay.cols.default'), width: 120 },
  { key: 'price', title: t('gmPay.cols.price'), width: 150 },
  { key: 'effective', title: t('gmPay.cols.effective'), width: 120 },
  { key: 'actions', title: '', width: 150 },
])

const asPrice = (row: Record<string, unknown>) => row as unknown as PayPriceRow
const effective = (p: PayPriceRow) => p.price || p.defaultPrice

const open = ref(false)
const target = ref<PayPriceRow>()
const text = ref('')

const openSet = (p: PayPriceRow) => {
  target.value = p
  text.value = effective(p) ? String(effective(p) / 100) : ''
  open.value = true
}

const confirm = () => {
  const price = parseMoney(text.value)
  if (!target.value || price === null || price <= 0) {
    feedback.warning(t('gmPay.badPrice'))
    return
  }
  emit('set', target.value, price)
  open.value = false
}
</script>

<style scoped>
.gpp {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.gpp__hint {
  font-size: 0.8125rem;
  color: var(--el-text-color-secondary);
}
.gpp__stack {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}
.gpp__name {
  font-weight: 600;
}
.gpp__sub {
  font-size: 0.75rem;
  color: var(--el-text-color-secondary);
}
.gpp__actions {
  display: flex;
  gap: 6px;
}
.gpp__form {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
</style>
