<!-- 回复里的一个 html 或 markdown 代码块：默认显示渲染后的样子（文件管理的 DocPreview），能切到源码（文件管理的
     预览 / 源码切换）、复制代码。 -->
<template>
  <div class="cpv">
    <div class="cpv__bar">
      <span class="ag-mono ag-muted">{{ lang }}</span>
      <span class="ag-grow" />
      <DocViewSwitch v-model:source="source" />
      <button type="button" class="ag-icon-btn cpv__copy" :aria-label="t('agentWorkspace.common.copy')" :title="t('agentWorkspace.common.copy')" @click="copy">
        <UIcon name="i-lucide-copy" />
      </button>
    </div>
    <DocPreview v-if="!source" :kind="kind" :text="code" :title="lang" class="cpv__doc" :class="`cpv__doc--${kind}`" />
    <pre v-else class="cpv__code"><code>{{ code }}</code></pre>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import DocPreview from '@/components/file/DocPreview.vue'
import DocViewSwitch from '@/components/file/DocViewSwitch.vue'
import { copyTextToClipboard, type FileDocKind } from '@/utils/file'

defineOptions({ name: 'CodePreview' })

const props = defineProps<{ kind: FileDocKind; lang: string; code: string }>()

const { t } = useI18n()
/** 显示源码（打开时是渲染后的样子） */
const source = ref(false)

const copy = async () => {
  await copyTextToClipboard(props.code)
  feedback.success(t('agentWorkspace.common.copied'))
}
</script>

<style scoped lang="scss">
.cpv {
  margin: 8px 0;
  border: 1px solid var(--m-line);
  border-radius: 12px;
  overflow: hidden;
}

.cpv__bar {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 6px 4px 12px;
  font-size: 12px;
  background: var(--m-s2);
}

.cpv__copy {
  width: 26px;
  height: 26px;
}

.cpv__doc--html {
  height: 360px;
  resize: vertical;
}

.cpv__doc--markdown {
  height: auto;
  max-height: 480px;
}

// 代码：外层已经有边框和底色条，代码块本身不再加圆角
.cpv__code {
  margin: 0;
  padding: 10px 12px;
  overflow-x: auto;
  font-size: 12px;
}
</style>
