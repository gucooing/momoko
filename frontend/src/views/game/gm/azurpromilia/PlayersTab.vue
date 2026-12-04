<!-- 蓝色星原 · 玩家：共用的玩家列表（GmPlayerList）；勾选后可以直接发邮件、强制下线、封禁、解封，其余去「操作与日志」。 -->
<template>
  <GmPlayerList :batch="BATCH" />
</template>

<script setup lang="ts">
import GmPlayerList from '../ui/GmPlayerList.vue'

defineOptions({ name: 'AzurPlayersTab' })

const BATCH = ['player.mail', 'player.kick', 'player.ban', 'player.unban']
</script>
