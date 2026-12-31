<template>
  <BaseDialog
    :show="show"
    :title="campaign ? t('admin.campaigns.edit') : t('admin.campaigns.create')"
    width="wide"
    @close="emit('close')"
  >
    <form id="campaign-form" class="space-y-5" @submit.prevent="submit">
      <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div class="sm:col-span-2">
          <label for="campaign-name" class="input-label">{{ t('admin.campaigns.form.name') }}</label>
          <input id="campaign-name" v-model="form.name" type="text" required maxlength="100" class="input" />
        </div>
        <div>
          <label for="campaign-amount" class="input-label">{{ t('admin.campaigns.form.bonusAmount') }}</label>
          <input
            id="campaign-amount"
            v-model.number="form.bonus_amount"
            type="number"
            step="0.01"
            min="0.01"
            max="1000"
            required
            class="input"
          />
        </div>
        <div>
          <label for="campaign-quota" class="input-label">{{ t('admin.campaigns.form.maxGrants') }}</label>
          <input
            id="campaign-quota"
            v-model.number="form.max_grants"
            type="number"
            step="1"
            min="0"
            required
            class="input"
          />
          <p class="input-hint">{{ budgetHint }}</p>
        </div>
        <div>
          <label for="campaign-start" class="input-label">{{ t('admin.campaigns.form.startsAt') }}</label>
          <input id="campaign-start" v-model="form.starts_at" type="datetime-local" class="input" />
          <p class="input-hint">{{ t('admin.campaigns.form.startsAtHint') }}</p>
        </div>
        <div>
          <label for="campaign-end" class="input-label">{{ t('admin.campaigns.form.endsAt') }}</label>
          <input id="campaign-end" v-model="form.ends_at" type="datetime-local" class="input" />
          <p class="input-hint">{{ t('admin.campaigns.form.endsAtHint') }}</p>
        </div>
      </div>

      <fieldset>
        <legend class="input-label">{{ t('admin.campaigns.form.signupSources') }}</legend>
        <div class="flex flex-wrap gap-x-5 gap-y-2">
          <label
            v-for="source in CAMPAIGN_SIGNUP_SOURCES"
            :key="source"
            class="flex items-center gap-2 text-sm text-gray-700 dark:text-dark-200"
          >
            <input
              v-model="form.signup_sources"
              type="checkbox"
              :value="source"
              class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500 dark:border-dark-600 dark:bg-dark-700"
            />
            {{ t(`admin.campaigns.sources.${source}`) }}
          </label>
        </div>
      </fieldset>

      <div>
        <label for="campaign-ip" class="input-label">{{ t('admin.campaigns.form.maxGrantsPerIP') }}</label>
        <input
          id="campaign-ip"
          v-model.number="form.max_grants_per_ip"
          type="number"
          step="1"
          min="0"
          required
          class="input sm:max-w-48"
        />
        <p class="input-hint">{{ t('admin.campaigns.form.maxGrantsPerIPHint') }}</p>
      </div>

      <div>
        <label for="campaign-domains" class="input-label">{{ t('admin.campaigns.form.emailDomains') }}</label>
        <textarea id="campaign-domains" v-model="form.email_domains" rows="3" class="input"></textarea>
        <p class="input-hint">{{ t('admin.campaigns.form.emailDomainsHint') }}</p>
      </div>

      <div class="space-y-3 rounded-xl border border-gray-200 p-4 dark:border-dark-700">
        <div class="flex items-center justify-between gap-4">
          <div>
            <p class="text-sm font-medium text-gray-900 dark:text-white">{{ t('admin.campaigns.form.showBanner') }}</p>
            <p class="input-hint">{{ t('admin.campaigns.form.showBannerHint') }}</p>
          </div>
          <Toggle v-model="form.show_banner" :aria-label="t('admin.campaigns.form.showBanner')" />
        </div>
        <div v-if="form.show_banner">
          <label for="campaign-banner" class="input-label">
            {{ t('admin.campaigns.form.bannerText') }}
            <span class="ml-1 text-xs font-normal text-gray-400">({{ t('common.optional') }})</span>
          </label>
          <textarea id="campaign-banner" v-model="form.banner_text" rows="2" maxlength="200" class="input"></textarea>
        </div>
      </div>
    </form>

    <template #footer>
      <div class="flex justify-end gap-3">
        <button type="button" class="btn btn-secondary" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button type="submit" form="campaign-form" :disabled="saving" class="btn btn-primary">
          {{ saving ? t('common.saving') : campaign ? t('common.save') : t('admin.campaigns.saveDraft') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Toggle from '@/components/common/Toggle.vue'
import { adminAPI } from '@/api/admin'
import type { Campaign, CampaignPayload } from '@/api/admin/campaigns'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { formatDateTimeLocalInput, parseDateTimeLocalInput } from '@/utils/format'
import { CAMPAIGN_SIGNUP_SOURCES, DEFAULT_CAMPAIGN_EMAIL_DOMAINS } from './campaignOptions'

const props = defineProps<{ show: boolean; campaign: Campaign | null }>()
const emit = defineEmits<{ (e: 'close'): void; (e: 'saved'): void }>()

const { t } = useI18n()
const appStore = useAppStore()
const saving = ref(false)

const form = reactive({
  name: '',
  bonus_amount: 5,
  max_grants: 200,
  starts_at: '',
  ends_at: '',
  signup_sources: [] as string[],
  max_grants_per_ip: 2,
  email_domains: '',
  show_banner: true,
  banner_text: ''
})

const toLocalInput = (value: string | null) =>
  value ? formatDateTimeLocalInput(Math.floor(new Date(value).getTime() / 1000)) : ''

const toISO = (value: string) => {
  const seconds = parseDateTimeLocalInput(value)
  return seconds === null ? null : new Date(seconds * 1000).toISOString()
}

watch(
  () => props.show,
  (show) => {
    if (!show) return
    const c = props.campaign
    const nowSeconds = Math.floor(Date.now() / 1000)
    Object.assign(form, {
      name: c?.name ?? t('admin.campaigns.defaultName'),
      bonus_amount: c?.bonus_amount ?? 5,
      max_grants: c?.max_grants ?? 200,
      starts_at: c ? toLocalInput(c.starts_at) : '',
      ends_at: c ? toLocalInput(c.ends_at) : formatDateTimeLocalInput(nowSeconds + 14 * 86400),
      signup_sources: [...(c?.rules.signup_sources ?? ['email', 'xingyu-store'])],
      max_grants_per_ip: c?.rules.max_grants_per_ip ?? 2,
      email_domains: (c?.rules.email_domains ?? DEFAULT_CAMPAIGN_EMAIL_DOMAINS).join(', '),
      show_banner: c?.rules.show_banner ?? true,
      banner_text: c?.rules.banner_text ?? ''
    })
  },
  { immediate: true }
)

const budgetHint = computed(() => {
  if (!form.max_grants) return t('admin.campaigns.form.unlimitedHint')
  return t('admin.campaigns.form.budgetHint', { amount: ((form.bonus_amount || 0) * form.max_grants).toFixed(2) })
})

const submit = async () => {
  if (form.signup_sources.length === 0) {
    appStore.showError(t('admin.campaigns.form.sourceRequired'))
    return
  }
  const payload: CampaignPayload = {
    name: form.name,
    type: props.campaign?.type ?? 'signup_bonus',
    starts_at: toISO(form.starts_at),
    ends_at: toISO(form.ends_at),
    bonus_amount: form.bonus_amount,
    max_grants: form.max_grants,
    rules: {
      signup_sources: form.signup_sources,
      max_grants_per_ip: form.max_grants_per_ip,
      email_domains: form.email_domains.split(/[\s,，;；、]+/).filter(Boolean),
      show_banner: form.show_banner,
      banner_text: form.banner_text
    }
  }
  if (payload.starts_at && payload.ends_at && payload.ends_at <= payload.starts_at) {
    appStore.showError(t('admin.campaigns.form.invalidRange'))
    return
  }
  saving.value = true
  try {
    if (props.campaign) {
      await adminAPI.campaigns.update(props.campaign.id, payload)
    } else {
      await adminAPI.campaigns.create(payload)
    }
    appStore.showSuccess(t(props.campaign ? 'admin.campaigns.updated' : 'admin.campaigns.created'))
    emit('saved')
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'admin.campaigns.errors', t('admin.campaigns.saveFailed')))
  } finally {
    saving.value = false
  }
}
</script>
