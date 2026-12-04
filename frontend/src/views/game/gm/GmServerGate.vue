<!-- GM 外壳的状态门：服务器能用（online）时才渲染里面的游戏模块；读取中、读取失败、没接入 MGP、游戏服务端连不上时
     只显示对应的说明，不加载游戏模块，所以不会向连不上的游戏服务端发请求。 -->
<template>
  <slot v-if="gm.state.value === 'online'" />
  <div v-else-if="gm.state.value === 'loading'" class="gsg__loading" aria-busy="true" />
  <EmptyState v-else :icon="view.icon" :title="view.title" :description="view.desc">
    <template v-if="gm.state.value !== 'noMgp'" #action>
      <UButton color="neutral" variant="outline" icon="i-lucide-refresh-cw" @click="gm.refresh()">{{ t('gm.shell.refresh') }}</UButton>
    </template>
  </EmptyState>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useGmServer } from './server'

const { t } = useI18n()
const gm = useGmServer()

const view = computed(() => {
  switch (gm.state.value) {
    case 'error':
      return { icon: 'HOutline:ExclamationTriangleIcon', title: t('gm.shell.loadFailed'), desc: gm.error.value }
    case 'noMgp':
      return { icon: 'HOutline:SignalIcon', title: t('gm.shell.noMgpTitle'), desc: t('gm.shell.noMgpDesc') }
    default: {
      // offline：后端最近一次探测没连上，或者还没探测过
      const unknown = gm.server.value?.state === 'unknown'
      return {
        icon: 'HOutline:SignalSlashIcon',
        title: unknown ? t('gm.shell.uncheckedTitle') : t('gm.shell.offlineTitle'),
        desc: unknown ? t('gm.shell.uncheckedDesc') : t('gm.shell.offlineDesc'),
      }
    }
  }
})
</script>

<style scoped>
.gsg__loading {
  min-height: 240px;
  border-radius: var(--app-radius-lg);
  background: var(--el-fill-color-light);
  opacity: 0.6;
}
</style>
