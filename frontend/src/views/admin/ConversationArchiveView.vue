<template>
  <AppLayout>
    <TablePageLayout>
      <template #filters>
        <div class="space-y-4">
          <div
            v-if="archiveDisabled"
            role="alert"
            class="flex items-start gap-3 rounded-xl border border-amber-200 bg-amber-50 p-4 text-sm text-amber-800 dark:border-amber-800/60 dark:bg-amber-900/20 dark:text-amber-300"
          >
            <svg
              class="mt-0.5 h-5 w-5 shrink-0"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              stroke-linecap="round"
              stroke-linejoin="round"
              aria-hidden="true"
            >
              <circle cx="12" cy="12" r="10" />
              <path d="M12 8v4m0 4h.01" />
            </svg>

            <div>
              <p class="font-medium">
                {{ t('admin.conversationArchive.disabled.title') }}
              </p>
              <p class="mt-1">
                {{ t('admin.conversationArchive.disabled.description') }}
              </p>
            </div>
          </div>

          <form
            class="flex flex-wrap items-end gap-3"
            @submit.prevent="applyFilters"
          >
            <div class="w-full min-w-0 sm:w-auto sm:min-w-[200px] sm:flex-1">
              <label
                for="archive-email"
                class="mb-1.5 block text-sm font-medium text-gray-700 dark:text-gray-300"
              >
                {{ t('admin.conversationArchive.filters.email') }}
              </label>
              <input
                id="archive-email"
                v-model="filters.email"
                type="text"
                inputmode="email"
                autocomplete="off"
                class="input w-full"
                :placeholder="t('admin.conversationArchive.filters.emailPlaceholder')"
              />
            </div>

            <div class="w-full min-w-0 sm:w-auto sm:min-w-[180px] sm:flex-1">
              <label
                for="archive-model"
                class="mb-1.5 block text-sm font-medium text-gray-700 dark:text-gray-300"
              >
                {{ t('admin.conversationArchive.filters.model') }}
              </label>
              <input
                id="archive-model"
                v-model="filters.model"
                type="text"
                autocomplete="off"
                class="input w-full"
                :placeholder="t('admin.conversationArchive.filters.modelPlaceholder')"
              />
            </div>

            <div class="grid w-full min-w-0 grid-cols-2 gap-3 sm:w-auto">
              <div class="min-w-0">
                <label
                  for="archive-from"
                  class="mb-1.5 block text-sm font-medium text-gray-700 dark:text-gray-300"
                >
                  {{ t('admin.conversationArchive.filters.from') }}
                </label>
                <input
                  id="archive-from"
                  v-model="filters.from"
                  type="date"
                  class="input w-full min-w-0"
                  :max="filters.to || undefined"
                />
              </div>

              <div class="min-w-0">
                <label
                  for="archive-to"
                  class="mb-1.5 block text-sm font-medium text-gray-700 dark:text-gray-300"
                >
                  {{ t('admin.conversationArchive.filters.to') }}
                </label>
                <input
                  id="archive-to"
                  v-model="filters.to"
                  type="date"
                  class="input w-full min-w-0"
                  :min="filters.from || undefined"
                />
              </div>
            </div>

            <div class="flex w-full items-center gap-2 sm:w-auto">
              <button
                type="submit"
                class="btn btn-secondary flex flex-1 items-center justify-center gap-2 whitespace-nowrap sm:flex-none"
                :disabled="loading || detailLoading"
              >
                <Icon
                  name="refresh"
                  class="h-4 w-4"
                  :class="{ 'animate-spin': loading }"
                />
                {{ t('admin.conversationArchive.actions.refresh') }}
              </button>

              <button
                type="button"
                class="btn btn-secondary flex-1 whitespace-nowrap sm:flex-none"
                :disabled="loading || detailLoading"
                @click="resetFilters"
              >
                {{ t('admin.conversationArchive.actions.reset') }}
              </button>
            </div>
          </form>
        </div>
      </template>

      <template #table>
        <DataTable
          :columns="columns"
          :data="entries"
          :loading="loading"
        >
          <template #cell-created_at="{ value }">
            <span class="whitespace-nowrap text-sm text-gray-600 dark:text-gray-300">
              {{ value ? formatDateTimeToMinute(value) : '—' }}
            </span>
          </template>

          <template #cell-user_email="{ row }">
            <div class="min-w-0">
              <div
                class="max-w-[220px] truncate text-sm font-medium text-gray-900 dark:text-white"
                :title="row.user_email || undefined"
              >
                {{ row.user_email || '—' }}
              </div>
              <div class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
                ID: {{ row.user_id }}
              </div>
            </div>
          </template>

          <template #cell-model="{ value }">
            <span
              class="inline-block max-w-[220px] truncate rounded-md bg-gray-100 px-2 py-1 align-middle font-mono text-xs text-gray-700 dark:bg-gray-800 dark:text-gray-300"
              :title="value || undefined"
            >
              {{ value || '—' }}
            </span>
          </template>

          <template #cell-endpoint="{ value }">
            <span
              class="block max-w-[260px] truncate font-mono text-xs text-gray-600 dark:text-gray-300"
              :title="value || undefined"
            >
              {{ value || '—' }}
            </span>
          </template>

          <template #cell-bytes="{ value }">
            <span
              class="whitespace-nowrap text-sm tabular-nums text-gray-600 dark:text-gray-300"
              :title="`${value} B`"
            >
              {{ formatBytes(value) }}
            </span>
          </template>

          <template #cell-actions="{ row }">
            <button
              type="button"
              class="inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-sm font-medium text-primary-600 transition-colors hover:bg-primary-50 disabled:cursor-not-allowed disabled:opacity-50 dark:text-primary-400 dark:hover:bg-primary-900/20"
              :title="t('admin.conversationArchive.actions.view')"
              :aria-label="t('admin.conversationArchive.actions.view')"
              :disabled="loading || detailLoading"
              @click="openDetail(row)"
            >
              <Icon name="eye" class="h-4 w-4" />
              <span class="hidden sm:inline">
                {{ t('admin.conversationArchive.actions.view') }}
              </span>
            </button>
          </template>
        </DataTable>
      </template>

      <template #pagination>
        <Pagination
          :page="page"
          :total="total"
          :page-size="pageSize"
          @update:page="handlePageChange"
          @update:pageSize="handlePageSizeChange"
        />
      </template>
    </TablePageLayout>

    <Teleport to="body">
      <Transition
        enter-active-class="transition-opacity duration-200"
        leave-active-class="transition-opacity duration-150"
        enter-from-class="opacity-0"
        leave-to-class="opacity-0"
      >
        <div
          v-if="drawerOpen"
          class="fixed inset-0 z-50 flex justify-end"
        >
          <div
            class="absolute inset-0 bg-black/40 backdrop-blur-sm"
            aria-hidden="true"
            @click="closeDetail"
          />

          <section
            ref="drawerRef"
            role="dialog"
            aria-modal="true"
            aria-labelledby="archive-detail-title"
            tabindex="-1"
            class="relative flex h-full w-full max-w-4xl flex-col overflow-hidden bg-white shadow-2xl outline-none dark:bg-gray-900"
            @keydown.esc.stop="closeDetail"
            @keydown.tab="handleDrawerTab"
          >
            <header
              class="flex shrink-0 items-center justify-between gap-4 border-b border-gray-200 px-4 py-4 dark:border-gray-700 sm:px-6"
            >
              <div class="min-w-0">
                <h2
                  id="archive-detail-title"
                  class="text-lg font-semibold text-gray-900 dark:text-white"
                >
                  {{ t('admin.conversationArchive.detail.title') }}
                </h2>

                <p
                  v-if="selectedEntry"
                  class="mt-1 truncate text-sm text-gray-500 dark:text-gray-400"
                >
                  #{{ selectedEntry.id }}
                  <span class="mx-1">·</span>
                  {{ selectedEntry.user_email || `ID: ${selectedEntry.user_id}` }}
                  <span class="mx-1">·</span>
                  {{ formatDateTimeToMinute(selectedEntry.created_at) }}
                </p>
              </div>

              <button
                ref="closeButtonRef"
                type="button"
                class="shrink-0 rounded-lg p-2 text-gray-400 transition-colors hover:bg-gray-100 hover:text-gray-700 dark:hover:bg-gray-800 dark:hover:text-gray-200"
                :aria-label="t('admin.conversationArchive.actions.close')"
                :title="t('admin.conversationArchive.actions.close')"
                @click="closeDetail"
              >
                <svg
                  class="h-5 w-5"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  stroke-width="2"
                  stroke-linecap="round"
                  stroke-linejoin="round"
                  aria-hidden="true"
                >
                  <path d="M6 18 18 6M6 6l12 12" />
                </svg>
              </button>
            </header>

            <div
              v-if="detailLoading"
              role="status"
              class="flex flex-1 flex-col items-center justify-center gap-3 text-gray-500 dark:text-gray-400"
            >
              <div
                class="h-8 w-8 animate-spin rounded-full border-2 border-gray-200 border-t-primary-500 dark:border-gray-700 dark:border-t-primary-400"
                aria-hidden="true"
              />
              <span class="text-sm">
                {{ t('admin.conversationArchive.detail.loading') }}
              </span>
            </div>

            <div
              v-else-if="detailError"
              role="alert"
              class="flex flex-1 flex-col items-center justify-center gap-4 p-6 text-center"
            >
              <p class="text-sm text-red-600 dark:text-red-400">
                {{ detailError }}
              </p>

              <button
                type="button"
                class="btn btn-secondary inline-flex items-center gap-2"
                @click="retryDetail"
              >
                <Icon name="refresh" class="h-4 w-4" />
                {{ t('admin.conversationArchive.actions.retry') }}
              </button>
            </div>

            <div
              v-else-if="archiveDetail"
              class="min-h-0 flex-1 space-y-6 overflow-y-auto overscroll-contain p-4 sm:p-6"
            >
              <section>
                <h3 class="mb-3 text-sm font-semibold text-gray-900 dark:text-white">
                  {{ t('admin.conversationArchive.detail.metadata') }}
                </h3>

                <dl
                  class="grid grid-cols-1 gap-x-6 gap-y-4 rounded-xl border border-gray-200 bg-gray-50 p-4 dark:border-gray-700 dark:bg-gray-800/50 sm:grid-cols-2 lg:grid-cols-3"
                >
                  <div
                    v-for="item in metadata"
                    :key="item.key"
                    class="min-w-0"
                    :class="{ 'sm:col-span-2 lg:col-span-3': item.wide }"
                  >
                    <dt class="text-xs font-medium text-gray-500 dark:text-gray-400">
                      {{ item.label }}
                    </dt>

                    <dd
                      class="mt-1 break-all text-sm text-gray-900 dark:text-gray-100"
                      :class="{ 'font-mono': item.mono }"
                    >
                      <span
                        v-if="item.key === 'status'"
                        class="inline-flex rounded-md px-2 py-0.5 text-xs font-medium"
                        :class="statusClass(archiveDetail.record.status)"
                      >
                        {{ item.value }}
                      </span>
                      <template v-else>
                        {{ item.value }}
                      </template>
                    </dd>
                  </div>
                </dl>
              </section>

              <section
                v-for="section in contentSections"
                :key="section.key"
                class="min-w-0"
              >
                <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
                  <div class="flex flex-wrap items-center gap-2">
                    <h3 class="text-sm font-semibold text-gray-900 dark:text-white">
                      {{ section.title }}
                    </h3>

                    <span
                      v-if="section.truncated"
                      class="inline-flex rounded-full bg-amber-100 px-2 py-0.5 text-xs font-medium text-amber-700 dark:bg-amber-900/30 dark:text-amber-300"
                    >
                      {{ t('admin.conversationArchive.detail.truncated') }}
                    </span>

                    <span
                      v-if="section.omitted"
                      class="inline-flex rounded-full bg-red-100 px-2 py-0.5 text-xs font-medium text-red-700 dark:bg-red-900/30 dark:text-red-300"
                    >
                      {{ t('admin.conversationArchive.detail.omitted') }}
                    </span>

                    <span
                      v-if="section.raw"
                      class="inline-flex rounded-full bg-gray-100 px-2 py-0.5 text-xs font-medium text-gray-600 dark:bg-gray-800 dark:text-gray-300"
                    >
                      {{ section.isJson ? 'JSON' : t('admin.conversationArchive.detail.rawText') }}
                    </span>
                  </div>

                  <button
                    type="button"
                    class="btn btn-secondary inline-flex items-center gap-1.5 px-3 py-1.5 text-xs"
                    :disabled="!section.raw || copyingSection !== null"
                    @click="copyContent(section.key, section.raw)"
                  >
                    <svg
                      class="h-4 w-4"
                      viewBox="0 0 24 24"
                      fill="none"
                      stroke="currentColor"
                      stroke-width="1.8"
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      aria-hidden="true"
                    >
                      <rect x="8" y="8" width="13" height="13" rx="2" />
                      <path d="M16 8V5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h3" />
                    </svg>

                    {{
                      copyingSection === section.key
                        ? t('admin.conversationArchive.actions.copying')
                        : t('admin.conversationArchive.actions.copy')
                    }}
                  </button>
                </div>

                <div
                  v-if="section.omitted && !section.raw"
                  class="rounded-xl border border-dashed border-gray-300 bg-gray-50 px-4 py-8 text-center text-sm text-gray-500 dark:border-gray-700 dark:bg-gray-800/50 dark:text-gray-400"
                >
                  {{ t('admin.conversationArchive.detail.responseOmitted') }}
                </div>

                <div
                  v-else-if="!section.raw"
                  class="rounded-xl border border-dashed border-gray-300 bg-gray-50 px-4 py-8 text-center text-sm text-gray-500 dark:border-gray-700 dark:bg-gray-800/50 dark:text-gray-400"
                >
                  {{ t('admin.conversationArchive.detail.emptyContent') }}
                </div>

                <pre
                  v-else
                  tabindex="0"
                  class="max-h-[50vh] overflow-auto overscroll-contain whitespace-pre rounded-xl border border-gray-200 bg-gray-950 p-4 font-mono text-xs leading-6 text-gray-100 dark:border-gray-700 sm:text-sm"
                ><code>{{ section.formatted }}</code></pre>
              </section>
            </div>

            <footer
              class="flex shrink-0 justify-end border-t border-gray-200 px-4 py-3 dark:border-gray-700 sm:px-6"
            >
              <button
                type="button"
                class="btn btn-secondary"
                @click="closeDetail"
              >
                {{ t('admin.conversationArchive.actions.close') }}
              </button>
            </footer>
          </section>
        </div>
      </Transition>
    </Teleport>

    <TotpStepUpDialog :controller="stepUp" />
  </AppLayout>
</template>

<script setup lang="ts">
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  reactive,
  ref,
  shallowRef
} from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import Icon from '@/components/icons/Icon.vue'
import TotpStepUpDialog from '@/components/auth/TotpStepUpDialog.vue'
import { useAppStore } from '@/stores/app'
import { useStepUp, isStepUpCancelled } from '@/composables/useStepUp'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import { formatDateTimeToMinute } from '@/utils/format'
import { extractI18nErrorMessage } from '@/utils/apiError'
import conversationArchiveAPI, {
  type ArchiveDetail,
  type IndexEntry,
  type ListFilters
} from '@/api/admin/conversationArchive'

type ContentKey = 'request' | 'response'

interface ContentSection {
  key: ContentKey
  title: string
  raw: string
  formatted: string
  isJson: boolean
  truncated: boolean
  omitted: boolean
}

interface MetadataItem {
  key: string
  label: string
  value: string
  mono?: boolean
  wide?: boolean
}

interface FilterForm {
  email: string
  model: string
  from: string
  to: string
}

const { t } = useI18n()
const appStore = useAppStore()
const stepUp = useStepUp()

const filters = reactive<FilterForm>({
  email: '',
  model: '',
  from: '',
  to: ''
})

const appliedFilters = ref<ListFilters>({})
const entries = shallowRef<IndexEntry[]>([])
const loading = ref(false)
const archiveDisabled = ref(false)

const page = ref(1)
const pageSize = ref(getPersistedPageSize())
const total = ref(0)

const drawerOpen = ref(false)
const drawerRef = ref<HTMLElement | null>(null)
const closeButtonRef = ref<HTMLButtonElement | null>(null)
const selectedEntry = shallowRef<IndexEntry | null>(null)
const archiveDetail = shallowRef<ArchiveDetail | null>(null)
const detailLoading = ref(false)
const detailError = ref('')
const copyingSection = ref<ContentKey | null>(null)

let listController: AbortController | null = null
let detailController: AbortController | null = null
let listRequestId = 0
let detailRequestId = 0
let disposed = false
let previousBodyOverflow: string | null = null
let previousFocus: HTMLElement | null = null

const columns = computed(() => [
  {
    key: 'created_at',
    label: t('admin.conversationArchive.columns.time')
  },
  {
    key: 'user_email',
    label: t('admin.conversationArchive.columns.user')
  },
  {
    key: 'model',
    label: t('admin.conversationArchive.columns.model')
  },
  {
    key: 'endpoint',
    label: t('admin.conversationArchive.columns.endpoint')
  },
  {
    key: 'bytes',
    label: t('admin.conversationArchive.columns.size')
  },
  {
    key: 'actions',
    label: t('admin.conversationArchive.columns.actions')
  }
])

const metadata = computed<MetadataItem[]>(() => {
  if (!archiveDetail.value) {
    return []
  }

  const { entry, record } = archiveDetail.value
  const prefix = 'admin.conversationArchive.detail'

  return [
    {
      key: 'time',
      label: t(`${prefix}.time`),
      value: entry.created_at
        ? formatDateTimeToMinute(entry.created_at)
        : '—'
    },
    {
      key: 'email',
      label: t(`${prefix}.email`),
      value: entry.user_email || '—'
    },
    {
      key: 'user_id',
      label: t(`${prefix}.userId`),
      value: String(record.user_id),
      mono: true
    },
    {
      key: 'api_key_id',
      label: t(`${prefix}.apiKeyId`),
      value: String(record.api_key_id),
      mono: true
    },
    {
      key: 'model',
      label: t(`${prefix}.model`),
      value: record.model || '—',
      mono: true
    },
    {
      key: 'size',
      label: t(`${prefix}.size`),
      value: formatBytes(entry.bytes)
    },
    {
      key: 'status',
      label: t(`${prefix}.status`),
      value: String(record.status)
    },
    {
      key: 'duration_ms',
      label: t(`${prefix}.duration`),
      value: `${record.duration_ms} ms`
    },
    {
      key: 'stream',
      label: t(`${prefix}.stream`),
      value: record.stream
        ? t(`${prefix}.yes`)
        : t(`${prefix}.no`)
    },
    {
      key: 'endpoint',
      label: t(`${prefix}.endpoint`),
      value: record.endpoint || '—',
      mono: true,
      wide: true
    },
    {
      key: 'request_id',
      label: t(`${prefix}.requestId`),
      value: record.request_id || '—',
      mono: true,
      wide: true
    },
    {
      key: 'object_key',
      label: t(`${prefix}.objectKey`),
      value: entry.object_key || '—',
      mono: true,
      wide: true
    },
    {
      key: 'line_no',
      label: t(`${prefix}.lineNo`),
      value: String(entry.line_no),
      mono: true
    }
  ]
})

const contentSections = computed<ContentSection[]>(() => {
  if (!archiveDetail.value) {
    return []
  }

  const { record } = archiveDetail.value

  return [
    createContentSection(
      'request',
      record.request ?? '',
      record.request_truncated,
      false
    ),
    createContentSection(
      'response',
      record.response ?? '',
      record.response_truncated,
      record.response_omitted === true
    )
  ]
})

function createContentSection(
  key: ContentKey,
  raw: string,
  truncated: boolean,
  omitted: boolean
): ContentSection {
  let formatted = raw
  let isJson = false

  if (raw) {
    try {
      const parsed: unknown = JSON.parse(raw)
      formatted = JSON.stringify(parsed, null, 2) ?? raw
      isJson = true
    } catch {
      // SSE and other non-JSON payloads are displayed verbatim.
    }
  }

  return {
    key,
    title: t(`admin.conversationArchive.detail.${key}`),
    raw,
    formatted,
    isJson,
    truncated,
    omitted
  }
}

function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) {
    return '—'
  }

  return `${(bytes / 1024).toFixed(2)} KB`
}

function statusClass(status: number): string {
  if (status >= 200 && status < 300) {
    return 'bg-green-100 text-green-700 dark:bg-green-900/30 dark:text-green-300'
  }

  if (status >= 300 && status < 400) {
    return 'bg-blue-100 text-blue-700 dark:bg-blue-900/30 dark:text-blue-300'
  }

  if (status >= 400 && status < 500) {
    return 'bg-amber-100 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300'
  }

  if (status >= 500) {
    return 'bg-red-100 text-red-700 dark:bg-red-900/30 dark:text-red-300'
  }

  return 'bg-gray-100 text-gray-700 dark:bg-gray-800 dark:text-gray-300'
}

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}

function isServiceUnavailable(error: unknown): boolean {
  if (!isObject(error)) {
    return false
  }

  if (error.status === 503 || error.statusCode === 503) {
    return true
  }

  return isObject(error.response) && error.response.status === 503
}

function isAbortError(error: unknown): boolean {
  if (!isObject(error)) {
    return false
  }

  return (
    error.name === 'AbortError' ||
    error.name === 'CanceledError' ||
    error.code === 'ERR_CANCELED'
  )
}

function buildFilters(): ListFilters {
  const email = filters.email.trim()
  const model = filters.model.trim()

  return {
    ...(email ? { email } : {}),
    ...(model ? { model } : {}),
    ...(filters.from ? { from: filters.from } : {}),
    ...(filters.to ? { to: filters.to } : {})
  }
}

function applyFilters(): void {
  if (loading.value || detailLoading.value) {
    return
  }

  if (filters.from && filters.to && filters.from > filters.to) {
    appStore.showError(
      t('admin.conversationArchive.errors.invalidDateRange')
    )
    return
  }

  appliedFilters.value = buildFilters()
  page.value = 1
  void loadEntries()
}

function resetFilters(): void {
  if (loading.value || detailLoading.value) {
    return
  }

  filters.email = ''
  filters.model = ''
  filters.from = ''
  filters.to = ''

  appliedFilters.value = {}
  page.value = 1

  void loadEntries()
}

function handlePageChange(value: number): void {
  if (value === page.value || value < 1 || detailLoading.value) {
    return
  }

  page.value = value
  void loadEntries()
}

function handlePageSizeChange(value: number): void {
  if (value === pageSize.value || value < 1 || detailLoading.value) {
    return
  }

  pageSize.value = value
  page.value = 1

  void loadEntries()
}

async function loadEntries(): Promise<void> {
  if (disposed) {
    return
  }

  listController?.abort()

  const controller = new AbortController()
  const requestId = ++listRequestId
  const requestedPage = page.value
  const requestedPageSize = pageSize.value
  const requestedFilters = { ...appliedFilters.value }

  listController = controller
  loading.value = true

  const isCurrent = (): boolean =>
    !disposed &&
    requestId === listRequestId &&
    !controller.signal.aborted

  try {
    const result = await stepUp.run(() =>
      conversationArchiveAPI.list(
        requestedPage,
        requestedPageSize,
        requestedFilters,
        { signal: controller.signal }
      )
    )

    if (!isCurrent() || !result) {
      return
    }

    archiveDisabled.value = false
    entries.value = result.items ?? []
    total.value = result.total
    page.value = result.page
    pageSize.value = result.page_size
  } catch (error: unknown) {
    if (!isCurrent() || isAbortError(error) || isStepUpCancelled(error)) {
      return
    }

    entries.value = []
    total.value = 0

    if (isServiceUnavailable(error)) {
      archiveDisabled.value = true
      return
    }

    appStore.showError(
      extractI18nErrorMessage(
        error,
        t,
        'admin.conversationArchive.errors',
        t('admin.conversationArchive.errors.loadFailed')
      )
    )
  } finally {
    if (isCurrent()) {
      loading.value = false
      listController = null
    }
  }
}

function openDetail(entry: IndexEntry): void {
  if (disposed || loading.value || detailLoading.value) {
    return
  }

  if (!drawerOpen.value) {
    previousFocus =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null

    previousBodyOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
  }

  selectedEntry.value = entry
  archiveDetail.value = null
  detailError.value = ''
  drawerOpen.value = true

  void nextTick(() => {
    if (drawerOpen.value && !disposed) {
      closeButtonRef.value?.focus()
    }
  })

  void loadDetail(entry.id)
}

async function loadDetail(id: number): Promise<void> {
  if (disposed || !drawerOpen.value) {
    return
  }

  detailController?.abort()

  const controller = new AbortController()
  const requestId = ++detailRequestId

  detailController = controller
  detailLoading.value = true
  detailError.value = ''
  archiveDetail.value = null

  const isCurrent = (): boolean =>
    !disposed &&
    drawerOpen.value &&
    requestId === detailRequestId &&
    !controller.signal.aborted &&
    selectedEntry.value?.id === id

  try {
    const result = await stepUp.run(() =>
      conversationArchiveAPI.detail(id, {
        signal: controller.signal
      })
    )

    if (!isCurrent()) {
      return
    }

    if (!result) {
      closeDetail()
      return
    }

    archiveDisabled.value = false
    archiveDetail.value = result
    selectedEntry.value = result.entry
  } catch (error: unknown) {
    if (!isCurrent() || isAbortError(error)) {
      return
    }

    if (isStepUpCancelled(error)) {
      closeDetail()
      return
    }

    if (isServiceUnavailable(error)) {
      archiveDisabled.value = true
      entries.value = []
      total.value = 0
      closeDetail()
      return
    }

    const message = extractI18nErrorMessage(
      error,
      t,
      'admin.conversationArchive.errors',
      t('admin.conversationArchive.errors.detailFailed')
    )

    detailError.value = message
    appStore.showError(message)
  } finally {
    if (isCurrent()) {
      detailLoading.value = false
      detailController = null
    }
  }
}

function retryDetail(): void {
  if (!selectedEntry.value || detailLoading.value) {
    return
  }

  void loadDetail(selectedEntry.value.id)
}

function restoreBodyOverflow(): void {
  if (previousBodyOverflow !== null) {
    document.body.style.overflow = previousBodyOverflow
    previousBodyOverflow = null
  }
}

function closeDetail(): void {
  detailRequestId++
  detailController?.abort()
  detailController = null

  drawerOpen.value = false
  detailLoading.value = false
  detailError.value = ''
  selectedEntry.value = null
  archiveDetail.value = null
  copyingSection.value = null

  restoreBodyOverflow()

  const focusTarget = previousFocus
  previousFocus = null

  void nextTick(() => {
    if (
      !disposed &&
      !drawerOpen.value &&
      focusTarget?.isConnected
    ) {
      focusTarget.focus()
    }
  })
}

function handleDrawerTab(event: KeyboardEvent): void {
  const drawer = drawerRef.value

  if (!drawer || !drawer.contains(document.activeElement)) {
    return
  }

  const focusable = Array.from(
    drawer.querySelectorAll<HTMLElement>(
      'button:not([disabled]), a[href], input:not([disabled]), [tabindex="0"]'
    )
  )

  if (focusable.length === 0) {
    event.preventDefault()
    drawer.focus()
    return
  }

  const first = focusable[0]
  const last = focusable[focusable.length - 1]

  if (!first || !last) {
    return
  }

  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault()
    last.focus()
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault()
    first.focus()
  }
}

async function copyContent(key: ContentKey, raw: string): Promise<void> {
  if (!raw || copyingSection.value !== null) {
    return
  }

  const requestId = detailRequestId
  copyingSection.value = key

  try {
    if (!navigator.clipboard?.writeText) {
      throw new Error('Clipboard API unavailable')
    }

    await navigator.clipboard.writeText(raw)

    if (!disposed && requestId === detailRequestId) {
      appStore.showSuccess(
        t('admin.conversationArchive.messages.copySuccess')
      )
    }
  } catch {
    if (!disposed && requestId === detailRequestId) {
      appStore.showError(
        t('admin.conversationArchive.errors.copyFailed')
      )
    }
  } finally {
    if (!disposed && requestId === detailRequestId) {
      copyingSection.value = null
    }
  }
}

onMounted(() => {
  void loadEntries()
})

onBeforeUnmount(() => {
  disposed = true
  listRequestId++
  detailRequestId++

  listController?.abort()
  detailController?.abort()

  listController = null
  detailController = null

  restoreBodyOverflow()
})
</script>

