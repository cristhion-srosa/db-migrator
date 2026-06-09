import { computed, ref } from 'vue'
import { entity } from '../../wailsjs/go/models'

export type ConnectionConfig = entity.ConnectionConfig

export interface PlanNotice {
  kind: 'info' | 'success' | 'warning' | 'error'
  message: string
}

const importedPlanActive = ref(false)
const reconnectRequired = ref(false)
const importedOriginSnapshot = ref<ConnectionConfig | null>(null)
const importedTargetSnapshot = ref<ConnectionConfig | null>(null)
const importedStepHint = ref(1)
const notice = ref<PlanNotice | null>(null)

export function usePlanExchange() {
  function markImportedSession(options: {
    originSnapshot: ConnectionConfig | null
    targetSnapshot: ConnectionConfig | null
    stepHint: number
  }) {
    importedPlanActive.value = true
    reconnectRequired.value = true
    importedOriginSnapshot.value = options.originSnapshot
      ? new entity.ConnectionConfig(options.originSnapshot)
      : null
    importedTargetSnapshot.value = options.targetSnapshot
      ? new entity.ConnectionConfig(options.targetSnapshot)
      : null
    importedStepHint.value = Math.max(1, Math.min(Math.trunc(options.stepHint || 1), 6))
  }

  function completeImportedReconnect() {
    reconnectRequired.value = false
  }

  function clearImportedSession() {
    importedPlanActive.value = false
    reconnectRequired.value = false
    importedOriginSnapshot.value = null
    importedTargetSnapshot.value = null
    importedStepHint.value = 1
  }

  function setNotice(kind: PlanNotice['kind'], message: string) {
    notice.value = { kind, message }
  }

  function clearNotice() {
    notice.value = null
  }

  return {
    importedPlanActive,
    reconnectRequired,
    importedOriginSnapshot,
    importedTargetSnapshot,
    importedStepHint,
    notice,
    preserveImportedDraftOnReconnect: computed(() =>
      importedPlanActive.value && reconnectRequired.value
    ),
    markImportedSession,
    completeImportedReconnect,
    clearImportedSession,
    setNotice,
    clearNotice,
  }
}
