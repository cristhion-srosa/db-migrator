import { createI18n } from 'vue-i18n'
import enUS from './locales/en-us'
import ptBR from './locales/pt-br'
import esAR from './locales/es-ar'

const messages = {
  'en-us': enUS,
  'pt-br': ptBR,
  'es-ar': esAR,
} as const

export type AppLocale = keyof typeof messages

export const languageOptions: Array<{ value: AppLocale; label: string }> = [
  { value: 'en-us', label: 'English (US)' },
  { value: 'pt-br', label: 'Português (Brasil)' },
  { value: 'es-ar', label: 'Español (Argentina)' },
]

const defaultLocale: AppLocale = 'en-us'
const storageKey = 'app-language'

function normalizeLocale(raw?: string | null): AppLocale {
  const value = (raw || '').trim().toLowerCase()
  if (value in messages) return value as AppLocale
  if (value.startsWith('pt')) return 'pt-br'
  if (value.startsWith('es')) return 'es-ar'
  if (value.startsWith('en')) return 'en-us'
  return defaultLocale
}

function resolveInitialLocale(): AppLocale {
  if (typeof window === 'undefined') return defaultLocale
  const savedLocale = window.localStorage.getItem(storageKey)
  return normalizeLocale(savedLocale || window.navigator.language)
}

const initialLocale = resolveInitialLocale()

export const i18n = createI18n({
  legacy: false,
  globalInjection: true,
  locale: initialLocale,
  fallbackLocale: defaultLocale,
  messages,
})

export function setAppLocale(value: AppLocale) {
  const nextLocale = normalizeLocale(value)
  i18n.global.locale.value = nextLocale
  if (typeof document !== 'undefined') {
    document.documentElement.lang = nextLocale
  }
  if (typeof window !== 'undefined') {
    window.localStorage.setItem(storageKey, nextLocale)
  }
}

if (typeof document !== 'undefined') {
  document.documentElement.lang = initialLocale
}
