<!-- 文档显示成渲染后的样子还是源码：两段切换（预览 / 源码），v-model:source。 -->
<template>
  <div class="dvs" role="group" :aria-label="t('fileManager.docView')">
    <button type="button" :aria-pressed="!source" @click="source = false">{{ t('fileManager.showPreview') }}</button>
    <button type="button" :aria-pressed="source" @click="source = true">{{ t('fileManager.showSource') }}</button>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

const source = defineModel<boolean>('source', { required: true })

const { t } = useI18n()
</script>

<style scoped>
.dvs {
  display: inline-flex;
  flex: none;
  gap: 2px;
  padding: 2px;
  border-radius: 10px;
  background: var(--m-s2);
}
.dvs button {
  height: 26px;
  padding: 0 10px;
  border: 0;
  border-radius: 8px;
  font-size: 12.5px;
  color: var(--m-ink2);
  cursor: pointer;
  background: none;
}
.dvs button[aria-pressed='true'] {
  color: var(--m-ink);
  font-weight: 600;
  background: var(--m-s);
  box-shadow: 0 1px 2px rgb(0 0 0 / 8%);
}
</style>
