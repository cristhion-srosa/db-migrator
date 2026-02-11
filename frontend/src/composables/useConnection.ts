import { ref } from 'vue'

export interface ConnectionConfig {
  host: string
  port: number
  user: string
  password: string
  database: string
  driver: string
}

const originConnected = ref(false)
const targetConnected = ref(false)
const originError = ref('')
const targetError = ref('')
const originLoading = ref(false)
const targetLoading = ref(false)

export function useConnection() {
  function defaultConfig(): ConnectionConfig {
    return {
      host: 'localhost',
      port: 3306,
      user: '',
      password: '',
      database: '',
      driver: 'mysql',
    }
  }

  function resetOrigin() {
    originConnected.value = false
    originError.value = ''
  }

  function resetTarget() {
    targetConnected.value = false
    targetError.value = ''
  }

  return {
    originConnected,
    targetConnected,
    originError,
    targetError,
    originLoading,
    targetLoading,
    defaultConfig,
    resetOrigin,
    resetTarget,
  }
}
