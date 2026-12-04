<template>
  <div class="pmc">
    <ListToolbar v-model:keyword="keyword" :placeholder="t('payAdmin.merchants.search')" @search="reload">
      <AppSelect v-model="typeFilter" :options="typeFilterOptions" fit :aria-label="t('payAdmin.merchants.type')" @update:model-value="reload" />
      <UButton v-if="canManage" icon="i-lucide-plus" @click="openCreate">{{ t('payAdmin.merchants.create') }}</UButton>
    </ListToolbar>

    <DataTable :columns="columns" :rows="(items as unknown as Record<string, unknown>[])" :loading="loading" :empty-text="t('payAdmin.merchants.empty')">
      <template #cell-name="{ row }">
        <span class="pmc__stack">
          <span class="pmc__name">{{ asMerchant(row).name }}</span>
          <span class="pmc__sub m-mono">{{ asMerchant(row).merchantNo }}</span>
        </span>
      </template>
      <template #cell-type="{ row }">
        <span>{{ t(`payAdmin.merchants.types.${asMerchant(row).type}`) }}</span>
      </template>
      <template #cell-notify="{ row }">
        <span class="pmc__sub m-mono">{{ asMerchant(row).notifyUrl }}</span>
      </template>
      <template #cell-enabled="{ row }">
        <StatusPill :variant="asMerchant(row).enabled ? 'success' : 'neutral'" :label="t(asMerchant(row).enabled ? 'payAdmin.merchants.on' : 'payAdmin.merchants.off')" />
      </template>
      <template #cell-time="{ row }">
        <span class="tnum">{{ dateTime(asMerchant(row).createTime) }}</span>
      </template>
      <template #cell-actions="{ row }">
        <span v-if="canManage" class="pmc__actions">
          <UButton size="xs" color="neutral" variant="outline" @click="openEdit(asMerchant(row))">{{ t('payAdmin.merchants.edit') }}</UButton>
          <UButton size="xs" color="neutral" variant="outline" @click="confirmReset(asMerchant(row))">{{ t('payAdmin.merchants.reset') }}</UButton>
        </span>
      </template>
    </DataTable>

    <Pagination v-if="total > pageSize" v-model:page="page" v-model:page-size="pageSize" :total="total" @change="load" />

    <FormDialog v-model="formOpen" :title="editing ? t('payAdmin.merchants.editTitle') : t('payAdmin.merchants.createTitle')" :width="480" :loading="saving" @confirm="save">
      <div class="pmc__form">
        <template v-if="!editing">
          <span class="pmc__label">{{ t('payAdmin.merchants.type') }}</span>
          <AppSelect v-model="type" :options="typeOptions" :aria-label="t('payAdmin.merchants.type')" />
        </template>
        <template v-if="type === 'game_server' && !editing">
          <span class="pmc__label">{{ t('payAdmin.merchants.server') }}</span>
          <GameServerPicker v-model="serverId" :selected="server" :search="searchServers" :placeholder="t('payAdmin.merchants.pickServer')" @select="server = $event" />
          <p class="pmc__sub">{{ t('payAdmin.merchants.serverHint') }}</p>
        </template>
        <template v-if="type === 'general'">
          <span class="pmc__label">{{ t('payAdmin.merchants.name') }}</span>
          <UInput v-model="name" :maxlength="64" />
        </template>
        <span class="pmc__label">{{ t('payAdmin.merchants.notifyUrl') }}</span>
        <UInput v-model="notifyUrl" :placeholder="type === 'game_server' ? t('payAdmin.merchants.notifyRootPh') : t('payAdmin.merchants.notifyUrlPh')" />
        <USwitch v-if="editing" v-model="enabled" :label="t('payAdmin.merchants.enabled')" />
        <p class="pmc__sub">{{ t('payAdmin.merchants.formHint') }}</p>
      </div>
    </FormDialog>

    <FormDialog v-model="secretOpen" :title="t('payAdmin.merchants.secretTitle')" :width="560">
      <div class="pmc__form">
        <p class="pmc__sub">{{ t('payAdmin.merchants.secretHint') }}</p>
        <span class="pmc__label">{{ t('payAdmin.merchants.id') }}</span>
        <div class="pmc__copy">
          <code class="m-mono">{{ secret?.merchantNo }}</code>
          <UButton size="xs" color="neutral" variant="ghost" icon="i-lucide-copy" @click="copyText(secret?.merchantNo || '')" />
        </div>
        <span class="pmc__label">{{ t('payAdmin.merchants.merchantPrivateKey') }}</span>
        <div class="pmc__copy">
          <code class="m-mono">{{ secret?.merchantPrivateKey }}</code>
          <UButton size="xs" color="neutral" variant="ghost" icon="i-lucide-copy" @click="copyText(secret?.merchantPrivateKey || '')" />
        </div>
        <span class="pmc__label">{{ t('payAdmin.merchants.platformPublicKey') }}</span>
        <div class="pmc__copy">
          <code class="m-mono">{{ secret?.platformPublicKey }}</code>
          <UButton size="xs" color="neutral" variant="ghost" icon="i-lucide-copy" @click="copyText(secret?.platformPublicKey || '')" />
        </div>
      </div>
      <template #footer>
        <UButton @click="secretOpen = false">{{ t('payAdmin.merchants.secretDone') }}</UButton>
      </template>
    </FormDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { createPayMerchant, listPayMerchants, resetPayMerchantKey, searchPayServers, updatePayMerchant } from '@/api/pay'
import type { GameServerBrief } from '@/types/v1/game_common'
import GameServerPicker from '@/views/game/components/GameServerPicker.vue'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import { useMenuStore } from '@/stores/menu'
import type { PayMerchant, PayMerchantKey } from '@/types/v1/pay'
import { Dialog } from '@/utils/dialog'
import { feedback } from '@/utils/feedback'
import { copyText, notifyError, usePassportTime } from '@/views/game/passport/shared'

const { t } = useI18n()
const { dateTime } = usePassportTime()
const menuStore = useMenuStore()
const canManage = computed(() => menuStore.hasButtonPermission('pay:merchant'))

const items = ref<PayMerchant[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const keyword = ref('')
const typeFilter = ref('')
const loading = ref(false)
const typeFilterOptions = computed(() => ['', 'general', 'game_server'].map((v) => ({ value: v, label: t(`payAdmin.merchants.types.${v || 'all'}`) })))

const columns = computed<DataTableColumn[]>(() => [
  { key: 'name', title: t('payAdmin.merchants.cols.name'), minWidth: 220 },
  { key: 'type', title: t('payAdmin.merchants.cols.type'), width: 120 },
  { key: 'notify', title: t('payAdmin.merchants.cols.notify'), minWidth: 220 },
  { key: 'enabled', title: t('payAdmin.merchants.cols.enabled'), width: 110 },
  { key: 'time', title: t('payAdmin.merchants.cols.time'), width: 170 },
  { key: 'actions', title: '', width: 200 },
])

const asMerchant = (row: Record<string, unknown>) => row as unknown as PayMerchant

const load = async () => {
  loading.value = true
  try {
    const res = (await listPayMerchants({ q: keyword.value.trim(), type: typeFilter.value, page: page.value, pageSize: pageSize.value })).data
    items.value = res.items || []
    total.value = res.total || 0
  } catch (e) {
    notifyError(e)
  } finally {
    loading.value = false
  }
}

const reload = () => {
  page.value = 1
  void load()
}

const formOpen = ref(false)
const saving = ref(false)
const editing = ref<PayMerchant>()
const type = ref('general')
const name = ref('')
const serverId = ref<string>()
const server = ref<GameServerBrief>()
const notifyUrl = ref('')
const enabled = ref(true)

const typeOptions = computed(() => ['general', 'game_server'].map((v) => ({ value: v, label: t(`payAdmin.merchants.types.${v}`) })))
const searchServers = async (q: string) => (await searchPayServers({ q })).data

const openCreate = () => {
  editing.value = undefined
  type.value = 'general'
  name.value = ''
  serverId.value = undefined
  server.value = undefined
  notifyUrl.value = ''
  enabled.value = true
  formOpen.value = true
}

const openEdit = (m: PayMerchant) => {
  editing.value = m
  type.value = m.type
  name.value = m.name
  notifyUrl.value = m.notifyUrl
  enabled.value = m.enabled
  formOpen.value = true
}

const secretOpen = ref(false)
const secret = ref<PayMerchantKey>()

const save = async () => {
  if (type.value === 'general' && !name.value.trim()) {
    feedback.warning(t('payAdmin.merchants.nameRequired'))
    return
  }
  if (type.value === 'game_server' && !editing.value && !serverId.value) {
    feedback.warning(t('payAdmin.merchants.serverRequired'))
    return
  }
  if (!notifyUrl.value.trim()) {
    feedback.warning(t('payAdmin.merchants.notifyUrlRequired'))
    return
  }
  saving.value = true
  try {
    if (editing.value) {
      await updatePayMerchant({ id: editing.value.id, name: name.value.trim(), notifyUrl: notifyUrl.value.trim(), enabled: enabled.value })
      feedback.success(t('payAdmin.merchants.saved'))
    } else {
      secret.value = (
        await createPayMerchant({ type: type.value, name: name.value.trim(), gameServerId: serverId.value || '', notifyUrl: notifyUrl.value.trim() })
      ).data
      secretOpen.value = true
    }
    formOpen.value = false
    await load()
  } catch (e) {
    notifyError(e)
  } finally {
    saving.value = false
  }
}

const confirmReset = (m: PayMerchant) => {
  Dialog.confirm({
    title: t('payAdmin.merchants.resetTitle'),
    content: t('payAdmin.merchants.resetConfirm', { name: m.name }),
    confirmText: t('payAdmin.merchants.reset'),
    cancelText: t('payAdmin.orders.cancel'),
    onConfirm: async () => {
      try {
        secret.value = (await resetPayMerchantKey(m.id)).data
        secretOpen.value = true
      } catch (e) {
        notifyError(e)
      }
    },
  })
}

onMounted(load)
</script>

<style scoped>
.pmc {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.pmc__bar {
  display: flex;
  justify-content: flex-end;
}
.pmc__stack {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}
.pmc__name {
  font-weight: 600;
}
.pmc__sub {
  font-size: 0.75rem;
  color: var(--el-text-color-secondary);
}
.pmc__actions {
  display: flex;
  gap: 6px;
}
.pmc__form {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.pmc__label {
  font-size: 13px;
  font-weight: 600;
}
.pmc__copy {
  display: flex;
  align-items: center;
  gap: 6px;
  word-break: break-all;
}
</style>
