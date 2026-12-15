<!-- Agent 设置（外壳里的页面）：顶部一排标签（?tab=），切到哪个分区才建哪个、才读它的数据。
     分区定义见 config/pageGroups.ts 的 agentSettings；单独打开的工作区整页里，同一组分区在 SettingsDialog 里。 -->
<template>
  <div class="as">
    <PageHeader :title="t('pageGroup.agentSettings.label')" />
    <SubNavTabs group="agentSettings" />
    <PageGroupHost group="agentSettings" />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import '../agent.scss'

defineOptions({ name: 'AgentSettings' })

const { t } = useI18n()
</script>
