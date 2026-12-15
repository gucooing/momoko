<!-- IDE 标签页里的图片、视频、音频：用文件管理的下载地址，交给文件管理的媒体显示区（缩放、拖动、播放）。 -->
<template>
  <FileMediaStage v-if="url" :name="name" :kind="kind" :url="url" class="mf" />
  <p v-else class="ag-hint mf__note" :class="{ 'ag-busy': !failed }">{{ failed ? t('agentWorkspace.ide.mediaFailed') : t('agentWorkspace.common.loading') }}</p>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import FileMediaStage from '@/components/file/FileMediaStage.vue'
import type { AgentFileRoot } from '@/types/v1/agent_file'
import { getBaseName, type FilePreviewKind } from '@/utils/file'
import { useFileUrl } from '../filePreview'

defineOptions({ name: 'MediaFile' })

const props = defineProps<{ root: AgentFileRoot; path: string; kind: FilePreviewKind }>()

const { t } = useI18n()
const name = getBaseName(props.path)
const { url, failed } = useFileUrl(props.root, props.path)
</script>

<style scoped lang="scss">
.mf {
  flex: 1;
  min-height: 0;
}

.mf__note {
  padding: 40px;
  text-align: center;
}
</style>
