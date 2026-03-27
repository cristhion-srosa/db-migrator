import { ref } from 'vue'
import { entity } from '../../wailsjs/go/models'

export type ConnectionConfig = entity.ConnectionConfig
export type ConnectionStatus = 'idle' | 'connecting' | 'loading_metadata' | 'ready'

const originConnected = ref(false)
const targetConnected = ref(false)
const originStatus = ref<ConnectionStatus>('idle')
const targetStatus = ref<ConnectionStatus>('idle')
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
    originStatus.value = 'idle'
    originError.value = ''
    originLoading.value = false
  }

  function resetTarget() {
    targetConnected.value = false
    targetStatus.value = 'idle'
    targetError.value = ''
    targetLoading.value = false
  }

  return {
    originConnected,
    targetConnected,
    originStatus,
    targetStatus,
    originError,
    targetError,
    originLoading,
    targetLoading,
    defaultConfig,
    resetOrigin,
    resetTarget,
  }
}
