<!-- 服务器的应用背景：只显示服务器「接入设置」里上传的背景（GameServerBrief.appBackground，图片或视频）；没有上传时什么都不显示。
     视频静音循环播放；hoverPlay 时只显示首帧，鼠标移上去才播放（列表卡片用，避免一屏很多视频同时解码）。
     管理端与通行证所有显示服务器背景的地方都用它，启动器同样只用这个链接。 -->
<template>
  <template v-if="src">
    <video
      v-if="video"
      ref="videoEl"
      :src="hoverPlay ? `${src}#t=0.1` : src"
      class="server-bg"
      muted
      loop
      playsinline
      :autoplay="!hoverPlay"
      :preload="hoverPlay ? 'metadata' : 'auto'"
      aria-hidden="true"
      @mouseenter="hoverPlay && play()"
      @mouseleave="hoverPlay && pause()"
    />
    <img v-else :src="src" alt="" class="server-bg" :loading="eager ? 'eager' : 'lazy'" decoding="async" draggable="false" />
  </template>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'

const props = withDefaults(defineProps<{ src?: string; eager?: boolean; hoverPlay?: boolean }>(), { src: '', eager: false, hoverPlay: false })

// 背景可以是视频：按链接的扩展名判断（对象沿用上传文件的扩展名）
const video = computed(() => /\.(mp4|webm|mov|m4v|mkv|ogv|avi)(\?|#|$)/i.test(props.src))
const videoEl = ref<HTMLVideoElement>()
const play = () => void videoEl.value?.play().catch(() => undefined)
const pause = () => videoEl.value?.pause()
</script>
