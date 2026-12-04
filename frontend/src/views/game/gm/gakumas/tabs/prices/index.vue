<template>
  <PayPrices :items="rows" :loading="loading" :busy="busy" @set="(row, price) => run('pay.price.set', row, price)" @clear="(row) => run('pay.price.clear', row, 0)" />
</template>

<script setup lang="ts">
import { computed, onActivated, ref } from 'vue'
import { listPayPrices } from '@/api/gakumas'
import { runGmOperation } from '@/api/gameGm'
import type { PayPrice } from '@/types/v1/gakumas/types'
import { feedback } from '@/utils/feedback'
import { getRequestErrorMessage } from '@/utils/request'
import { useGakumasContext } from '../../context'
import { executionError } from '../../../runOperation'
import PayPrices, { type PayPriceRow } from '../../../ui/PayPrices.vue'

defineOptions({ name: 'GakumasGmPrices' })

const ctx = useGakumasContext()
const items = ref<PayPrice[]>([])
const loading = ref(false)
const busy = ref('')

const rows = computed<PayPriceRow[]>(() =>
  items.value.map((p) => ({
    id: p.id,
    name: p.name,
    sub: p.dmmGamesProductId,
    original: p.originalCurrency ? `${p.originalPrice} ${p.originalCurrency}` : '',
    defaultPrice: Number(p.defaultPrice || 0),
    price: Number(p.price || 0),
    operator: p.operator,
  })),
)

const load = async () => {
  loading.value = true
  try {
    items.value = (await listPayPrices(ctx.serverId.value)).items || []
  } catch (e) {
    feedback.error(getRequestErrorMessage(e, String(e)))
  } finally {
    loading.value = false
  }
}

const run = async (op: string, row: PayPriceRow, price: number) => {
  busy.value = row.id
  try {
    const e = await runGmOperation(ctx.serverId.value, op, {
      params: op === 'pay.price.set' ? { id: row.id, price } : { id: row.id },
      summary: { name: row.name || row.sub },
    })
    const failed = executionError(e)
    if (failed) feedback.error(failed)
    await load()
  } catch (e) {
    feedback.error(getRequestErrorMessage(e, String(e)))
  } finally {
    busy.value = ''
  }
}

onActivated(load)
void load()
</script>
