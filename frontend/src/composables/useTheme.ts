import { ref } from 'vue'

const isDark = ref(false)

function applyTheme(dark: boolean) {
  isDark.value = dark
  document.documentElement.classList.toggle('dark', dark)
}

/**
 * 控制台的深浅主题。优先使用用户保存的选择，没有保存时跟随系统。
 * 每次调用都会重新读取，保证从首页等自带切换按钮的页面返回后状态一致。
 */
export function useTheme() {
  const savedTheme = localStorage.getItem('theme')
  applyTheme(
    savedTheme === 'dark' ||
      (!savedTheme && window.matchMedia('(prefers-color-scheme: dark)').matches)
  )

  function toggleTheme() {
    applyTheme(!isDark.value)
    localStorage.setItem('theme', isDark.value ? 'dark' : 'light')
  }

  return { isDark, toggleTheme }
}
