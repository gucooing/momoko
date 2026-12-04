<!-- 一个通行证的全部登录记录（含失败），从新到旧分页。 -->
<template>
  <FormDialog
    :model-value="modelValue"
    :title="t('passportAdmin.logs.title', { name })"
    :width="560"
    :show-footer="false"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <div class="plg">
      <p v-if="loading && !items.length" class="plg__hint">{{ t('passportAdmin.common.loading') }}</p>
      <EmptyState v-else-if="!items.length" icon="HOutline:ClockIcon" :title="t('passportAdmin.logs.empty')" />
      <LoginLogList v-else :items="items" :class="{ 'is-loading': loading }" />
      <Pagination v-if="total > pageSize" v-model:page="page" v-model:page-size="pageSize" :total="total" @change="load" />
    </div>
  </FormDialog>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { listPassportUserLoginLogs } from '@/api/passportAdmin'
import type { PassportAdminLoginLog } from '@/types/v1/passport_admin'
import LoginLogList from './LoginLogList.vue'
import { notifyError } from '../shared'

const props = defineProps<{ modelValue: boolean; userId: string; name: string }>()
const emit = defineEmits<{ 'update:modelValue': [value: boolean] }>()

const { t } = useI18n()
const items = ref<PassportAdminLoginLog[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const loading = ref(false)

const load = async () => {
  loading.value = true
  try {
    const res = await listPassportUserLoginLogs(props.userId, page.value, pageSize.value)
    items.value = res.data.items || []
    total.value = res.data.total || 0
  } catch (e) {
    notifyError(e)
  } finally {
    loading.value = false
  }
}

watch(
  () => props.modelValue,
  (open) => {
    if (!open) return
    page.value = 1
    void load()
  },
)
</script>

<style scoped>
.plg {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.plg__hint {
  margin: 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.is-loading {
  opacity: 0.6;
}
</style>
