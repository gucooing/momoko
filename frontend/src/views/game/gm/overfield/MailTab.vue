<!-- 开放空间 · 邮件补偿：全服邮件历史（逐页翻，点一封查看）；「写邮件」在弹窗里编写：发给全服（现有玩家和之后进入游戏的玩家都会收到）
     或指定玩家（逐个发送，一个失败不影响其他人），可先试运行。邮件发出后不能撤回。 -->
<template>
  <div class="ofm">
    <PageHeader>
      <template #title>{{ t('gm.tabs.mail') }}</template>
      <template #description>{{ t('ofGm.mail.historyDesc') }}</template>
      <template #actions>
        <AppIconButton icon="HOutline:ArrowPathIcon" :label="t('ofGm.common.refresh')" :box="32" @click="pages.load()" />
        <UButton color="primary" icon="i-lucide-pencil" @click="compose">{{ t('ofGm.mail.compose') }}</UButton>
      </template>
    </PageHeader>

    <p v-if="pages.error.value" class="ofm__error">{{ t('ofGm.common.loadFailed', { msg: pages.error.value }) }}</p>
    <DataTable :columns="columns" :rows="rows" row-key="id" :loading="pages.loading.value" :empty-text="t('ofGm.mail.empty')" @row-click="view">
      <template #cell-items="{ row }">
        <ItemList :list="(row as unknown as GlobalMail).items" compact />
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

    <FormDialog v-model="editing" :title="t('ofGm.mail.compose')" :width="680" :show-footer="false">
      <div class="ofm__form">
        <div class="ofm__seg" role="radiogroup">
          <button
            v-for="k in TARGETS"
            :key="k"
            type="button"
            role="radio"
            :aria-checked="form.target === k"
            :class="{ 'is-on': form.target === k }"
            @click="form.target = k"
          >
            {{ t(`ofGm.mail.target.${k}`) }}
          </button>
        </div>
        <p class="ofm__hint">{{ form.target === 'all' ? t('ofGm.mail.allHint') : t('ofGm.mail.playersHint') }}</p>
        <GmField v-if="form.target === 'players'" :label="t('ofGm.mail.pids')" required>
          <UTextarea v-model="form.pids" :rows="2" />
        </GmField>
        <GmField :label="t('ofGm.form.title')" required>
          <UInput v-model="form.title" :maxlength="64" />
        </GmField>
        <GmField :label="t('ofGm.form.sender')">
          <UInput v-model="form.sender" :maxlength="32" />
        </GmField>
        <GmField :label="t('ofGm.form.content')">
          <UTextarea v-model="form.content" :rows="5" />
        </GmField>
        <GmField :label="t('ofGm.form.items')">
          <ItemEditor v-model="form.items" />
        </GmField>
        <GmField :label="t('ofGm.form.days')" short>
          <UInput v-model.number="form.days" type="number" :min="0" :max="3650" />
        </GmField>
        <p class="ofm__hint">{{ t('ofGm.mail.noRevoke') }}</p>
        <p v-if="formError" class="ofm__error">{{ formError }}</p>
        <p v-if="notice" class="ofm__ok">{{ notice }}</p>
        <div class="ofm__actions">
          <UButton color="neutral" variant="soft" :loading="sending === 'dry'" :disabled="!!sending" @click="send(true)">{{ t('ofGm.common.dryRun') }}</UButton>
          <UButton :loading="sending === 'run'" :disabled="!!sending" @click="send(false)">{{ t('ofGm.mail.send') }}</UButton>
        </div>
      </div>
    </FormDialog>

    <FormDialog v-model="viewing" :title="current?.title || ''" :width="600" :show-footer="false">
      <div v-if="current" class="ofm__form">
        <DescriptionList :items="detail" :columns="2" />
        <div v-if="current.items.length" class="ofm__items">
          <span class="ofm__label">{{ t('ofGm.form.items') }}</span>
          <ItemList :list="current.items" />
        </div>
        <p v-if="current.content" class="ofm__body">{{ current.content }}</p>
      </div>
    </FormDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import * as api from '@/api/overfield'
import { runGmOperation } from '@/api/gameGm'
import type { DataTableColumn } from '@/components/ui/DataTable.vue'
import type { GlobalMail, ItemNum } from '@/types/v1/overfield/types'
import { feedback } from '@/utils/feedback'
import { executionError } from '../runOperation'
import CursorPager from '../ui/CursorPager.vue'
import { useCursorPages } from '../ui/cursorPages'
import GmField from '../ui/GmField.vue'
import { useOverfieldContext } from './context'
import ItemEditor from './ItemEditor.vue'
import ItemList from './ItemList.vue'
import { errorMessage, parsePids, resultOf } from './shared'

const TARGETS = ['all', 'players'] as const
type Target = (typeof TARGETS)[number]
// 指定玩家时一次最多发给的人数（服务端规则）
const MAX_PLAYERS = 200

const { t } = useI18n()
const ctx = useOverfieldContext()

// 服务端不给总数：翻页条只显示第几页
const pages = useCursorPages<GlobalMail>(async (cursor) => {
  const page = await api.listMails(ctx.serverId.value, cursor, 20)
  return { items: page.items, nextCursor: page.nextCursor, total: 0 }
})

const daysText = (days: number) => (days ? t('ofGm.mail.daysValue', { n: days }) : t('ofGm.mail.noExpire'))

const columns = computed<DataTableColumn[]>(() => [
  { key: 'id', title: t('ofGm.mail.cols.id'), width: 90 },
  { key: 'title', title: t('ofGm.mail.cols.title'), minWidth: 180, ellipsis: true },
  { key: 'sender', title: t('ofGm.mail.cols.sender'), width: 140, ellipsis: true },
  { key: 'items', title: t('ofGm.mail.cols.items'), minWidth: 220 },
  { key: 'daysText', title: t('ofGm.mail.cols.days'), width: 120 },
])
const rows = computed(() => pages.items.value.map((m) => ({ ...m, sender: m.sender || '—', daysText: daysText(m.days) })))

// ---------- 写邮件 ----------
const editing = ref(false)
const form = reactive({ target: 'all' as Target, pids: '', title: '', sender: '', content: '', items: [] as ItemNum[], days: 30 })
const formError = ref('')
const notice = ref('')
const sending = ref<'' | 'dry' | 'run'>('')

const compose = () => {
  Object.assign(form, { target: 'all', pids: '', title: '', sender: '', content: '', items: [], days: 30 })
  formError.value = ''
  notice.value = ''
  editing.value = true
}

const send = async (dryRun: boolean) => {
  formError.value = ''
  notice.value = ''
  if (!form.title.trim()) {
    formError.value = t('ofGm.form.required', { field: t('ofGm.form.title') })
    return
  }
  const pids = form.target === 'players' ? parsePids(form.pids) : []
  if (form.target === 'players' && !pids.length) {
    formError.value = t('ofGm.form.required', { field: t('ofGm.mail.pids') })
    return
  }
  if (pids.length > MAX_PLAYERS) {
    formError.value = t('ofGm.mail.tooMany', { n: MAX_PLAYERS })
    return
  }
  sending.value = dryRun ? 'dry' : 'run'
  try {
    const e = await runGmOperation(ctx.serverId.value, 'mail.send', {
      params: {
        target: form.target,
        pids,
        mail: {
          sender: form.sender.trim(),
          title: form.title.trim(),
          content: form.content,
          days: Math.max(0, Math.floor(form.days || 0)),
          items: form.items,
        },
      },
      dryRun,
      summary: { title: form.title.trim() },
    })
    const failed = executionError(e)
    if (failed) {
      formError.value = failed
      return
    }
    const r = resultOf(e)
    if (dryRun) {
      notice.value = form.target === 'all' ? t('ofGm.mail.dryRunAll') : t('ofGm.mail.dryRunPlayers', { n: pids.length })
      return
    }
    if (r.failed?.length) {
      formError.value = t('ofGm.mail.failures', { n: r.failed.length, list: r.failed.map((f) => `${f.pid} ${f.error}`).join('；') })
      notice.value = t('ofGm.mail.sentPlayers', { n: r.sent || 0 })
    } else {
      editing.value = false
    }
    feedback.success(form.target === 'all' ? t('ofGm.mail.sentAll') : t('ofGm.mail.sentPlayers', { n: r.sent || pids.length }))
    if (form.target === 'all') void pages.reset()
  } catch (e) {
    formError.value = errorMessage(e)
  } finally {
    sending.value = ''
  }
}

// ---------- 查看 ----------
const viewing = ref(false)
const current = ref<GlobalMail>()

const view = (row: Record<string, unknown>) => {
  current.value = pages.items.value.find((m) => m.id === row.id)
  viewing.value = !!current.value
}

const detail = computed(() => {
  const m = current.value
  if (!m) return []
  return [
    { label: t('ofGm.mail.cols.id'), value: m.id },
    { label: t('ofGm.mail.cols.sender'), value: m.sender || '—' },
    { label: t('ofGm.mail.cols.days'), value: daysText(m.days) },
  ]
})

void pages.reset()
</script>

<style scoped lang="scss">
.ofm {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.ofm__form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.ofm__seg {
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
.ofm__actions {
  display: flex;
  gap: 8px;
}
.ofm__error {
  margin: 0;
  color: var(--m-bad);
  font-size: 13px;
}
.ofm__ok {
  margin: 0;
  color: var(--m-ok);
  font-size: 13px;
}
.ofm__hint {
  margin: 0;
  color: var(--el-text-color-secondary);
  font-size: 13px;
}
.ofm__items {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.ofm__label {
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.ofm__body {
  margin: 0;
  white-space: pre-wrap;
  word-break: break-word;
  padding: 10px 12px;
  border-radius: var(--app-radius-sm);
  background: var(--el-fill-color-light);
}
</style>
