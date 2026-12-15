<!-- 把文档渲染出来：Markdown 不认 HTML（文档不能往页面里注入东西），链接在新窗口打开；HTML 放在沙箱里（能跑脚本，
     但和页面不同源，碰不到页面的登录和数据，也不能跳走页面、弹窗），底色按浅色文档来。占满外面给的地方。 -->
<template>
  <iframe v-if="kind === 'html'" class="dp dp--html" :srcdoc="text" sandbox="allow-scripts" referrerpolicy="no-referrer" :title="title" />
  <!-- eslint-disable-next-line vue/no-v-html -->
  <div v-else class="dp dp--md" v-html="html" />
</template>

<script lang="ts">
import MarkdownIt from 'markdown-it'

// 所有实例共用一个解析器
const md = new MarkdownIt({ html: false, linkify: true })

md.renderer.rules.link_open = (tokens, idx, options, _env, self) => {
  tokens[idx]?.attrSet('target', '_blank')
  tokens[idx]?.attrSet('rel', 'noopener noreferrer')
  return self.renderToken(tokens, idx, options)
}
</script>

<script setup lang="ts">
import { computed } from 'vue'
import type { FileDocKind } from '@/utils/file'

defineOptions({ name: 'DocPreview' })

const props = defineProps<{ kind: FileDocKind; text: string; title: string }>()

const html = computed(() => (props.kind === 'markdown' ? md.render(props.text) : ''))
</script>

<style scoped lang="scss">
.dp {
  display: block;
  width: 100%;
  height: 100%;
  min-height: 0;
  border: 0;
}

.dp--html {
  color-scheme: light;
  background: Canvas;
}

.dp--md {
  padding: 20px 28px;
  overflow: auto;
  font-size: 14px;
  line-height: 1.7;
  color: var(--m-ink);
  word-break: break-word;
  background: var(--m-s);

  :deep(h1),
  :deep(h2),
  :deep(h3),
  :deep(h4) {
    margin: 1.2em 0 0.5em;
    line-height: 1.35;
  }

  :deep(h1) {
    font-size: 1.6em;
  }

  :deep(h2) {
    padding-bottom: 0.3em;
    font-size: 1.3em;
    border-bottom: 1px solid var(--m-line);
  }

  :deep(p),
  :deep(ul),
  :deep(ol),
  :deep(blockquote),
  :deep(table),
  :deep(pre) {
    margin: 0 0 0.9em;
  }

  :deep(ul),
  :deep(ol) {
    padding-left: 1.6em;
  }

  :deep(a) {
    color: var(--m-p);
  }

  :deep(code) {
    padding: 1px 5px;
    border-radius: 5px;
    font-family: var(--m-mono, ui-monospace, SFMono-Regular, Menlo, Consolas, monospace);
    font-size: 0.9em;
    background: var(--m-s2);
  }

  :deep(pre) {
    padding: 10px 12px;
    overflow-x: auto;
    border-radius: 10px;
    background: var(--m-s2);

    code {
      padding: 0;
      background: none;
    }
  }

  :deep(blockquote) {
    padding: 0 1em;
    color: var(--m-ink2);
    border-left: 3px solid var(--m-line);
  }

  :deep(table) {
    border-collapse: collapse;
  }

  :deep(th),
  :deep(td) {
    padding: 5px 10px;
    border: 1px solid var(--m-line);
  }

  :deep(img) {
    max-width: 100%;
  }

  :deep(hr) {
    border: 0;
    border-top: 1px solid var(--m-line);
  }
}
</style>
