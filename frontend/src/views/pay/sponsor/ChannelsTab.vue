<!-- 赞助渠道：通行证赞助页上玩家点开前往的地址（如爱发电），按排序从小到大列出。 -->
<template>
  <div class="spc">
    <div class="spc__bar">
      <UButton icon="i-lucide-plus" @click="openCreate">{{ t('sponsorAdmin.channels.create') }}</UButton>
    </div>

    <DataTable :columns="columns" :rows="(items as unknown as Record<string, unknown>[])" :loading="loading" :empty-text="t('sponsorAdmin.channels.empty')">
      <template #cell-name="{ row }">
        <span class="spc__stack">
          <span class="spc__name">{{ asChannel(row).name }}</span>
          <span v-if="asChannel(row).description" class="spc__sub">{{ asChannel(row).description }}</span>
        </span>
      </template>
      <template #cell-url="{ row }">
        <a class="spc__link m-mono" :href="asChannel(row).url" target="_blank" rel="noopener noreferrer">{{ asChannel(row).url }}</a>
      </template>
      <template #cell-sort="{ row }">
        <span class="tnum">{{ asChannel(row).sort }}</span>
      </template>
      <template #cell-actions="{ row }">
        <span class="spc__actions">
          <UButton size="xs" color="neutral" variant="outline" @click="openEdit(asChannel(row))">{{ t('sponsorAdmin.edit') }}</UButton>
          <UButton size="xs" color="error" variant="outline" @click="confirmDelete(asChannel(row))">{{ t('sponsorAdmin.delete') }}</UButton>
        </span>
      </template>
    </DataTable>

    <FormDialog
      v-model="formOpen"
      :title="editing ? t('sponsorAdmin.channels.editTitle') : t('sponsorAdmin.channels.createTitle')"
      :width="480"
      :loading="saving"
      @confirm="save"
    >
      <div class="spc__form">
        <span class="spc__label">{{ t('sponsorAdmin.channels.name') }}</span>
        <UInput v-model="name" :maxlength="32" :placeholder="t('sponsorAdmin.channels.namePh')" />
        <span class="spc__label">{{ t('sponsorAdmin.channels.url') }}</span>
        <UInput v-model="url" :maxlength="512" placeholder="https://" />
        <span class="spc__label">{{ t('sponsorAdmin.channels.description') }}</span>
        <UTextarea v-model="description" :rows="2" :maxlength="200" :placeholder="t('sponsorAdmin.channels.descriptionPh')" />
        <span class="spc__label">{{ t('sponsorAdmin.sort') }}</span>
        <UInput v-model="sort" inputmode="numeric" />
        <p class="spc__sub">{{ t('sponsorAdmin.sortHint') }}</p>
      </div>
    </FormDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { createSponsorChannel, deleteSponsorChannel, listSponsorChannels, updateSponsorChannel } from '@/api/sponsor'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import type { SponsorChannel } from '@/types/v1/sponsor_admin'
import { Dialog } from '@/utils/dialog'
import { feedback } from '@/utils/feedback'
import { notifyError } from '@/views/game/passport/shared'

const { t } = useI18n()

const items = ref<SponsorChannel[]>([])
const loading = ref(false)

const columns = computed<DataTableColumn[]>(() => [
  { key: 'name', title: t('sponsorAdmin.channels.cols.name'), minWidth: 220 },
  { key: 'url', title: t('sponsorAdmin.channels.cols.url'), minWidth: 240 },
  { key: 'sort', title: t('sponsorAdmin.cols.sort'), width: 90 },
  { key: 'actions', title: '', width: 150 },
])

const asChannel = (row: Record<string, unknown>) => row as unknown as SponsorChannel

const load = async () => {
  loading.value = true
  try {
    items.value = (await listSponsorChannels()).data.items || []
  } catch (e) {
    notifyError(e)
  } finally {
    loading.value = false
  }
}

// —— 添加与编辑 ——
const formOpen = ref(false)
const saving = ref(false)
const editing = ref<SponsorChannel>()
const name = ref('')
const url = ref('')
const description = ref('')
const sort = ref('0')

const openCreate = () => {
  editing.value = undefined
  name.value = ''
  url.value = ''
  description.value = ''
  // 新加的默认排在最后
  sort.value = String(items.value.reduce((max, c) => Math.max(max, c.sort + 1), 0))
  formOpen.value = true
}

const openEdit = (c: SponsorChannel) => {
  editing.value = c
  name.value = c.name
  url.value = c.url
  description.value = c.description
  sort.value = String(c.sort)
  formOpen.value = true
}

const save = async () => {
  if (!name.value.trim()) {
    feedback.warning(t('sponsorAdmin.nameRequired'))
    return
  }
  if (!/^https?:\/\/\S+$/i.test(url.value.trim())) {
    feedback.warning(t('sponsorAdmin.channels.urlInvalid'))
    return
  }
  const sortValue = Number(sort.value.trim() || '0')
  if (!Number.isInteger(sortValue)) {
    feedback.warning(t('sponsorAdmin.sortInvalid'))
    return
  }
  const body = { name: name.value.trim(), url: url.value.trim(), description: description.value.trim(), sort: sortValue }
  saving.value = true
  try {
    if (editing.value) await updateSponsorChannel({ id: editing.value.id, ...body })
    else await createSponsorChannel(body)
    feedback.success(t('sponsorAdmin.saved'))
    formOpen.value = false
    await load()
  } catch (e) {
    notifyError(e)
  } finally {
    saving.value = false
  }
}

// —— 删除 ——
const confirmDelete = (c: SponsorChannel) => {
  Dialog.confirm({
    title: t('sponsorAdmin.channels.deleteTitle'),
    content: t('sponsorAdmin.channels.deleteConfirm', { name: c.name }),
    confirmText: t('sponsorAdmin.delete'),
    onConfirm: async () => {
      try {
        await deleteSponsorChannel(c.id)
        feedback.success(t('sponsorAdmin.deleted'))
        await load()
      } catch (e) {
        notifyError(e)
      }
    },
  })
}

onMounted(load)
</script>

<style scoped>
.spc {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.spc__bar {
  display: flex;
  justify-content: flex-end;
}
.spc__stack {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}
.spc__name {
  font-weight: 600;
}
.spc__sub {
  font-size: 0.75rem;
  color: var(--el-text-color-secondary);
}
.spc__link {
  font-size: 0.8125rem;
  color: var(--m-pInk, var(--el-color-primary));
  word-break: break-all;
}
.spc__link:hover {
  text-decoration: underline;
}
.spc__actions {
  display: flex;
  gap: 6px;
}
.spc__form {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.spc__label {
  font-size: 13px;
  font-weight: 600;
}
</style>
