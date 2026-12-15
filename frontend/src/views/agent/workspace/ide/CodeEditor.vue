<!-- 代码编辑器（Monaco，打开文件时才下载）：按扩展名认语言，跟着明暗主题；Ctrl+S 保存；能跳到某一行；
     选中几行后能引用到消息里。 -->
<template>
  <div ref="host" class="ce" />
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { monaco } from '@/components/file/monaco'
import { detectMonacoLanguage } from '@/utils/file'
import type { AgentEditorSettings } from '@/types/v1/agent_setting'

defineOptions({ name: 'CodeEditor' })

const props = defineProps<{ path: string; line: number; settings: AgentEditorSettings | null }>()
const text = defineModel<string>({ required: true })
const emit = defineEmits<{ save: []; selection: [from: number, to: number] }>()

const themeStore = useThemeStore()
const host = ref<HTMLElement>()
let editor: monaco.editor.IStandaloneCodeEditor | null = null

const options = () => ({
  fontSize: props.settings?.fontSize ?? 13,
  tabSize: props.settings?.tabSize ?? 2,
  wordWrap: (props.settings?.wordWrap ? 'on' : 'off') as 'on' | 'off',
})

onMounted(() => {
  if (!host.value) return
  editor = monaco.editor.create(host.value, {
    value: text.value,
    language: detectMonacoLanguage(props.path),
    theme: themeStore.isDarkTheme ? 'vs-dark' : 'vs',
    automaticLayout: true,
    minimap: { enabled: false },
    ...options(),
  })
  editor.onDidChangeModelContent(() => {
    const v = editor?.getValue() ?? ''
    if (v !== text.value) text.value = v
  })
  editor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyCode.KeyS, () => emit('save'))
  editor.onDidChangeCursorSelection((e) => {
    const s = e.selection
    if (s.startLineNumber !== s.endLineNumber || s.startColumn !== s.endColumn) emit('selection', s.startLineNumber, s.endLineNumber)
  })
  if (props.line) editor.revealLineInCenter(props.line)
})

// 外面换了内容（重读、别的标签切过来）
watch(text, (v) => {
  if (editor && editor.getValue() !== v) editor.setValue(v)
})
watch(
  () => props.line,
  (l) => {
    if (editor && l) {
      editor.revealLineInCenter(l)
      editor.setPosition({ lineNumber: l, column: 1 })
    }
  },
)
watch(() => props.settings, () => editor?.updateOptions(options()))
watch(
  () => themeStore.isDarkTheme,
  (dark) => monaco.editor.setTheme(dark ? 'vs-dark' : 'vs'),
)

onBeforeUnmount(() => {
  editor?.dispose()
  editor = null
})
</script>

<style scoped lang="scss">
.ce {
  width: 100%;
  height: 100%;
}
</style>
