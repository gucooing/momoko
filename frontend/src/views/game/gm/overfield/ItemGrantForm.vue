<!-- 开放空间「获取物品」操作的参数：指定物品（按种类与名称查找、多选、逐个填数量），或选中种类的全部物品按最大数量。
     取数与选择的逻辑在 @/games/overfield/grant（用户通行证的同名表单共用），这里只有界面。 -->
<template>
  <div class="ofg">
    <div class="ofg__seg" role="radiogroup">
      <button type="button" role="radio" :aria-checked="!g.all.value" :class="{ 'is-on': !g.all.value }" :disabled="disabled" @click="g.all.value = false">
        {{ t('ofGm.grant.list') }}
      </button>
      <button type="button" role="radio" :aria-checked="g.all.value" :class="{ 'is-on': g.all.value }" :disabled="disabled" @click="g.all.value = true">
        {{ t('ofGm.grant.all') }}
      </button>
    </div>

    <GmField v-if="types.length > 1" :label="t('ofGm.grant.kinds')" :hint="t(g.all.value ? 'ofGm.grant.kindsHintAll' : 'ofGm.grant.kindsHintList')">
      <div class="ofg__chips">
        <button
          v-for="k in types"
          :key="k"
          type="button"
          class="ofg__chip"
          :class="{ 'is-on': g.kinds.value.includes(k) }"
          :aria-pressed="g.kinds.value.includes(k)"
          :disabled="disabled"
          @click="g.toggleKind(k)"
        >
          {{ itemTypeName(k, locale) }}
        </button>
      </div>
    </GmField>

    <p v-if="g.all.value" class="ofg__hint">{{ t('ofGm.grant.allHint') }}</p>

    <template v-else>
      <div class="ofg__bar">
        <input v-model="g.q.value" type="search" class="ofg__input ofg__search" :placeholder="t('ofGm.items.search')" :disabled="disabled" />
        <label class="ofg__default">
          {{ t('ofGm.grant.num') }}
          <input v-model.number="g.num.value" type="number" min="1" :max="GRANT_MAX" class="ofg__input ofg__num m-num" :disabled="disabled" />
        </label>
      </div>

      <div class="ofg__box">
        <ul class="ofg__list">
          <li v-for="it in g.list.value" :key="it.id">
            <label class="ofg__row">
              <input type="checkbox" :checked="g.picked.value.has(it.id)" :disabled="disabled" @change="g.toggle(it.id)" />
              <span class="ofg__name">{{ it.name || `#${it.id}` }}</span>
              <span v-if="types.length > 1" class="ofg__dim">{{ itemTypeName(it.type, locale) }}</span>
              <span class="ofg__dim m-num">#{{ it.id }}</span>
            </label>
          </li>
          <li v-if="!g.list.value.length" class="ofg__empty">
            {{ g.loading.value ? t('ofGm.grant.loading') : g.error.value ? errorMessage(g.error.value) : t('ofGm.items.noMatch') }}
          </li>
        </ul>
        <div v-if="g.list.value.length" class="ofg__foot">
          <span class="ofg__dim m-num">{{ t('ofGm.grant.shown', { n: g.list.value.length, total: g.total.value }) }}</span>
          <span v-if="g.error.value" class="ofg__error">{{ errorMessage(g.error.value) }}</span>
          <UButton size="xs" color="neutral" variant="soft" :disabled="disabled" @click="g.pickShown">{{ t('ofGm.grant.pickShown') }}</UButton>
          <UButton v-if="g.hasMore.value" size="xs" color="neutral" variant="soft" :loading="g.loading.value" :disabled="disabled" @click="g.loadMore">
            {{ t('ofGm.grant.more') }}
          </UButton>
        </div>
      </div>

      <div v-if="g.selected.value.length" class="ofg__box">
        <div class="ofg__foot ofg__foot--head">
          <b class="m-num">{{ t('ofGm.grant.selected', { n: g.selected.value.length }) }}</b>
          <UButton size="xs" color="neutral" variant="soft" :disabled="disabled" @click="g.applyNum">{{ t('ofGm.grant.applyNum') }}</UButton>
          <UButton size="xs" color="neutral" variant="ghost" :disabled="disabled" @click="g.clear">{{ t('ofGm.grant.clear') }}</UButton>
        </div>
        <ul class="ofg__list">
          <li v-for="it in g.selected.value" :key="it.id" class="ofg__row">
            <span class="ofg__name">{{ items.name(it.id) || '…' }}</span>
            <span class="ofg__dim m-num">#{{ it.id }}</span>
            <input
              type="number"
              min="1"
              :max="GRANT_MAX"
              class="ofg__input ofg__num m-num"
              :value="it.num"
              :disabled="disabled"
              :aria-label="t('ofGm.items.num')"
              @change="g.setNum(it.id, ($event.target as HTMLInputElement).value)"
            />
            <AppIconButton icon="HOutline:XMarkIcon" :label="t('ofGm.items.remove')" :box="28" :disabled="disabled" @click="g.remove(it.id)" />
          </li>
        </ul>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { watchEffect } from 'vue'
import { useI18n } from 'vue-i18n'
import { GRANT_MAX, itemTypeName, useItemGrant } from '@/games/overfield/grant'
import GmField from '../ui/GmField.vue'
import { useOverfieldContext } from './context'
import { errorMessage } from './shared'

const props = withDefaults(defineProps<{ types: string[]; disabled?: boolean }>(), { disabled: false })
/** 操作参数，与是否还没有选物品 */
const value = defineModel<{ params: Record<string, unknown>; empty: boolean }>({ required: true })

const { t, locale } = useI18n()
const { items } = useOverfieldContext()
const g = useItemGrant(items, props.types)
watchEffect(() => {
  value.value = { params: g.params.value, empty: g.empty.value }
})
</script>

<style scoped>
.ofg {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
}
.ofg__seg {
  display: inline-flex;
  align-self: flex-start;
  gap: 2px;
  max-width: 100%;
  padding: 3px;
  border-radius: 999px;
  background: var(--el-fill-color-light);
}
.ofg__seg > button {
  min-height: 30px;
  padding: 0 14px;
  border: 0;
  border-radius: 999px;
  background: transparent;
  color: var(--el-text-color-secondary);
  font: inherit;
  font-size: 13px;
  cursor: pointer;
}
.ofg__seg > button.is-on {
  background: var(--el-bg-color);
  color: var(--el-text-color-primary);
  font-weight: 600;
}
.ofg__chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.ofg__chip {
  min-height: 28px;
  padding: 0 12px;
  border: 1px solid var(--el-border-color-light);
  border-radius: 999px;
  background: var(--el-bg-color);
  color: var(--el-text-color-primary);
  font: inherit;
  font-size: 13px;
  cursor: pointer;
}
.ofg__chip.is-on {
  border-color: var(--el-color-primary);
  background: var(--el-color-primary-light-9);
  color: var(--el-color-primary);
}
.ofg__hint {
  margin: 0;
  font-size: 13px;
  line-height: 1.6;
  color: var(--el-text-color-secondary);
}
.ofg__bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 12px;
}
.ofg__default {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.ofg__input {
  height: 32px;
  padding: 0 10px;
  border: 1px solid var(--el-border-color-light);
  border-radius: var(--app-radius-sm);
  background: var(--el-bg-color);
  color: var(--el-text-color-primary);
  font: inherit;
}
.ofg__search {
  flex: 1 1 200px;
  min-width: 0;
}
.ofg__num {
  width: 116px;
}
.ofg__box {
  overflow: hidden;
  border: 1px solid var(--el-border-color-light);
  border-radius: var(--app-radius-sm);
}
.ofg__list {
  max-height: 260px;
  margin: 0;
  padding: 4px;
  overflow: auto;
  list-style: none;
}
.ofg__row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 32px;
  padding: 2px 8px;
  border-radius: var(--app-radius-sm);
}
label.ofg__row {
  cursor: pointer;
}
label.ofg__row:hover {
  background: var(--el-fill-color-light);
}
.ofg__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ofg__dim {
  flex: none;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.ofg__empty {
  padding: 10px 8px;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.ofg__foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  padding: 6px 10px;
  border-top: 1px solid var(--el-border-color-light);
  font-size: 13px;
}
.ofg__foot--head {
  border-top: 0;
  border-bottom: 1px solid var(--el-border-color-light);
}
.ofg__foot > :first-child {
  margin-right: auto;
}
.ofg__error {
  font-size: 12px;
  color: var(--m-bad);
}
</style>
