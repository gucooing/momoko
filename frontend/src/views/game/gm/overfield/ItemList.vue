<!-- 开放空间物品列表的显示（邮件附件、兑换码奖励、收货地址里的实物）：名称 ×数量；名称取自游戏服务端。 -->
<template>
  <span v-if="list?.length" class="ofl" :class="{ 'ofl--compact': compact }">
    <span v-for="it in list" :key="it.id" class="ofl__item" :title="`${items.name(it.id)} ×${it.num}`">
      <span class="ofl__name">{{ items.name(it.id) || '…' }}</span>
      <span class="ofl__num m-num">×{{ it.num.toLocaleString() }}</span>
    </span>
  </span>
  <span v-else>—</span>
</template>

<script setup lang="ts">
import type { ItemNum } from '@/types/v1/overfield/types'
import { useOverfieldContext } from './context'

defineProps<{ list: ItemNum[] | undefined; compact?: boolean }>()
const { items } = useOverfieldContext()
</script>

<style scoped>
.ofl {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 12px;
  min-width: 0;
}
.ofl--compact {
  flex-wrap: nowrap;
  overflow: hidden;
}
.ofl__item {
  display: inline-flex;
  align-items: baseline;
  gap: 4px;
  min-width: 0;
}
.ofl__name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ofl__num {
  color: var(--el-text-color-secondary);
}
</style>
