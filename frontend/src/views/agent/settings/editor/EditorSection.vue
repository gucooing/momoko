<!-- 设置 · 编辑器：IDE 里编辑器的字号、缩进、自动换行、自动保存。改了马上保存。 -->
<template>
  <section>
    <div class="ag-card">
      <p v-if="!settings" class="ag-empty ag-busy">{{ t('agentSettings.common.loading') }}</p>
      <template v-else>
        <div class="ag-row ed__row">
          <span class="ag-row__name">{{ t('agentSettings.editor.fontSize') }}</span>
          <div class="ag-seg" role="group" :aria-label="t('agentSettings.editor.fontSize')">
            <button v-for="n in FONT_SIZES" :key="n" type="button" :aria-pressed="settings.fontSize === n" @click="update({ fontSize: n })">{{ n }}</button>
          </div>
        </div>
        <div class="ag-row ed__row">
          <span class="ag-row__name">{{ t('agentSettings.editor.tabSize') }}</span>
          <div class="ag-seg" role="group" :aria-label="t('agentSettings.editor.tabSize')">
            <button v-for="n in TAB_SIZES" :key="n" type="button" :aria-pressed="settings.tabSize === n" @click="update({ tabSize: n })">{{ n }}</button>
          </div>
        </div>
        <label class="ag-row ed__row">
          <span class="ag-row__name">{{ t('agentSettings.editor.wordWrap') }}</span>
          <input type="checkbox" :checked="settings.wordWrap" @change="update({ wordWrap: !settings.wordWrap })" />
        </label>
        <label class="ag-row ed__row">
          <span>
            <span class="ag-row__name">{{ t('agentSettings.editor.autoSave') }}</span>
          </span>
          <input type="checkbox" :checked="settings.autoSave" @change="update({ autoSave: !settings.autoSave })" />
        </label>
      </template>
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useEditorSettings } from '../sessions/useSessions'

defineOptions({ name: 'EditorSection' })

const FONT_SIZES = [12, 13, 14, 16]
const TAB_SIZES = [2, 4, 8]

const { t } = useI18n()
const { settings, update } = useEditorSettings()
</script>

<style scoped lang="scss">
.ed__row {
  flex-direction: row;
  align-items: center;
  justify-content: space-between;
  cursor: default;
}

.ed__sub {
  display: block;
}
</style>
