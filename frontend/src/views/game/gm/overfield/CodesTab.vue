<!-- 开放空间 · 兑换码：码列表（按码或批次名称搜索，逐页翻）、新建（指定码或按长度随机生成一批，奖励、可用时间、全服可兑换次数）、
     点一个码查看详情：停用 / 恢复、兑换记录。兑换码存在游戏服务端，每名玩家每个码只能兑换一次。 -->
<template>
  <div class="ofc">
    <PageHeader>
      <template #title>{{ t('gm.tabs.codes') }}</template>
      <template #description>{{ t('ofGm.codes.desc') }}</template>
      <template #actions>
        <AppIconButton icon="HOutline:ArrowPathIcon" :label="t('ofGm.common.refresh')" :box="32" @click="pages.load()" />
        <UButton color="primary" icon="i-lucide-plus" @click="startCreate">{{ t('ofGm.codes.create') }}</UButton>
      </template>
    </PageHeader>
    <ListToolbar v-model:keyword="q" :placeholder="t('ofGm.codes.search')" searchable @search="pages.reset()" />

    <p v-if="pages.error.value" class="ofc__error">{{ t('ofGm.common.loadFailed', { msg: pages.error.value }) }}</p>
    <DataTable :columns="columns" :rows="rows" row-key="code" :loading="pages.loading.value" :empty-text="t('ofGm.common.empty')" @row-click="openCode">
      <template #cell-code="{ row }">
        <span class="ofc__code m-num">{{ row.code }}</span>
      </template>
      <template #cell-items="{ row }">
        <ItemList :list="(row as unknown as Code).items" compact />
      </template>
      <template #cell-state="{ row }">
        <StatusPill :variant="stateVariant(String(row.state))" :label="t(`ofGm.codes.state.${row.state}`)" />
      </template>
    </DataTable>
    <CursorPager
      :page="pages.page.value"
      :total="pages.total.value"
      :has-prev="pages.hasPrev.value"
      :has-next="pages.hasNext.value"
      :loading="pages.loading.value"
      @prev="pages.prev()"
      @next="pages.next()"
    />

    <FormDialog v-model="creating" :title="t('ofGm.codes.create')" :width="680" :show-footer="false">
      <div class="ofc__form">
        <GmField :label="t('ofGm.codes.batch')" :hint="t('ofGm.codes.batchHint')">
          <UInput v-model="form.batch" :maxlength="64" />
        </GmField>
        <div class="ofc__seg" role="radiogroup">
          <button
            v-for="k in KINDS"
            :key="k"
            type="button"
            role="radio"
            :aria-checked="form.kind === k"
            :class="{ 'is-on': form.kind === k }"
            @click="setKind(k)"
          >
            {{ t(`ofGm.codes.kind.${k}`) }}
          </button>
        </div>
        <GmField v-if="form.kind === 'given'" :label="t('ofGm.codes.codes')" :hint="t('ofGm.codes.codesHint')" required>
          <UTextarea v-model="form.codes" :rows="3" />
        </GmField>
        <div v-else class="ofc__row">
          <GmField :label="t('ofGm.codes.count')" required>
            <UInput v-model.number="form.count" type="number" :min="1" />
          </GmField>
          <GmField :label="t('ofGm.codes.length')" required>
            <UInput v-model.number="form.length" type="number" :min="6" :max="32" />
          </GmField>
        </div>
        <div class="ofc__row">
          <GmField :label="t('ofGm.codes.maxUses')" :hint="form.kind === 'random' ? t('ofGm.codes.maxUsesRandom') : ''">
            <UInput v-model.number="form.maxUses" type="number" :min="0" />
          </GmField>
          <GmField :label="t('ofGm.codes.startAt')">
            <UInput v-model="form.startAt" type="datetime-local" />
          </GmField>
          <GmField :label="t('ofGm.codes.endAt')">
            <UInput v-model="form.endAt" type="datetime-local" />
          </GmField>
        </div>
        <GmField :label="t('ofGm.codes.items')" required>
          <ItemEditor v-model="form.items" />
        </GmField>
        <p class="ofc__hint">{{ t('ofGm.codes.onePerPlayer') }}</p>
        <p v-if="formError" class="ofc__error">{{ formError }}</p>
        <div v-if="createdCodes.length" class="ofc__created">
          <span>{{ t('ofGm.codes.created', { n: createdCodes.length }) }}</span>
          <UButton size="sm" color="neutral" variant="soft" icon="i-lucide-download" @click="downloadCodes(form.batch, createdCodes)">{{ t('ofGm.codes.export') }}</UButton>
        </div>
        <div class="ofc__actions">
          <UButton :loading="saving" :disabled="saving" @click="create">{{ t('ofGm.codes.create') }}</UButton>
        </div>
      </div>
    </FormDialog>

    <FormDialog v-model="viewing" :title="code?.code || ''" :width="640" :show-footer="false">
      <div v-if="code" class="ofc__form">
        <DescriptionList :items="codeDetail" :columns="2" />
        <div v-if="code.items.length" class="ofc__items">
          <span class="ofc__label">{{ t('ofGm.codes.items') }}</span>
          <ItemList :list="code.items" />
        </div>
        <div class="ofc__actions">
          <UButton color="neutral" variant="soft" :loading="toggling" @click="toggle">
            {{ code.disabled ? t('ofGm.codes.enable') : t('ofGm.codes.disable') }}
          </UButton>
        </div>
        <p v-if="formError" class="ofc__error">{{ formError }}</p>
        <span class="ofc__label">{{ t('ofGm.codes.uses') }}</span>
        <DataTable :columns="useColumns" :rows="useRows" row-key="key" :loading="usesLoading" :empty-text="usesError || t('ofGm.codes.noUses')">
          <template #cell-pid="{ row }">
            <RouterLink v-prefetch="gmPlayerPath(ctx.game.value, ctx.serverId.value, String(row.pid))" class="ofc__link m-num" :to="gmPlayerPath(ctx.game.value, ctx.serverId.value, String(row.pid))">{{ row.pid }}</RouterLink>
          </template>
        </DataTable>
        <p v-if="uses.length >= USES_LIMIT" class="ofc__hint">{{ t('ofGm.codes.usesLimit', { n: USES_LIMIT }) }}</p>
      </div>
    </FormDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import * as api from '@/api/overfield'
import { runGmOperation } from '@/api/gameGm'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import type { Code, CodeUse, ItemNum } from '@/types/v1/overfield/types'
import { feedback } from '@/utils/feedback'
import { gmPlayerPath } from '../links'
import { executionError } from '../runOperation'
import CursorPager from '../ui/CursorPager.vue'
import { useCursorPages } from '../ui/cursorPages'
import GmField from '../ui/GmField.vue'
import { useOverfieldContext } from './context'
import ItemEditor from './ItemEditor.vue'
import ItemList from './ItemList.vue'
import { errorMessage, fmtTime, fromInput, resultOf } from './shared'

const KINDS = ['given', 'random'] as const
type Kind = (typeof KINDS)[number]
const USES_LIMIT = 100

const { t } = useI18n()
const ctx = useOverfieldContext()
const q = ref('')

const pages = useCursorPages<Code>((cursor) => api.listCodes({ serverId: ctx.serverId.value, q: q.value.trim(), cursor, limit: 20 }))

const stateOf = (c: Code) => {
  const now = Date.now()
  if (c.disabled) return 'disabled'
  if (c.endAt && c.endAt <= now) return 'expired'
  if (c.startAt && c.startAt > now) return 'pending'
  if (c.maxUses && c.used >= c.maxUses) return 'usedUp'
  return 'active'
}
const stateVariant = (s: string) => (s === 'active' ? 'success' : s === 'pending' ? 'warning' : 'neutral')
const range = (c: Code) => (c.startAt || c.endAt ? `${fmtTime(c.startAt)} ~ ${fmtTime(c.endAt)}` : t('ofGm.common.anyTime'))
const usesText = (c: Code) => (c.maxUses ? `${c.used} / ${c.maxUses}` : t('ofGm.codes.usedUnlimited', { n: c.used }))

const columns = computed<DataTableColumn[]>(() => [
  { key: 'code', title: t('ofGm.codes.cols.code'), minWidth: 160 },
  { key: 'batch', title: t('ofGm.codes.cols.batch'), minWidth: 120, ellipsis: true },
  { key: 'items', title: t('ofGm.codes.cols.items'), minWidth: 200 },
  { key: 'time', title: t('ofGm.codes.cols.time'), minWidth: 230 },
  { key: 'uses', title: t('ofGm.codes.cols.uses'), width: 120, align: 'right' },
  { key: 'state', title: t('ofGm.codes.cols.state'), width: 100 },
])
const rows = computed(() => pages.items.value.map((c) => ({ ...c, batch: c.batch || '—', time: range(c), uses: usesText(c), state: stateOf(c) })))

// ---------- 新建 ----------
const creating = ref(false)
const saving = ref(false)
const formError = ref('')
const createdCodes = ref<string[]>([])
const newForm = () => ({ batch: '', kind: 'given' as Kind, codes: '', count: 100, length: 10, maxUses: 0, startAt: '', endAt: '', items: [] as ItemNum[] })
const form = reactive(newForm())

const setKind = (k: Kind) => {
  form.kind = k
  form.maxUses = k === 'random' ? 1 : 0
}

const startCreate = () => {
  Object.assign(form, newForm())
  formError.value = ''
  createdCodes.value = []
  creating.value = true
}

const create = async () => {
  formError.value = ''
  createdCodes.value = []
  const codes = form.kind === 'given' ? [...new Set(form.codes.split(/[\s,，]+/).map((s) => s.trim()).filter(Boolean))] : []
  const count = Math.floor(form.count || 0)
  const length = Math.floor(form.length || 0)
  if (form.kind === 'given' && !codes.length) {
    formError.value = t('ofGm.form.required', { field: t('ofGm.codes.codes') })
    return
  }
  if (form.kind === 'random' && (count <= 0 || length < 6 || length > 32)) {
    formError.value = t('ofGm.codes.randomInvalid')
    return
  }
  if (!form.items.length) {
    formError.value = t('ofGm.form.required', { field: t('ofGm.codes.items') })
    return
  }
  saving.value = true
  try {
    const e = await runGmOperation(ctx.serverId.value, 'code.create', {
      params: {
        batch: form.batch.trim(),
        codes,
        count: form.kind === 'random' ? count : 0,
        length: form.kind === 'random' ? length : 0,
        items: form.items,
        startAt: fromInput(form.startAt),
        endAt: fromInput(form.endAt),
        maxUses: Math.max(0, Math.floor(form.maxUses || 0)),
      },
      summary: { batch: form.batch.trim() || codes.slice(0, 3).join(', ') },
    })
    const failed = executionError(e)
    if (failed) {
      formError.value = failed
      return
    }
    createdCodes.value = resultOf(e).codes || []
    feedback.success(t('ofGm.codes.created', { n: createdCodes.value.length }))
    void pages.reset()
  } catch (e) {
    formError.value = errorMessage(e)
  } finally {
    saving.value = false
  }
}

const downloadCodes = (name: string, list: string[]) => {
  const blob = new Blob([list.join('\n') + '\n'], { type: 'text/plain;charset=utf-8' })
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = `${name.trim() || 'codes'}.txt`
  a.click()
  setTimeout(() => URL.revokeObjectURL(a.href), 1000)
}

// ---------- 详情 ----------
const viewing = ref(false)
const code = ref<Code>()
const toggling = ref(false)
const uses = shallowRef<CodeUse[]>([])
const usesLoading = ref(false)
const usesError = ref('')

const loadUses = async (c: string) => {
  usesLoading.value = true
  usesError.value = ''
  try {
    const page = await api.listCodeUses(ctx.serverId.value, c, USES_LIMIT)
    if (code.value?.code === c) uses.value = page.items
  } catch (e) {
    usesError.value = t('ofGm.common.loadFailed', { msg: errorMessage(e) })
    uses.value = []
  } finally {
    usesLoading.value = false
  }
}

const openCode = (row: Record<string, unknown>) => {
  code.value = pages.items.value.find((c) => c.code === row.code)
  if (!code.value) return
  formError.value = ''
  uses.value = []
  viewing.value = true
  void loadUses(code.value.code)
}

const codeDetail = computed(() => {
  const c = code.value
  if (!c) return []
  return [
    { label: t('ofGm.codes.cols.state'), value: t(`ofGm.codes.state.${stateOf(c)}`) },
    { label: t('ofGm.codes.cols.batch'), value: c.batch || '—' },
    { label: t('ofGm.codes.cols.time'), value: range(c) },
    { label: t('ofGm.codes.cols.uses'), value: usesText(c) },
  ]
})

const useColumns = computed<DataTableColumn[]>(() => [
  { key: 'pid', title: t('ofGm.codes.player'), minWidth: 160 },
  { key: 'at', title: t('ofGm.codes.usedAt'), width: 180 },
])
const useRows = computed(() => uses.value.map((u, i) => ({ key: `${u.pid}:${i}`, pid: u.pid, at: fmtTime(u.usedAt) })))

const toggle = async () => {
  const c = code.value
  if (!c) return
  toggling.value = true
  formError.value = ''
  try {
    const e = await runGmOperation(ctx.serverId.value, c.disabled ? 'code.enable' : 'code.disable', { params: { code: c.code }, summary: { code: c.code } })
    const failed = executionError(e)
    if (failed) {
      formError.value = failed
      return
    }
    code.value = { ...c, disabled: !c.disabled }
    feedback.success(c.disabled ? t('ofGm.codes.enabled') : t('ofGm.codes.disabled'))
    void pages.load()
  } catch (e) {
    formError.value = errorMessage(e)
  } finally {
    toggling.value = false
  }
}

void pages.reset()
</script>

<style scoped lang="scss">
.ofc {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.ofc__form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.ofc__row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 12px;
}
.ofc__seg {
  display: inline-flex;
  gap: 4px;
  padding: 3px;
  border-radius: var(--app-radius-pill);
  background: var(--el-fill-color-light);
  align-self: flex-start;
  button {
    padding: 4px 14px;
    border: 0;
    border-radius: var(--app-radius-pill);
    background: transparent;
    color: var(--el-text-color-secondary);
    font: inherit;
    cursor: pointer;
    &.is-on {
      background: var(--el-bg-color);
      color: var(--el-text-color-primary);
    }
  }
}
.ofc__code {
  font-weight: 600;
}
.ofc__link {
  color: var(--m-link);
  text-decoration: none;
}
.ofc__actions {
  display: flex;
  gap: 8px;
}
.ofc__created {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 13px;
}
.ofc__hint {
  margin: 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.ofc__error {
  margin: 0;
  color: var(--m-bad);
  font-size: 13px;
}
.ofc__items {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.ofc__label {
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
</style>
