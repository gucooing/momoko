<!-- 分享一个文件或文件夹：新建时选要分享的内容（编辑时不能改），设置提取码或直链（二选一）、有效期、下载次数与启用。
     创建成功切换为详情视图，可复制链接（开了直链时就是直链）与提取码。 -->
<template>
  <FormDialog
    v-model="visible"
    :title="dialogTitle"
    :width="560"
    :loading="saving"
  >
    <!-- 创建成功：展示分享详情，便于复制/转发 -->
    <div v-if="created" class="share-result">
      <div class="share-result__hero">
        <component :is="menuStore.iconComponents['HSolid:CheckCircleIcon']" class="share-result__ico" />
        <div>
          <div class="share-result__title">{{ t('file.share.createdTitle') }}</div>
          <div class="share-result__sub">{{ created.name }}</div>
        </div>
      </div>
      <div class="share-result__list">
        <div class="share-kv">
          <span class="share-kv__label">{{ t('file.share.link') }}</span>
          <div v-if="link" class="share-kv__copy">
            <input class="app-input" :value="link" readonly />
            <UButton color="neutral" variant="soft" size="sm" icon="i-lucide-copy" @click="copy(link)" />
          </div>
          <span v-else class="share-kv__val">
            {{ t('file.share.noSite') }}
            <RouterLink v-if="canSetSite" :to="pageTabTo('settings', 'general')" @click="visible = false">{{ t('file.share.goSettings') }}</RouterLink>
            <template v-else>{{ t('file.share.askAdmin') }}</template>
          </span>
        </div>

        <div v-if="created.code" class="share-kv">
          <span class="share-kv__label">{{ t('file.share.code') }}</span>
          <div class="share-kv__copy">
            <input class="app-input" :value="created.code" readonly />
            <UButton color="neutral" variant="soft" size="sm" icon="i-lucide-copy" @click="copy(created.code)" />
          </div>
        </div>
        <div class="share-kv">
          <span class="share-kv__label">{{ t('file.share.expires') }}</span>
          <span class="share-kv__val">{{ created.expiresAt ? formatTime(created.expiresAt) : t('file.share.never') }}</span>
        </div>
        <div class="share-kv">
          <span class="share-kv__label">{{ t('file.share.maxDownloads') }}</span>
          <span class="share-kv__val">{{ Number(created.maxDownloads) > 0 ? created.maxDownloads : t('file.share.unlimited') }}</span>
        </div>
      </div>
    </div>

    <!-- 表单：新建 / 编辑 -->
    <div v-else class="share-form">
      <div class="app-field">
        <div class="share-picked__head">
          <label class="app-label app-label--required">{{ t('file.share.target') }}</label>
          <button v-if="!isEdit" type="button" class="share-picked__pick" @click="pickerOpen = true">
            <component :is="menuStore.iconComponents['HOutline:FolderPlusIcon']" />
            {{ form.target ? t('file.share.reselect') : t('file.share.pickTarget') }}
          </button>
        </div>
        <div v-if="form.target" class="share-picked" :class="{ 'is-error': pathError }">
          <ul class="share-picked__list">
            <li class="share-picked__item">
              <component :is="menuStore.iconComponents[targetIcon]" class="share-picked__ico" />
              <span class="share-picked__name">{{ baseName(form.target.path) }}</span>
              <span class="share-picked__path" :title="form.target.path">{{ form.target.path }}</span>
            </li>
          </ul>
        </div>
        <button v-else type="button" class="share-picked__empty" @click="pickerOpen = true">
          {{ t('file.share.noTarget') }}
        </button>
        <span v-if="pathError" class="app-field__error">{{ t('file.share.targetRequired') }}</span>
      </div>
      <div class="app-field">
        <label class="app-label">{{ t('file.share.name') }}</label>
        <input v-model="form.name" class="app-input" :placeholder="t('file.share.namePlaceholder')" />
      </div>

      <div class="share-form__grid">
        <div class="app-field">
          <label class="app-label">{{ t('file.share.code') }}</label>
          <div class="share-form__code">
            <input
              v-model="form.code"
              class="app-input m-mono"
              :placeholder="form.direct ? t('file.share.codeOffWithDirect') : t('file.share.codePlaceholder')"
              :disabled="form.direct"
              maxlength="16"
            />
            <button
              type="button"
              class="share-form__dice"
              :disabled="form.direct"
              :aria-label="t('file.share.randomCode')"
              :title="t('file.share.randomCode')"
              @click="randomCode"
            >
              <UIcon name="i-lucide-dices" />
            </button>
          </div>
        </div>
        <div class="app-field">
          <label class="app-label">{{ t('file.share.maxDownloads') }}</label>
          <input v-model.number="form.maxDownloads" class="app-input" type="number" min="0" placeholder="0" />
        </div>
      </div>

      <div class="app-field">
        <label class="app-label">{{ t('file.share.expires') }}</label>
        <div class="share-form__quick" role="group" :aria-label="t('file.share.quickExpire')">
          <button
            v-for="opt in quickExpires"
            :key="opt.days"
            type="button"
            class="share-form__chip"
            :class="{ 'is-on': quickOn(opt.days) }"
            @click="setExpireDays(opt.days)"
          >
            {{ opt.label }}
          </button>
        </div>
        <input v-model="form.expiresAt" class="app-input" type="datetime-local" />
        <span class="share-form__hint">{{ t('file.share.neverPlaceholder') }}</span>
      </div>

      <div class="app-field share-form__switch">
        <span class="share-form__switch-text">
          <label class="app-label">{{ t('file.share.direct') }}</label>
          <span class="share-form__hint">{{ t('file.share.directHint') }}</span>
        </span>
        <AppSwitch :model-value="form.direct" @update:model-value="setDirect" />
      </div>
      <div class="app-field share-form__switch">
        <label class="app-label">{{ t('file.share.enabled') }}</label>
        <AppSwitch v-model="form.enabled" />
      </div>
    </div>

    <FilePicker v-model="pickerOpen" :initial-items="form.target ? [form.target] : []" @confirm="onPick" />

    <template #footer>
      <template v-if="created">
        <UButton color="primary" @click="visible = false">{{ t('file.share.done') }}</UButton>
      </template>
      <template v-else>
        <UButton color="neutral" variant="soft" @click="visible = false">{{ t('system.common.cancel') }}</UButton>
        <UButton color="primary" :loading="saving" @click="save">{{ t('system.common.confirm') }}</UButton>
      </template>
    </template>
  </FormDialog>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import FilePicker from '@/components/file/FilePicker.vue'
import { getBaseName } from '@/utils/file'
import type { PickedFile } from '@/components/file/types'
import { createShareRequest, shareLinkOf, updateShareRequest } from '@/api/share'
import { getPublicLoginConfig } from '@/api/login'
import { pageTabTo } from '@/config/pageGroups'
import { ShareKind, type Share } from '@/types/v1/file'

const props = defineProps<{
  modelValue: boolean
  // 编辑已有分享（分享的内容不能改）
  share?: Share | null
  // 新建时预置的内容（从文件管理里选中的文件或文件夹）
  target?: PickedFile | null
  // 预置内容是不是文件夹
  targetIsDir?: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  saved: []
}>()

const { t } = useI18n()
const menuStore = useMenuStore()

const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit('update:modelValue', v),
})

const isEdit = computed(() => !!props.share)
const dialogTitle = computed(() => {
  if (created.value) return t('file.share.createdTitle')
  return isEdit.value ? t('file.share.editTitle') : t('file.share.createTitle')
})

const saving = ref(false)
const pathError = ref(false)
const created = ref<Share | null>(null)
// 对外地址（常量接口，前端缓存）：分享链接按它拼
const site = ref('')
const canSetSite = computed(() => menuStore.hasButtonPermission('system_config:edit'))
const link = computed(() => (created.value ? shareLinkOf(created.value, site.value) : ''))

// Date → datetime-local 字符串（YYYY-MM-DDTHH:mm，本地时区）
const toLocalInput = (value: Date | string): string => {
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

const defaultForm = () => ({
  target: null as PickedFile | null,
  isDir: false,
  name: '',
  code: '',
  direct: false,
  expiresAt: '' as string,
  maxDownloads: 0,
  enabled: true,
})
const form = reactive(defaultForm())
const baseName = (path: string) => getBaseName(path) || path
const targetIcon = computed(() => (form.isDir ? 'HOutline:FolderIcon' : 'HOutline:DocumentIcon'))

// 直链与提取码二选一：打开直链时清掉提取码。
const setDirect = (on: boolean) => {
  form.direct = on
  if (on) form.code = ''
}

// 快捷有效期：1/3/7/30 天或永久（0）；与 datetime-local 双向一致。
const quickExpires = computed(() => [
  { days: 1, label: t('file.share.days', { n: 1 }) },
  { days: 3, label: t('file.share.days', { n: 3 }) },
  { days: 7, label: t('file.share.days', { n: 7 }) },
  { days: 30, label: t('file.share.days', { n: 30 }) },
  { days: 0, label: t('file.share.forever') },
])
const quickBase = ref(Date.now())
const setExpireDays = (days: number) => {
  quickBase.value = Date.now()
  form.expiresAt = days ? toLocalInput(new Date(quickBase.value + days * 86400000)) : ''
}
const quickOn = (days: number) =>
  days === 0
    ? !form.expiresAt
    : form.expiresAt === toLocalInput(new Date(quickBase.value + days * 86400000))
// 随机提取码：4 位，去掉易混字符。
const randomCode = () => {
  const chars = 'abcdefghjkmnpqrstuvwxyzABCDEFGHJKMNPQRSTUVWXYZ23456789'
  const buf = new Uint32Array(4)
  crypto.getRandomValues(buf)
  form.code = Array.from(buf, (n) => chars[n % chars.length]).join('')
}

// 在文件树里选要分享的文件或文件夹（可选任一来源）。
const pickerOpen = ref(false)
const onPick = (items: PickedFile[]) => {
  const picked = items[0]
  if (!picked) return
  form.target = { sourceId: picked.sourceId, path: picked.path }
  form.isDir = false
  pathError.value = false
}

const formatTime = (v: unknown) => (v ? new Date(v as string).toLocaleString() : '')

const copy = async (text: string) => {
  try {
    await navigator.clipboard.writeText(text)
    feedback.success(t('file.share.copied'))
  } catch {
    feedback.error(t('file.share.copyFailed'))
  }
}

// 弹窗打开时重置/回填（modelValue false→true）
watch(
  () => props.modelValue,
  (open) => {
    if (!open) return
    getPublicLoginConfig()
      .then(({ data }) => (site.value = data?.externalUrl || ''))
      .catch(() => (site.value = ''))
    created.value = null
    pathError.value = false
    Object.assign(form, defaultForm())
    if (props.share) {
      Object.assign(form, {
        target: { sourceId: props.share.sourceId, path: props.share.path },
        isDir: props.share.kind === ShareKind.SHARE_KIND_FOLDER,
        name: props.share.name,
        code: props.share.code,
        direct: props.share.direct,
        expiresAt: props.share.expiresAt ? toLocalInput(props.share.expiresAt as unknown as string) : '',
        maxDownloads: Number(props.share.maxDownloads) || 0,
        enabled: props.share.enabled,
      })
    } else if (props.target) {
      form.target = { sourceId: props.target.sourceId, path: props.target.path }
      form.isDir = !!props.targetIsDir
    }
  },
)

const save = async () => {
  if (!form.target) {
    pathError.value = true
    feedback.warning(t('file.share.targetRequired'))
    return
  }
  saving.value = true
  try {
    const expiresAt = form.expiresAt ? new Date(form.expiresAt) : undefined
    const code = form.direct ? '' : form.code
    if (props.share) {
      await updateShareRequest({
        id: props.share.id,
        name: form.name,
        code,
        direct: form.direct,
        expiresAt,
        maxDownloads: form.maxDownloads,
        enabled: form.enabled,
      })
      feedback.success(t('system.common.editSuccess'))
      visible.value = false
      emit('saved')
    } else {
      const { data } = await createShareRequest({
        sourceId: form.target.sourceId,
        path: form.target.path,
        name: form.name,
        code,
        direct: form.direct,
        expiresAt,
        maxDownloads: form.maxDownloads,
        enabled: form.enabled,
      })
      created.value = data ?? null
      emit('saved')
    }
  } finally {
    saving.value = false
  }
}
</script>

<style scoped lang="scss">
.share-form {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.share-form__grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 14px;
}
.share-form__switch {
  flex-direction: row;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}
.share-form__switch-text {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.share-form__code {
  display: flex;
  gap: 6px;
}
.share-form__code .app-input {
  flex: 1;
  min-width: 0;
}
.share-form__dice {
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 40px;
  border: none;
  border-radius: var(--app-radius-sm);
  background: var(--el-fill-color-light);
  color: var(--el-text-color-secondary);
  cursor: pointer;
}
.share-form__dice:hover {
  background: var(--m-pSoft);
  color: var(--m-pInk);
}
.share-form__dice :deep(svg),
.share-form__dice :deep(.iconify) {
  width: 18px;
  height: 18px;
}
.share-form__quick {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 4px;
}
.share-form__chip {
  min-height: 30px;
  padding: 0 14px;
  border: 1.5px solid var(--el-border-color-light);
  border-radius: 999px;
  background: var(--el-bg-color);
  color: var(--el-text-color-secondary);
  font-size: 0.8125rem;
  font-weight: 600;
  cursor: pointer;
}
.share-form__chip:hover {
  border-color: var(--m-p);
  color: var(--m-pInk);
}
.share-form__chip.is-on {
  border-color: var(--m-ink);
  background: var(--m-ink);
  color: var(--m-bg);
}
.share-form__hint {
  font-size: 0.75rem;
  color: var(--el-text-color-placeholder);
}
.share-picked__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 6px;
}
.share-picked__pick {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px 9px;
  border: 1px solid var(--el-border-color);
  border-radius: var(--app-radius-sm);
  background: var(--el-bg-color);
  color: var(--el-color-primary);
  font-size: 0.78rem;
  cursor: pointer;
  transition: border-color 0.15s, background 0.15s;
}
.share-picked__pick:hover {
  border-color: var(--el-color-primary);
  background: color-mix(in srgb, var(--el-color-primary) 6%, transparent);
}
.share-picked__pick :deep(svg) {
  width: 14px;
  height: 14px;
}
/* 定高滚动容器：多文件不撑破弹窗 */
.share-picked {
  border: 1px solid var(--el-border-color-lighter);
  border-radius: var(--app-radius-sm);
  background: var(--el-fill-color-lighter);
  overflow: hidden;
}
.share-picked.is-error {
  border-color: var(--el-color-danger, #ef4444);
}
.share-picked__list {
  max-height: 148px;
  overflow-y: auto;
  margin: 0;
  padding: 4px;
  list-style: none;
}
.share-picked__item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 5px 6px;
  border-radius: var(--app-radius-xs);
  min-width: 0;
}
.share-picked__item:hover {
  background: var(--el-fill-color-light);
}
.share-picked__ico {
  width: 15px;
  height: 15px;
  flex-shrink: 0;
  color: var(--el-text-color-placeholder);
}
.share-picked__name {
  flex-shrink: 0;
  max-width: 180px;
  font-size: 0.8125rem;
  font-weight: 500;
  color: var(--el-text-color-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.share-picked__path {
  flex: 1;
  min-width: 0;
  font-family: 'Cascadia Code', 'Fira Code', 'JetBrains Mono', Consolas, monospace;
  font-size: 0.7rem;
  color: var(--el-text-color-placeholder);
  text-align: right;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  direction: rtl;
}
.share-picked__empty {
  width: 100%;
  padding: 14px;
  border: 1px dashed var(--el-border-color);
  border-radius: var(--app-radius-sm);
  background: transparent;
  color: var(--el-text-color-placeholder);
  font-size: 0.8125rem;
  cursor: pointer;
  transition: border-color 0.15s;
}
.share-picked__empty:hover {
  border-color: var(--el-color-primary);
  color: var(--el-color-primary);
}
/* 创建成功详情 */
.share-result {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.share-result__hero {
  display: flex;
  align-items: center;
  gap: 12px;
}
.share-result__ico {
  width: 28px;
  height: 28px;
  flex-shrink: 0;
  color: var(--el-color-success, #16a34a);
}
.share-result__title {
  font-size: 0.95rem;
  font-weight: 600;
  color: var(--el-text-color-primary);
}
.share-result__sub {
  font-size: 0.8125rem;
  color: var(--el-text-color-secondary);
}
.share-result__list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.share-kv {
  display: flex;
  align-items: center;
  gap: 12px;
}
.share-kv__label {
  width: 72px;
  flex-shrink: 0;
  font-size: 0.8125rem;
  color: var(--el-text-color-secondary);
}
.share-kv__val {
  font-size: 0.8125rem;
  color: var(--el-text-color-primary);
  font-variant-numeric: tabular-nums;
}
.share-kv__copy {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: 1;
  min-width: 0;
}
@media (width <= 768px) {
  .share-form__grid {
    grid-template-columns: 1fr;
  }
}
</style>
