<!-- 开放空间 · 公告与消息：定时滚动公告、立即发送（滚动公告与系统消息）、推荐频道、问卷，当前子页记在 ?view=。 -->
<template>
  <ViewSwitch :title="t('ofGm.tabs.notices')" :views="views" />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import QuestionnaireList from './notices/QuestionnaireList.vue'
import RecommendChannels from './notices/RecommendChannels.vue'
import RollNotices from './notices/RollNotices.vue'
import SendMessages from './notices/SendMessages.vue'
import ViewSwitch, { type OfView } from './ViewSwitch.vue'

const { t } = useI18n()

const views = computed<OfView[]>(() => [
  { key: 'roll', label: t('ofGm.notices.views.roll'), view: RollNotices },
  { key: 'send', label: t('ofGm.notices.views.send'), view: SendMessages },
  { key: 'recommend', label: t('ofGm.notices.views.recommend'), view: RecommendChannels },
  { key: 'questionnaires', label: t('ofGm.notices.views.questionnaires'), view: QuestionnaireList },
])
</script>
