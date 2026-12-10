<!-- 开放空间 · 玩家：共用的玩家列表（GmPlayerList），多一列世界等级；勾选后可以直接发邮件、强制下线、封禁、解封、限制，
     其余去「操作与日志」。 -->
<template>
  <GmPlayerList :batch="OF_PLAYER_BATCH" :extra-columns="columns">
    <template #cell-worldLevel="{ row }">
      <span class="m-num">{{ (row.raw as Player).worldLevel || '—' }}</span>
    </template>
  </GmPlayerList>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import type { Player } from '@/types/v1/overfield/types'
import GmPlayerList from '../ui/GmPlayerList.vue'
import { OF_PLAYER_BATCH } from './operations'

defineOptions({ name: 'OverfieldPlayersTab' })

const { t } = useI18n()
const columns = computed<DataTableColumn[]>(() => [{ key: 'worldLevel', title: t('ofGm.player.fields.worldLevel'), width: 110 }])
</script>
