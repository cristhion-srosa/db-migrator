import { ref } from 'vue'

const config = ref({
  wrapInTransaction: false,
})

export function useConfig() {
  function resetConfig() {
    config.value = { wrapInTransaction: false }
  }

  return { config, resetConfig }
}
