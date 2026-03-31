import { ref } from 'vue'
import { entity } from '../../wailsjs/go/models'

export type ConnectionConfig = entity.ConnectionConfig
export type ConnectionStatus = 'idle' | 'connecting' | 'loading_metadata' | 'ready'

function buildDefaultConfig(driver: string = 'mysql'): ConnectionConfig {
  return new entity.ConnectionConfig({
    host: 'localhost',
    port: defaultPortForDriver(driver),
    user: '',
    password: '',
    database: '',
    driver,
  })
}

const originConnected = ref(false)
const targetConnected = ref(false)
const originStatus = ref<ConnectionStatus>('idle')
const targetStatus = ref<ConnectionStatus>('idle')
const originError = ref('')
const targetError = ref('')
const originLoading = ref(false)
const targetLoading = ref(false)
const originConfig = ref<ConnectionConfig>(buildDefaultConfig())
const targetConfig = ref<ConnectionConfig>(buildDefaultConfig())

export function useConnection() {
  function defaultConfig(driver: string = 'mysql'): ConnectionConfig {
    return buildDefaultConfig(driver)
  }

  function setOriginConfig(config: ConnectionConfig) {
    originConfig.value = new entity.ConnectionConfig(config)
  }

  function setTargetConfig(config: ConnectionConfig) {
    targetConfig.value = new entity.ConnectionConfig(config)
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

  function resetConfigs() {
    originConfig.value = defaultConfig()
    targetConfig.value = defaultConfig()
  }

  function resetAll() {
    resetOrigin()
    resetTarget()
    resetConfigs()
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
    originConfig,
    targetConfig,
    defaultConfig,
    setOriginConfig,
    setTargetConfig,
    resetOrigin,
    resetTarget,
    resetConfigs,
    resetAll,
  }
}

export function defaultPortForDriver(driver: string): number {
  return driver === 'postgres' ? 5432 : 3306
}

export function configMatches(config: ConnectionConfig, other: ConnectionConfig): boolean {
  return normalizeConnectionConfig(config).driver === normalizeConnectionConfig(other).driver
    && normalizeConnectionConfig(config).host === normalizeConnectionConfig(other).host
    && normalizeConnectionConfig(config).port === normalizeConnectionConfig(other).port
    && normalizeConnectionConfig(config).user === normalizeConnectionConfig(other).user
    && normalizeConnectionConfig(config).database === normalizeConnectionConfig(other).database
}

export function isDefaultConnectionConfig(config: ConnectionConfig): boolean {
  return configMatches(config, buildDefaultConfig(config?.driver || 'mysql'))
}

export function normalizeConnectionConfig(config: Partial<ConnectionConfig> | null | undefined): ConnectionConfig {
  const driver = config?.driver === 'postgres' ? 'postgres' : 'mysql'
  return new entity.ConnectionConfig({
    host: config?.host || 'localhost',
    port: typeof config?.port === 'number' && Number.isFinite(config.port)
      ? config.port
      : defaultPortForDriver(driver),
    user: config?.user || '',
    password: config?.password || '',
    database: config?.database || '',
    driver,
  })
}

export function toSerializableConnection(config: ConnectionConfig) {
  const normalized = normalizeConnectionConfig(config)
  return {
    driver: normalized.driver,
    host: normalized.host,
    port: normalized.port,
    user: normalized.user,
    database: normalized.database,
  }
}
