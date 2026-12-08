<!-- 客户端日志（Momoko）：这个玩家绑定的通行证在这台服务器上传的错误日志（从新到旧）。
     与「客户端日志」是同一个列表和查看器：点一行读全文、在日志里查找、复制全部，行内复制摘要、下载 .log 与删除。
     玩家没有绑定通行证时没有日志。 -->
<template>
  <div class="pv">
    <div class="pv__line">
      <span>{{ t('clientLogs.playerHint', { n: CLIENT_LOG_KEEP }) }}</span>
      <span class="pv__spacer" />
      <AppIconButton icon="HOutline:ArrowPathIcon" :label="t('gmData.common.refresh')" @click="load" />
    </div>
    <div v-if="error" class="pv__error">{{ error }}</div>
    <ClientLogTable
      :items="items"
      :loading="loading"
      :empty-text="userId ? t('clientLogs.emptyPlayer') : t('clientLogs.noPassport')"
      @changed="load"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { listGmClientLogs } from '@/api/gameGm'
import type { GmClientLog } from '@/types/v1/game_gm'
import { getRequestErrorMessage } from '@/utils/request'
import { CLIENT_LOG_KEEP } from '@/views/game/clientLogs'
import ClientLogTable from '@/views/game/components/ClientLogTable.vue'
import { useGakumasContext } from '../../context'
import { usePlayerPage } from '../context'

const { t } = useI18n()
const ctx = useGakumasContext()
const page = usePlayerPage()

const userId = computed(() => page.link.value?.passportUserId || '')
const items = shallowRef<GmClientLog[]>([])
const loading = ref(false)
const error = ref('')
let seq = 0

const load = async () => {
  const id = ++seq
  if (!userId.value) {
    items.value = []
    error.value = ''
    loading.value = false
    return
  }
  loading.value = true
  error.value = ''
  try {
    const { data } = await listGmClientLogs({ serverId: ctx.serverId.value, userId: userId.value, pageSize: 100 })
    if (id === seq) items.value = data.items || []
  } catch (e) {
    if (id === seq) {
      error.value = getRequestErrorMessage(e)
      items.value = []
    }
  } finally {
    if (id === seq) loading.value = false
  }
}
watch([page.version, userId], () => void load(), { immediate: true })
</script>

<style scoped lang="scss">
@use '../shared/views';
</style>
