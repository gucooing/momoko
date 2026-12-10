<!-- 开放空间玩家详情 · 客户端日志：这名玩家所属的通行证在这台服务器上传的错误日志（从新到旧）；与「客户端日志」是同一个列表和查看器。
     玩家不属于任何通行证时没有日志。 -->
<template>
  <AppPanel>
    <div class="ofcl__head">
      <span class="ofcl__hint">{{ t('clientLogs.playerHint', { n: CLIENT_LOG_KEEP }) }}</span>
      <AppIconButton icon="HOutline:ArrowPathIcon" :label="t('ofGm.common.refresh')" :box="32" @click="load" />
    </div>
    <p v-if="error" class="ofcl__error">{{ error }}</p>
    <ClientLogTable :items="items" :loading="loading" :empty-text="userId ? t('clientLogs.emptyPlayer') : t('clientLogs.noPassport')" @changed="load" />
  </AppPanel>
</template>

<script setup lang="ts">
import { ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { listGmClientLogs } from '@/api/gameGm'
import type { GmClientLog } from '@/types/v1/game_gm'
import { getRequestErrorMessage } from '@/utils/request'
import { CLIENT_LOG_KEEP } from '@/views/game/clientLogs'
import ClientLogTable from '@/views/game/components/ClientLogTable.vue'
import { useOverfieldContext } from '../context'

const props = defineProps<{ userId: string }>()

const { t } = useI18n()
const ctx = useOverfieldContext()

const items = shallowRef<GmClientLog[]>([])
const loading = ref(false)
const error = ref('')

const load = async () => {
  if (!props.userId) {
    items.value = []
    return
  }
  loading.value = true
  try {
    const { data } = await listGmClientLogs({ serverId: ctx.serverId.value, userId: props.userId, pageSize: 100 })
    items.value = data.items || []
    error.value = ''
  } catch (e) {
    error.value = getRequestErrorMessage(e)
    items.value = []
  } finally {
    loading.value = false
  }
}

void load()
</script>

<style scoped>
.ofcl__head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}
.ofcl__hint {
  flex: 1;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.ofcl__error {
  margin: 0 0 8px;
  font-size: 13px;
  color: var(--m-bad);
}
</style>
