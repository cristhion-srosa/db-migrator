import { ref } from 'vue'
import { entity } from '../../wailsjs/go/models'
import type { TriggerInfo } from './useSchema'

export type TriggerMigration = entity.TriggerMigration
export type TriggerReview = entity.TriggerReview
export type TriggerReviewResult = entity.TriggerReviewResult

const triggerMigrations = ref<TriggerMigration[]>([])
const triggerReviews = ref<TriggerReview[]>([])
const reviewingTriggers = ref(false)
const triggerReviewRun = ref(false)
const triggerReviewError = ref('')
const triggerReviewStale = ref(false)

export function useTriggers() {
  function syncFromOriginSchema(originTriggers: TriggerInfo[] | null | undefined, preserveExisting = false) {
    const existingByID = preserveExisting
      ? new Map(triggerMigrations.value.map(trigger => [trigger.id, trigger]))
      : new Map<string, TriggerMigration>()

    triggerMigrations.value = (originTriggers || []).map(originTrigger => {
      const id = triggerMigrationID(originTrigger)
      const sourceSQL = triggerSourceSQL(originTrigger)
      const existing = existingByID.get(id)

      return new entity.TriggerMigration({
        id,
        name: originTrigger.name,
        originTable: originTrigger.table,
        targetTable: existing?.targetTable || '',
        timing: originTrigger.timing,
        events: [...(originTrigger.events || [])],
        level: originTrigger.level,
        enabledMode: originTrigger.enabledMode || '',
        sourceSQL,
        sql: existing?.sql || sourceSQL,
        keep: existing ? !!existing.keep : true,
        functionSchema: originTrigger.functionSchema || '',
        functionName: originTrigger.functionName || '',
        definer: originTrigger.definer || '',
        actionOrder: typeof originTrigger.actionOrder === 'number' ? originTrigger.actionOrder : undefined,
      })
    })

    clearTriggerReviewState()
  }

  function setTriggerMigrations(migrations: TriggerMigration[]) {
    triggerMigrations.value = (migrations || []).map(trigger => new entity.TriggerMigration({
      ...trigger,
      sql: trigger.sql || trigger.sourceSQL || '',
    }))
    clearTriggerReviewState()
  }

  function updateTriggerMigration(id: string, patch: Partial<TriggerMigration>) {
    const index = triggerMigrations.value.findIndex(trigger => trigger.id === id)
    if (index === -1) return

    triggerMigrations.value[index] = new entity.TriggerMigration({
      ...triggerMigrations.value[index],
      ...patch,
    })
    markTriggerReviewStale()
  }

  function resetTriggerSQL(id: string) {
    const trigger = triggerMigrations.value.find(item => item.id === id)
    if (!trigger) return
    updateTriggerMigration(id, { sql: trigger.sourceSQL || '' })
  }

  function setTriggerReviewResult(result: TriggerReviewResult | null) {
    triggerReviews.value = (result?.reviews || []).map(review => new entity.TriggerReview(review))
    triggerReviewRun.value = true
    triggerReviewError.value = ''
    triggerReviewStale.value = false
  }

  function setTriggerReviewError(message: string) {
    triggerReviewError.value = message
    triggerReviewRun.value = true
    triggerReviewStale.value = false
  }

  function clearTriggerReviewState() {
    triggerReviews.value = []
    triggerReviewRun.value = false
    triggerReviewError.value = ''
    triggerReviewStale.value = triggerMigrations.value.length > 0
  }

  function markTriggerReviewStale() {
    if (!triggerReviewRun.value && !triggerReviewError.value && triggerReviews.value.length === 0) {
      triggerReviewStale.value = triggerMigrations.value.length > 0
      return
    }
    triggerReviewStale.value = true
  }

  function resetTriggers() {
    triggerMigrations.value = []
    triggerReviews.value = []
    reviewingTriggers.value = false
    triggerReviewRun.value = false
    triggerReviewError.value = ''
    triggerReviewStale.value = false
  }

  return {
    triggerMigrations,
    triggerReviews,
    reviewingTriggers,
    triggerReviewRun,
    triggerReviewError,
    triggerReviewStale,
    syncFromOriginSchema,
    setTriggerMigrations,
    updateTriggerMigration,
    resetTriggerSQL,
    setTriggerReviewResult,
    setTriggerReviewError,
    clearTriggerReviewState,
    markTriggerReviewStale,
    resetTriggers,
  }
}

function triggerSourceSQL(trigger: TriggerInfo): string {
  return [
    trigger.functionDefinitionSQL?.trim(),
    trigger.definitionSQL?.trim(),
  ]
    .filter((part): part is string => !!part)
    .join('\n\n')
}

function triggerMigrationID(trigger: TriggerInfo): string {
  const events = [...(trigger.events || [])]
    .map(eventName => String(eventName || '').trim().toUpperCase())
    .filter(Boolean)
    .sort()
    .join('|')

  return `${trigger.table}::${trigger.name}::${trigger.timing}::${events}`
}
