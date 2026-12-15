<!-- 设置 · 运行和进程：空闲多久后结束 Agent 进程。改了马上保存。 -->
<template>
  <section>
    <div class="ag-card">
      <p v-if="!settings" class="ag-empty ag-busy">{{ t('agentSettings.common.loading') }}</p>
      <template v-else>
        <div class="ag-row rn__row">
          <div>
            <div class="ag-row__name">{{ t('agentSettings.run.idleTitle') }}</div>
          </div>
          <div class="ag-seg" role="group" :aria-label="t('agentSettings.run.idleAria')">
            <button v-for="m in IDLE_OPTIONS" :key="m" type="button" :aria-pressed="settings.idleMinutes === m" @click="update({ idleMinutes: m })">
              {{ m ? t('agentSettings.run.minutes', { n: m }) : t('agentSettings.run.never') }}
            </button>
          </div>
        </div>
      </template>
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRunSettings } from '../sessions/useSessions'

defineOptions({ name: 'RunSection' })

const IDLE_OPTIONS = [5, 15, 30, 0]

const { t } = useI18n()
const { settings, update } = useRunSettings()
</script>

<style scoped lang="scss">
.rn__row {
  flex-direction: row;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}
</style>
