<template>
  <AuthLayout>
    <div class="space-y-6">
      <div class="text-center">
        <h2 class="text-2xl font-bold text-gray-900 dark:text-white">
          {{ t('auth.bridge.callbackTitle') }}
        </h2>
        <p class="mt-2 text-sm text-gray-500 dark:text-dark-400">
          {{ needsTotpChallenge ? t('auth.bridge.totpHint') : t('auth.bridge.callbackProcessing') }}
        </p>
      </div>

      <div v-if="needsTotpChallenge" class="space-y-3">
        <input
          v-model="totpCode"
          data-testid="bridge-totp"
          type="text"
          inputmode="numeric"
          maxlength="6"
          class="input w-full"
          placeholder="123456"
          :disabled="isSubmitting"
          @keyup.enter="handleSubmitTotpChallenge"
        />
        <button
          data-testid="bridge-totp-submit"
          class="btn btn-primary w-full"
          :disabled="isSubmitting || totpCode.trim().length !== 6"
          @click="handleSubmitTotpChallenge"
        >
          {{ isSubmitting ? t('common.processing') : t('auth.bridge.verifyAndContinue') }}
        </button>
      </div>
    </div>
  </AuthLayout>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { AuthLayout } from '@/components/layout'
import { useAuthStore, useAppStore } from '@/stores'
import {
  exchangeBridgeTicket,
  isTotp2FARequired,
  login2FA,
  persistOAuthTokenContext
} from '@/api/auth'
import { clearAllAffiliateReferralCodes } from '@/utils/oauthAffiliate'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const authStore = useAuthStore()
const appStore = useAppStore()

const needsTotpChallenge = ref(false)
const totpTempToken = ref('')
const totpCode = ref('')
const isSubmitting = ref(false)

function sanitizeRedirectPath(path: string | null | undefined): string {
  if (!path || !path.startsWith('/') || path.startsWith('//') || path.includes('://')) {
    return '/dashboard'
  }
  return path
}

async function failToLogin() {
  appStore.showError(t('auth.bridge.failed'))
  await router.replace({ path: '/login', query: { error: 'bridge_failed' } })
}

async function finalizeLogin(accessToken: string) {
  await authStore.setToken(accessToken)
  clearAllAffiliateReferralCodes()
  appStore.showSuccess(t('auth.loginSuccess'))
  await router.replace(sanitizeRedirectPath(route.query.redirect as string | undefined))
}

async function handleSubmitTotpChallenge() {
  const code = totpCode.value.trim()
  if (!totpTempToken.value || code.length !== 6) return
  isSubmitting.value = true
  try {
    const completion = await login2FA({ temp_token: totpTempToken.value, totp_code: code })
    await finalizeLogin(completion.access_token)
  } catch {
    await failToLogin()
  } finally {
    isSubmitting.value = false
  }
}

onMounted(async () => {
  // 先读票据并立即清 URL，票据不留在地址栏/历史/Referer 中。
  const ticket = typeof route.query.ticket === 'string' ? route.query.ticket.trim() : ''
  if (typeof window !== 'undefined') {
    window.history.replaceState(window.history.state, '', window.location.pathname)
  }
  if (!ticket) {
    await failToLogin()
    return
  }
  try {
    const data = await exchangeBridgeTicket(ticket)
    if (isTotp2FARequired(data)) {
      if (!data.temp_token) {
        await failToLogin()
        return
      }
      totpTempToken.value = data.temp_token
      needsTotpChallenge.value = true
      return
    }
    persistOAuthTokenContext(data)
    await finalizeLogin(data.access_token)
  } catch {
    await failToLogin()
  }
})
</script>
