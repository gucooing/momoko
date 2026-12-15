<!-- 悬浮终端的设置（标题栏「终端设置」弹出）：
     外观（背景不透明度、透明时模糊背后的页面、字号）记在本机，改了马上生效；
     无连接超时是节点的设置，打开时从节点读取，有「编辑系统配置」权限才能改。 -->
<template>
  <div class="tdl">
    <div class="tdl__row">
      <span class="tdl__k">{{ t('termDock.opacity') }}</span>
      <b class="tdl__v">{{ opacityPct }}%</b>
    </div>
    <input
      class="tdl__range"
      type="range"
      :min="Math.round(LOOK_OPACITY_MIN * 100)"
      max="100"
      step="5"
      :value="opacityPct"
      :aria-label="t('termDock.opacity')"
      @input="setLook({ opacity: Number(($event.target as HTMLInputElement).value) / 100 })"
    />

    <label class="tdl__row tdl__check" :class="{ 'is-off': dock.look.opacity >= 1 }" :title="t('termDock.blurHint')">
      <input type="checkbox" :checked="dock.look.blur" @change="setLook({ blur: ($event.target as HTMLInputElement).checked })" />
      <span class="tdl__k">{{ t('termDock.blur') }}</span>
    </label>

    <div class="tdl__row">
      <span class="tdl__k">{{ t('termDock.fontSize') }}</span>
      <span class="tdl__step">
        <button
          type="button"
          class="td-ib"
          :disabled="dock.look.fontSize <= FONT_SIZE_MIN"
          :aria-label="t('termDock.smaller')"
          :title="t('termDock.smaller')"
          @click="setLook({ fontSize: dock.look.fontSize - 1 })"
        >
          <UIcon name="i-lucide-minus" />
        </button>
        <b class="tdl__v">{{ dock.look.fontSize }}</b>
        <button
          type="button"
          class="td-ib"
          :disabled="dock.look.fontSize >= FONT_SIZE_MAX"
          :aria-label="t('termDock.bigger')"
          :title="t('termDock.bigger')"
          @click="setLook({ fontSize: dock.look.fontSize + 1 })"
        >
          <UIcon name="i-lucide-plus" />
        </button>
      </span>
    </div>
    <button type="button" class="td-mi" @click="resetLook">
      <UIcon name="i-lucide-rotate-ccw" />
      <span class="td-ellipsis">{{ t('termDock.resetLook') }}</span>
    </button>

    <div class="td-sep" />
    <label class="tdl__row" :title="t('termDock.idleHint')">
      <span class="tdl__k">{{ t('termDock.idle') }}</span>
      <input
        v-model.number="idle"
        class="tdl__num"
        type="number"
        :min="IDLE_MIN"
        :max="IDLE_MAX"
        step="1"
        :disabled="!loaded || !canEdit || saving"
        :aria-label="t('termDock.idle')"
        @change="saveIdle"
      />
      <span class="tdl__unit">{{ t('termDock.minutes') }}</span>
    </label>
    <p class="tdl__note">{{ canEdit ? t('termDock.idleHint') : t('termDock.idleReadonly') }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { FONT_SIZE_MAX, FONT_SIZE_MIN } from '@/components/terminal/fontSize'
import { PERM } from '@/config/permission'
import { LOOK_OPACITY_MIN, dock, resetLook, setLook } from './state'
import { IDLE_MAX, IDLE_MIN, useDockSettings } from './useDockSettings'

defineOptions({ name: 'DockLook' })

const { t } = useI18n()
const menuStore = useMenuStore()

const opacityPct = computed(() => Math.round(dock.look.opacity * 100))
const canEdit = computed(() => menuStore.hasButtonPermission(PERM.SYSTEM_CONFIG_EDIT))

const { idleMinutes, loaded, saving, saveIdle: save } = useDockSettings()
// 输入框里正在改的值；不合法或保存失败时回到节点上的值
const idle = ref(0)
watch(idleMinutes, (v) => (idle.value = v), { immediate: true })

const saveIdle = async () => {
  try {
    idle.value = await save(Math.round(idle.value))
  } catch {
    idle.value = idleMinutes.value
  }
}
</script>

<style scoped lang="scss">
.tdl {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 4px 2px 0;
}
.tdl__row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 30px;
  padding: 0 8px;
}
.tdl__k {
  flex: 1;
  min-width: 0;
  font-size: 12.5px;
  color: var(--m-ink);
}
.tdl__v {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--m-ink);
  font-variant-numeric: tabular-nums;
}
.tdl__range {
  width: calc(100% - 16px);
  margin: 0 8px 4px;
  accent-color: var(--m-p);
  cursor: pointer;
}
.tdl__check {
  cursor: pointer;
  input {
    accent-color: var(--m-p);
  }
}
// 不透明时模糊没有效果，看着淡一点
.tdl__check.is-off .tdl__k {
  color: var(--m-ink2);
}
.tdl__step {
  display: inline-flex;
  align-items: center;
  gap: 2px;
}
.tdl__step .tdl__v {
  min-width: 22px;
  text-align: center;
}
.tdl__num {
  width: 64px;
  height: 28px;
  padding: 0 8px;
  border: 1px solid var(--m-line);
  border-radius: 8px;
  background: var(--m-bg);
  color: var(--m-ink);
  font-size: 12.5px;
  font-variant-numeric: tabular-nums;
  text-align: right;
}
.tdl__unit {
  font-size: 12px;
  color: var(--m-ink2);
}
.tdl__note {
  margin: 0;
  padding: 0 8px 6px;
  font-size: 11.5px;
  line-height: 1.5;
  color: var(--m-ink2);
}
</style>
