<!-- 编辑服务器：名称、标签、备注（应用图标与背景在服务器的「接入设置」里上传）。 -->
<template>
  <FormDialog
    :model-value="modelValue"
    :title="t('gameServers.edit.title')"
    :width="620"
    :loading="saving"
    @update:model-value="(v: boolean) => emit('update:modelValue', v)"
    @confirm="save"
  >
    <div class="gse">
      <label class="gse__field">
        <span>{{ t('gameServers.edit.name') }}</span>
        <UInput v-model="form.name" size="lg" :maxlength="64" />
      </label>
      <div class="gse__field">
        <span>{{ t('gameServers.edit.tags') }} <small>{{ t('gameServers.edit.tagsHint') }}</small></span>
        <TagInput v-model="form.tags" :label="t('gameServers.edit.tags')" />
      </div>
      <label class="gse__field">
        <span>{{ t('gameServers.edit.remark') }}</span>
        <UTextarea v-model="form.remark" :rows="2" :maxlength="500" />
      </label>
    </div>
  </FormDialog>
</template>

<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { updateGameServer } from '@/api/gameServer'
import { getRequestErrorMessage } from '@/utils/request'
import type { GameServerInfo } from '@/types/v1/game_server'
import TagInput from './TagInput.vue'

const props = defineProps<{ modelValue: boolean; server: GameServerInfo | null }>()
const emit = defineEmits<{ 'update:modelValue': [value: boolean]; saved: [info: GameServerInfo] }>()
const { t } = useI18n()
const fb = useFeedback()

const form = reactive({ name: '', tags: [] as string[], remark: '' })
const saving = ref(false)

watch(
  () => [props.modelValue, props.server] as const,
  ([open, s]) => {
    if (!open || !s) return
    form.name = s.brief?.name || ''
    form.tags = [...(s.brief?.tags || [])]
    form.remark = s.remark || ''
  },
  { immediate: true },
)

const save = async () => {
  const s = props.server
  if (!s?.brief) return
  if (!form.name.trim()) {
    fb.warning(t('gameServers.edit.nameRequired'))
    return
  }
  saving.value = true
  try {
    const { data } = await updateGameServer({
      id: s.brief.id,
      name: form.name.trim(),
      tags: form.tags,
      remark: form.remark,
      mgpEndpoint: s.mgpEndpoint,
      keyId: s.keyId,
      secret: '',
      passportAccess: s.passportAccess,
      timezone: s.timezone,
      clientSdkUrl: s.clientSdkUrl,
      clientGameUrl: s.clientGameUrl,
      clientResourceUrl: s.clientResourceUrl,
    })
    fb.success(t('gameServers.common.saved'))
    emit('saved', data)
    emit('update:modelValue', false)
  } catch (e) {
    fb.error(getRequestErrorMessage(e, t('gameServers.common.failed')))
  } finally {
    saving.value = false
  }
}
</script>

<style scoped lang="scss">
.gse {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.gse__field {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
}
.gse__field > span {
  font-size: 0.8125rem;
  font-weight: 600;
}
.gse__field small {
  font-weight: 500;
  color: var(--el-text-color-secondary);
}
</style>
