<!-- 账号详情 · 最近登录：最近 5 条登录记录（含失败），「查看全部」打开分页的全部记录。 -->
<template>
  <div class="pul">
    <div class="pul__head">
      <span class="pul__label">{{ t('passportAdmin.logs.recent') }}</span>
      <UButton v-if="total > items.length" size="xs" color="neutral" variant="ghost" @click="allOpen = true">{{ t('passportAdmin.logs.all', { n: total }) }}</UButton>
    </div>
    <p v-if="loaded && !items.length" class="pul__hint">{{ t('passportAdmin.logs.empty') }}</p>
    <LoginLogList v-else :items="items" />
    <LoginLogsDialog v-model="allOpen" :user-id="userId" :name="name" />
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { listPassportUserLoginLogs } from '@/api/passportAdmin'
import type { PassportAdminLoginLog } from '@/types/v1/passport_admin'
import LoginLogList from './LoginLogList.vue'
import LoginLogsDialog from './LoginLogsDialog.vue'
import { notifyError } from '../shared'

const props = defineProps<{ userId: string; name: string }>()

const { t } = useI18n()
const items = ref<PassportAdminLoginLog[]>([])
const total = ref(0)
const loaded = ref(false)
const allOpen = ref(false)

const load = async () => {
  try {
    const res = await listPassportUserLoginLogs(props.userId, 1, 5)
    items.value = res.data.items || []
    total.value = res.data.total || 0
  } catch (e) {
    notifyError(e)
  } finally {
    loaded.value = true
  }
}
onMounted(load)
</script>

<style scoped>
.pul {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.pul__head {
  display: flex;
  align-items: center;
  gap: 8px;
}
.pul__label {
  flex: 1;
  font-size: 12px;
  font-weight: 600;
  color: var(--el-text-color-secondary);
}
.pul__hint {
  margin: 0;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
</style>
