import { ref } from 'vue'

const STORAGE_KEY = 'sidebar_collapsed_groups'

function readCollapsedGroups(): Set<string> {
  try {
    const parsed: unknown = JSON.parse(localStorage.getItem(STORAGE_KEY) || '[]')
    return new Set(Array.isArray(parsed) ? parsed.filter((key): key is string => typeof key === 'string') : [])
  } catch {
    return new Set()
  }
}

// 每个页面都会重新挂载侧边栏，折叠状态放在模块级才能跨页面保留
const collapsedGroups = ref<Set<string>>(readCollapsedGroups())

function saveCollapsedGroups(groups: Set<string>) {
  collapsedGroups.value = groups
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify([...groups]))
  } catch {
    // 存储不可用时只在本次会话内生效
  }
}

/** 侧边栏导航分组的折叠状态，默认全部展开。 */
export function useSidebarGroups() {
  function isGroupOpen(key: string): boolean {
    return !collapsedGroups.value.has(key)
  }

  function toggleGroupOpen(key: string) {
    const next = new Set(collapsedGroups.value)
    if (!next.delete(key)) next.add(key)
    saveCollapsedGroups(next)
  }

  function expandAllGroups() {
    if (collapsedGroups.value.size > 0) saveCollapsedGroups(new Set())
  }

  return { isGroupOpen, toggleGroupOpen, expandAllGroups }
}
