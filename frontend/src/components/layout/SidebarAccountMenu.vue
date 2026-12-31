<template>
  <div v-if="user" ref="dropdownRef" class="relative">
    <button
      type="button"
      class="flex w-full items-center gap-2.5 rounded-xl p-1.5 text-left transition-colors hover:bg-gray-100 dark:hover:bg-dark-800"
      :class="{ 'bg-gray-100 dark:bg-dark-800': dropdownOpen }"
      :aria-label="t('common.userMenu')"
      :title="collapsed ? displayName : undefined"
      @click="toggleDropdown"
    >
      <span
        class="flex h-9 w-9 flex-shrink-0 items-center justify-center overflow-hidden rounded-lg bg-gradient-to-br from-primary-500 to-primary-600 text-sm font-medium text-white shadow-sm"
      >
        <img v-if="avatarUrl" :src="avatarUrl" :alt="displayName" class="h-full w-full object-cover">
        <span v-else>{{ userInitials }}</span>
      </span>
      <span v-if="!collapsed" class="min-w-0 flex-1">
        <span class="block truncate text-sm font-medium text-gray-900 dark:text-white">{{ displayName }}</span>
        <span class="block truncate text-xs text-gray-500 dark:text-dark-400">{{ t('admin.users.roles.' + user.role) }}</span>
      </span>
    </button>

    <!-- 移动端向上弹出，桌面端在侧边栏右侧弹出 -->
    <transition name="dropdown">
      <div
        v-if="dropdownOpen"
        class="dropdown bottom-full left-0 mb-2 w-64 max-w-[calc(100vw-1rem)] origin-bottom-left lg:bottom-0 lg:left-full lg:mb-0 lg:ml-5"
      >
        <!-- User Info -->
        <div class="border-b border-gray-100 px-4 py-3 dark:border-dark-700">
          <div class="text-sm font-medium text-gray-900 dark:text-white">
            {{ displayName }}
          </div>
          <div class="truncate text-xs text-gray-500 dark:text-dark-400" :title="user.email">{{ user.email }}</div>
        </div>

        <!-- Balance (mobile only) -->
        <div class="border-b border-gray-100 px-4 py-2 dark:border-dark-700 sm:hidden">
          <div class="text-xs text-gray-500 dark:text-dark-400">
            {{ t('common.balance') }}
          </div>
          <div class="text-sm font-semibold tabular-nums text-primary-600 dark:text-primary-400">
            {{ formatHeaderMoney(availableBalance) }}
          </div>
          <div v-if="frozenBalance > 0" class="mt-1 text-xs text-amber-600 dark:text-amber-300">
            {{ balanceFrozenText }} {{ formatHeaderMoney(frozenBalance) }}
          </div>
        </div>

        <div class="py-1">
          <router-link to="/profile" @click="closeDropdown" class="dropdown-item">
            <Icon name="user" size="sm" />
            {{ t('nav.profile') }}
          </router-link>

          <router-link to="/keys" @click="closeDropdown" class="dropdown-item">
            <Icon name="key" size="sm" />
            {{ t('nav.apiKeys') }}
          </router-link>

          <a
            v-if="authStore.isAdmin"
            href="https://github.com/sp1128/sub2api-xingyu"
            target="_blank"
            rel="noopener noreferrer"
            @click="closeDropdown"
            class="dropdown-item"
          >
            <svg class="h-4 w-4" fill="currentColor" viewBox="0 0 24 24">
              <path
                fill-rule="evenodd"
                clip-rule="evenodd"
                d="M12 2C6.477 2 2 6.477 2 12c0 4.42 2.865 8.17 6.839 9.49.5.092.682-.217.682-.482 0-.237-.008-.866-.013-1.7-2.782.604-3.369-1.34-3.369-1.34-.454-1.156-1.11-1.464-1.11-1.464-.908-.62.069-.608.069-.608 1.003.07 1.531 1.03 1.531 1.03.892 1.529 2.341 1.087 2.91.831.092-.646.35-1.086.636-1.336-2.22-.253-4.555-1.11-4.555-4.943 0-1.091.39-1.984 1.029-2.683-.103-.253-.446-1.27.098-2.647 0 0 .84-.269 2.75 1.025A9.578 9.578 0 0112 6.836c.85.004 1.705.114 2.504.336 1.909-1.294 2.747-1.025 2.747-1.025.546 1.377.203 2.394.1 2.647.64.699 1.028 1.592 1.028 2.683 0 3.842-2.339 4.687-4.566 4.935.359.309.678.919.678 1.852 0 1.336-.012 2.415-.012 2.743 0 .267.18.578.688.48C19.138 20.167 22 16.418 22 12c0-5.523-4.477-10-10-10z"
              />
            </svg>
            {{ t('nav.github') }}
          </a>

        </div>

        <!-- Contact Support (only show if configured) -->
        <div
          v-if="contactInfo"
          class="border-t border-gray-100 px-4 py-2.5 dark:border-dark-700"
        >
          <div class="flex items-center gap-2 text-xs text-gray-500 dark:text-gray-400">
            <svg
              class="h-3.5 w-3.5 flex-shrink-0"
              fill="none"
              viewBox="0 0 24 24"
              stroke="currentColor"
              stroke-width="1.5"
            >
              <path
                stroke-linecap="round"
                stroke-linejoin="round"
                d="M20.25 8.511c.884.284 1.5 1.128 1.5 2.097v4.286c0 1.136-.847 2.1-1.98 2.193-.34.027-.68.052-1.02.072v3.091l-3-3c-1.354 0-2.694-.055-4.02-.163a2.115 2.115 0 01-.825-.242m9.345-8.334a2.126 2.126 0 00-.476-.095 48.64 48.64 0 00-8.048 0c-1.131.094-1.976 1.057-1.976 2.192v4.286c0 .837.46 1.58 1.155 1.951m9.345-8.334V6.637c0-1.621-1.152-3.026-2.76-3.235A48.455 48.455 0 0011.25 3c-2.115 0-4.198.137-6.24.402-1.608.209-2.76 1.614-2.76 3.235v6.226c0 1.621 1.152 3.026 2.76 3.235.577.075 1.157.14 1.74.194V21l4.155-4.155"
              />
            </svg>
            <span class="flex-shrink-0 whitespace-nowrap">{{ t('common.contactSupport') }}:</span>
          </div>
          <div class="mt-1 pl-[1.375rem] break-all text-xs font-medium text-gray-700 dark:text-gray-300">
            <a
              v-if="/^\S+@\S+\.\S+$/.test(contactInfo)"
              :href="`mailto:${contactInfo}`"
              class="hover:underline"
            >{{ contactInfo }}</a>
            <span v-else>{{ contactInfo }}</span>
          </div>
        </div>

        <div class="border-t border-gray-100 py-1 dark:border-dark-700">
          <button
            @click="handleLogout"
            class="dropdown-item w-full text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/20"
          >
            <svg
              class="h-4 w-4"
              fill="none"
              viewBox="0 0 24 24"
              stroke="currentColor"
              stroke-width="1.5"
            >
              <path
                stroke-linecap="round"
                stroke-linejoin="round"
                d="M15.75 9V5.25A2.25 2.25 0 0013.5 3h-6a2.25 2.25 0 00-2.25 2.25v13.5A2.25 2.25 0 007.5 21h6a2.25 2.25 0 002.25-2.25V15M12 9l-3 3m0 0l3 3m-3-3h12.75"
              />
            </svg>
            {{ t('nav.logout') }}
          </button>
        </div>
      </div>
    </transition>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAppStore, useAuthStore } from '@/stores'
import Icon from '@/components/icons/Icon.vue'
import { formatHeaderMoney, useHeaderBalance } from '@/composables/useHeaderBalance'

defineProps<{ collapsed: boolean }>()

const router = useRouter()
const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()

const user = computed(() => authStore.user)
const dropdownOpen = ref(false)
const dropdownRef = ref<HTMLElement | null>(null)
const contactInfo = computed(() => appStore.contactInfo)
const avatarUrl = computed(() => user.value?.avatar_url?.trim() || '')
const { availableBalance, frozenBalance, balanceFrozenText } = useHeaderBalance()

const userInitials = computed(() => {
  if (!user.value) return ''
  // Prefer username, fallback to email
  if (user.value.username) {
    return user.value.username.substring(0, 2).toUpperCase()
  }
  if (user.value.email) {
    // Get the part before @ and take first 2 chars
    const localPart = user.value.email.split('@')[0]
    return localPart.substring(0, 2).toUpperCase()
  }
  return ''
})

const displayName = computed(() => {
  if (!user.value) return ''
  return user.value.username || user.value.email?.split('@')[0] || ''
})

function toggleDropdown() {
  dropdownOpen.value = !dropdownOpen.value
}

function closeDropdown() {
  dropdownOpen.value = false
}

async function handleLogout() {
  closeDropdown()
  try {
    await authStore.logout()
  } catch (error) {
    // Ignore logout errors - still redirect to login
    console.error('Logout error:', error)
  }
  await router.push('/login')
}

function handleClickOutside(event: MouseEvent) {
  if (dropdownRef.value && !dropdownRef.value.contains(event.target as Node)) {
    closeDropdown()
  }
}

onMounted(() => {
  document.addEventListener('click', handleClickOutside)
})

onBeforeUnmount(() => {
  document.removeEventListener('click', handleClickOutside)
})
</script>

<style scoped>
.dropdown-enter-active,
.dropdown-leave-active {
  transition: all 0.2s ease;
}

.dropdown-enter-from,
.dropdown-leave-to {
  opacity: 0;
  transform: scale(0.95);
}
</style>
