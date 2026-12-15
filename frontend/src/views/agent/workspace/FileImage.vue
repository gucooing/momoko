<!-- 一个图片文件（消息里的缩略图、工具看的图片）：按文件管理的下载地址显示，取不到时显示名字。 -->
<template>
  <img v-if="url" :src="url" :alt="name" />
  <span v-else class="fi ag-hint" :class="{ 'ag-busy': !failed }">{{ name }}</span>
</template>

<script setup lang="ts">
import type { AgentFileRoot } from '@/types/v1/agent_file'
import { getBaseName } from '@/utils/file'
import { useFileUrl } from './filePreview'

defineOptions({ name: 'FileImage' })

const props = defineProps<{ root: AgentFileRoot; path: string }>()
const name = getBaseName(props.path)
const { url, failed } = useFileUrl(props.root, props.path)
</script>

<style scoped lang="scss">
.fi {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  font-size: 11px;
  overflow-wrap: anywhere;
}
</style>
