<!-- 开放空间的物品列表（自助发邮件的附件）：按名称或编号搜索游戏服务器上的物品 → 填数量；只显示名称。 -->
<template>
  <div class="ofip">
    <ul v-if="modelValue.length" class="ofip__list">
      <li v-for="(it, i) in modelValue" :key="it.id" class="ofip__item">
        <span class="ofip__name">{{ items.name(it.id) || '…' }}</span>
        <input class="ofip__num pp-num" type="number" min="1" :value="it.num" :aria-label="t('game.of.form.num')" @input="setNum(i, ($event.target as HTMLInputElement).value)" />
        <PButton size="sm" variant="ghost" @click="remove(i)">{{ t('game.of.form.remove') }}</PButton>
      </li>
    </ul>
    <p v-else class="pp-hint">{{ t('game.of.form.noItems') }}</p>
    <div class="ofip__search">
      <input v-model="q" type="search" :placeholder="t('game.of.form.searchItem')" @input="search" @focus="search" @blur="open = false" />
      <ul v-if="open && searched" class="ofip__hits">
        <li v-for="h in hits" :key="h.id">
          <button type="button" @mousedown.prevent="add(h.id)">
            <span>{{ h.name || `#${h.id}` }}</span>
            <span class="pp-hint pp-num">#{{ h.id }}</span>
          </button>
        </li>
        <li v-if="!hits.length" class="pp-hint ofip__empty">{{ error || t('game.of.form.noMatch') }}</li>
      </ul>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import PButton from '@passport/components/PButton.vue'
import { errorText } from '@passport/utils/format'
import type { ItemNames } from '@/games/overfield/items'
import type { Item, ItemNum } from '@/types/v1/overfield/types'

const props = defineProps<{ modelValue: ItemNum[]; items: ItemNames }>()
const emit = defineEmits<{ 'update:modelValue': [value: ItemNum[]] }>()
const { t } = useI18n()

const q = ref('')
const hits = ref<Item[]>([])
const open = ref(false)
const searched = ref(false)
const error = ref('')

let seq = 0
let timer: ReturnType<typeof setTimeout> | undefined
const search = () => {
  open.value = true
  clearTimeout(timer)
  timer = setTimeout(async () => {
    const my = ++seq
    try {
      const res = await props.items.search(q.value, 20)
      if (my !== seq) return
      hits.value = res
      error.value = ''
    } catch (e) {
      if (my !== seq) return
      hits.value = []
      error.value = errorText(e)
    } finally {
      if (my === seq) searched.value = true
    }
  }, 250)
}

onBeforeUnmount(() => clearTimeout(timer))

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

<style scoped>
.ofip {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.ofip__list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.ofip__item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  border-radius: 10px;
  background: var(--m-s2);
}
.ofip__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ofip__num {
  width: 88px;
  height: 30px;
  padding: 0 8px;
  border: 1px solid var(--m-line);
  border-radius: 8px;
  background: var(--m-s);
  color: var(--m-ink);
}
.ofip__search {
  position: relative;
}
.ofip__search input {
  width: 100%;
  height: 34px;
  padding: 0 10px;
  border: 1px solid var(--m-line);
  border-radius: 10px;
  background: var(--m-s);
  color: var(--m-ink);
  font: inherit;
}
.ofip__hits {
  position: absolute;
  z-index: 20;
  left: 0;
  right: 0;
  top: 38px;
  max-height: 240px;
  overflow: auto;
  margin: 0;
  padding: 4px;
  list-style: none;
  border: 1px solid var(--m-line);
  border-radius: 10px;
  background: var(--m-s);
}
.ofip__hits button {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 6px 8px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--m-ink);
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.ofip__hits button:hover {
  background: var(--m-s2);
}
.ofip__empty {
  padding: 6px 8px;
}
</style>
