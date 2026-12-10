<!-- 开放空间玩家详情：/game/gm/:serverId/overfield/players/:pid?tab=…（独立路由）。
     先看服务器状态（GmServerGate），能用时才渲染玩家详情，连不上时不发游戏请求。服务器编号在页面创建时取定：
     编号变了就是另一个页面，会重新创建。 -->
<template>
  <GmServerGate>
    <PlayerPage />
  </GmServerGate>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useRoute } from 'vue-router'
import GmServerGate from '../../GmServerGate.vue'
import { provideGmServer } from '../../server'
import PlayerPage from './PlayerPage.vue'

defineOptions({ name: 'OverfieldGmPlayerView' })

const route = useRoute()
const gm = provideGmServer(ref(String(route.params.serverId || '')))
void gm.refresh()
</script>
