<!-- 开放空间 · 活动：设置活动的全服进度；锦鲤活动开奖（在玩家的抽奖码中随机抽取，用邮件寄出奖品），开奖后列出中奖名单。 -->
<template>
  <div class="ofa">
    <PageHeader>
      <template #title>{{ t('ofGm.tabs.activities') }}</template>
      <template #description>{{ t('ofGm.activities.desc') }}</template>
    </PageHeader>

    <div class="ofa__grid">
      <AppPanel :title="t('ofGm.activities.progress.title')" :caption="t('ofGm.activities.progress.hint')">
        <div class="ofa__form">
          <div class="ofa__row">
            <GmField :label="t('ofGm.activities.id')" required>
              <UInput v-model.number="progress.id" type="number" :min="1" />
            </GmField>
            <GmField :label="t('ofGm.activities.progress.value')" required>
              <UInput v-model.number="progress.value" type="number" :min="0" />
            </GmField>
          </div>
          <p v-if="progressError" class="ofa__error">{{ progressError }}</p>
          <div class="ofa__actions">
            <UButton :loading="op.running.value === 'activity.progress'" @click="setProgress">{{ t('ofGm.activities.progress.set') }}</UButton>
          </div>
        </div>
      </AppPanel>

      <AppPanel :title="t('ofGm.activities.koi.title')" :caption="t('ofGm.activities.koi.hint')">
        <div class="ofa__form">
          <div class="ofa__row">
            <GmField :label="t('ofGm.activities.id')" required>
              <UInput v-model.number="koi.id" type="number" :min="1" />
            </GmField>
            <GmField :label="t('ofGm.activities.koi.winners')" required>
              <UInput v-model.number="koi.winners" type="number" :min="1" />
            </GmField>
          </div>
          <GmField :label="t('ofGm.activities.koi.items')" required>
            <ItemEditor v-model="koi.items" />
          </GmField>
          <p v-if="koiError" class="ofa__error">{{ koiError }}</p>
          <div class="ofa__actions">
            <UButton color="error" :loading="op.running.value === 'activity.koi'" @click="draw">{{ t('ofGm.activities.koi.draw') }}</UButton>
          </div>
          <div v-if="winners" class="ofa__result">
            <span class="ofa__label">{{ t('ofGm.activities.koi.result', { n: winners.length }) }}</span>
            <ul v-if="winners.length" class="ofa__winners">
              <li v-for="w in winners" :key="w.code">
                <RouterLink v-prefetch="gmPlayerPath(ctx.game.value, ctx.serverId.value, w.pid)" class="ofa__link m-num" :to="gmPlayerPath(ctx.game.value, ctx.serverId.value, w.pid)">{{ w.pid }}</RouterLink>
                <span class="ofa__dim m-num">{{ w.code }}</span>
              </li>
            </ul>
          </div>
        </div>
      </AppPanel>
    </div>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ItemNum, KoiWinner } from '@/types/v1/overfield/types'
import { feedback } from '@/utils/feedback'
import { gmPlayerPath } from '../links'
import GmField from '../ui/GmField.vue'
import { useOverfieldContext } from './context'
import ItemEditor from './ItemEditor.vue'
import { useServerOp } from './serverOp'

const { t } = useI18n()
const ctx = useOverfieldContext()
const op = useServerOp()

// ---------- 全服进度 ----------
const progress = reactive({ id: 0, value: 0 })
const progressError = ref('')
const setProgress = async () => {
  progressError.value = ''
  const id = Math.floor(progress.id || 0)
  const value = Math.max(0, Math.floor(progress.value || 0))
  if (id <= 0) {
    progressError.value = t('ofGm.form.required', { field: t('ofGm.activities.id') })
    return
  }
  const r = await op.confirmRun('activity.progress', t('ofGm.activities.progress.confirm', { id, value }), { id, progress: value }, { id: String(id), progress: String(value) })
  if (r) feedback.success(t('ofGm.activities.progress.done'))
  else progressError.value = op.error.value
}

// ---------- 锦鲤开奖 ----------
const koi = reactive({ id: 0, winners: 1, items: [] as ItemNum[] })
const koiError = ref('')
const winners = ref<KoiWinner[]>()
const draw = async () => {
  koiError.value = ''
  const id = Math.floor(koi.id || 0)
  const n = Math.floor(koi.winners || 0)
  const missing = id <= 0 ? t('ofGm.activities.id') : n <= 0 ? t('ofGm.activities.koi.winners') : !koi.items.length ? t('ofGm.activities.koi.items') : ''
  if (missing) {
    koiError.value = t('ofGm.form.required', { field: missing })
    return
  }
  const r = await op.confirmRun('activity.koi', t('ofGm.activities.koi.confirm', { id, n }), { id, winners: n, items: koi.items }, { id: String(id), winners: String(n) })
  if (r) {
    winners.value = r.winners || []
    feedback.success(t('ofGm.activities.koi.done'))
  } else {
    koiError.value = op.error.value
  }
}
</script>

<style scoped lang="scss">
.ofa {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.ofa__grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(340px, 1fr));
  gap: 14px;
  align-items: start;
}
.ofa__form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.ofa__row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(140px, 1fr));
  gap: 12px;
}
.ofa__error {
  margin: 0;
  font-size: 13px;
  color: var(--m-bad);
}
.ofa__actions {
  display: flex;
  gap: 8px;
}
.ofa__result {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 10px 12px;
  border-radius: var(--app-radius-sm);
  background: var(--el-fill-color-light);
}
.ofa__label {
  font-size: 13px;
  font-weight: 600;
}
.ofa__winners {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
  li {
    display: flex;
    gap: 10px;
  }
}
.ofa__link {
  color: var(--m-pInk);
  text-decoration: none;
}
.ofa__dim {
  color: var(--el-text-color-secondary);
}
</style>
