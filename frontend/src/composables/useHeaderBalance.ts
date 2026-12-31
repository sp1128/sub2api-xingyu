import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores'

export function formatHeaderMoney(value: number): string {
  if (!Number.isFinite(value)) return '$0.00'
  return `$${value.toFixed(2)}`
}

/** 顶栏余额徽章和侧边栏账户菜单共用的余额数据与文案。 */
export function useHeaderBalance() {
  const { t } = useI18n()
  const authStore = useAuthStore()
  const user = computed(() => authStore.user)

  const availableBalance = computed(() => Number(user.value?.balance || 0))
  const frozenBalance = computed(() => Number(user.value?.frozen_balance || 0))
  const totalBalance = computed(() => availableBalance.value + frozenBalance.value)
  const balanceAvailableText = computed(() => t('common.availableBalance') === 'common.availableBalance' ? '可用余额' : t('common.availableBalance'))
  const balanceFrozenText = computed(() => t('common.frozenBalance') === 'common.frozenBalance' ? '冻结金额' : t('common.frozenBalance'))
  const balanceTotalText = computed(() => t('common.totalBalance') === 'common.totalBalance' ? '总余额' : t('common.totalBalance'))

  return {
    availableBalance,
    frozenBalance,
    totalBalance,
    balanceAvailableText,
    balanceFrozenText,
    balanceTotalText
  }
}
