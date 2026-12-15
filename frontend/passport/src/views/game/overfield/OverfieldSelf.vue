<!-- 开放空间 游戏空间 · 自助服务：管理员开放的操作（规则与使用情况）、我的申请、操作记录。操作只作用于我在这台服务器上的号；
     参数与服务端（pkg/mgp/overfield）的操作参数相同。 -->
<template>
  <div class="ofs">
    <p class="pp-hint">{{ t('game.self.banner', { server: serverName, nickname }) }}</p>

    <div class="ofs__main">
      <section class="ofs__fns">
        <div v-for="f in items" :key="f.command" class="pp-card ofs__fn">
          <span class="ofs__fn-title">{{ opTitle(f.command, f.title) }}</span>
          <span v-if="f.playerNote" class="pp-hint">{{ f.playerNote }}</span>
          <div class="ofs__rules">
            <span v-for="r in rules(f)" :key="r" class="pp-tag">{{ r }}</span>
          </div>
          <div class="ofs__fn-foot">
            <span class="pp-hint">{{ stateText(f) }}</span>
            <PButton size="sm" :variant="usable(f) ? 'primary' : 'outline'" :disabled="!usable(f)" @click="open(f)">
              {{ f.needApproval ? t('game.self.apply') : t('game.self.run') }}
            </PButton>
          </div>
        </div>
        <PEmpty v-if="loaded && !items.length" class="pp-card" :title="error || t('game.self.empty')" :description="error ? '' : t('game.self.emptyDesc')" />
      </section>

      <aside class="ofs__aside">
        <div v-for="box in boxes" :key="box.key" class="pp-card ofs__box">
          <span class="ofs__box-head">{{ t(`game.self.${box.key}`) }}</span>
          <ul v-if="box.list.items.length" class="ofs__records">
            <li v-for="r in box.list.items" :key="r.id">
              <span>{{ opTitle(r.command, r.commandTitle) }}</span>
              <span class="pp-hint">{{ statusText(r.status) }} · {{ fmtTime(r.createTime) }}</span>
              <span v-if="r.reviewNote" class="pp-hint">{{ r.reviewNote }}</span>
            </li>
          </ul>
          <span v-else-if="box.list.loaded" class="pp-hint">{{ box.list.error || t(`game.self.${box.key}Empty`) }}</span>
          <PPager
            v-if="box.list.loaded && box.list.total > PAGE"
            :page="box.list.page"
            :total="box.list.total"
            :page-size="PAGE"
            @update:page="(p) => loadBox(box.key, p)"
          />
        </div>
      </aside>
    </div>

    <PDialog :model-value="!!active" :title="active ? opTitle(active.command, active.title) : ''" :width="560" @update:model-value="(v) => !v && (active = null)">
      <form v-if="active" class="ofs__form" @submit.prevent="submit">
        <p v-if="grantTypes.length || ONLINE.includes(active.command)" class="pp-hint">{{ t('game.of.form.needOnline') }}</p>
        <template v-if="active.command === 'player.mail'">
          <PField :label="t('game.of.form.title')"><input v-model="form.title" maxlength="64" /></PField>
          <PField :label="t('game.of.form.content')"><textarea v-model="form.content" rows="3" /></PField>
          <PField :label="t('game.of.form.items')"><OverfieldItemPicker v-model="form.items" :items="itemNames" /></PField>
        </template>
        <OverfieldItemGrant v-else-if="grantTypes.length" v-model="grant" :types="grantTypes" :items="itemNames" />
        <template v-else-if="active.command === 'player.buff'">
          <PField :label="t('game.of.form.buffSystem')">
            <select v-model.number="form.buffSystem">
              <option :value="1">{{ t('game.of.form.buffGlobal') }}</option>
              <option :value="2">{{ t('game.of.form.buffLife') }}</option>
            </select>
          </PField>
          <PField :label="t('game.of.form.buffId')"><input v-model.number="form.buffId" type="number" min="1" /></PField>
          <PField :label="t('game.of.form.buffMinutes')"><input v-model.number="form.buffMinutes" type="number" min="1" /></PField>
        </template>
        <template v-else-if="active.command === 'player.forbid' || active.command === 'player.unforbid'">
          <PField :label="t('game.of.form.forbidType')">
            <select v-model.number="form.forbidType">
              <option v-for="(k, i) in FORBID_TYPES" :key="k" :value="i">{{ t(`game.of.limits.types.${k}`) }}</option>
            </select>
          </PField>
          <template v-if="active.command === 'player.forbid'">
            <label class="ofs__check"><input v-model="form.permanent" type="checkbox" /> {{ t('game.of.form.permanent') }}</label>
            <PField v-if="!form.permanent" :label="t('game.of.form.until')"><input v-model="form.until" type="datetime-local" /></PField>
          </template>
        </template>

        <PField v-if="active.needApproval" :label="t('game.self.reason')" :hint="t('game.self.reasonHint')">
          <textarea v-model="form.reason" rows="2" maxlength="200" />
        </PField>
        <PField v-if="active.needTotp" :label="t('game.self.totpCode')" :hint="t('game.self.totpHint')">
          <input v-model="form.totp" inputmode="numeric" maxlength="6" autocomplete="one-time-code" />
        </PField>
        <p v-if="formError" class="pp-error">{{ formError }}</p>
        <PButton type="submit" variant="primary" block :loading="running">
          {{ active.needApproval ? t('game.self.submitApply') : t('game.self.submit') }}
        </PButton>
      </form>
    </PDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import PButton from '@passport/components/PButton.vue'
import PDialog from '@passport/components/PDialog.vue'
import PEmpty from '@passport/components/PEmpty.vue'
import PField from '@passport/components/PField.vue'
import PPager from '@passport/components/PPager.vue'
import { listGameRecords, listGameRequests, listSelfService, runSelfService } from '@passport/api/passport'
import { useUiStore } from '@passport/stores/ui'
import { errorText, fmtTime, toDate } from '@passport/utils/format'
import { itemTypesOf } from '@/games/overfield/grant'
import type { ItemNames } from '@/games/overfield/items'
import type { ItemNum } from '@/types/v1/overfield/types'
import type { PassportGameRecord, PassportSelfService } from '@/types/v1/passport'
import OverfieldItemGrant from './OverfieldItemGrant.vue'
import OverfieldItemPicker from './OverfieldItemPicker.vue'
import { FORBID_TYPES } from './limits'

const props = defineProps<{ serverId: string; serverName: string; nickname: string; itemNames: ItemNames }>()
const { t, te } = useI18n()
const ui = useUiStore()
const PAGE = 10
// 要求号在线的操作（游戏服务端规则）
const ONLINE = ['player.buff']

const opTitle = (command: string, title: string) => (command && te(`game.of.ops.${command}`) ? t(`game.of.ops.${command}`) : title || command)
const statusText = (s: string) => (te(`game.self.status.${s}`) ? t(`game.self.status.${s}`) : s)

// ---------- 已开放的操作 ----------
const items = ref<PassportSelfService[]>([])
const loaded = ref(false)
const error = ref('')

const loadItems = async () => {
  try {
    items.value = (await listSelfService(props.serverId)).items ?? []
    error.value = ''
  } catch (e) {
    error.value = errorText(e)
  } finally {
    loaded.value = true
  }
}

const usable = (f: PassportSelfService) => f.remaining !== 0 && !f.hasPending

const rules = (f: PassportSelfService) => {
  const out: string[] = []
  if (f.limit > 0) {
    if (!f.periodDays) out.push(t('game.self.perForever', { n: f.limit }))
    else if (f.periodDays === 1) out.push(t('game.self.perDay', { n: f.limit }))
    else out.push(t('game.self.perDays', { d: f.periodDays, n: f.limit }))
  }
  if (f.needApproval) out.push(t('game.self.needApproval'))
  if (f.needTotp) out.push(t('game.self.needTotp'))
  if (!out.length) out.push(t('game.self.unlimited'))
  return out
}

const stateText = (f: PassportSelfService) => {
  if (f.hasPending) return t('game.self.pending')
  const resets = toDate(f.resetsAt)
  if (f.remaining === 0) return resets ? t('game.self.usedUpUntil', { time: fmtTime(resets) }) : t('game.self.usedUp')
  if (f.remaining > 0) return f.periodDays === 1 ? t('game.self.leftToday', { n: f.remaining }) : t('game.self.left', { n: f.remaining })
  if (f.lastUsedAt) return t('game.self.last', { time: fmtTime(f.lastUsedAt), status: statusText(f.lastStatus) })
  return t('game.self.never')
}

// ---------- 我的申请 / 操作记录 ----------
type Box = { items: PassportGameRecord[]; total: number; page: number; loaded: boolean; error: string }
const newBox = (): Box => ({ items: [], total: 0, page: 1, loaded: false, error: '' })
const requests = reactive(newBox())
const records = reactive(newBox())
const boxes = [
  { key: 'requests' as const, list: requests },
  { key: 'records' as const, list: records },
]

const loadBox = async (key: 'requests' | 'records', page = 1) => {
  const box = key === 'requests' ? requests : records
  try {
    const res = await (key === 'requests' ? listGameRequests : listGameRecords)(props.serverId, page, PAGE)
    box.items = res.items
    box.total = res.total
    box.page = page
    box.error = ''
  } catch (e) {
    box.error = errorText(e)
  } finally {
    box.loaded = true
  }
}

// ---------- 执行 ----------
const active = ref<PassportSelfService | null>(null)
const running = ref(false)
const formError = ref('')
const newForm = () => ({
  title: '',
  content: '',
  items: [] as ItemNum[],
  buffSystem: 1,
  buffId: 0,
  buffMinutes: 60,
  forbidType: 0,
  permanent: false,
  until: '',
  reason: '',
  totp: '',
})
const form = reactive(newForm())
const grantTypes = computed(() => itemTypesOf(active.value?.command || ''))
const newGrant = () => ({ params: {} as Record<string, unknown>, empty: true })
const grant = ref(newGrant())

const open = (f: PassportSelfService) => {
  Object.assign(form, newForm())
  grant.value = newGrant()
  formError.value = ''
  active.value = f
}

const required = (field: string) => t('game.self.required', { field })
const untilOf = () => (form.permanent ? 0 : new Date(form.until).getTime() || 0)

/** 操作参数（与服务端 pkg/mgp/overfield 的操作参数相同）；表单没填好时返回要显示的错误。 */
const paramsOf = (f: PassportSelfService): Record<string, unknown> | string => {
  if (itemTypesOf(f.command).length) return grant.value.empty ? t('game.of.grant.pickFirst') : grant.value.params
  switch (f.command) {
    case 'player.mail':
      if (!form.title.trim()) return required(t('game.of.form.title'))
      return { mail: { sender: '', title: form.title.trim(), content: form.content, days: 0, items: form.items } }
    case 'player.buff': {
      const id = Math.floor(form.buffId || 0)
      const seconds = Math.floor(form.buffMinutes || 0) * 60
      if (id <= 0) return required(t('game.of.form.buffId'))
      if (seconds <= 0) return required(t('game.of.form.buffMinutes'))
      return { system: form.buffSystem, id, seconds }
    }
    case 'player.forbid': {
      const until = untilOf()
      if (!form.permanent && until <= Date.now()) return required(t('game.of.form.until'))
      return { type: form.forbidType, until, reason: '' }
    }
    case 'player.unforbid':
      return { type: form.forbidType }
  }
  return {}
}

const submit = async () => {
  const f = active.value
  if (!f) return
  formError.value = ''
  if (f.needTotp && !/^\d{6}$/.test(form.totp.trim())) {
    formError.value = required(t('game.self.totpCode'))
    return
  }
  const params = paramsOf(f)
  if (typeof params === 'string') {
    formError.value = params
    return
  }
  running.value = true
  try {
    const res = await runSelfService(props.serverId, f.command, params, form.reason.trim(), form.totp.trim())
    if (res.status === 'failed') {
      formError.value = res.errorMessage || res.errorCode || statusText(res.status)
    } else {
      ui.toast(res.status === 'pending' ? t('game.self.resultPending') : t('game.self.resultSuccess'), 'ok')
      active.value = null
    }
    void loadItems()
    void loadBox('requests')
    void loadBox('records')
  } catch (e) {
    formError.value = errorText(e)
  } finally {
    running.value = false
  }
}

void loadItems()
void loadBox('requests')
void loadBox('records')
</script>

<style scoped>
.ofs {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.ofs > .pp-hint {
  margin: 0;
}
.ofs__main {
  display: grid;
  grid-template-columns: minmax(0, 2fr) minmax(240px, 1fr);
  gap: 14px;
}
@media (max-width: 860px) {
  .ofs__main {
    grid-template-columns: 1fr;
  }
}
.ofs__fns {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(240px, 1fr));
  gap: 12px;
  align-content: start;
}
.ofs__fn {
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.ofs__fn-title {
  font-weight: 600;
}
.ofs__rules {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.ofs__fn-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: auto;
}
.ofs__aside {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.ofs__box {
  padding: 14px 16px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.ofs__box-head {
  font-weight: 600;
}
.ofs__records {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.ofs__records li {
  display: flex;
  flex-direction: column;
}
.ofs__form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.ofs__form input:not([type='checkbox']),
.ofs__form textarea,
.ofs__form select {
  width: 100%;
  padding: 8px 10px;
  border: 1px solid var(--m-line);
  border-radius: 10px;
  background: var(--m-s);
  color: var(--m-ink);
  font: inherit;
}
.ofs__check {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
</style>
