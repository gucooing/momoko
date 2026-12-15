<!-- 开放空间自助「获取物品」的参数：指定物品（按种类与名称查找、多选、逐个填数量），或选中种类的全部物品按最大数量。
     取数与选择的逻辑在 @/games/overfield/grant（管理端的表单共用），这里只有界面。 -->
<template>
  <div class="ofgr">
    <div class="pp-seg ofgr__seg">
      <button type="button" :class="{ 'is-on': !g.all.value }" :aria-pressed="!g.all.value" @click="g.all.value = false">{{ t('game.of.grant.list') }}</button>
      <button type="button" :class="{ 'is-on': g.all.value }" :aria-pressed="g.all.value" @click="g.all.value = true">{{ t('game.of.grant.all') }}</button>
    </div>

    <div v-if="types.length > 1" class="ofgr__kinds">
      <div class="ofgr__chips">
        <button
          v-for="k in types"
          :key="k"
          type="button"
          class="pp-chip"
          :class="{ 'is-on': g.kinds.value.includes(k) }"
          :aria-pressed="g.kinds.value.includes(k)"
          @click="g.toggleKind(k)"
        >
          {{ itemTypeName(k, locale) }}
        </button>
      </div>
      <span class="pp-hint">{{ t(g.all.value ? 'game.of.grant.kindsHintAll' : 'game.of.grant.kindsHintList') }}</span>
    </div>

    <p v-if="g.all.value" class="pp-hint ofgr__hint">{{ t('game.of.grant.allHint') }}</p>

    <template v-else>
      <input v-model="g.q.value" type="search" :placeholder="t('game.of.form.searchItem')" @keydown.enter.prevent />
      <label class="ofgr__default">
        <span>{{ t('game.of.grant.num') }}</span>
        <input v-model.number="g.num.value" class="ofgr__num pp-num" type="number" min="1" :max="GRANT_MAX" @keydown.enter.prevent />
      </label>

      <div class="ofgr__box">
        <ul class="ofgr__list">
          <li v-for="it in g.list.value" :key="it.id">
            <label class="ofgr__row">
              <input type="checkbox" :checked="g.picked.value.has(it.id)" @change="g.toggle(it.id)" />
              <span class="ofgr__name">{{ it.name || `#${it.id}` }}</span>
              <span v-if="types.length > 1" class="pp-hint">{{ itemTypeName(it.type, locale) }}</span>
            </label>
          </li>
          <li v-if="!g.list.value.length" class="pp-hint ofgr__empty">
            {{ g.loading.value ? t('game.of.grant.loading') : g.error.value ? errorText(g.error.value) : t('game.of.form.noMatch') }}
          </li>
        </ul>
        <div v-if="g.list.value.length" class="ofgr__foot">
          <span class="pp-hint pp-num">{{ t('game.of.grant.shown', { n: g.list.value.length, total: g.total.value }) }}</span>
          <PButton size="sm" variant="ghost" @click="g.pickShown">{{ t('game.of.grant.pickShown') }}</PButton>
          <PButton v-if="g.hasMore.value" size="sm" variant="ghost" :loading="g.loading.value" @click="g.loadMore">{{ t('game.of.grant.more') }}</PButton>
          <span v-if="g.error.value" class="pp-error">{{ errorText(g.error.value) }}</span>
        </div>
      </div>

      <div v-if="g.selected.value.length" class="ofgr__box">
        <div class="ofgr__foot ofgr__foot--head">
          <b class="pp-num">{{ t('game.of.grant.selected', { n: g.selected.value.length }) }}</b>
          <PButton size="sm" variant="ghost" @click="g.applyNum">{{ t('game.of.grant.applyNum') }}</PButton>
          <PButton size="sm" variant="ghost" @click="g.clear">{{ t('game.of.grant.clear') }}</PButton>
        </div>
        <ul class="ofgr__list">
          <li v-for="it in g.selected.value" :key="it.id" class="ofgr__row">
            <span class="ofgr__name">{{ items.name(it.id) || '…' }}</span>
            <input
              class="ofgr__num pp-num"
              type="number"
              min="1"
              :max="GRANT_MAX"
              :value="it.num"
              :aria-label="t('game.of.form.num')"
              @change="g.setNum(it.id, ($event.target as HTMLInputElement).value)"
              @keydown.enter.prevent
            />
            <PButton size="sm" variant="ghost" @click="g.remove(it.id)">{{ t('game.of.form.remove') }}</PButton>
          </li>
        </ul>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { watchEffect } from 'vue'
import { useI18n } from 'vue-i18n'
import PButton from '@passport/components/PButton.vue'
import { errorText } from '@passport/utils/format'
import { GRANT_MAX, itemTypeName, useItemGrant } from '@/games/overfield/grant'
import type { ItemNames } from '@/games/overfield/items'

const props = defineProps<{ types: string[]; items: ItemNames }>()
/** 操作参数，与是否还没有选物品 */
const value = defineModel<{ params: Record<string, unknown>; empty: boolean }>({ required: true })

const { t, locale } = useI18n()
const g = useItemGrant(props.items, props.types)
watchEffect(() => {
  value.value = { params: g.params.value, empty: g.empty.value }
})
</script>

<style scoped>
.ofgr {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
}
.ofgr__seg {
  align-self: flex-start;
}
.ofgr__kinds {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.ofgr__chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.ofgr__hint {
  margin: 0;
  line-height: 1.6;
}
.ofgr input:not([type='checkbox']) {
  width: 100%;
  height: 34px;
  padding: 0 10px;
  border: 1px solid var(--m-line);
  border-radius: 10px;
  background: var(--m-s);
  color: var(--m-ink);
  font: inherit;
}
.ofgr input.ofgr__num {
  flex: none;
  width: 116px;
}
.ofgr__default {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}
.ofgr__box {
  overflow: hidden;
  border: 1px solid var(--m-line);
  border-radius: 10px;
}
.ofgr__list {
  max-height: 220px;
  margin: 0;
  padding: 4px;
  overflow: auto;
  list-style: none;
}
.ofgr__row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 34px;
  padding: 2px 8px;
  border-radius: 8px;
}
label.ofgr__row {
  cursor: pointer;
}
label.ofgr__row:hover {
  background: var(--m-s2);
}
.ofgr__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ofgr__empty {
  padding: 10px 8px;
}
.ofgr__foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  border-top: 1px solid var(--m-line);
}
.ofgr__foot--head {
  border-top: 0;
  border-bottom: 1px solid var(--m-line);
}
.ofgr__foot > :first-child {
  margin-right: auto;
}
</style>
