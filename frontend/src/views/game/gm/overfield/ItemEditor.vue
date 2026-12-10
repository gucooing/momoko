<!-- 开放空间物品列表的编辑（邮件附件、兑换码奖励、锦鲤奖品）：按名称或编号搜索游戏服务端的物品 → 填数量；列表里显示名称。 -->
<template>
  <div class="ofi">
    <ul v-if="modelValue.length" class="ofi__list">
      <li v-for="(it, i) in modelValue" :key="it.id" class="ofi__item">
        <span class="ofi__name">{{ items.name(it.id) || '…' }}</span>
        <span class="ofi__id m-num">#{{ it.id }}</span>
        <input
          class="ofi__num m-num"
          type="number"
          min="1"
          :value="it.num"
          :disabled="disabled"
          :aria-label="t('ofGm.items.num')"
          @input="setNum(i, ($event.target as HTMLInputElement).value)"
        />
        <AppIconButton icon="HOutline:XMarkIcon" :label="t('ofGm.items.remove')" :box="28" :disabled="disabled" @click="remove(i)" />
      </li>
    </ul>
    <p v-else class="ofi__none">{{ t('ofGm.items.none') }}</p>
    <div class="ofi__search">
      <input
        v-model="q"
        type="search"
        :placeholder="t('ofGm.items.search')"
        :disabled="disabled"
        @input="search"
        @focus="search"
        @blur="open = false"
      />
      <ul v-if="open && (hits.length || searched)" class="ofi__hits">
        <li v-for="h in hits" :key="h.id">
          <button type="button" @mousedown.prevent="add(h.id)">
            <span>{{ h.name || `#${h.id}` }}</span>
            <span class="ofi__id m-num">#{{ h.id }}</span>
          </button>
        </li>
        <li v-if="!hits.length" class="ofi__empty">{{ searchError || t('ofGm.items.noMatch') }}</li>
      </ul>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useDebounceFn } from '@vueuse/core'
import type { Item, ItemNum } from '@/types/v1/overfield/types'
import { useOverfieldContext } from './context'
import { errorMessage } from './shared'

const props = withDefaults(defineProps<{ modelValue: ItemNum[]; disabled?: boolean }>(), { disabled: false })
const emit = defineEmits<{ 'update:modelValue': [value: ItemNum[]] }>()
const { t } = useI18n()
const { items } = useOverfieldContext()

const q = ref('')
const hits = ref<Item[]>([])
const open = ref(false)
const searched = ref(false)
const searchError = ref('')

let seq = 0
const search = useDebounceFn(async () => {
  const my = ++seq
  open.value = true
  try {
    const res = await items.search(q.value, 20)
    if (my !== seq) return
    hits.value = res
    searchError.value = ''
  } catch (e) {
    if (my !== seq) return
    hits.value = []
    searchError.value = errorMessage(e)
  } finally {
    if (my === seq) searched.value = true
  }
}, 250)

const add = (id: number) => {
  const list = [...props.modelValue]
  const at = list.findIndex((x) => x.id === id)
  const cur = list[at]
  if (cur) list[at] = { id, num: cur.num + 1 }
  else list.push({ id, num: 1 })
  emit('update:modelValue', list)
  open.value = false
  q.value = ''
}

const setNum = (i: number, v: string) => {
  const cur = props.modelValue[i]
  if (!cur) return
  const list = [...props.modelValue]
  list[i] = { id: cur.id, num: Math.max(1, Math.floor(Number(v) || 1)) }
  emit('update:modelValue', list)
}

const remove = (i: number) => {
  const list = [...props.modelValue]
  list.splice(i, 1)
  emit('update:modelValue', list)
}
</script>

<style scoped lang="scss">
.ofi {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.ofi__list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.ofi__item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  border-radius: var(--app-radius-sm);
  background: var(--el-fill-color-light);
}
.ofi__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ofi__id {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.ofi__num {
  width: 96px;
  height: 30px;
  padding: 0 8px;
  border: 1px solid var(--el-border-color-light);
  border-radius: var(--app-radius-sm);
  background: var(--el-bg-color);
  color: var(--el-text-color-primary);
}
.ofi__none {
  margin: 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.ofi__search {
  position: relative;
  input {
    width: 100%;
    height: 34px;
    padding: 0 10px;
    border: 1px solid var(--el-border-color-light);
    border-radius: var(--app-radius-sm);
    background: var(--el-bg-color);
    color: var(--el-text-color-primary);
    font: inherit;
  }
}
.ofi__hits {
  position: absolute;
  z-index: 20;
  left: 0;
  right: 0;
  top: 38px;
  max-height: 260px;
  overflow: auto;
  margin: 0;
  padding: 4px;
  list-style: none;
  border: 1px solid var(--el-border-color-light);
  border-radius: var(--app-radius-sm);
  background: var(--el-bg-color);
  box-shadow: var(--el-box-shadow-light);
  button {
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 6px 8px;
    border: 0;
    border-radius: var(--app-radius-sm);
    background: transparent;
    color: var(--el-text-color-primary);
    font: inherit;
    text-align: left;
    cursor: pointer;
    &:hover {
      background: var(--el-fill-color-light);
    }
  }
}
.ofi__empty {
  padding: 6px 8px;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
</style>
