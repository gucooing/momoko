<!-- 选通行证账号（建指定人邀请用）：输入用户名、昵称或邮箱搜索（最多 8 条），点一下选中或取消；选中的显示成可移除的标签。 -->
<template>
  <div class="ppk">
    <div v-if="modelValue.length" class="ppk__chips">
      <span v-for="u in modelValue" :key="u.id" class="ppk__chip">
        {{ u.name || u.username }}
        <button type="button" class="ppk__chip-x" :aria-label="t('passportAdmin.picker.remove', { name: u.name || u.username })" @click="remove(u.id)">
          <UIcon name="i-lucide-x" />
        </button>
      </span>
    </div>
    <UInput v-model="q" icon="i-lucide-search" :placeholder="t('passportAdmin.picker.search')" />
    <div v-if="q.trim()" class="ppk__results">
      <p v-if="loading && !results.length" class="ppk__sub">{{ t('passportAdmin.common.loading') }}</p>
      <p v-else-if="!results.length" class="ppk__sub">{{ t('passportAdmin.picker.none') }}</p>
      <button v-for="u in results" :key="u.id" type="button" class="ppk__row" :class="{ 'is-on': picked(u.id) }" @click="toggle(u)">
        <PassportAvatar :avatar="u.avatar" :avatar-asset="u.avatarAsset" :name="u.name || u.username" :size="28" />
        <span class="ppk__text">
          <span class="ppk__name">{{ u.name || u.username }}</span>
          <span class="ppk__sub">@{{ u.username }}<template v-if="u.emailMasked"> · {{ u.emailMasked }}</template></span>
        </span>
        <UIcon v-if="picked(u.id)" name="i-lucide-check" class="ppk__check" />
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useDebounceFn } from '@vueuse/core'
import { listPassportUsers } from '@/api/passportAdmin'
import type { PassportAdminUser } from '@/types/v1/passport_admin'
import PassportAvatar from './PassportAvatar.vue'

const props = defineProps<{ modelValue: PassportAdminUser[] }>()
const emit = defineEmits<{ 'update:modelValue': [value: PassportAdminUser[]] }>()

const { t } = useI18n()
const q = ref('')
const results = ref<PassportAdminUser[]>([])
const loading = ref(false)
let seq = 0

const search = async () => {
  const keyword = q.value.trim()
  const id = ++seq
  if (!keyword) {
    results.value = []
    return
  }
  loading.value = true
  try {
    const res = await listPassportUsers({ q: keyword, page: 1, pageSize: 8 })
    if (id !== seq) return
    results.value = res.data.items || []
  } catch {
    if (id === seq) results.value = []
  } finally {
    if (id === seq) loading.value = false
  }
}
const debounced = useDebounceFn(search, 250)
watch(q, () => void debounced())

const picked = (id: string) => props.modelValue.some((u) => u.id === id)
const remove = (id: string) => emit('update:modelValue', props.modelValue.filter((u) => u.id !== id))
const toggle = (u: PassportAdminUser) => {
  emit('update:modelValue', picked(u.id) ? props.modelValue.filter((x) => x.id !== u.id) : [...props.modelValue, u])
}
</script>

<style scoped>
.ppk {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
}
.ppk__chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.ppk__chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-height: 28px;
  padding: 0 4px 0 10px;
  border-radius: 999px;
  background: var(--m-pSoft);
  color: var(--m-pInk);
  font-size: 12px;
  font-weight: 600;
}
.ppk__chip-x {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 20px;
  height: 20px;
  border: 0;
  border-radius: 50%;
  background: transparent;
  color: inherit;
  cursor: pointer;
}
.ppk__results {
  display: flex;
  flex-direction: column;
  max-height: 240px;
  overflow-y: auto;
  border-radius: var(--app-radius);
  border: 1px solid var(--el-border-color-lighter);
}
.ppk__results > p {
  margin: 0;
  padding: 10px 12px;
}
.ppk__row {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 8px 12px;
  border: 0;
  border-top: 1px solid var(--el-border-color-lighter);
  background: transparent;
  color: var(--el-text-color-primary);
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.ppk__row:first-child {
  border-top: 0;
}
.ppk__row:hover,
.ppk__row.is-on {
  background: var(--el-fill-color-light);
}
.ppk__text {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.ppk__name {
  font-size: 13px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ppk__sub {
  font-size: 12px;
  color: var(--el-text-color-secondary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ppk__check {
  flex: none;
  color: var(--m-p);
}
</style>
