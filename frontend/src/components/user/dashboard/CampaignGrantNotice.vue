<template>
  <div
    v-if="notices.length > 0"
    data-testid="campaign-grant-notice"
    class="flex items-start gap-3 rounded-xl border border-green-200 bg-green-50 p-4 dark:border-green-800/50 dark:bg-green-900/20"
  >
    <Icon name="gift" size="md" class="mt-0.5 flex-shrink-0 text-green-600 dark:text-green-400" />
    <div class="min-w-0 flex-1 space-y-1">
      <p
        v-for="notice in notices"
        :key="notice.id"
        class="break-words text-sm font-medium text-green-800 dark:text-green-300"
      >
        {{ t('dashboard.campaignGranted', { name: notice.campaign_name, amount: notice.amount.toFixed(2) }) }}
      </p>
    </div>
    <button
      type="button"
      class="flex-shrink-0 rounded-lg p-1 text-green-700 transition-colors hover:bg-green-100 dark:text-green-400 dark:hover:bg-green-900/40"
      :title="t('common.close')"
      :aria-label="t('common.close')"
      @click="dismiss"
    >
      <Icon name="x" size="sm" />
    </button>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { ackCampaignNotices, listCampaignNotices, type CampaignNotice } from '@/api/campaigns'

const { t } = useI18n()
const notices = ref<CampaignNotice[]>([])

const dismiss = async () => {
  notices.value = []
  try {
    await ackCampaignNotices()
  } catch (error) {
    // 失败时下次进入控制台会再提示一次
    console.warn('Failed to acknowledge campaign notices:', error)
  }
}

onMounted(async () => {
  try {
    notices.value = await listCampaignNotices()
  } catch (error) {
    console.warn('Failed to load campaign notices:', error)
  }
})
</script>
