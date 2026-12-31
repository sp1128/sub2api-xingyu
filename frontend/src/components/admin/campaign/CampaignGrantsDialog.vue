<template>
  <BaseDialog
    :show="show"
    :title="campaign ? t('admin.campaigns.grants.title', { name: campaign.name }) : ''"
    width="extra-wide"
    @close="emit('close')"
  >
    <div class="space-y-4">
      <form class="flex flex-wrap items-end gap-3" @submit.prevent="grantManually">
        <div>
          <label for="campaign-grant-user" class="input-label">{{ t('admin.campaigns.grants.manualLabel') }}</label>
          <input
            id="campaign-grant-user"
            v-model.number="manualUserId"
            type="number"
            min="1"
            step="1"
            required
            class="input w-40"
            :placeholder="t('admin.campaigns.grants.userId')"
          />
        </div>
        <button type="submit" class="btn btn-secondary" :disabled="granting || campaign?.status === 'draft'">
          {{ t('admin.campaigns.grants.manualGrant') }}
        </button>
        <p class="input-hint basis-full">{{ t('admin.campaigns.grants.manualHint') }}</p>
      </form>

      <div class="flex flex-wrap items-center gap-3">
        <input
          v-model="search"
          type="text"
          class="input sm:max-w-64"
          :placeholder="t('admin.campaigns.grants.search')"
          @input="handleSearch"
        />
        <Select v-model="status" :options="statusOptions" class="w-36" @change="reload" />
      </div>

      <DataTable :columns="columns" :data="grants" :loading="loading">
        <template #cell-email="{ row }">
          <p class="text-sm text-gray-900 dark:text-white">{{ row.email }}</p>
          <p class="text-xs text-gray-500 dark:text-dark-400">#{{ row.user_id }}</p>
        </template>
        <template #cell-signup_source="{ value }">
          <span class="text-sm text-gray-600 dark:text-dark-300">{{ sourceLabel(value) }}</span>
        </template>
        <template #cell-ip="{ value }">
          <span class="text-sm text-gray-600 dark:text-dark-300">{{ value || '-' }}</span>
        </template>
        <template #cell-status="{ row }">
          <span :class="['badge', row.status === 'granted' ? 'badge-success' : 'badge-gray']">
            {{ row.status === 'granted' ? `+$${row.amount.toFixed(2)}` : t(`admin.campaigns.reasons.${row.reason}`) }}
          </span>
          <span v-if="row.manual" class="ml-2 text-xs text-gray-500 dark:text-dark-400">
            {{ t('admin.campaigns.grants.manual') }}
          </span>
        </template>
        <template #cell-created_at="{ row }">
          <span class="text-sm text-gray-500 dark:text-dark-400">
            {{ formatDateTime(row.granted_at || row.created_at) }}
          </span>
        </template>
      </DataTable>

      <Pagination
        v-if="total > pageSize"
        :page="page"
        :total="total"
        :page-size="pageSize"
        :show-page-size-selector="false"
        @update:page="changePage"
      />
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import Select from '@/components/common/Select.vue'
import type { Column } from '@/components/common/types'
import { adminAPI } from '@/api/admin'
import type { Campaign, CampaignGrant } from '@/api/admin/campaigns'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { formatDateTime } from '@/utils/format'
import { CAMPAIGN_SIGNUP_SOURCES } from './campaignOptions'

const props = defineProps<{ show: boolean; campaign: Campaign | null }>()
const emit = defineEmits<{ (e: 'close'): void; (e: 'granted'): void }>()

const { t } = useI18n()
const appStore = useAppStore()

const grants = ref<CampaignGrant[]>([])
const loading = ref(false)
const granting = ref(false)
const search = ref('')
const status = ref('')
const page = ref(1)
const pageSize = 20
const total = ref(0)
const manualUserId = ref<number | ''>('')

const statusOptions = computed(() => [
  { value: '', label: t('admin.campaigns.grants.all') },
  { value: 'granted', label: t('admin.campaigns.grants.granted') },
  { value: 'rejected', label: t('admin.campaigns.grants.rejected') }
])

const columns = computed<Column[]>(() => [
  { key: 'email', label: t('admin.campaigns.grants.user') },
  { key: 'signup_source', label: t('admin.campaigns.grants.source') },
  { key: 'ip', label: 'IP' },
  { key: 'status', label: t('admin.campaigns.grants.result') },
  { key: 'created_at', label: t('admin.campaigns.grants.time') }
])

const sourceLabel = (source: string) =>
  (CAMPAIGN_SIGNUP_SOURCES as readonly string[]).includes(source)
    ? t(`admin.campaigns.sources.${source}`)
    : source || '-'

let requestSeq = 0
const load = async () => {
  if (!props.campaign) return
  const seq = ++requestSeq
  loading.value = true
  try {
    const res = await adminAPI.campaigns.listGrants(props.campaign.id, page.value, pageSize, {
      status: status.value || undefined,
      search: search.value.trim() || undefined
    })
    if (seq !== requestSeq) return
    grants.value = res.items
    total.value = res.total
  } catch (error) {
    if (seq !== requestSeq) return
    appStore.showError(extractI18nErrorMessage(error, t, 'admin.campaigns.errors', t('admin.campaigns.loadFailed')))
  } finally {
    if (seq === requestSeq) loading.value = false
  }
}

const reload = () => {
  page.value = 1
  load()
}

const changePage = (next: number) => {
  page.value = next
  load()
}

let searchTimer: ReturnType<typeof setTimeout> | undefined
const handleSearch = () => {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(reload, 300)
}
onUnmounted(() => clearTimeout(searchTimer))

const grantManually = async () => {
  if (!props.campaign || !manualUserId.value) return
  granting.value = true
  try {
    const grant = await adminAPI.campaigns.grantManually(props.campaign.id, manualUserId.value)
    appStore.showSuccess(t('admin.campaigns.grants.manualDone', { email: grant.email, amount: grant.amount.toFixed(2) }))
    manualUserId.value = ''
    emit('granted')
    reload()
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'admin.campaigns.errors', t('admin.campaigns.saveFailed')))
  } finally {
    granting.value = false
  }
}

watch(
  () => props.show,
  (show) => {
    if (!show) return
    grants.value = []
    total.value = 0
    search.value = ''
    status.value = ''
    manualUserId.value = ''
    reload()
  }
)
</script>
