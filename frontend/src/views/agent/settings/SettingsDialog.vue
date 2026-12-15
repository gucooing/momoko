<!-- 设置弹窗（单独打开的工作区整页里用）：左边是分区导航，右边一次显示一个分区；分区和外壳里的设置页是同一组
     （config/pageGroups.ts 的 agentSettings）。换分区只在弹窗里换，不改地址。 -->
<template>
  <FormDialog :model-value="true" :title="t(def.labelKey)" :width="1120" :show-footer="false" @update:model-value="emit('close')">
    <div class="sd">
      <nav class="sd__nav" :aria-label="t(def.labelKey)">
        <button
          v-for="tab in tabs"
          :key="tab.key"
          type="button"
          class="sd__item"
          :aria-current="tab.key === current?.key ? 'page' : undefined"
          @click="currentKey = tab.key"
        >
          <UIcon :name="ICONS[tab.key] ?? 'i-lucide-settings'" />
          <span>{{ t(tab.labelKey) }}</span>
        </button>
      </nav>
      <main class="sd__main">
        <component :is="pageTabComponent(current)" v-if="current" :key="current.key" />
      </main>
    </div>
  </FormDialog>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import FormDialog from '@/components/ui/FormDialog.vue'
import { PAGE_GROUPS, pageTabComponent, pickPageTab, visiblePageTabs } from '@/config/pageGroups'
import '../agent.scss'

defineOptions({ name: 'SettingsDialog' })

const props = defineProps<{ tab: string }>()
const emit = defineEmits<{ close: [] }>()

const ICONS: Record<string, string> = {
  agents: 'i-lucide-bot',
  providers: 'i-lucide-key-round',
  mcp: 'i-lucide-plug',
  skills: 'i-lucide-book-open',
  hooks: 'i-lucide-anchor',
  projects: 'i-lucide-folder',
  sessions: 'i-lucide-messages-square',
  run: 'i-lucide-cpu',
  editor: 'i-lucide-code',
}

const { t } = useI18n()
const def = PAGE_GROUPS.agentSettings
const tabs = computed(() => visiblePageTabs(def))
const currentKey = ref(props.tab)
const current = computed(() => pickPageTab(tabs.value, currentKey.value))
</script>

<style scoped lang="scss">
.sd {
  display: flex;
  gap: 20px;
  height: min(72vh, 760px);
}

.sd__nav {
  display: flex;
  flex: none;
  flex-direction: column;
  gap: 2px;
  width: 190px;
  overflow-y: auto;
}

.sd__item {
  display: flex;
  align-items: center;
  gap: 9px;
  height: 34px;
  padding: 0 12px;
  border-radius: 9px;
  color: var(--m-ink2);
  text-align: left;

  &:hover {
    background: var(--m-s2);
  }

  &[aria-current='page'] {
    color: var(--m-pInk);
    background: var(--m-pSoft);
  }
}

.sd__main {
  flex: 1;
  min-width: 0;
  overflow-y: auto;
}
</style>
