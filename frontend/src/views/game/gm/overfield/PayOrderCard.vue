<!-- 开放空间的一笔付费订单：商品、金额、状态与各个时间；待付款的可以关单，待付款或已付款未发货的可以补单（不经 Momoko 确认已付款并发货）。
     「举报与订单」按订单号查到的订单与玩家详情的订单共用；处理后 emit update（处理后的订单）。 -->
<template>
  <div class="ofo">
    <div class="ofo__head">
      <span class="ofo__product">{{ order.productName || items.name(order.itemId) || '—' }}</span>
      <StatusPill :variant="orderStatusVariant(order.status)" :label="orderStatusName(order.status)" />
      <span class="ofo__spacer" />
      <span class="ofo__amount m-num">{{ money(order.amount) }}</span>
    </div>
    <DescriptionList :items="facts" :columns="2" />
    <div v-if="canConfirm || canClose" class="ofo__actions">
      <UButton v-if="canConfirm" color="error" variant="soft" :loading="op.running.value === 'pay.order.confirm'" :disabled="!!op.running.value" @click="confirmPaid">
        {{ t('ofGm.order.confirm') }}
      </UButton>
      <UButton v-if="canClose" color="neutral" variant="soft" :loading="op.running.value === 'pay.order.close'" :disabled="!!op.running.value" @click="closeOrder">
        {{ t('ofGm.order.close') }}
      </UButton>
    </div>
    <p v-if="op.error.value" class="ofo__error">{{ op.error.value }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { PayOrder } from '@/types/v1/overfield/types'
import { feedback } from '@/utils/feedback'
import { useMoney } from '@/views/pay/money'
import { useOverfieldContext } from './context'
import { useServerOp } from './serverOp'
import { fmtTime, orderStatusName, orderStatusVariant } from './shared'

const props = defineProps<{ order: PayOrder }>()
const emit = defineEmits<{ update: [order: PayOrder] }>()

const { t } = useI18n()
const { items } = useOverfieldContext()
const op = useServerOp()
const money = useMoney()

const canConfirm = computed(() => props.order.status === 'created' || props.order.status === 'paid')
const canClose = computed(() => props.order.status === 'created')

const facts = computed(() => {
  const o = props.order
  const out: { label: string; value?: string | number | null }[] = [
    { label: t('ofGm.order.orderId'), value: o.orderId },
    { label: t('ofGm.order.player'), value: o.pid },
  ]
  if (o.toPid) out.push({ label: t('ofGm.order.toPlayer'), value: o.toPid })
  out.push(
    { label: t('ofGm.order.item'), value: o.itemId ? `${items.name(o.itemId) || '…'} ×${o.itemNum}` : '—' },
    { label: t('ofGm.order.momokoNo'), value: o.momokoNo || '—' },
    { label: t('ofGm.order.createdAt'), value: fmtTime(o.createdAt) },
  )
  if (o.paidAt) out.push({ label: t('ofGm.order.paidAt'), value: fmtTime(o.paidAt) })
  if (o.deliveredAt) out.push({ label: t('ofGm.order.deliveredAt'), value: fmtTime(o.deliveredAt) })
  if (o.closedAt) out.push({ label: t('ofGm.order.closedAt'), value: fmtTime(o.closedAt) })
  if (o.refundedAt) out.push({ label: t('ofGm.order.refundedAt'), value: fmtTime(o.refundedAt) })
  return out
})

const done = (order: PayOrder | undefined, message: string) => {
  feedback.success(message)
  emit('update', order || props.order)
}

const confirmPaid = async () => {
  const o = props.order
  const r = await op.confirmRun('pay.order.confirm', t('ofGm.order.confirmAsk', { id: o.orderId, amount: money(o.amount) }), { orderId: o.orderId }, { orderId: o.orderId })
  if (r) done(r.order, t('ofGm.order.confirmed'))
}

const closeOrder = async () => {
  const o = props.order
  const r = await op.confirmRun('pay.order.close', t('ofGm.order.closeAsk', { id: o.orderId }), { orderId: o.orderId }, { orderId: o.orderId })
  if (r) done(r.order, t('ofGm.order.closed'))
}
</script>

<style scoped>
.ofo {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.ofo__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}
.ofo__product {
  font-size: 16px;
  font-weight: 600;
}
.ofo__spacer {
  flex: 1;
}
.ofo__amount {
  font-size: 18px;
  font-weight: 600;
}
.ofo__actions {
  display: flex;
  gap: 8px;
}
.ofo__error {
  margin: 0;
  font-size: 13px;
  color: var(--m-bad);
}
</style>
