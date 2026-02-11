import { ref } from 'vue'

export interface MigrationStep {
  order: number
  tableMapping: {
    id: string
    originTable: string
    targetTable: string
  }
  originRowCount: number
  isLargest: boolean
}

export interface MigrationPlan {
  steps: MigrationStep[]
}

export interface MigrationProgress {
  currentTable: string
  currentStep: number
  totalSteps: number
  rowsProcessed: number
  totalRows: number
  status: string
}

export interface LogEntry {
  timestamp: string
  level: string
  table: string
  row: number
  message: string
  data: string
}

const migrationPlan = ref<MigrationPlan | null>(null)
const progress = ref<MigrationProgress | null>(null)
const logs = ref<LogEntry[]>([])
const migrationStatus = ref<'idle' | 'running' | 'completed' | 'error'>('idle')

export function useMigration() {
  function addLog(entry: LogEntry) {
    logs.value.push(entry)
  }

  function clearLogs() {
    logs.value = []
  }

  function reset() {
    migrationPlan.value = null
    progress.value = null
    logs.value = []
    migrationStatus.value = 'idle'
  }

  return {
    migrationPlan,
    progress,
    logs,
    migrationStatus,
    addLog,
    clearLogs,
    reset,
  }
}
