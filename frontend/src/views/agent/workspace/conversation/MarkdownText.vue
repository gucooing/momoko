<!-- Agent 写的 Markdown：不认 HTML（Agent 的输出不能往页面里注入东西），链接在新窗口打开；指向本机文件的链接
     （file://、盘符或 / 开头的绝对路径）点了在这里打开预览（浏览器不让网页打开本机文件），本机的图片也显示成这样的链接。
     最外层的 html、markdown 代码块单独拿出来，默认显示渲染后的样子（能切到代码）；还在流式输出时（preview 关）照普通代码块显示。 -->
<template>
  <div class="md" @click="onClick">
    <template v-for="(part, i) in parts" :key="i">
      <!-- eslint-disable-next-line vue/no-v-html -->
      <div v-if="part.kind === 'text'" v-html="part.html" />
      <CodePreview v-else :kind="part.kind" :lang="part.lang" :code="part.code" />
    </template>
  </div>
</template>

<script lang="ts">
import MarkdownIt from 'markdown-it'
import { localPathOf } from '../filePreview'

// 所有实例共用一个解析器
const md = new MarkdownIt({ html: false, linkify: true, breaks: true })

// file: 链接默认不认；这里认下来，点了在页面里打开预览（不会真的去访问本机文件）
const validate = md.validateLink.bind(md)
md.validateLink = (url) => /^file:/i.test(url.trim()) || validate(url)

const renderImage = md.renderer.rules.image!
md.renderer.rules.image = (tokens, idx, options, env, self) => {
  const token = tokens[idx]
  const local = token && localPathOf(token.attrGet('src') ?? '')
  if (!token || !local) return renderImage(tokens, idx, options, env, self)
  const alt = self.renderInlineAsText(token.children ?? [], options, env) || local.split(/[\\/]/).pop() || local
  return `<a href="#" data-local-path="${md.utils.escapeHtml(local)}">${md.utils.escapeHtml(alt)}</a>`
}

md.renderer.rules.link_open = (tokens, idx, options, _env, self) => {
  const token = tokens[idx]
  if (!token) return ''
  const local = localPathOf(token.attrGet('href') ?? '')
  if (local) token.attrSet('data-local-path', local)
  else {
    token.attrSet('target', '_blank')
    token.attrSet('rel', 'noopener noreferrer')
  }
  return self.renderToken(tokens, idx, options)
}
</script>

<script setup lang="ts">
import { computed } from 'vue'
import type { FileDocKind } from '@/utils/file'
import { useMessageFiles } from '../filePreview'
import CodePreview from './CodePreview.vue'

defineOptions({ name: 'MarkdownText' })

const props = withDefaults(defineProps<{ text: string; preview?: boolean }>(), { preview: true })

// 本机文件的链接：在页面里打开预览
const files = useMessageFiles()
const onClick = (e: MouseEvent) => {
  const a = (e.target as HTMLElement).closest('a[data-local-path]')
  const path = a?.getAttribute('data-local-path')
  if (!path || !files) return
  e.preventDefault()
  files.open({ name: path.split(/[\\/]/).pop() || path, path })
}

// 能渲染的代码块语言
const DOC_LANGS: Record<string, FileDocKind> = { html: 'html', htm: 'html', markdown: 'markdown', md: 'markdown' }

type Part = { kind: 'text'; html: string } | { kind: FileDocKind; lang: string; code: string }

// 按最外层的 html、markdown 代码块切开：前后的文字照常渲染，代码块交给 CodePreview
const parts = computed<Part[]>(() => {
  if (!props.preview) return [{ kind: 'text', html: md.render(props.text) }]
  const lines = props.text.split('\n')
  const out: Part[] = []
  let from = 0
  const text = (to: number) => {
    if (to > from) out.push({ kind: 'text', html: md.render(lines.slice(from, to).join('\n')) })
  }
  for (const tk of md.parse(props.text, {})) {
    const lang = tk.info.trim().split(/\s+/)[0]?.toLowerCase() ?? ''
    const kind = DOC_LANGS[lang]
    if (tk.type !== 'fence' || tk.level !== 0 || !tk.map || !kind) continue
    text(tk.map[0])
    out.push({ kind, lang, code: tk.content })
    from = tk.map[1]
  }
  text(lines.length)
  return out
})
</script>

<style scoped lang="scss">
.md {
  line-height: 1.7;
  word-break: break-word;

  :deep(p) {
    margin: 0 0 8px;
  }

  :deep(p:last-child) {
    margin-bottom: 0;
  }

  :deep(pre) {
    margin: 8px 0;
    padding: 10px 12px;
    border-radius: 10px;
    overflow-x: auto;
    font-size: 12px;
    background: var(--m-s2);
  }

  :deep(code) {
    font-family: var(--m-mono, ui-monospace, SFMono-Regular, Menlo, Consolas, monospace);
    font-size: 12px;
  }

  :deep(:not(pre) > code) {
    padding: 1px 5px;
    border-radius: 5px;
    background: var(--m-s2);
  }

  :deep(ul),
  :deep(ol) {
    margin: 4px 0 8px;
    padding-left: 22px;
  }

  :deep(a) {
    color: var(--m-p);
  }

  :deep(table) {
    border-collapse: collapse;
  }

  :deep(th),
  :deep(td) {
    padding: 4px 8px;
    border: 1px solid var(--m-line);
  }
}
</style>
