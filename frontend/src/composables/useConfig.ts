import { ref } from 'vue'
import { entity } from '../../wailsjs/go/models'

export type MigrationConfig = entity.MigrationConfig

function buildDefaultConfig(): MigrationConfig {
  return new entity.MigrationConfig({
    wrapInTransaction: false,
    fetchBatchSize: 10000,
    insertBatchSize: 500,
    preserveOriginIDs: false,
  })
}

const config = ref<MigrationConfig>(buildDefaultConfig())

export function useConfig() {
  function setConfig(nextConfig: MigrationConfig) {
    config.value = new entity.MigrationConfig(nextConfig)
  }

  function resetConfig() {
    config.value = buildDefaultConfig()
  }

  return { config, setConfig, resetConfig }
}

export function defaultMigrationConfig(): MigrationConfig {
  return buildDefaultConfig()
}

export function isDefaultMigrationConfig(configValue: MigrationConfig): boolean {
  const defaults = buildDefaultConfig()
  return defaults.wrapInTransaction === !!configValue?.wrapInTransaction
    && defaults.fetchBatchSize === Number(configValue?.fetchBatchSize)
    && defaults.insertBatchSize === Number(configValue?.insertBatchSize)
    && defaults.preserveOriginIDs === !!configValue?.preserveOriginIDs
}
