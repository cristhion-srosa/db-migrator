<script setup lang="ts">
import ConnectionForm from '../components/ConnectionForm.vue'
import { useConnection } from '../composables/useConnection'
import { useLocale } from '../composables/useLocale'
import { useSchema } from '../composables/useSchema'
import { ConnectOrigin, ConnectTarget, GetOriginSchema, GetTargetColumnTypeOptions, GetTargetSchema, GetTargetSchemaDraft } from '../../wailsjs/go/main/MigratorService'
import { entity } from '../../wailsjs/go/models'

const {
  originConnected, targetConnected,
  originStatus, targetStatus,
  originError, targetError,
  originLoading, targetLoading,
} = useConnection()

const {
  originSchema,
  liveTargetSchema,
  draftTargetSchema,
  setLiveTargetSchema,
  setDraftTargetSchema,
  setTargetColumnTypeOptions,
} = useSchema()
const { t, formatNumber } = useLocale()

const emit = defineEmits<{
  next: []
}>()

async function connectOrigin(cfg: entity.ConnectionConfig) {
  originLoading.value = true
  originStatus.value = 'connecting'
  originError.value = ''
  originConnected.value = false
  originSchema.value = null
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
    originSchema.value = schema
    originStatus.value = 'ready'
    originConnected.value = true
  } catch (e: any) {
    originError.value = t('connectionPage.schemaFetchFailed', { error: e.toString() })
    originSchema.value = null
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
  setDraftTargetSchema(null)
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
    setDraftTargetSchema(draftSchema)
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

    <div class="connections">
      <ConnectionForm
        :label="t('connectionPage.originDatabase')"
        :status="originStatus"
        :connected="originConnected"
        :error="originError"
        :loading="originLoading"
        @connect="connectOrigin"
      />
      <ConnectionForm
        :label="t('connectionPage.targetDatabase')"
        :status="targetStatus"
        :connected="targetConnected"
        :error="targetError"
        :loading="targetLoading"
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
</style>
