import { ref } from 'vue'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import { entity } from '../../wailsjs/go/models'

export type MigrationStep = entity.MigrationStep
export type MigrationPlan = entity.MigrationPlan

export interface MigrationProgress {
  currentTable: string
  currentStep: number
  totalSteps: number
  rowsProcessed: number
  totalRows: number
  status: string
}

export interface RuntimeLogEntry {
  timestamp: string
  level: string
  table: string
  row: number
  stepId?: string
  message: string
  data: string
}

export interface LogEntry extends RuntimeLogEntry {
  id: number
}

export interface RuntimeEventOptions {
  log?: boolean
  progress?: boolean
  complete?: boolean
}

const MAX_LOG_ENTRIES = 1000

const migrationPlan = ref<MigrationPlan | null>(null)
const progress = ref<MigrationProgress | null>(null)
const logs = ref<LogEntry[]>([])
const migrationStatus = ref<'idle' | 'running' | 'completed' | 'error'>('idle')
let nextLogID = 0
let runtimeEventDisposers: Array<() => void> = []

export function useMigration() {
  function addLog(entry: RuntimeLogEntry) {
    logs.value.push({
      ...entry,
      id: nextLogID++,
    })

    const overflow = logs.value.length - MAX_LOG_ENTRIES
    if (overflow > 0) {
      logs.value.splice(0, overflow)
    }
  }

  function clearLogs() {
    logs.value.length = 0
    nextLogID = 0
  }

  function disposeRuntimeEvents() {
    for (const dispose of runtimeEventDisposers) {
      dispose()
    }
    runtimeEventDisposers = []
  }

  function subscribeRuntimeEvents(options: RuntimeEventOptions) {
    disposeRuntimeEvents()

    if (options.log) {
      runtimeEventDisposers.push(
        EventsOn('migration:log', (data: RuntimeLogEntry) => {
          addLog(data)
        }),
      )
    }

    if (options.progress) {
      runtimeEventDisposers.push(
        EventsOn('migration:progress', (data: MigrationProgress) => {
          progress.value = data
        }),
      )
    }

    if (options.complete) {
      runtimeEventDisposers.push(
        EventsOn('migration:complete', () => {
          migrationStatus.value = 'completed'
          progress.value = null
        }),
      )
    }
  }

  function reset() {
    disposeRuntimeEvents()
    migrationPlan.value = null
    progress.value = null
    clearLogs()
    migrationStatus.value = 'idle'
  }

  return {
    migrationPlan,
    progress,
    logs,
    migrationStatus,
    addLog,
    clearLogs,
    subscribeRuntimeEvents,
    disposeRuntimeEvents,
    reset,
  }
}
