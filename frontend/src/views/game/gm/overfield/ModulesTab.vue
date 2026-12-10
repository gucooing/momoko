<!-- 开放空间 · 功能开关：关闭的功能（卡池、活动按编号，其余整个功能）与重新开放；关闭对在线玩家立即生效，重新开放后在线玩家
     会收到重新登录的提示。下面是推送客户端热修补丁（给在线玩家）。 -->
<template>
  <div class="ofmd">
    <PageHeader>
      <template #title>{{ t('ofGm.tabs.modules') }}</template>
      <template #description>{{ t('ofGm.modules.desc') }}</template>
      <template #actions>
        <AppIconButton icon="HOutline:ArrowPathIcon" :label="t('ofGm.common.refresh')" :box="32" @click="load" />
      </template>
    </PageHeader>

    <div class="ofmd__grid">
      <AppPanel :title="t('ofGm.modules.closedTitle')">
        <p v-if="loadError" class="ofmd__error">{{ t('ofGm.common.loadFailed', { msg: loadError }) }}</p>
        <div v-if="loading && !closed.length" class="ofmd__loading" aria-busy="true" />
        <p v-else-if="!closed.length" class="ofmd__hint">{{ t('ofGm.modules.none') }}</p>
        <ul v-else class="ofmd__list">
          <li v-for="m in closed" :key="m.module" class="ofmd__item">
            <div class="ofmd__item-head">
              <StatusPill variant="warning" :label="t('ofGm.modules.closed')" />
              <span class="ofmd__name">{{ moduleName(m.module) }}</span>
              <span class="ofmd__spacer" />
              <UButton size="sm" color="neutral" variant="soft" :loading="opening === `${m.module}`" @click="open(m.module, m.ids)">
                {{ moduleById(m.module) && m.ids.length > 1 ? t('ofGm.modules.openAll') : t('ofGm.modules.open') }}
              </UButton>
            </div>
            <div v-if="moduleById(m.module) && m.ids.length" class="ofmd__ids">
              <span v-for="id in m.ids" :key="id" class="ofmd__chip m-num">
                {{ id }}
                <button
                  v-if="m.ids.length > 1"
                  type="button"
                  class="ofmd__chip-btn"
                  :disabled="!!opening"
                  :aria-label="t('ofGm.modules.openOne', { id })"
                  :title="t('ofGm.modules.openOne', { id })"
                  @click="open(m.module, [id])"
                >
                  {{ t('ofGm.modules.open') }}
                </button>
              </span>
            </div>
          </li>
        </ul>
      </AppPanel>

      <AppPanel :title="t('ofGm.modules.closeTitle')">
        <div class="ofmd__form">
          <GmField :label="t('ofGm.modules.module')" short>
            <AppSelect v-model="closeForm.module" :options="moduleOptions" />
          </GmField>
          <GmField v-if="moduleById(closeForm.module)" :label="t('ofGm.modules.ids')" :hint="t('ofGm.modules.idsHint')" required>
            <UInput v-model="closeForm.ids" />
          </GmField>
          <p class="ofmd__hint">{{ t('ofGm.modules.closeHint') }}</p>
          <p v-if="closeError" class="ofmd__error">{{ closeError }}</p>
          <div class="ofmd__actions">
            <UButton color="error" :loading="op.running.value === 'module.close'" @click="close">{{ t('ofGm.modules.close') }}</UButton>
          </div>
        </div>
      </AppPanel>
    </div>

    <AppPanel :title="t('ofGm.modules.hotfix.title')" :caption="t('ofGm.modules.hotfix.hint')">
      <div class="ofmd__form">
        <GmField :label="t('ofGm.modules.hotfix.url')" required>
          <UInput v-model="hotfix.url" type="url" />
        </GmField>
        <GmField :label="t('ofGm.modules.hotfix.pids')" :hint="t('ofGm.modules.hotfix.pidsHint')">
          <UTextarea v-model="hotfix.pids" :rows="2" />
        </GmField>
        <p v-if="hotfixError" class="ofmd__error">{{ hotfixError }}</p>
        <div class="ofmd__actions">
          <UButton color="error" :loading="op.running.value === 'client.hotfix'" @click="pushHotfix">{{ t('ofGm.modules.hotfix.push') }}</UButton>
        </div>
      </div>
    </AppPanel>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import * as api from '@/api/overfield'
import type { ClosedModule } from '@/types/v1/overfield/types'
import { feedback } from '@/utils/feedback'
import GmField from '../ui/GmField.vue'
import { useOverfieldContext } from './context'
import { useServerOp } from './serverOp'
import { MODULES, errorMessage, moduleById, moduleName, parseIds, parsePids } from './shared'

const { t } = useI18n()
const ctx = useOverfieldContext()
const op = useServerOp()

const closed = shallowRef<ClosedModule[]>([])
const loading = ref(false)
const loadError = ref('')

const load = async () => {
  loading.value = true
  try {
    closed.value = (await api.listClosedModules(ctx.serverId.value)).items
    loadError.value = ''
  } catch (e) {
    loadError.value = errorMessage(e)
  } finally {
    loading.value = false
  }
}

const moduleOptions = computed(() => MODULES.map((m) => ({ label: moduleName(m), value: m as number })))

// ---------- 开放 ----------
const opening = ref('')
const open = async (module: number, ids: number[]) => {
  const what = moduleById(module) && ids.length ? `${moduleName(module)} ${ids.join(', ')}` : moduleName(module)
  opening.value = `${module}`
  const r = await op.confirmRun('module.open', t('ofGm.modules.openConfirm', { what }), { module, ids: moduleById(module) ? ids : [] }, { module: what })
  opening.value = ''
  if (r) {
    feedback.success(t('ofGm.modules.opened', { what }))
    void load()
  } else if (op.error.value) {
    feedback.error(op.error.value)
  }
}

// ---------- 关闭 ----------
const closeForm = reactive({ module: 1, ids: '' })
const closeError = ref('')
const close = async () => {
  closeError.value = ''
  const module = closeForm.module
  const ids = moduleById(module) ? parseIds(closeForm.ids) : []
  if (moduleById(module) && !ids.length) {
    closeError.value = t('ofGm.form.required', { field: t('ofGm.modules.ids') })
    return
  }
  const what = ids.length ? `${moduleName(module)} ${ids.join(', ')}` : moduleName(module)
  const r = await op.confirmRun('module.close', t('ofGm.modules.closeConfirm', { what }), { module, ids }, { module: what })
  if (r) {
    feedback.success(t('ofGm.modules.closedDone', { what }))
    closeForm.ids = ''
    void load()
  } else {
    closeError.value = op.error.value
  }
}

// ---------- 客户端热修 ----------
const hotfix = reactive({ url: '', pids: '' })
const hotfixError = ref('')
const pushHotfix = async () => {
  hotfixError.value = ''
  const url = hotfix.url.trim()
  if (!url) {
    hotfixError.value = t('ofGm.form.required', { field: t('ofGm.modules.hotfix.url') })
    return
  }
  const pids = parsePids(hotfix.pids)
  const who = pids.length ? t('ofGm.modules.hotfix.toPlayers', { n: pids.length }) : t('ofGm.modules.hotfix.toAll')
  const r = await op.confirmRun('client.hotfix', t('ofGm.modules.hotfix.confirm', { url, who }), { url, pids }, { url })
  if (r) feedback.success(t('ofGm.modules.hotfix.pushed'))
  else hotfixError.value = op.error.value
}

void load()
</script>

<style scoped lang="scss">
.ofmd {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.ofmd__grid {
  display: grid;
  grid-template-columns: minmax(0, 3fr) minmax(280px, 2fr);
  gap: 14px;
  @media (max-width: 960px) {
    grid-template-columns: 1fr;
  }
}
.ofmd__loading {
  min-height: 100px;
  border-radius: var(--app-radius-sm);
  background: var(--el-fill-color-light);
  opacity: 0.6;
}
.ofmd__list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.ofmd__item {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px 12px;
  border-radius: var(--app-radius-sm);
  background: var(--el-fill-color-light);
}
.ofmd__item-head {
  display: flex;
  align-items: center;
  gap: 10px;
}
.ofmd__name {
  font-weight: 600;
}
.ofmd__spacer {
  flex: 1;
}
.ofmd__ids {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.ofmd__chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 2px 4px 2px 10px;
  border-radius: 999px;
  background: var(--el-bg-color);
  border: 1px solid var(--el-border-color-light);
  font-size: 13px;
}
.ofmd__chip-btn {
  padding: 1px 8px;
  border: 0;
  border-radius: 999px;
  background: var(--el-fill-color-light);
  color: var(--el-text-color-secondary);
  font: inherit;
  font-size: 12px;
  cursor: pointer;
  &:hover:not(:disabled) {
    color: var(--el-text-color-primary);
  }
}
.ofmd__form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.ofmd__hint {
  margin: 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.ofmd__error {
  margin: 0;
  font-size: 13px;
  color: var(--m-bad);
}
.ofmd__actions {
  display: flex;
  gap: 8px;
}
</style>
