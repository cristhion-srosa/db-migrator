import { ref } from 'vue'

export type ThemeMode = 'dark' | 'light'
export type InterfaceStyle = 'operational' | 'technical' | 'industrial'

const theme = ref<ThemeMode>(readTheme())
const interfaceStyle = ref<InterfaceStyle>(readStyle())

function readTheme(): ThemeMode {
  const saved = window.localStorage.getItem('theme')
  return saved === 'light' ? 'light' : 'dark'
}

function readStyle(): InterfaceStyle {
  const saved = window.localStorage.getItem('interface-style')
  if (saved === 'technical' || saved === 'industrial') return saved
  return 'operational'
}

function applyTheme() {
  document.documentElement.dataset.theme = theme.value
  document.documentElement.dataset.style = interfaceStyle.value
  window.localStorage.setItem('theme', theme.value)
  window.localStorage.setItem('interface-style', interfaceStyle.value)
}

applyTheme()

export function useTheme() {
  function setTheme(value: ThemeMode) {
    theme.value = value
    applyTheme()
  }

  function setInterfaceStyle(value: InterfaceStyle) {
    interfaceStyle.value = value
    applyTheme()
  }

  return {
    theme,
    interfaceStyle,
    setTheme,
    setInterfaceStyle,
  }
}
