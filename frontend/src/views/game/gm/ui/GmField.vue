<!-- GM 表单的一个字段（所有游戏共用）：标题（必填带 *）、输入（slot）、说明；short 时输入框收窄（数字、日期、短文字）。 -->
<template>
  <div class="gmf" :class="{ 'gmf--short': short }">
    <span v-if="label" class="gmf__label">
      {{ label }}
      <span v-if="required" class="gmf__req" aria-hidden="true">*</span>
    </span>
    <slot />
    <small v-if="hint" class="gmf__hint">{{ hint }}</small>
  </div>
</template>

<script setup lang="ts">
defineProps<{ label?: string; required?: boolean; hint?: string; short?: boolean }>()
</script>

<style scoped>
.gmf {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}
.gmf--short > :not(.gmf__label):not(.gmf__hint) {
  max-width: 260px;
}
.gmf__label {
  font-size: 13px;
  font-weight: 500;
  color: var(--el-text-color-primary);
}
.gmf__req {
  margin-left: 2px;
  color: var(--m-bad);
}
.gmf__hint {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
</style>
