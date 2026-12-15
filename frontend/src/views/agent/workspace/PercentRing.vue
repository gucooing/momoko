<!-- 用了百分之多少的小圆环（使用情况收起时的用量限额），照 Claude 桌面版：从正上方顺时针画，颜色按用了多少换档。只是图形，文字由用的地方给。 -->
<template>
  <svg viewBox="0 0 20 20" class="pr" :class="`is-${usageTone(percent)}`" aria-hidden="true">
    <circle cx="10" cy="10" :r="RADIUS" class="pr__track" />
    <circle cx="10" cy="10" :r="RADIUS" class="pr__arc" :stroke-dasharray="`${arc} ${CIRCUMFERENCE}`" />
  </svg>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { usageTone } from '../format'

defineOptions({ name: 'PercentRing' })

const props = defineProps<{ percent: number }>()

const RADIUS = 7
const CIRCUMFERENCE = 2 * Math.PI * RADIUS
const arc = computed(() => (Math.min(100, Math.max(0, props.percent)) / 100) * CIRCUMFERENCE)
</script>

<style scoped lang="scss">
.pr {
  --pr-tone: var(--m-p);

  flex: none;
  width: 16px;
  height: 16px;
  transform: rotate(-90deg);

  &.is-warn {
    --pr-tone: var(--m-warn);
  }

  &.is-bad {
    --pr-tone: var(--m-bad);
  }
}

.pr__track,
.pr__arc {
  fill: none;
  stroke-width: 2.6;
}

.pr__track {
  stroke: var(--m-line);
}

.pr__arc {
  stroke: var(--pr-tone);
  transition: stroke-dasharray 0.3s ease;
}
</style>
