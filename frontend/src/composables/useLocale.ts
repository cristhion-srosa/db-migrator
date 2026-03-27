import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { languageOptions, setAppLocale, type AppLocale } from '../i18n'

export function useLocale() {
  const { locale, t } = useI18n({ useScope: 'global' })

  const currentLocale = computed<AppLocale>({
    get: () => locale.value as AppLocale,
    set: (value) => setAppLocale(value),
  })

  function formatNumber(value: number): string {
    return new Intl.NumberFormat(currentLocale.value).format(value)
  }

  function formatTime(value: string | number | Date): string {
    const date = value instanceof Date ? value : new Date(value)
    if (Number.isNaN(date.getTime())) return String(value)

    return new Intl.DateTimeFormat(currentLocale.value, {
      hour: 'numeric',
      minute: '2-digit',
      second: '2-digit',
    }).format(date)
  }

  return {
    t,
    locale: currentLocale,
    languageOptions,
    setLocale: setAppLocale,
    formatNumber,
    formatTime,
  }
}
