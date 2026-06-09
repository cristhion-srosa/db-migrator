<script setup lang="ts">
import ConnectionForm from '../components/ConnectionForm.vue'
import { computed } from 'vue'
import { configMatches, useConnection } from '../composables/useConnection'
import { useLocale } from '../composables/useLocale'
import { useSchema } from '../composables/useSchema'
import { useTriggers } from '../composables/useTriggers'
import { usePlanExchange } from '../composables/usePlanExchange'
import { ConnectOrigin, ConnectTarget, GetOriginSchema, GetTargetColumnTypeOptions, GetTargetSchema, GetTargetSchemaDraft } from '../../wailsjs/go/main/MigratorService'
import { entity } from '../../wailsjs/go/models'

const {
  originConfig,
  targetConfig,
  setOriginConfig,
  setTargetConfig,
  originConnected, targetConnected,
  originStatus, targetStatus,
  originError, targetError,
  originLoading, targetLoading,
} = useConnection()

const {
  originSchema,
  liveTargetSchema,
  draftTargetSchema,
  setOriginSchema,
  setLiveTargetSchema,
  setDraftTargetSchema,
  setTargetColumnTypeOptions,
} = useSchema()
const {
  triggerMigrations,
  syncFromOriginSchema,
  resetTriggers,
} = useTriggers()
const {
  importedPlanActive,
  reconnectRequired,
  importedOriginSnapshot,
  importedTargetSnapshot,
} = usePlanExchange()
const { t, formatNumber } = useLocale()

const emit = defineEmits<{
  next: []
}>()

const originEnvironmentChanged = computed(() =>
  reconnectRequired.value
  && importedOriginSnapshot.value !== null
  && !configMatches(originConfig.value, importedOriginSnapshot.value)
)

const targetEnvironmentChanged = computed(() =>
  reconnectRequired.value
  && importedTargetSnapshot.value !== null
  && !configMatches(targetConfig.value, importedTargetSnapshot.value)
)

const environmentChanged = computed(() =>
  originEnvironmentChanged.value || targetEnvironmentChanged.value
)

async function connectOrigin(cfg: entity.ConnectionConfig) {
  const preserveTriggerState = importedPlanActive.value && reconnectRequired.value && triggerMigrations.value.length > 0
  originLoading.value = true
  originStatus.value = 'connecting'
  originError.value = ''
  originConnected.value = false
  setOriginSchema(null)
  if (!preserveTriggerState) {
    resetTriggers()
  }
  try {
    await ConnectOrigin(cfg)
  } catch (e: any) {
    originError.value = e.toString()
    originStatus.value = 'idle'
    originConnected.value = false
    originLoading.value = false
    return
  }

  originStatus.value = 'loading_metadata'

  try {
    const schema = await GetOriginSchema()
    setOriginSchema(schema)
    syncFromOriginSchema(schema?.triggers, preserveTriggerState)
    originStatus.value = 'ready'
    originConnected.value = true
  } catch (e: any) {
    originError.value = t('connectionPage.schemaFetchFailed', { error: e.toString() })
    setOriginSchema(null)
    if (!preserveTriggerState) {
      resetTriggers()
    }
    originStatus.value = 'idle'
    originConnected.value = false
  } finally {
    originLoading.value = false
  }
}

async function connectTarget(cfg: entity.ConnectionConfig) {
  targetLoading.value = true
  targetStatus.value = 'connecting'
  targetError.value = ''
  targetConnected.value = false
  setLiveTargetSchema(null)
  if (!(importedPlanActive.value && reconnectRequired.value && draftTargetSchema.value)) {
    setDraftTargetSchema(null)
  }
  setTargetColumnTypeOptions([])
  try {
    await ConnectTarget(cfg)
  } catch (e: any) {
    targetError.value = e.toString()
    targetStatus.value = 'idle'
    targetConnected.value = false
    targetLoading.value = false
    return
  }

  targetStatus.value = 'loading_metadata'

  try {
    const [schema, draftSchema, columnTypeOptions] = await Promise.all([
      GetTargetSchema(),
      GetTargetSchemaDraft(),
      GetTargetColumnTypeOptions(),
    ])
    setLiveTargetSchema(schema)
    if (!(importedPlanActive.value && reconnectRequired.value && draftTargetSchema.value)) {
      setDraftTargetSchema(draftSchema)
    }
    setTargetColumnTypeOptions(columnTypeOptions || [])
    targetStatus.value = 'ready'
    targetConnected.value = true
  } catch (e: any) {
    targetError.value = t('connectionPage.schemaFetchFailed', { error: e.toString() })
    setLiveTargetSchema(null)
    setDraftTargetSchema(null)
    setTargetColumnTypeOptions([])
    targetStatus.value = 'idle'
    targetConnected.value = false
  } finally {
    targetLoading.value = false
  }
}
</script>

<template>
  <div class="connection-page">
    <h2>{{ t('connectionPage.title') }}</h2>
    <p class="subtitle">{{ t('connectionPage.subtitle') }}</p>

    <div v-if="importedPlanActive && reconnectRequired" class="import-banner">
      {{ t('connectionPage.importedBanner') }}
    </div>
    <div v-if="environmentChanged" class="warning-banner">
      {{ t('connectionPage.environmentChangedWarning') }}
    </div>

    <div class="connections">
      <ConnectionForm
        :label="t('connectionPage.originDatabase')"
        :status="originStatus"
        :connected="originConnected"
        :error="originError"
        :loading="originLoading"
        :config="originConfig"
        @update:config="setOriginConfig"
        @connect="connectOrigin"
      />
      <ConnectionForm
        :label="t('connectionPage.targetDatabase')"
        :status="targetStatus"
        :connected="targetConnected"
        :error="targetError"
        :loading="targetLoading"
        :config="targetConfig"
        @update:config="setTargetConfig"
        @connect="connectTarget"
      />
    </div>

    <div class="schema-info" v-if="originConnected && originSchema">
      <span>{{ t('connectionPage.originTablesFound', { count: formatNumber(originSchema.tables?.length || 0) }) }}</span>
    </div>
    <div class="schema-info" v-if="targetConnected && liveTargetSchema">
      <span>{{ t('connectionPage.targetTablesFound', { count: formatNumber(liveTargetSchema.tables?.length || 0) }) }}</span>
    </div>
    <div class="schema-info" v-if="targetConnected && draftTargetSchema">
      <span>{{ t('connectionPage.draftTargetReady', { count: formatNumber(draftTargetSchema.tables?.length || 0) }) }}</span>
    </div>
    <button
      v-if="originConnected && targetConnected"
      @click="emit('next')"
      class="btn-next"
    >
      {{ t('connectionPage.next') }}
    </button>
  </div>
</template>

<style scoped>
.connection-page {
  max-width: 900px;
  margin: 0 auto;
}

h2 {
  color: var(--color-text-primary);
  margin: 0;
}

.subtitle {
  color: var(--color-text-secondary);
  margin: 4px 0 24px 0;
}

.connections {
  display: flex;
  gap: 24px;
}

.import-banner,
.warning-banner {
  border-radius: 8px;
  padding: 12px 14px;
  font-size: 14px;
  margin-bottom: 16px;
}

.import-banner {
  background: rgba(137, 180, 250, 0.14);
  border: 1px solid rgba(137, 180, 250, 0.28);
  color: var(--color-accent-blue);
}

.warning-banner {
  background: rgba(249, 226, 175, 0.12);
  border: 1px solid rgba(249, 226, 175, 0.28);
  color: var(--color-accent-yellow);
}

.schema-info {
  color: var(--color-accent-green);
  font-size: 14px;
  margin-top: 12px;
}

.btn-next {
  margin-top: 24px;
  padding: 12px 32px;
  background: var(--color-accent-blue);
  color: var(--color-on-accent);
  border: none;
  border-radius: 8px;
  font-size: 16px;
  font-weight: 600;
  cursor: pointer;
  float: right;
}

.btn-next:hover {
  background: var(--color-accent-blue-hover);
}

@media (max-width: 860px) {
  .connections {
    flex-direction: column;
  }
}
</style>
