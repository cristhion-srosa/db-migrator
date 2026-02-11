import { ref } from 'vue'
import { entity } from '../../wailsjs/go/models'

export type ConnectionConfig = entity.ConnectionConfig

const originConnected = ref(false)
const targetConnected = ref(false)
const originError = ref('')
const targetError = ref('')
const originLoading = ref(false)
const targetLoading = ref(false)

export function useConnection() {
  function defaultConfig(): ConnectionConfig {
    return new entity.ConnectionConfig({
      host: 'localhost',
      port: 3306,
      user: '',
      password: '',
      database: '',
      driver: 'mysql',
    })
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
