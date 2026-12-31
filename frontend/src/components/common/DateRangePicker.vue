<template>
  <div class="relative" ref="containerRef">
    <button
      type="button"
      @click="toggle"
      :class="['date-picker-trigger', isOpen && 'date-picker-trigger-open']"
    >
      <span class="date-picker-icon">
        <Icon name="calendar" size="sm" />
      </span>
      <span class="date-picker-value">
        {{ displayValue }}
      </span>
      <span class="date-picker-chevron">
        <Icon
          name="chevronDown"
          size="sm"
          :class="['transition-transform duration-200', isOpen && 'rotate-180']"
        />
      </span>
    </button>

    <Teleport to="body">
      <Transition name="date-picker-dropdown">
        <div
          v-if="isOpen"
          ref="dropdownRef"
          class="date-picker-dropdown"
          :style="dropdownStyle"
        >
          <!-- Quick presets -->
          <div class="date-picker-presets">
            <button
              v-for="preset in presets"
              :key="preset.value"
              @click="selectPreset(preset)"
              :class="['date-picker-preset', isPresetActive(preset) && 'date-picker-preset-active']"
            >
              {{ t(preset.labelKey) }}
            </button>
          </div>

          <div class="date-picker-divider"></div>

          <!-- Custom date range inputs -->
          <div class="date-picker-custom">
            <div class="date-picker-field">
              <label class="date-picker-label">{{ t('dates.startDate') }}</label>
              <input
                type="date"
                v-model="localStartDate"
                :max="localEndDate || tomorrow()"
                class="date-picker-input"
                @change="onDateChange"
              />
            </div>
            <div class="date-picker-separator">
              <Icon name="arrowRight" size="sm" class="text-gray-400" />
            </div>
            <div class="date-picker-field">
              <label class="date-picker-label">{{ t('dates.endDate') }}</label>
              <input
                type="date"
                v-model="localEndDate"
                :min="localStartDate"
                :max="tomorrow()"
                class="date-picker-input"
                @change="onDateChange"
              />
            </div>
          </div>

          <!-- Apply button -->
          <div class="date-picker-actions">
            <button @click="apply" class="date-picker-apply">
              {{ t('dates.apply') }}
            </button>
          </div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import type { CSSProperties } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

interface DatePreset {
  labelKey: string
  value: string
  getRange: () => { start: string; end: string }
}

interface Props {
  startDate: string
  endDate: string
}

interface Emits {
  (e: 'update:startDate', value: string): void
  (e: 'update:endDate', value: string): void
  (e: 'change', range: { startDate: string; endDate: string; preset: string | null }): void
}

const props = defineProps<Props>()
const emit = defineEmits<Emits>()

const { t, locale } = useI18n()

const isOpen = ref(false)
const containerRef = ref<HTMLElement | null>(null)

// XY overlay: teleported date range picker
const dropdownRef = ref<HTMLElement | null>(null)

const dropdownStyle = ref<CSSProperties>({
  position: 'fixed',
  left: '0px',
  top: '0px',
  visibility: 'hidden',
  zIndex: 'var(--z-dropdown, 1000)'
})

const localStartDate = ref(props.startDate)
const localEndDate = ref(props.endDate)
const activePreset = ref<string | null>('last24Hours')

const today = () => formatDateToString(new Date())

// Tomorrow's date - used for max date to handle timezone differences
// When user is in a timezone behind the server, "today" on server might be "tomorrow" locally
const tomorrow = () => {
  const d = new Date()
  d.setDate(d.getDate() + 1)
  return formatDateToString(d)
}

// Helper function to format date to YYYY-MM-DD using local timezone
const formatDateToString = (date: Date): string => {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

const presets: DatePreset[] = [
  {
    labelKey: 'dates.today',
    value: 'today',
    getRange: () => {
      const t = today()
      return { start: t, end: t }
    }
  },
  {
    labelKey: 'dates.yesterday',
    value: 'yesterday',
    getRange: () => {
      const d = new Date()
      d.setDate(d.getDate() - 1)
      const yesterday = formatDateToString(d)
      return { start: yesterday, end: yesterday }
    }
  },
  {
    labelKey: 'dates.last24Hours',
    value: 'last24Hours',
    getRange: () => {
      const end = new Date()
      const start = new Date(end.getTime() - 24 * 60 * 60 * 1000)
      return {
        start: formatDateToString(start),
        end: formatDateToString(end)
      }
    }
  },
  {
    labelKey: 'dates.last7Days',
    value: '7days',
    getRange: () => {
      const end = today()
      const d = new Date()
      d.setDate(d.getDate() - 6)
      const start = formatDateToString(d)
      return { start, end }
    }
  },
  {
    labelKey: 'dates.last14Days',
    value: '14days',
    getRange: () => {
      const end = today()
      const d = new Date()
      d.setDate(d.getDate() - 13)
      const start = formatDateToString(d)
      return { start, end }
    }
  },
  {
    labelKey: 'dates.last30Days',
    value: '30days',
    getRange: () => {
      const end = today()
      const d = new Date()
      d.setDate(d.getDate() - 29)
      const start = formatDateToString(d)
      return { start, end }
    }
  },
  {
    labelKey: 'dates.thisMonth',
    value: 'thisMonth',
    getRange: () => {
      const now = new Date()
      const start = formatDateToString(new Date(now.getFullYear(), now.getMonth(), 1))
      return { start, end: today() }
    }
  },
  {
    labelKey: 'dates.lastMonth',
    value: 'lastMonth',
    getRange: () => {
      const now = new Date()
      const start = formatDateToString(new Date(now.getFullYear(), now.getMonth() - 1, 1))
      const end = formatDateToString(new Date(now.getFullYear(), now.getMonth(), 0))
      return { start, end }
    }
  }
]

const displayValue = computed(() => {
  if (activePreset.value) {
    const preset = presets.find((p) => p.value === activePreset.value)
    if (preset) return t(preset.labelKey)
  }

  if (localStartDate.value && localEndDate.value) {
    if (localStartDate.value === localEndDate.value) {
      return formatDate(localStartDate.value)
    }
    return `${formatDate(localStartDate.value)} - ${formatDate(localEndDate.value)}`
  }

  return t('dates.selectDateRange')
})

const formatDate = (dateStr: string): string => {
  const date = new Date(dateStr + 'T00:00:00')
  const dateLocale = locale.value === 'zh' ? 'zh-CN' : 'en-US'
  return date.toLocaleDateString(dateLocale, { month: 'short', day: 'numeric' })
}

const isPresetActive = (preset: DatePreset): boolean => {
  return activePreset.value === preset.value
}

const selectPreset = (preset: DatePreset) => {
  const range = preset.getRange()
  localStartDate.value = range.start
  localEndDate.value = range.end
  activePreset.value = preset.value
}

const onDateChange = () => {
  // Check if current dates match any preset
  activePreset.value = null
  for (const preset of presets) {
    const range = preset.getRange()
    if (range.start === localStartDate.value && range.end === localEndDate.value) {
      activePreset.value = preset.value
      break
    }
  }
}

// ----------------------------------------------------------
// Teleported dropdown positioning
// ----------------------------------------------------------

const DROPDOWN_GAP = 8
const VIEWPORT_PADDING = 8
const PREFERRED_DROPDOWN_WIDTH = 320

let positionFrame: number | null = null
let dropdownResizeObserver: ResizeObserver | null = null
let overlayListenersAttached = false

const getTriggerElement = (): HTMLElement | null => {
  return containerRef.value?.querySelector<HTMLElement>(
    '.date-picker-trigger'
  ) ?? containerRef.value
}

const updateDropdownPosition = () => {
  if (!isOpen.value || typeof window === 'undefined') return

  const trigger = getTriggerElement()
  const dropdown = dropdownRef.value

  if (!trigger || !dropdown) return

  const rect = trigger.getBoundingClientRect()

  // visualViewport improves behavior on mobile browsers,
  // especially when the virtual keyboard changes available space.
  const viewport = window.visualViewport

  const viewportWidth =
    viewport?.width ||
    document.documentElement.clientWidth ||
    window.innerWidth

  const viewportHeight =
    viewport?.height ||
    document.documentElement.clientHeight ||
    window.innerHeight

  const viewportLeft = viewport?.offsetLeft ?? 0
  const viewportTop = viewport?.offsetTop ?? 0

  const viewportRight = viewportLeft + viewportWidth
  const viewportBottom = viewportTop + viewportHeight

  const paddingX = Math.min(VIEWPORT_PADDING, viewportWidth / 2)
  const paddingY = Math.min(VIEWPORT_PADDING, viewportHeight / 2)

  const availableWidth = Math.max(
    0,
    viewportWidth - paddingX * 2
  )

  // The usual width is 320px. Extremely narrow mobile screens
  // shrink the dropdown instead of creating horizontal overflow.
  const width = Math.min(
    Math.max(PREFERRED_DROPDOWN_WIDTH, rect.width),
    availableWidth
  )

  // Apply width before measuring height so wrapped content and
  // mobile layouts are measured at their final available width.
  dropdown.style.width = `${width}px`

  const borderHeight = Math.max(
    0,
    dropdown.offsetHeight - dropdown.clientHeight
  )

  // scrollHeight preserves the full content height even when a
  // previous placement already constrained max-height.
  const naturalHeight = Math.max(
    dropdown.scrollHeight + borderHeight,
    dropdown.offsetHeight
  )

  const minLeft = viewportLeft + paddingX

  const maxLeft = Math.max(
    minLeft,
    viewportRight - paddingX - width
  )

  const left = Math.min(
    Math.max(rect.left, minLeft),
    maxLeft
  )

  const minTop = viewportTop + paddingY
  const maxBottom = viewportBottom - paddingY

  // A completely scrolled-away trigger should not leave a
  // detached menu floating at the viewport edge.
  //
  // Skip this check for zero-sized DOM geometry, as used by
  // jsdom and temporarily hidden layout containers.
  if (
    (rect.width > 0 || rect.height > 0) &&
    (
      rect.bottom < viewportTop ||
      rect.top > viewportBottom ||
      rect.right < viewportLeft ||
      rect.left > viewportRight
    )
  ) {
    isOpen.value = false
    return
  }

  const spaceBelow = Math.max(
    0,
    maxBottom - rect.bottom - DROPDOWN_GAP
  )

  const spaceAbove = Math.max(
    0,
    rect.top - DROPDOWN_GAP - minTop
  )

  // Prefer opening downwards. Flip upwards when the dropdown
  // does not fit and the upper side has more usable space.
  const openAbove =
    naturalHeight > spaceBelow &&
    spaceAbove > spaceBelow

  const availableHeight = openAbove
    ? spaceAbove
    : spaceBelow

  const renderedHeight = Math.min(
    naturalHeight,
    availableHeight
  )

  let top = openAbove
    ? rect.top - DROPDOWN_GAP - renderedHeight
    : rect.bottom + DROPDOWN_GAP

  const maxTop = Math.max(
    minTop,
    maxBottom - renderedHeight
  )

  top = Math.min(Math.max(top, minTop), maxTop)

  dropdownStyle.value = {
    position: 'fixed',
    left: `${left}px`,
    top: `${top}px`,
    width: `${width}px`,
    maxHeight: `${availableHeight}px`,
    visibility: 'visible',
    zIndex: 'var(--z-dropdown, 1000)',
    transformOrigin: openAbove ? 'bottom left' : 'top left'
  }
}

const scheduleDropdownPosition = () => {
  if (!isOpen.value || typeof window === 'undefined') return

  if (positionFrame !== null) return

  if (typeof window.requestAnimationFrame !== 'function') {
    updateDropdownPosition()
    return
  }

  positionFrame = window.requestAnimationFrame(() => {
    positionFrame = null
    updateDropdownPosition()
  })
}

const handleOverlayScroll = (event: Event) => {
  const target = event.target

  // Scrolling inside a height-constrained dropdown must not
  // dismiss or unnecessarily reposition the dropdown itself.
  if (
    target instanceof Node &&
    dropdownRef.value?.contains(target)
  ) {
    return
  }

  scheduleDropdownPosition()
}

const startOverlayTracking = () => {
  if (typeof window === 'undefined') return
  if (overlayListenersAttached) return

  overlayListenersAttached = true

  // Capture scroll events from nested scroll containers too.
  window.addEventListener('scroll', handleOverlayScroll, true)
  window.addEventListener('resize', scheduleDropdownPosition)

  window.visualViewport?.addEventListener(
    'resize',
    scheduleDropdownPosition
  )

  window.visualViewport?.addEventListener(
    'scroll',
    scheduleDropdownPosition
  )

  if (typeof ResizeObserver !== 'undefined') {
    dropdownResizeObserver = new ResizeObserver(() => {
      scheduleDropdownPosition()
    })

    const trigger = getTriggerElement()

    if (trigger) {
      dropdownResizeObserver.observe(trigger)
    }

    if (dropdownRef.value) {
      dropdownResizeObserver.observe(dropdownRef.value)
    }
  }
}

const stopOverlayTracking = () => {
  if (typeof window === 'undefined') return

  if (
    positionFrame !== null &&
    typeof window.cancelAnimationFrame === 'function'
  ) {
    window.cancelAnimationFrame(positionFrame)
  }

  positionFrame = null

  dropdownResizeObserver?.disconnect()
  dropdownResizeObserver = null

  if (!overlayListenersAttached) return

  overlayListenersAttached = false

  window.removeEventListener('scroll', handleOverlayScroll, true)
  window.removeEventListener('resize', scheduleDropdownPosition)

  window.visualViewport?.removeEventListener(
    'resize',
    scheduleDropdownPosition
  )

  window.visualViewport?.removeEventListener(
    'scroll',
    scheduleDropdownPosition
  )
}

// flush: 'post' ensures that Vue has mounted the Teleport target
// before measuring. It also avoids an extra nextTick requirement
// for the initial positioning in component tests.
watch(isOpen, (open) => {
  if (!open) {
    stopOverlayTracking()
    return
  }

  startOverlayTracking()
  updateDropdownPosition()
}, { flush: 'post' })

// Locale changes can alter preset text and dropdown geometry.
watch(locale, () => {
  if (isOpen.value) {
    scheduleDropdownPosition()
  }
}, { flush: 'post' })

const toggle = () => {
  if (!isOpen.value) {
    // Avoid a visible flash at the previous trigger position.
    dropdownStyle.value = {
      position: 'fixed',
      left: '0px',
      top: '0px',
      visibility: 'hidden',
      zIndex: 'var(--z-dropdown, 1000)'
    }
  }

  isOpen.value = !isOpen.value
}

const apply = () => {
  emit('update:startDate', localStartDate.value)
  emit('update:endDate', localEndDate.value)
  emit('change', {
    startDate: localStartDate.value,
    endDate: localEndDate.value,
    preset: activePreset.value
  })
  isOpen.value = false
}

const handleClickOutside = (event: MouseEvent) => {
  if (!isOpen.value) return

  const target = event.target
  const container = containerRef.value
  const dropdown = dropdownRef.value

  if (!container || !(target instanceof Node)) return

  // Teleport moves the dropdown outside containerRef.
  // Both the trigger and the teleported panel are internal.
  const path = typeof event.composedPath === 'function'
    ? event.composedPath()
    : []

  if (container.contains(target) || path.includes(container)) {
    return
  }

  if (
    dropdown &&
    (dropdown.contains(target) || path.includes(dropdown))
  ) {
    return
  }

  isOpen.value = false
}

const handleEscape = (event: KeyboardEvent) => {
  if (event.key === 'Escape' && isOpen.value) {
    isOpen.value = false
  }
}

// Restore the applied range after dismissal, including parent updates from Apply.
watch(isOpen, (open) => {
  if (open) return
  localStartDate.value = props.startDate
  localEndDate.value = props.endDate
  onDateChange()
}, { flush: 'post' })

// Sync local state with props
watch(
  () => props.startDate,
  (val) => {
    localStartDate.value = val
    onDateChange()
  }
)

watch(
  () => props.endDate,
  (val) => {
    localEndDate.value = val
    onDateChange()
  }
)

onMounted(() => {
  document.addEventListener('click', handleClickOutside)
  document.addEventListener('keydown', handleEscape)
  // Initialize active preset detection
  onDateChange()
})

onUnmounted(() => {
  stopOverlayTracking()
  document.removeEventListener('click', handleClickOutside)
  document.removeEventListener('keydown', handleEscape)
})
</script>

<style scoped>
.date-picker-trigger {
  @apply flex items-center gap-2;
  @apply rounded-lg px-3 py-2 text-sm;
  @apply bg-white dark:bg-dark-800;
  @apply border border-gray-200 dark:border-dark-600;
  @apply text-gray-700 dark:text-gray-300;
  @apply transition-all duration-200;
  @apply focus:border-primary-500 focus:outline-none focus:ring-2 focus:ring-primary-500/30;
  @apply hover:border-gray-300 dark:hover:border-dark-500;
  @apply cursor-pointer;
}

.date-picker-trigger-open {
  @apply border-primary-500 ring-2 ring-primary-500/30;
}

.date-picker-icon {
  @apply text-gray-400 dark:text-dark-400;
}

.date-picker-value {
  @apply font-medium;
}

.date-picker-chevron {
  @apply text-gray-400 dark:text-dark-400;
}

.date-picker-dropdown {
  position: fixed;
  z-index: var(--z-dropdown, 1000);

  box-sizing: border-box;
  width: 320px;
  min-width: 0;
  max-width: calc(100vw - 16px);
  margin: 0;

  overflow-x: hidden;
  overflow-y: auto;
  overscroll-behavior: contain;

  @apply bg-white dark:bg-dark-800;
  @apply rounded-xl;
  @apply border border-gray-200 dark:border-dark-700;
  @apply shadow-lg shadow-black/10 dark:shadow-black/30;
}

.date-picker-presets {
  @apply grid grid-cols-2 gap-1 p-2;
}

.date-picker-preset {
  @apply rounded-md px-3 py-1.5 text-xs font-medium;
  @apply text-gray-600 dark:text-gray-400;
  @apply hover:bg-gray-100 dark:hover:bg-dark-700;
  @apply transition-colors duration-150;
}

.date-picker-preset-active {
  @apply bg-primary-100 dark:bg-primary-900/30;
  @apply text-primary-700 dark:text-primary-300;
}

.date-picker-divider {
  @apply border-t border-gray-100 dark:border-dark-700;
}

.date-picker-custom {
  @apply flex items-end gap-2 p-3;
}

.date-picker-field {
  @apply flex-1;
  min-width: 0;
}

.date-picker-field input {
  min-width: 0;
  max-width: 100%;
}

/* Avoid squeezing native date inputs on narrow mobile screens. */
@media (max-width: 380px) {
  .date-picker-custom {
    flex-direction: column;
    align-items: stretch;
  }

  .date-picker-field {
    width: 100%;
  }

  .date-picker-separator {
    display: none;
  }
}

.date-picker-label {
  @apply mb-1 block text-xs font-medium text-gray-500 dark:text-gray-400;
}

.date-picker-input {
  @apply w-full rounded-md px-2 py-1.5 text-sm;
  @apply bg-gray-50 dark:bg-dark-700;
  @apply border border-gray-200 dark:border-dark-600;
  @apply text-gray-900 dark:text-gray-100;
  @apply focus:border-primary-500 focus:outline-none focus:ring-2 focus:ring-primary-500/30;
}

.date-picker-input::-webkit-calendar-picker-indicator {
  @apply cursor-pointer opacity-60 hover:opacity-100;
  filter: invert(0.5);
}

.dark .date-picker-input::-webkit-calendar-picker-indicator {
  filter: none;
}

.date-picker-separator {
  @apply flex items-center justify-center pb-1;
}

.date-picker-actions {
  @apply flex justify-end p-2 pt-0;
}

.date-picker-apply {
  @apply rounded-lg px-4 py-1.5 text-sm font-medium;
  @apply bg-primary-600 text-white;
  @apply hover:bg-primary-700;
  @apply transition-colors duration-150;
}

/* Dropdown animation */
.date-picker-dropdown-enter-active,
.date-picker-dropdown-leave-active {
  /* Never animate fixed top/left during scroll or resize. */
  transition: opacity 0.2s ease, transform 0.2s ease;
}

.date-picker-dropdown-leave-active {
  pointer-events: none;
}

.date-picker-dropdown-enter-from,
.date-picker-dropdown-leave-to {
  opacity: 0;
  transform: translateY(-8px);
}
</style>
