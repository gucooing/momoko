<!-- 服务器的应用图标：只显示服务器「接入设置」里上传的图标（GameServerBrief.appIcon）；没有上传或图片取不到时是空白占位。
     管理端与通行证所有显示服务器图标的地方都用它，启动器同样只用这个链接。 -->
<template>
  <span class="server-icon" :style="{ width: `${size}px`, height: `${size}px` }" role="img" :aria-label="name">
    <img v-if="shown" :src="src" alt="" class="server-icon__img" loading="lazy" decoding="async" draggable="false" @error="failed = src" />
  </span>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'

const props = withDefaults(defineProps<{ src?: string; name?: string; size?: number }>(), { src: '', name: '', size: 40 })

// 图片取不到时显示占位（记下失败的地址，换了地址再试）
const failed = ref('')
const shown = computed(() => !!props.src && props.src !== failed.value)
</script>

<style scoped>
.server-icon {
  display: inline-block;
  flex: none;
  overflow: hidden;
  border-radius: 28%;
  background: var(--m-s2);
  box-shadow: inset 0 0 0 1px var(--m-line);
}
.server-icon__img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}
</style>
