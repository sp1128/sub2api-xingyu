<template>
  <Teleport to="body">
    <div v-if="open" class="fixed inset-0 z-50" data-testid="upstream-errors-drawer">
      <div class="absolute inset-0 bg-black/50" @click="emit('close')" />
      <aside
        class="absolute inset-y-0 right-0 flex w-full max-w-md flex-col bg-white shadow-xl dark:bg-dark-800"
        role="dialog"
        aria-modal="true"
        :aria-label="t('admin.accounts.card.upstreamErrorsTitle', { name: accountName })"
      >
        <header class="flex items-center justify-between gap-3 border-b border-gray-200 px-4 py-3 dark:border-dark-700">
          <div class="min-w-0">
            <h3 class="truncate text-sm font-semibold text-gray-900 dark:text-white">
              {{ t('admin.accounts.card.upstreamErrorsTitle', { name: accountName }) }}
            </h3>
            <p class="text-xs text-gray-400">{{ t('admin.accounts.card.upstreamErrorsHint') }}</p>
          </div>
          <div class="flex shrink-0 items-center gap-1">
            <button
              type="button"
              data-testid="upstream-errors-refresh"
              class="inline-flex h-8 w-8 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 disabled:opacity-50 dark:text-gray-300 dark:hover:bg-dark-700"
              :title="t('common.refresh')"
              :disabled="loading"
              @click="load"
            >
              <Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" />
            </button>
            <button
              type="button"
              data-testid="upstream-errors-close"
              class="inline-flex h-8 w-8 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-dark-700"
              :title="t('common.close')"
              @click="emit('close')"
            >
              <Icon name="x" size="sm" />
            </button>
          </div>
        </header>

        <div class="min-h-0 flex-1 overflow-y-auto px-4 py-3">
          <div v-if="loading && errors.length === 0" class="space-y-2" aria-busy="true">
            <div v-for="i in 4" :key="i" class="h-16 animate-pulse rounded-lg bg-gray-100 dark:bg-dark-700" />
          </div>
          <div
            v-else-if="loadError"
            data-testid="upstream-errors-load-error"
            class="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700 dark:bg-red-900/20 dark:text-red-300"
          >
            {{ t('admin.accounts.card.upstreamErrorsLoadFailed') }}
            <button type="button" class="ml-2 font-medium underline" @click="load">
              {{ t('common.refresh') }}
            </button>
          </div>
          <div
            v-else-if="errors.length === 0"
            data-testid="upstream-errors-empty"
            class="py-10 text-center text-sm text-gray-400"
          >
            {{ t('admin.accounts.card.upstreamErrorsEmpty') }}
          </div>
          <ul v-else class="space-y-2">
            <li
              v-for="error in errors"
              :key="error.id"
              data-testid="upstream-error-item"
              class="rounded-lg border border-gray-200 px-3 py-2.5 dark:border-dark-700"
            >
              <div class="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs">
                <span class="font-semibold tabular-nums text-red-600 dark:text-red-400">
                  {{ error.status_code || '—' }}
                </span>
                <span v-if="error.model" class="font-medium text-gray-700 dark:text-gray-200">{{ error.model }}</span>
                <span class="text-gray-400">{{ formatDateTime(error.created_at) }}</span>
                <span v-if="error.phase" class="rounded bg-gray-100 px-1.5 py-0.5 text-[11px] text-gray-500 dark:bg-dark-700 dark:text-gray-300">
                  {{ error.phase }}
                </span>
              </div>
              <p class="mt-1 break-words text-sm text-gray-800 dark:text-gray-100">
                {{ sanitizeUpstreamErrorText(error.message) || t('admin.accounts.card.upstreamErrorsNoMessage') }}
              </p>
              <div v-if="error.request_id" class="mt-1 flex items-center gap-1 text-[11px] text-gray-400">
                <span class="truncate font-mono" :title="error.request_id">{{ error.request_id }}</span>
                <button
                  type="button"
                  class="shrink-0 rounded px-1 py-0.5 hover:bg-gray-100 hover:text-gray-600 dark:hover:bg-dark-700"
                  :title="t('common.copy')"
                  @click="copyRequestId(error.request_id)"
                >
                  <Icon name="copy" size="xs" />
                </button>
              </div>
            </li>
          </ul>
        </div>
      </aside>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { opsAPI, type OpsErrorLog } from '@/api/admin/ops'
import { formatDateTime } from '@/utils/format'
import { sanitizeUpstreamErrorText, todayStartISO } from './upstreamErrorText'

const props = defineProps<{
  open: boolean
  accountId: number
  accountName: string
}>()

const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()

const errors = ref<OpsErrorLog[]>([])
const loading = ref(false)
const loadError = ref(false)

async function load() {
  if (!props.accountId) return
  loading.value = true
  loadError.value = false
  try {
    const result = await opsAPI.listUpstreamErrors({
      account_id: props.accountId,
      page: 1,
      page_size: 20,
      start_time: todayStartISO()
    })
    errors.value = result.items ?? []
  } catch {
    loadError.value = true
  } finally {
    loading.value = false
  }
}

async function copyRequestId(requestId: string) {
  try {
    await navigator.clipboard.writeText(requestId)
  } catch {
    // 剪贴板不可用时静默，request_id 已完整展示可手动复制
  }
}

watch(
  () => props.open,
  (open) => {
    if (open) void load()
  },
  { immediate: true }
)
</script>
