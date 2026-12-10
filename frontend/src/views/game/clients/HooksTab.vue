<!-- 已上传的 Hook 包：每个游戏、每个平台最多一个，只列上传过的。上传的是一个不加密的 Hook 包（.mhook），游戏、平台、客户端版本号和版本
     从包里读出；上传后立即替换这个游戏、平台原来的包（Momoko 为新版本生成密钥并加密，原来的文件和密钥一起删掉），玩家下次启动就用新的。
     上传有两种：上传按钮打开的对话框，或把文件拖到页面上（页面交来 dropped，逐个直接上传）。 -->
<template>
  <div class="ch">
    <p v-if="dropping" class="ch__progress">
      <UIcon name="i-lucide-upload" />
      {{ t('clientHook.upload.dropping', { name: dropping.name, n: Math.round(droppingItem?.progress || 0), left: droppedQueue.length }) }}
    </p>
    <DataTable :columns="columns" :rows="(hooks as unknown as Record<string, unknown>[])" :loading="loading" :empty-text="t('clientHook.empty')">
      <template #cell-game="{ row }">
        <span class="ch__name">{{ gameName(hook(row).game) }}</span>
      </template>
      <template #cell-platform="{ row }">
        <span>{{ platformName(hook(row).platform) }}</span>
      </template>
      <template #cell-client="{ row }">
        <span class="m-num">{{ hook(row).client }}</span>
      </template>
      <template #cell-version="{ row }">
        <span class="ch__stack">
          <span class="m-mono">{{ hook(row).version }}</span>
          <span class="ch__sub m-num">{{ formatFileSize(hook(row).size) }}</span>
        </span>
      </template>
      <template #cell-uploaded="{ row }">
        <span class="ch__stack">
          <span class="tnum">{{ dateTime(hook(row).uploadTime) }}</span>
          <span class="ch__sub">{{ hook(row).uploader || t('clientHook.uploaderGone') }}</span>
        </span>
      </template>
      <template #cell-actions="{ row }">
        <UButton size="xs" color="error" variant="outline" @click="confirmDelete(hook(row))">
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
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { createClientHookUpload, deleteClientHook, listClientHooks, saveClientHook } from '@/api/clientHook'
import { uploadOne, useFileUpload } from '@/components/file/useFileUpload'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import type { ClientHook } from '@/types/v1/client_hook_admin'
import { Dialog } from '@/utils/dialog'
import { feedback } from '@/utils/feedback'
import { formatFileSize } from '@/utils/file'
import { notifyError, useGameName, usePassportTime } from '@/views/game/passport/shared'

const uploadOpen = defineModel<boolean>('uploadOpen', { default: false })
// 拖到页面上的文件：交来后清空，在这里排队逐个上传
const dropped = defineModel<File[]>('dropped', { default: () => [] })

const { t } = useI18n()
const { dateTime } = usePassportTime()
const gameNameOf = useGameName()

const gameName = (game: string) => gameNameOf(game)
const platformName = (platform: string) => t(`clientHook.platforms.${platform}`)
const hook = (row: Record<string, unknown>) => row as unknown as ClientHook

// —— 列表：已上传的包 ——
const hooks = ref<ClientHook[]>([])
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
    hooks.value = (await listClientHooks()).data.hooks || []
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
const uploading = ref(false)
const picked = ref<File>()
const fileInput = ref<HTMLInputElement>()
const uploadItem = computed(() => (picked.value ? queue.items.value.find((i) => i.file === picked.value) : undefined))

// 每次打开都从头选文件
watch(uploadOpen, (open) => {
  if (open) picked.value = undefined
})

const onPicked = (e: Event) => {
  const input = e.target as HTMLInputElement
  picked.value = input.files?.[0]
  // 清空，下次选同一个文件也会触发
  input.value = ''
}

// 上传一个包并替换原来的；成功时刷新列表
const uploadFile = async (file: File) => {
  try {
    const uploadId = await uploadOne(queue, file, t('clientHook.upload.failed'))
    const saved = (await saveClientHook(uploadId)).data
    feedback.success(t('clientHook.upload.done', { game: gameName(saved.game), platform: platformName(saved.platform), version: saved.version }))
    await load()
    return true
  } catch (e) {
    notifyError(e)
    return false
  }
}

const submitUpload = async () => {
  if (!picked.value) {
    feedback.warning(t('clientHook.upload.needFile'))
    return
  }
  uploading.value = true
  try {
    if (await uploadFile(picked.value)) uploadOpen.value = false
  } finally {
    uploading.value = false
  }
}

// —— 拖到页面上的文件：只收 .mhook，逐个上传 ——
const droppedQueue = shallowRef<File[]>([])
const dropping = shallowRef<File>()
const droppingItem = computed(() => (dropping.value ? queue.items.value.find((i) => i.file === dropping.value) : undefined))

const drainDropped = async () => {
  if (dropping.value) return
  for (let file = droppedQueue.value[0]; file; file = droppedQueue.value[0]) {
    droppedQueue.value = droppedQueue.value.slice(1)
    dropping.value = file
    await uploadFile(file)
  }
  dropping.value = undefined
}

watch(
  dropped,
  (files) => {
    if (!files.length) return
    const hooks = files.filter((f) => f.name.toLowerCase().endsWith('.mhook'))
    if (hooks.length < files.length) feedback.warning(t('clientHook.upload.dropOnlyMhook'))
    dropped.value = []
    if (!hooks.length) return
    droppedQueue.value = [...droppedQueue.value, ...hooks]
    void drainDropped()
  },
  { immediate: true },
)

// —— 删除 ——
const confirmDelete = (h: ClientHook) => {
  Dialog.confirm({
    title: t('clientHook.delete'),
    content: t('clientHook.deleteConfirm', { game: gameName(h.game), platform: platformName(h.platform) }),
    confirmText: t('clientHook.delete'),
    onConfirm: async () => {
      try {
        await deleteClientHook(h.game, h.platform)
        feedback.success(t('clientHook.deleted'))
        await load()
      } catch (e) {
        notifyError(e)
      }
    },
  })
}

onMounted(load)
// 离开时停掉还在传的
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
.ch__progress {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  padding: 10px 14px;
  border-radius: var(--app-radius-lg);
  background: var(--m-pSoft);
  color: var(--m-pInk);
  font-size: 0.875rem;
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
