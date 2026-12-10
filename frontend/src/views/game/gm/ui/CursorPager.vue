<!-- 游标分页的翻页条（所有游戏的 GM 列表共用）：第 N 页 · 共 M 条（服务端不给总数时 total 为 0，只显示第 N 页），上一页 / 下一页。 -->
<template>
  <div v-if="total > 0 || hasPrev || hasNext" class="gcp">
    <span class="gcp__info m-num">{{ total > 0 ? t('gm.pager.page', { n: page, total }) : t('gm.pager.pageOnly', { n: page }) }}</span>
    <AppIconButton icon="HOutline:ChevronLeftIcon" :label="t('gm.pager.prev')" :box="28" :disabled="!hasPrev || loading" @click="emit('prev')" />
    <AppIconButton icon="HOutline:ChevronRightIcon" :label="t('gm.pager.next')" :box="28" :disabled="!hasNext || loading" @click="emit('next')" />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

defineProps<{ page: number; total: number; hasPrev: boolean; hasNext: boolean; loading?: boolean }>()
const emit = defineEmits<{ prev: []; next: [] }>()
const { t } = useI18n()
</script>

<style scoped>
.gcp {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 6px;
  padding-top: 10px;
}
.gcp__info {
  margin-right: 6px;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
</style>
