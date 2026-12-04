<!-- 登录记录列表：时间、方式、成功或失败原因、IP、设备。 -->
<template>
  <div class="pll">
    <div v-for="l in items" :key="l.id" class="pll__row">
      <span class="pll__dot" :class="l.success ? 'is-ok' : 'is-bad'" aria-hidden="true" />
      <span class="pll__main">
        <span class="pll__title">
          <span>{{ t(`passportAdmin.loginMethod.${l.method || 'password'}`) }}</span>
          <span v-if="!l.success" class="pll__bad">{{ l.reason ? passportAdminErrorText(l.reason) : t('passportAdmin.logs.fail') }}</span>
        </span>
        <span class="pll__sub">{{ [l.ip, l.device || deviceLabel(l.deviceType)].filter(Boolean).join(' · ') }}</span>
      </span>
      <span class="pll__time m-num" :title="dateTime(l.time)">{{ ago(l.time) }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { passportAdminErrorText } from '@/api/passportAdmin'
import type { PassportAdminLoginLog } from '@/types/v1/passport_admin'
import { usePassportTime } from '../shared'

defineProps<{ items: PassportAdminLoginLog[] }>()

const { t, te } = useI18n()
const { ago, dateTime } = usePassportTime()

const deviceLabel = (type: string) => (type && te(`passportAdmin.device.${type}`) ? t(`passportAdmin.device.${type}`) : '')
</script>

<style scoped>
.pll {
  display: flex;
  flex-direction: column;
}
.pll__row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 2px;
  border-top: 1px solid var(--el-border-color-lighter);
}
.pll__row:first-child {
  border-top: 0;
}
.pll__dot {
  flex: none;
  width: 8px;
  height: 8px;
  border-radius: 50%;
}
.pll__dot.is-ok {
  background: var(--m-ok);
}
.pll__dot.is-bad {
  background: var(--m-bad);
}
.pll__main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.pll__title {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  font-size: 13px;
  font-weight: 600;
}
.pll__bad {
  color: var(--m-bad);
  font-weight: 500;
}
.pll__sub,
.pll__time {
  font-size: 12px;
  color: var(--el-text-color-secondary);
  overflow-wrap: anywhere;
}
.pll__time {
  flex: none;
}
</style>
