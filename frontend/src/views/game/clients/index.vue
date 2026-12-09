<!-- 客户端 Hook（权限 game:hook）：每个游戏、每个平台只有一个 Hook 包。上传的是一个不加密的 Hook 包（.mhook），游戏、平台、客户端版本号和版本从包里读出；
     上传后立即替换这个游戏、平台原来的包（Momoko 为新版本生成密钥并加密，原来的文件和密钥一起删掉），玩家下次启动就用新的。 -->
<template>
  <div class="ch">
    <PageHeader :title="t('clientHook.title')" :description="t('clientHook.description')">
      <template #actions>
        <UButton icon="i-lucide-upload" @click="openUpload">{{ t('clientHook.upload.button') }}</UButton>
      </template>
    </PageHeader>

    <DataTable :columns="columns" :rows="(slots as unknown as Record<string, unknown>[])" :loading="loading" :empty-text="t('clientHook.empty')">
      <template #cell-game="{ row }">
        <span class="ch__name">{{ gameName(slot(row).game) }}</span>
      </template>
      <template #cell-platform="{ row }">
        <span>{{ t(`clientHook.platforms.${slot(row).platform}`) }}</span>
      </template>
      <template #cell-client="{ row }">
        <span v-if="slot(row).hook" class="m-num">{{ slot(row).hook?.client }}</span>
        <span v-else class="ch__sub">—</span>
      </template>
      <template #cell-version="{ row }">
        <span v-if="slot(row).hook" class="ch__stack">
          <span class="m-mono">{{ slot(row).hook?.version }}</span>
          <span class="ch__sub m-num">{{ formatFileSize(slot(row).hook?.size) }}</span>
        </span>
        <StatusPill v-else variant="warning" :label="t('clientHook.none')" />
      </template>
      <template #cell-uploaded="{ row }">
        <span v-if="slot(row).hook" class="ch__stack">
          <span class="tnum">{{ dateTime(slot(row).hook?.uploadTime) }}</span>
          <span class="ch__sub">{{ slot(row).hook?.uploader || t('clientHook.uploaderGone') }}</span>
        </span>
      </template>
      <template #cell-actions="{ row }">
        <UButton v-if="slot(row).hook" size="xs" color="error" variant="outline" @click="confirmDelete(slot(row))">
          {{ t('clientHook.delete') }}
        </UButton>
      </template>
    </DataTable>

    <FormDialog
      v-model="uploadOpen"
      :title="t('clientHook.upload.title')"
      :width="480"
      :loading="uploading"
      :confirm-text="t('clientHook.upload.confirm')"
      :close-on-overlay="!uploading"
      @confirm="submitUpload"
    >
      <div class="ch__form">
        <div class="ch__file">
          <UButton color="neutral" variant="outline" icon="i-lucide-file-up" :disabled="uploading" @click="fileInput?.click()">
            {{ t('clientHook.upload.pick') }}
          </UButton>
          <span class="ch__sub">{{ picked ? `${picked.name} · ${formatFileSize(picked.size)}` : t('clientHook.upload.none') }}</span>
        </div>
        <p v-if="uploadItem" class="ch__sub">{{ t('clientHook.upload.progress', { n: Math.round(uploadItem.progress) }) }}</p>
        <p class="ch__sub">{{ t('clientHook.upload.hint') }}</p>
      </div>
    </FormDialog>
    <input ref="fileInput" type="file" accept=".mhook" hidden @change="onPicked" />
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { createClientHookUpload, deleteClientHook, listClientHooks, saveClientHook } from '@/api/clientHook'
import { uploadOne, useFileUpload } from '@/components/file/useFileUpload'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import type { ClientHookSlot } from '@/types/v1/client_hook_admin'
import { Dialog } from '@/utils/dialog'
import { feedback } from '@/utils/feedback'
import { formatFileSize } from '@/utils/file'
import { notifyError, useGameName, usePassportTime } from '@/views/game/passport/shared'

defineOptions({ name: 'GameClientHooks' })

const { t } = useI18n()
const { dateTime } = usePassportTime()
const gameNameOf = useGameName()

const gameName = (game: string) => gameNameOf(game)
const platformName = (platform: string) => t(`clientHook.platforms.${platform}`)
const slot = (row: Record<string, unknown>) => row as unknown as ClientHookSlot

// —— 列表：每个游戏、每个平台一行 ——
const slots = ref<ClientHookSlot[]>([])
const loading = ref(false)

const columns = computed<DataTableColumn[]>(() => [
  { key: 'game', title: t('clientHook.cols.game'), minWidth: 200 },
  { key: 'platform', title: t('clientHook.cols.platform'), width: 120 },
  { key: 'client', title: t('clientHook.cols.client'), width: 130 },
  { key: 'version', title: t('clientHook.cols.version'), minWidth: 180 },
  { key: 'uploaded', title: t('clientHook.cols.uploaded'), width: 190 },
  { key: 'actions', title: '', width: 100 },
])

const load = async () => {
  loading.value = true
  try {
    slots.value = (await listClientHooks()).data.slots || []
  } catch (e) {
    notifyError(e)
  } finally {
    loading.value = false
  }
}

// —— 上传：替换包里写明的游戏、平台原来的包 ——
const uploadClient = {
  startUpload: (p: { fileName: string; fileSize: number; hash: string }) =>
    createClientHookUpload({ fileName: p.fileName, fileSize: p.fileSize, hash: p.hash }).then(({ data }) => {
      if (!data) throw new Error(t('clientHook.upload.failed'))
      return data
    }),
}
const queue = useFileUpload(() => uploadClient, () => '')
const uploadOpen = ref(false)
const uploading = ref(false)
const picked = ref<File>()
const fileInput = ref<HTMLInputElement>()
const uploadItem = computed(() => (picked.value ? queue.items.value.find((i) => i.file === picked.value) : undefined))

const openUpload = () => {
  picked.value = undefined
  uploadOpen.value = true
}

const onPicked = (e: Event) => {
  const input = e.target as HTMLInputElement
  picked.value = input.files?.[0]
  // 清空，下次选同一个文件也会触发
  input.value = ''
}

const submitUpload = async () => {
  if (!picked.value) {
    feedback.warning(t('clientHook.upload.needFile'))
    return
  }
  uploading.value = true
  try {
    const uploadId = await uploadOne(queue, picked.value, t('clientHook.upload.failed'))
    const saved = (await saveClientHook(uploadId)).data
    feedback.success(t('clientHook.upload.done', { game: gameName(saved.game), platform: platformName(saved.platform), version: saved.version }))
    uploadOpen.value = false
    await load()
  } catch (e) {
    notifyError(e)
  } finally {
    uploading.value = false
  }
}

// —— 删除 ——
const confirmDelete = (s: ClientHookSlot) => {
  Dialog.confirm({
    title: t('clientHook.delete'),
    content: t('clientHook.deleteConfirm', { game: gameName(s.game), platform: platformName(s.platform) }),
    confirmText: t('clientHook.delete'),
    onConfirm: async () => {
      try {
        await deleteClientHook(s.game, s.platform)
        feedback.success(t('clientHook.deleted'))
        await load()
      } catch (e) {
        notifyError(e)
      }
    },
  })
}

onMounted(load)
// 离开页面时停掉还在传的
onBeforeUnmount(() => queue.cancelAll())
</script>

<style scoped>
.ch {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.ch__stack {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}
.ch__name {
  font-weight: 600;
}
.ch__sub {
  font-size: 0.75rem;
  color: var(--el-text-color-secondary);
}
.ch__form {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.ch__file {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
</style>
