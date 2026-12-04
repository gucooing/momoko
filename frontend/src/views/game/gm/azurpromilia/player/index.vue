<!-- 蓝色星原玩家详情：/game/gm/:serverId/azurpromilia/players/:pid?tab=…（独立路由）。
     先看服务器状态（GmServerGate），能用时才渲染玩家详情，连不上时不发游戏请求。 -->
<template>
  <GmServerGate>
    <PlayerPage :key="serverId" />
  </GmServerGate>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import GmServerGate from '../../GmServerGate.vue'
import { provideGmServer } from '../../server'
import PlayerPage from './PlayerPage.vue'

defineOptions({ name: 'AzurGmPlayerView' })

const route = useRoute()
const serverId = computed(() => (typeof route.params.serverId === 'string' ? route.params.serverId : ''))
const serverRef = ref('')
watch(serverId, (id) => {
  if (id) serverRef.value = id
}, { immediate: true })

const gm = provideGmServer(serverRef)
watch(serverRef, () => void gm.refresh(), { immediate: true })
</script>
