<!-- 游戏空间 · 自助服务：管理员开放的指令（规则与使用情况）、兑换码、我的申请、操作记录。 -->
<template>
  <div class="gsv">
    <div class="gsv__banner">
      <ShieldCheckIcon aria-hidden="true" />
      <span>{{ t('game.self.banner', { server: ctx.data.value?.game?.server?.name || '', nickname: nickname }) }}</span>
    </div>

    <div class="gsv__main">
      <section class="gsv__fns">
        <div v-for="(f, i) in items" :key="f.command" class="pp-card gsv__fn">
          <div class="gsv__fn-head">
            <span class="gsv__fn-icon pp-sticker" :style="{ transform: `rotate(${tilt(i)}deg)` }">
              <SparklesIcon aria-hidden="true" />
            </span>
            <span class="gsv__fn-text">
              <span class="gsv__fn-title">{{ opTitle(f.command, f.title) }}</span>
              <span v-if="f.playerNote" class="pp-hint">{{ f.playerNote }}</span>
            </span>
          </div>
          <div class="gsv__rules">
            <span v-for="r in rules(f)" :key="r" class="pp-tag">{{ r }}</span>
          </div>
          <div class="gsv__fn-foot">
            <span class="gsv__state" :class="`is-${stateOf(f).tone}`">{{ stateOf(f).text }}</span>
            <PButton size="sm" :variant="usable(f) ? 'primary' : 'outline'" :disabled="!usable(f)" @click="active = f">
              {{ f.needApproval ? t('game.self.apply') : t('game.self.run') }}
            </PButton>
          </div>
        </div>
        <PEmpty
          v-if="loaded && !items.length"
          class="pp-card gsv__empty"
          :icon="SparklesIcon"
          :title="error || t('game.self.empty')"
          :description="error ? '' : t('game.self.emptyDesc')"
        />
      </section>

      <aside class="gsv__aside">
        <div class="pp-card gsv__box">
          <span class="gsv__box-head">
            <TicketIcon aria-hidden="true" />
            {{ t('game.self.redeem') }}
          </span>
          <form class="gsv__redeem" @submit.prevent="redeem">
            <input
              v-model="code"
              class="pp-mono"
              type="text"
              :placeholder="t('game.self.redeemPlaceholder')"
              :aria-label="t('game.self.redeem')"
              autocomplete="off"
              maxlength="64"
            />
            <PButton type="submit" variant="ink" size="sm" :loading="redeeming" :disabled="!code.trim()">{{ t('game.self.redeemBtn') }}</PButton>
          </form>
          <div v-if="redeemResult" class="gsv__rr" :class="redeemResult.result === 'success' ? 'is-ok' : 'is-bad'">
            <span>{{ redeemText(redeemResult.result) }}</span>
            <span v-if="redeemResult.rewards.length" class="gsv__rewards">
              <span v-for="(r, i) in redeemResult.rewards" :key="i" class="gsv__reward">
                <span class="gsv__reward-img"><GameImage :src="ctx.resourceImage(r.resourceType, r.resourceId)" /></span>
                {{ ctx.resourceName(r.resourceType, r.resourceId) || t('game.unnamed') }} ×{{ fmtNum(r.quantity) }}
              </span>
            </span>
          </div>
          <span v-if="redeemError" class="gsv__rr is-bad">{{ redeemError }}</span>
          <span class="pp-hint">{{ t('game.self.redeemHint') }}</span>
        </div>

        <div class="pp-card gsv__box">
          <span class="gsv__box-head">{{ t('game.self.requests') }}</span>
          <div v-if="requests.items.length" class="pp-rows">
            <div v-for="r in requests.items" :key="r.id" class="gsv__row">
              <span class="gsv__row-text">
                <span class="gsv__row-t">{{ opTitle(r.command, r.commandTitle) }}</span>
                <span class="pp-hint">{{ requestLine(r) }}</span>
                <span v-if="r.reviewNote" class="pp-hint">{{ t('game.self.reviewNote', { note: r.reviewNote }) }}</span>
              </span>
              <PPill :tone="statusTone(r.status)">{{ requestStatus(r) }}</PPill>
            </div>
          </div>
          <span v-else-if="requests.loaded" class="pp-hint">{{ requests.error || t('game.self.requestsEmpty') }}</span>
          <PPager
            v-if="requests.loaded && requests.total"
            :page="requests.page"
            :total="requests.total"
            :page-size="PAGE"
            :disabled="requests.loading"
            @update:page="(p) => void requestPages.load(p)"
          />
        </div>

        <div class="pp-card gsv__box">
          <span class="gsv__box-head">{{ t('game.self.records') }}</span>
          <div v-if="records.items.length" class="pp-rows">
            <div v-for="r in records.items" :key="`${r.kind}-${r.id}`" class="gsv__log">
              <span class="pp-hint pp-num gsv__log-at">{{ fmtTime(r.createTime) }}</span>
              <span class="gsv__log-t">{{ recordText(r) }}</span>
            </div>
          </div>
          <span v-else-if="records.loaded" class="pp-hint">{{ records.error || t('game.self.recordsEmpty') }}</span>
          <PPager
            v-if="records.loaded && records.total"
            :page="records.page"
            :total="records.total"
            :page-size="PAGE"
            :disabled="records.loading"
            @update:page="(p) => void recordPages.load(p)"
          />
        </div>
      </aside>
    </div>

    <SelfServiceDialog :item="active" @close="active = null" @done="onDone" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ShieldCheckIcon, SparklesIcon, TicketIcon } from '@heroicons/vue/24/outline'
import GameImage from '@/components/game/GameImage.vue'
import PButton from '@passport/components/PButton.vue'
import PPager from '@passport/components/PPager.vue'
import PEmpty from '@passport/components/PEmpty.vue'
import PPill from '@passport/components/PPill.vue'
import { listGameRecords, listGameRequests, listSelfService, redeemGiftCode } from '@passport/api/passport'
import { useUiStore } from '@passport/stores/ui'
import { errorText, fmtNum, fmtTime, toDate } from '@passport/utils/format'
import { usePagedList } from '@passport/utils/paged'
import type { PassportGameRecord, PassportSelfService, RedeemPassportGiftCodeResponse } from '@/types/v1/passport'
import SelfServiceDialog from './SelfServiceDialog.vue'
import { recordChanges, useGameContext, valueText } from './context'

const PAGE = 20

const { t, te } = useI18n()

/** 操作名称：当前语言的译名，没有时用服务端给的标题。 */
const opTitle = (command: string, title: string) => (command && te(`game.self.ops.${command}`) ? t(`game.self.ops.${command}`) : title || command)
const ctx = useGameContext()
const ui = useUiStore()

const nickname = computed(() => ctx.data.value?.game?.account?.nickname || ctx.player.value?.name || '')

// ---------- 自助指令 ----------
const items = ref<PassportSelfService[]>([])
const loaded = ref(false)
const error = ref('')
const active = ref<PassportSelfService | null>(null)

async function loadItems() {
  try {
    items.value = (await listSelfService(ctx.serverId.value)).items ?? []
    error.value = ''
  } catch (e) {
    error.value = errorText(e)
  } finally {
    loaded.value = true
  }
}

const tilt = (i: number) => [-3, -2, 4, -4, 2, 3][i % 6]

const usable = (f: PassportSelfService) => f.remaining !== 0 && !f.hasPending

/** 次数规则：每天 / 每 X 天 / 永久 N 次（0 点刷新）。 */
const limitRule = (f: PassportSelfService) => {
  if (!f.periodDays) return t('game.self.perForever', { n: f.limit })
  if (f.periodDays === 1) return t('game.self.perDay', { n: f.limit })
  return t('game.self.perDays', { d: f.periodDays, n: f.limit })
}

const rules = (f: PassportSelfService) => {
  const out: string[] = []
  if (f.limit > 0) out.push(limitRule(f))
  if (f.needApproval) out.push(t('game.self.needApproval'))
  if (f.needTotp) out.push(t('game.self.needTotp'))
  if (!out.length) out.push(t('game.self.unlimited'))
  return out
}

const statusText = (status: string) => (te(`game.self.status.${status}`) ? t(`game.self.status.${status}`) : status)

const stateOf = (f: PassportSelfService): { text: string; tone: 'ok' | 'warn' | 'off' } => {
  if (f.hasPending) return { text: t('game.self.pending'), tone: 'warn' }
  const resets = toDate(f.resetsAt)
  if (f.remaining === 0) {
    return { text: resets ? t('game.self.usedUpUntil', { time: fmtTime(resets) }) : t('game.self.usedUp'), tone: 'off' }
  }
  if (f.remaining > 0) {
    return { text: f.periodDays === 1 ? t('game.self.leftToday', { n: f.remaining }) : t('game.self.left', { n: f.remaining }), tone: 'ok' }
  }
  if (f.lastUsedAt) return { text: t('game.self.last', { time: fmtTime(f.lastUsedAt), status: statusText(f.lastStatus) }), tone: 'off' }
  return { text: t('game.self.never'), tone: 'ok' }
}

const onDone = (status: string) => {
  ui.toast(status === 'pending' ? t('game.self.resultPending') : statusText(status), status === 'failed' ? 'bad' : 'ok')
  void loadItems()
  void loadRequests()
  void loadRecords()
  void ctx.reload()
}

// ---------- 兑换码 ----------
const code = ref('')
const redeeming = ref(false)
const redeemResult = ref<RedeemPassportGiftCodeResponse | null>(null)
const redeemError = ref('')

const redeemText = (result: string) =>
  te(`game.self.redeemResult.${result}`) ? t(`game.self.redeemResult.${result}`) : result

async function redeem() {
  const c = code.value.trim()
  if (!c) return
  redeeming.value = true
  redeemError.value = ''
  redeemResult.value = null
  try {
    redeemResult.value = await redeemGiftCode(ctx.serverId.value, c)
    if (redeemResult.value.result === 'success') {
      code.value = ''
      void loadRecords()
    }
  } catch (e) {
    redeemError.value = errorText(e)
  } finally {
    redeeming.value = false
  }
}

// ---------- 我的申请、操作记录（页码分页） ----------
const requestPages = usePagedList<PassportGameRecord>(async (page, size) => {
  const res = await listGameRequests(ctx.serverId.value, page, size)
  return { items: res.items ?? [], total: res.total ?? 0 }
}, PAGE)
const recordPages = usePagedList<PassportGameRecord>(async (page, size) => {
  const res = await listGameRecords(ctx.serverId.value, page, size)
  return { items: res.items ?? [], total: res.total ?? 0 }
}, PAGE)
const requests = requestPages.list
const records = recordPages.list
const loadRequests = () => requestPages.reload()
const loadRecords = () => recordPages.reload()

const statusTone = (status: string): 'ok' | 'warn' | 'bad' | 'off' => {
  switch (status) {
    case 'pending':
    case 'running':
      return 'warn'
    case 'success':
    case 'partial':
      return 'ok'
    case 'rejected':
    case 'failed':
      return 'bad'
    default:
      return 'off'
  }
}

const requestStatus = (r: PassportGameRecord) =>
  (r.status === 'success' || r.status === 'partial') && r.reviewedAt ? t('game.self.status.approved') : statusText(r.status)

const requestLine = (r: PassportGameRecord) => {
  const parts = [t('game.self.submittedAt', { time: fmtTime(r.createTime) })]
  if (r.reviewedAt) parts.push(t('game.self.reviewedAt', { time: fmtTime(r.reviewedAt) }))
  return parts.join(' · ')
}

const recordText = (r: PassportGameRecord) => {
  if (r.kind === 'redeem') return `${t('game.self.redeemRecord', { code: r.code })} · ${redeemText(r.status)}`
  const changes = recordChanges(r.data)
    .map((c) => `${valueText(c.before)} → ${valueText(c.after)}`)
    .join(' · ')
  const title = opTitle(r.command, r.commandTitle)
  return changes ? `${title} · ${changes}` : `${title} · ${statusText(r.status)}`
}

onMounted(() => {
  void loadItems()
  void loadRequests()
  void loadRecords()
})
</script>

<style scoped>
.gsv {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.gsv__banner {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 14px 14px;
  border-radius: 14px;
  background: var(--m-gSoft);
  font-size: 13px;
  line-height: 1.6;
}
.gsv__banner svg {
  flex: none;
  width: 24px;
  height: 24px;
  color: var(--m-gInk);
}
.gsv__main {
  display: flex;
  flex-wrap: wrap;
  gap: 14px;
  align-items: flex-start;
}
.gsv__fns {
  flex: 3 1 600px;
  min-width: 0;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}
.gsv__empty {
  grid-column: 1 / -1;
}
.gsv__fn {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 14px;
  min-width: 0;
}
.gsv__fn-head {
  display: flex;
  align-items: center;
  gap: 12px;
}
.gsv__fn-icon {
  width: 46px;
  height: 46px;
  border-radius: 15px;
  background: var(--m-gSoft);
  color: var(--m-gInk);
}
.gsv__fn-icon svg {
  width: 24px;
  height: 24px;
}
.gsv__fn-text {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.gsv__fn-title {
  font-size: 14px;
  font-weight: 600;
}
.gsv__rules {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.gsv__fn-foot {
  display: flex;
  align-items: center;
  gap: 10px;
  padding-top: 10px;
  border-top: 1px solid var(--m-line);
  margin-top: auto;
}
.gsv__state {
  flex: 1;
  min-width: 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--m-ink2);
}
.gsv__state.is-ok {
  color: var(--m-gInk);
}
.gsv__state.is-warn {
  color: var(--m-warn);
}
.gsv__aside {
  flex: 2 1 340px;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.gsv__box {
  padding: 14px 14px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.gsv__box-head {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 14px;
  font-weight: 600;
}
.gsv__box-head svg {
  width: 24px;
  height: 24px;
  color: var(--m-gInk);
}
.gsv__redeem {
  display: flex;
  gap: 8px;
}
.gsv__redeem input {
  flex: 1;
  min-width: 0;
  min-height: 34px;
  padding: 0 14px;
  border-radius: 999px;
  border: 1.5px solid var(--m-line);
  background: var(--m-s);
  color: var(--m-ink);
  font-size: 14px;
  outline: none;
}
.gsv__redeem input:focus {
  border-color: var(--m-g);
}
.gsv__redeem :deep(.pb) {
  min-height: 44px;
}
.gsv__rr {
  display: flex;
  flex-direction: column;
  gap: 6px;
  font-size: 13px;
  font-weight: 600;
}
.gsv__rr.is-ok {
  color: var(--m-ok);
}
.gsv__rr.is-bad {
  color: var(--m-bad);
}
.gsv__rewards {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  color: var(--m-ink);
}
.gsv__reward {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-weight: 600;
}
.gsv__reward-img,
.gsv__reward-img :deep(img) {
  width: 24px;
  height: 24px;
  object-fit: contain;
  background: transparent;
}
.gsv__row {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 52px;
  padding: 6px 0;
}
.gsv__row-text {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.gsv__row-t {
  font-size: 13px;
  font-weight: 600;
}
.gsv__log {
  display: flex;
  gap: 10px;
  padding: 8px 0;
  font-size: 13px;
}
.gsv__log-at {
  flex: none;
  width: 92px;
}
.gsv__log-t {
  flex: 1;
  min-width: 0;
  word-break: break-word;
}
@media (max-width: 768px) {
  .gsv__fns {
    grid-template-columns: minmax(0, 1fr);
  }
  .gsv__fn-foot :deep(.pb) {
    min-height: 44px;
  }
}
</style>
