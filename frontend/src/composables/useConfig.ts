import { ref } from 'vue'

const config = ref({
  wrapInTransaction: false,
  fetchBatchSize: 10000,
  insertBatchSize: 500,
})

export function useConfig() {
  function resetConfig() {
    config.value = { wrapInTransaction: false, fetchBatchSize: 10000, insertBatchSize: 500 }
  }

  return { config, resetConfig }
}
