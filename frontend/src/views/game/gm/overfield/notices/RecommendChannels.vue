<!-- 公告与消息 · 推荐频道：玩家换频道界面里推荐的场景频道。读出当前的推荐，在这里增删改，保存时整组替换。 -->
<template>
  <AppPanel>
    <div class="ofrc__head">
      <p class="ofrc__hint">{{ t('ofGm.notices.recommend.hint') }}</p>
      <AppIconButton icon="HOutline:ArrowPathIcon" :label="t('ofGm.common.refresh')" :box="32" @click="load" />
    </div>
    <p v-if="loadError" class="ofrc__error">{{ t('ofGm.common.loadFailed', { msg: loadError }) }}</p>
    <div v-if="loading && !loaded" class="ofrc__loading" aria-busy="true" />
    <template v-else>
      <div v-for="(c, i) in list" :key="i" class="ofrc__item">
        <div class="ofrc__item-head">
          <span>{{ t('ofGm.notices.recommend.n', { n: i + 1 }) }}</span>
          <AppIconButton icon="HOutline:XMarkIcon" :label="t('ofGm.common.delete')" :box="26" @click="list.splice(i, 1)" />
        </div>
        <div class="ofrc__row">
          <GmField :label="t('ofGm.notices.recommend.channel')" required>
            <UInput v-model.number="c.channel" type="number" :min="1" />
          </GmField>
          <GmField :label="t('ofGm.notices.recommend.title')">
            <UInput v-model="c.title" :maxlength="64" />
          </GmField>
          <GmField :label="t('ofGm.notices.recommend.imageUrl')">
            <UInput v-model="c.imageUrl" />
          </GmField>
          <GmField :label="t('ofGm.notices.recommend.imageId')">
            <UInput v-model="c.imageId" />
          </GmField>
        </div>
      </div>
      <p v-if="!list.length" class="ofrc__hint">{{ t('ofGm.notices.recommend.empty') }}</p>
      <p v-if="op.error.value" class="ofrc__error">{{ op.error.value }}</p>
      <div class="ofrc__actions">
        <UButton size="sm" color="neutral" variant="soft" icon="i-lucide-plus" @click="add">{{ t('ofGm.notices.recommend.add') }}</UButton>
        <span class="ofrc__spacer" />
        <UButton :loading="!!op.running.value" @click="save">{{ t('ofGm.common.save') }}</UButton>
      </div>
    </template>
  </AppPanel>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import * as api from '@/api/overfield'
import type { RecommendChannel } from '@/types/v1/overfield/types'
import { feedback } from '@/utils/feedback'
import GmField from '../../ui/GmField.vue'
import { useOverfieldContext } from '../context'
import { useServerOp } from '../serverOp'
import { errorMessage } from '../shared'

const { t } = useI18n()
const ctx = useOverfieldContext()
const op = useServerOp()

const list = ref<RecommendChannel[]>([])
const loading = ref(false)
const loaded = ref(false)
const loadError = ref('')

const load = async () => {
  loading.value = true
  try {
    list.value = (await api.listRecommendChannels(ctx.serverId.value)).items.map((c) => ({ ...c }))
    loadError.value = ''
    loaded.value = true
  } catch (e) {
    loadError.value = errorMessage(e)
  } finally {
    loading.value = false
  }
}

const add = () => {
  list.value.push({ channel: 0, imageUrl: '', imageId: '', title: '' })
}

const save = async () => {
  const channels = list.value.map((c) => ({
    channel: Math.floor(c.channel || 0),
    imageUrl: c.imageUrl.trim(),
    imageId: c.imageId.trim(),
    title: c.title.trim(),
  }))
  if (channels.some((c) => c.channel <= 0)) {
    op.error.value = t('ofGm.form.required', { field: t('ofGm.notices.recommend.channel') })
    return
  }
  const r = await op.run('chat.recommend', { channels }, { channels: channels.map((c) => c.channel).join(', ') })
  if (!r) return
  feedback.success(t('ofGm.common.saved'))
  void load()
}

void load()
</script>

<style scoped lang="scss">
.ofrc__head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}
.ofrc__hint {
  flex: 1;
  margin: 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.ofrc__error {
  margin: 0 0 8px;
  font-size: 13px;
  color: var(--m-bad);
}
.ofrc__loading {
  min-height: 120px;
  border-radius: var(--app-radius-sm);
  background: var(--el-fill-color-light);
  opacity: 0.6;
}
.ofrc__item {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  margin-bottom: 10px;
  border-radius: var(--app-radius-sm);
  background: var(--el-fill-color-light);
}
.ofrc__item-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 13px;
  font-weight: 600;
}
.ofrc__row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
  gap: 12px;
}
.ofrc__actions {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 4px;
}
.ofrc__spacer {
  flex: 1;
}
</style>
