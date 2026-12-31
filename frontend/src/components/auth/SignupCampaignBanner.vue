<template>
  <div
    v-if="campaign"
    data-testid="signup-campaign-banner"
    class="rounded-xl border border-primary-200 bg-primary-50 p-4 dark:border-primary-800/50 dark:bg-primary-900/20"
  >
    <div class="flex items-start gap-3">
      <Icon name="gift" size="md" class="mt-0.5 flex-shrink-0 text-primary-600 dark:text-primary-400" />
      <div class="min-w-0 space-y-1">
        <p class="text-sm font-semibold text-gray-900 dark:text-white">
          {{ t('auth.signupCampaign.title', { amount: formatAmount(campaign.bonus_amount) }) }}
        </p>
        <p v-if="campaign.banner_text" class="break-words text-sm text-gray-600 dark:text-dark-300">
          {{ campaign.banner_text }}
        </p>
        <p v-if="meta" class="text-xs text-gray-500 dark:text-dark-400">{{ meta }}</p>
        <p
          v-if="emailNotEligible"
          data-testid="signup-campaign-ineligible"
          class="text-xs text-amber-700 dark:text-amber-400"
        >
          {{ t('auth.signupCampaign.emailNotEligible') }}
        </p>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { getSignupCampaign, type SignupCampaign } from '@/api/campaigns'
import { formatDateTimeToMinute } from '@/utils/format'

const props = defineProps<{ email: string }>()

const { t } = useI18n()
const campaign = ref<SignupCampaign | null>(null)

const formatAmount = (value: number) => String(Number(value.toFixed(2)))

const meta = computed(() => {
  if (!campaign.value) return ''
  const parts: string[] = []
  if (campaign.value.remaining !== null) {
    parts.push(t('auth.signupCampaign.remaining', { count: campaign.value.remaining }))
  }
  if (campaign.value.ends_at) {
    parts.push(t('auth.signupCampaign.endsAt', { time: formatDateTimeToMinute(campaign.value.ends_at) }))
  }
  return parts.join(' · ')
})

// 域名输完整后再提示，避免输入过程中闪烁
const emailNotEligible = computed(() => {
  const domains = campaign.value?.email_domains ?? []
  const domain = props.email.trim().toLowerCase().split('@')[1] ?? ''
  if (domains.length === 0 || !/\.[a-z]{2,}$/.test(domain)) return false
  return !domains.some((allowed) => allowed === domain || allowed.startsWith(`${domain}.`))
})

onMounted(async () => {
  try {
    campaign.value = await getSignupCampaign()
  } catch (error) {
    // 横幅只是锦上添花，拿不到就不显示，不打扰注册
    console.warn('Failed to load signup campaign:', error)
  }
})
</script>
