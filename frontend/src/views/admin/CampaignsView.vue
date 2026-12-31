<template>
  <AppLayout>
    <TablePageLayout>
      <template #filters>
        <div class="flex flex-wrap items-center gap-3">
          <div class="flex-1 sm:max-w-64">
            <input
              v-model="search"
              type="text"
              :placeholder="t('admin.campaigns.search')"
              class="input"
              @input="handleSearch"
            />
          </div>
          <Select v-model="status" :options="statusOptions" class="w-36" @change="reload" />
          <div class="flex w-full items-center justify-end gap-2 sm:w-auto sm:flex-1">
            <button class="btn btn-secondary" :disabled="loading" :title="t('common.refresh')" @click="load">
              <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />
            </button>
            <button class="btn btn-primary" data-testid="campaign-create" @click="openForm(null)">
              <Icon name="plus" size="md" class="mr-1" />
              {{ t('admin.campaigns.create') }}
            </button>
          </div>
        </div>
      </template>

      <template #table>
        <DataTable :columns="columns" :data="campaigns" :loading="loading">
          <template #cell-name="{ row }">
            <p class="text-sm font-medium text-gray-900 dark:text-white">{{ row.name }}</p>
            <p class="text-xs text-gray-500 dark:text-dark-400">{{ t(`admin.campaigns.types.${row.type}`) }}</p>
          </template>
          <template #cell-phase="{ value }">
            <span :class="['badge', CAMPAIGN_PHASE_BADGES[value as CampaignPhase]]">
              {{ t(`admin.campaigns.phases.${value}`) }}
            </span>
          </template>
          <template #cell-bonus_amount="{ value }">
            <span class="text-sm font-medium text-gray-900 dark:text-white">${{ value.toFixed(2) }}</span>
          </template>
          <template #cell-granted_count="{ row }">
            <p class="text-sm text-gray-900 dark:text-white">
              {{ row.granted_count }} / {{ row.max_grants === 0 ? '∞' : row.max_grants }}
            </p>
            <p class="text-xs text-gray-500 dark:text-dark-400">
              {{ t('admin.campaigns.totalGranted', { amount: row.granted_amount.toFixed(2) }) }}
            </p>
          </template>
          <template #cell-period="{ row }">
            <p class="text-sm text-gray-600 dark:text-dark-300">
              {{ row.starts_at ? formatDateTimeToMinute(row.starts_at) : t('admin.campaigns.startsImmediately') }}
            </p>
            <p class="text-sm text-gray-600 dark:text-dark-300">
              {{ row.ends_at ? t('admin.campaigns.until', { time: formatDateTimeToMinute(row.ends_at) }) : t('admin.campaigns.noEnd') }}
            </p>
          </template>
          <template #cell-actions="{ row }">
            <div class="flex items-center gap-1">
              <button
                v-for="action in statusActions(row)"
                :key="action.status"
                class="btn btn-secondary btn-sm"
                :data-testid="`campaign-${action.status}`"
                @click="pending = { campaign: row, ...action }"
              >
                {{ action.label }}
              </button>
              <button :class="iconButton" :title="t('admin.campaigns.viewGrants')" @click="openGrants(row)">
                <Icon name="eye" size="sm" />
              </button>
              <button
                v-if="row.status !== 'ended'"
                :class="iconButton"
                :title="t('common.edit')"
                @click="openForm(row)"
              >
                <Icon name="edit" size="sm" />
              </button>
              <button
                v-if="row.status === 'draft'"
                :class="iconButton"
                :title="t('common.delete')"
                @click="pending = { campaign: row, status: 'delete', label: t('common.delete') }"
              >
                <Icon name="trash" size="sm" />
              </button>
            </div>
          </template>
        </DataTable>
      </template>

      <template #pagination>
        <Pagination
          v-if="pagination.total > 0"
          :page="pagination.page"
          :total="pagination.total"
          :page-size="pagination.page_size"
          @update:page="(page: number) => { pagination.page = page; load() }"
          @update:pageSize="(size: number) => { pagination.page_size = size; reload() }"
        />
      </template>
    </TablePageLayout>

    <CampaignFormDialog :show="formOpen" :campaign="editing" @close="formOpen = false" @saved="onSaved" />
    <CampaignGrantsDialog :show="grantsOpen" :campaign="viewing" @close="grantsOpen = false" @granted="load" />
    <ConfirmDialog
      :show="pending !== null"
      :title="pending?.label ?? ''"
      :message="pending ? t(`admin.campaigns.confirm.${pending.status}`, confirmParams(pending.campaign)) : ''"
      :confirm-text="pending?.label"
      :cancel-text="t('common.cancel')"
      :danger="pending?.status === 'ended' || pending?.status === 'delete'"
      @confirm="runPending"
      @cancel="pending = null"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import CampaignFormDialog from '@/components/admin/campaign/CampaignFormDialog.vue'
import CampaignGrantsDialog from '@/components/admin/campaign/CampaignGrantsDialog.vue'
import { CAMPAIGN_PHASE_BADGES } from '@/components/admin/campaign/campaignOptions'
import type { Column } from '@/components/common/types'
import { adminAPI } from '@/api/admin'
import type { Campaign, CampaignPhase, CampaignStatus } from '@/api/admin/campaigns'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import { useAppStore } from '@/stores/app'
import { extractI18nErrorMessage } from '@/utils/apiError'
import { formatDateTimeToMinute } from '@/utils/format'

type StatusAction = { status: CampaignStatus | 'delete'; label: string }

const { t } = useI18n()
const appStore = useAppStore()

const iconButton =
  'rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-gray-100 hover:text-gray-700 dark:hover:bg-dark-600 dark:hover:text-gray-300'

const campaigns = ref<Campaign[]>([])
const loading = ref(false)
const search = ref('')
const status = ref('')
const pagination = reactive({ page: 1, page_size: getPersistedPageSize(), total: 0 })

const formOpen = ref(false)
const editing = ref<Campaign | null>(null)
const grantsOpen = ref(false)
const viewing = ref<Campaign | null>(null)
const pending = ref<(StatusAction & { campaign: Campaign }) | null>(null)

const statusOptions = computed(() => [
  { value: '', label: t('admin.campaigns.allStatus') },
  { value: 'draft', label: t('admin.campaigns.statuses.draft') },
  { value: 'active', label: t('admin.campaigns.statuses.active') },
  { value: 'paused', label: t('admin.campaigns.statuses.paused') },
  { value: 'ended', label: t('admin.campaigns.statuses.ended') }
])

const columns = computed<Column[]>(() => [
  { key: 'name', label: t('admin.campaigns.columns.name') },
  { key: 'phase', label: t('admin.campaigns.columns.status') },
  { key: 'bonus_amount', label: t('admin.campaigns.columns.bonusAmount') },
  { key: 'granted_count', label: t('admin.campaigns.columns.granted') },
  { key: 'period', label: t('admin.campaigns.columns.period') },
  { key: 'actions', label: t('admin.campaigns.columns.actions') }
])

const statusActions = (c: Campaign): StatusAction[] => {
  // 时间已过的活动无法再开启，先编辑结束时间
  const start = { status: 'active' as const, label: t(c.status === 'paused' ? 'admin.campaigns.resume' : 'admin.campaigns.start') }
  const end = { status: 'ended' as const, label: t('admin.campaigns.end') }
  if (c.status === 'draft') return [start]
  if (c.status === 'paused') return [start, end]
  if (c.status === 'active') {
    return [...(c.phase === 'ended' ? [] : [{ status: 'paused' as const, label: t('admin.campaigns.pause') }]), end]
  }
  return []
}

const confirmParams = (c: Campaign) => ({
  name: c.name,
  amount: c.bonus_amount.toFixed(2),
  quota: c.max_grants === 0 ? t('admin.campaigns.unlimited') : c.max_grants
})

let controller: AbortController | null = null
const load = async () => {
  controller?.abort()
  const current = new AbortController()
  controller = current
  loading.value = true
  try {
    const res = await adminAPI.campaigns.list(
      pagination.page,
      pagination.page_size,
      { status: status.value || undefined, search: search.value.trim() || undefined },
      { signal: current.signal }
    )
    if (controller !== current) return
    campaigns.value = res.items
    pagination.total = res.total
  } catch (error) {
    if (controller !== current || current.signal.aborted) return
    appStore.showError(extractI18nErrorMessage(error, t, 'admin.campaigns.errors', t('admin.campaigns.loadFailed')))
  } finally {
    if (controller === current) {
      loading.value = false
      controller = null
    }
  }
}

const reload = () => {
  pagination.page = 1
  load()
}

let searchTimer: ReturnType<typeof setTimeout> | undefined
const handleSearch = () => {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(reload, 300)
}

const openForm = (campaign: Campaign | null) => {
  editing.value = campaign
  formOpen.value = true
}

const onSaved = () => {
  formOpen.value = false
  load()
}

const openGrants = (campaign: Campaign) => {
  viewing.value = campaign
  grantsOpen.value = true
}

const runPending = async () => {
  const action = pending.value
  if (!action) return
  pending.value = null
  try {
    if (action.status === 'delete') {
      await adminAPI.campaigns.delete(action.campaign.id)
    } else {
      await adminAPI.campaigns.setStatus(action.campaign.id, action.status)
    }
    appStore.showSuccess(t(`admin.campaigns.done.${action.status}`))
  } catch (error) {
    appStore.showError(extractI18nErrorMessage(error, t, 'admin.campaigns.errors', t('admin.campaigns.saveFailed')))
  }
  load()
}

onMounted(load)
onUnmounted(() => {
  clearTimeout(searchTimer)
  controller?.abort()
})
</script>
