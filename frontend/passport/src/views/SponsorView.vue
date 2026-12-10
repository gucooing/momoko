<!-- 赞助：赞助渠道（点开在新标签页前往）和每月成本（每一项与合计），由管理后台配置。进来时读一次。 -->
<template>
  <div class="sp">
    <div class="sp__head">
      <h1 class="pp-title sp__title">{{ t('nav.sponsor') }}</h1>
      <p class="pp-hint">{{ t('sponsor.lead') }}</p>
    </div>

    <p v-if="error" class="pp-error">{{ error }}</p>
    <p v-else-if="!page" class="pp-hint">{{ t('common.loading') }}</p>
    <template v-else>
      <section class="pp-card sp__sec">
        <h2 class="pp-title sp__sec-title">{{ t('sponsor.channels') }}</h2>
        <PEmpty v-if="!page.channels.length" compact :icon="HeartIcon" :title="t('sponsor.noChannels')" />
        <div v-else class="sp__channels">
          <a v-for="(c, i) in page.channels" :key="i" class="sp__channel" :href="c.url" target="_blank" rel="noopener noreferrer">
            <span class="sp__channel-ico" aria-hidden="true"><HeartIcon /></span>
            <span class="sp__channel-text">
              <b>{{ c.name }}</b>
              <span v-if="c.description">{{ c.description }}</span>
            </span>
            <span class="sp__channel-go">
              {{ t('sponsor.go') }}
              <ArrowTopRightOnSquareIcon aria-hidden="true" />
            </span>
          </a>
        </div>
      </section>

      <section class="pp-card sp__sec">
        <h2 class="pp-title sp__sec-title">{{ t('sponsor.costs') }}</h2>
        <PEmpty v-if="!page.costs.length" compact :icon="ReceiptPercentIcon" :title="t('sponsor.noCosts')" />
        <template v-else>
          <div class="pp-rows">
            <div v-for="(c, i) in page.costs" :key="i" class="sp__cost">
              <span class="sp__cost-text">
                <b>{{ c.name }}</b>
                <span v-if="c.description">{{ c.description }}</span>
              </span>
              <span class="pp-num sp__cost-amount">{{ t('sponsor.perMonth', { n: fmtYuan(c.amount) }) }}</span>
            </div>
          </div>
          <div class="sp__total">
            <span>{{ t('sponsor.total') }}</span>
            <b class="pp-num">{{ t('sponsor.perMonth', { n: fmtYuan(page.total) }) }}</b>
          </div>
        </template>
      </section>
    </template>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowTopRightOnSquareIcon, HeartIcon, ReceiptPercentIcon } from '@heroicons/vue/24/outline'
import { getSponsorPage } from '@passport/api/sponsor'
import PEmpty from '@passport/components/PEmpty.vue'
import { errorText } from '@passport/utils/format'
import { fmtYuan } from '@passport/utils/money'
import type { SponsorPage } from '@/types/v1/sponsor'

const { t } = useI18n()

const page = ref<SponsorPage>()
const error = ref('')

onMounted(async () => {
  try {
    const res = await getSponsorPage()
    page.value = { channels: res.channels || [], costs: res.costs || [], total: Number(res.total || 0) }
  } catch (e) {
    error.value = errorText(e)
  }
})
</script>

<style scoped>
.sp {
  width: 100%;
  max-width: 1000px;
  margin: 0 auto;
  padding: 18px 20px 42px;
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.sp__head {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.sp__head .pp-hint {
  margin: 0;
  font-size: 13px;
}
.sp__title {
  font-size: 22px;
}
.sp__sec {
  padding: 16px 18px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.sp__sec-title {
  font-size: 16px;
}
.sp__channels {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
  gap: 10px;
}
.sp__channel {
  display: flex;
  align-items: center;
  gap: 12px;
  min-height: 64px;
  padding: 12px 14px;
  border: 1px solid var(--m-line);
  border-radius: 16px;
  background: var(--m-s2);
  color: var(--m-ink);
  text-decoration: none;
  transition:
    border-color 0.15s,
    background 0.15s;
}
.sp__channel:hover,
.sp__channel:focus-visible {
  border-color: var(--m-p);
  background: var(--m-pSoft);
}
.sp__channel-ico {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 38px;
  height: 38px;
  border-radius: 12px;
  flex: none;
  background: var(--m-pSoft);
  color: var(--m-pInk);
}
.sp__channel-ico svg {
  width: 20px;
  height: 20px;
}
.sp__channel-text,
.sp__cost-text {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.sp__channel-text b,
.sp__cost-text b {
  font-size: 14px;
  font-weight: 600;
}
.sp__channel-text span,
.sp__cost-text span {
  font-size: 12px;
  line-height: 1.5;
  color: var(--m-ink2);
}
.sp__channel-go {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex: none;
  font-size: 13px;
  font-weight: 600;
  color: var(--m-pInk);
}
.sp__channel-go svg {
  width: 15px;
  height: 15px;
}
.sp__cost {
  display: flex;
  align-items: center;
  gap: 12px;
  min-height: 48px;
  padding: 8px 0;
}
.sp__cost-amount {
  flex: none;
  font-size: 14px;
  font-weight: 600;
}
.sp__total {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 14px;
  border-radius: 14px;
  background: var(--m-pSoft);
  font-size: 14px;
  font-weight: 600;
}
.sp__total b {
  font-size: 20px;
  color: var(--m-pInk);
}
@media (max-width: 768px) {
  .sp {
    padding: 16px;
  }
  .sp__title {
    font-size: 18px;
  }
  .sp__sec {
    padding: 12px;
  }
  .sp__channels {
    grid-template-columns: 1fr;
  }
}
</style>
