<script setup lang="ts">
import { ref } from 'vue'
import ProgressBar from '../components/ProgressBar.vue'
import LogPanel from '../components/LogPanel.vue'
import { useMapping } from '../composables/useMapping'
import { useMigration, type LogEntry, type MigrationProgress } from '../composables/useMigration'
import { useConfig } from '../composables/useConfig'
import { BuildMigrationPlan, ExecuteMigration, CancelMigration, ValidateTableMappings } from '../../wailsjs/go/main/MigratorService'
import { EventsOn } from '../../wailsjs/runtime/runtime'

const { tableMappings } = useMapping()
const { config } = useConfig()
const { migrationPlan, progress, logs, migrationStatus, addLog, clearLogs, reset } = useMigration()

const emit = defineEmits<{
  back: []
  exit: []
}>()

const validationErrors = ref<string[]>([])
const buildError = ref('')

async function buildPlan() {
  buildError.value = ''
  validationErrors.value = []

  try {
    const errors = await ValidateTableMappings(tableMappings.value)
    if (errors && errors.length > 0) {
      validationErrors.value = errors
      return
    }

    const plan = await BuildMigrationPlan(tableMappings.value)
    migrationPlan.value = plan
  } catch (e: any) {
    buildError.value = e.toString()
  }
}

async function startMigration() {
  if (!migrationPlan.value) return

  clearLogs()
  migrationStatus.value = 'running'

  EventsOn('migration:progress', (data: MigrationProgress) => {
    progress.value = data
  })

  EventsOn('migration:log', (data: LogEntry) => {
    addLog(data)
  })

  EventsOn('migration:complete', () => {
    migrationStatus.value = 'completed'
    progress.value = null
  })

  try {
    await ExecuteMigration(migrationPlan.value, config.value)
    migrationStatus.value = 'completed'
  } catch (e: any) {
    migrationStatus.value = 'error'
    addLog({
      timestamp: new Date().toISOString(),
      level: 'error',
      table: '',
      row: 0,
      message: `Migration halted: ${e.toString()}`,
      data: '',
    })
  }
}

function cancelMigration() {
  CancelMigration()
  migrationStatus.value = 'error'
}

async function retryMigration() {
  migrationStatus.value = 'idle'
  progress.value = null
  clearLogs()
  migrationPlan.value = null
  await buildPlan()
  if (migrationPlan.value) {
    await startMigration()
  }
}

// Build plan on mount
buildPlan()
</script>

<template>
  <div class="migration-page">
    <h2>Migration</h2>

    <div v-if="validationErrors.length > 0" class="validation-errors">
      <h4>Validation Errors</h4>
      <ul>
        <li v-for="err in validationErrors" :key="err">{{ err }}</li>
      </ul>
      <button @click="emit('back')" class="btn-back">← Go Back and Fix</button>
    </div>

    <div v-else-if="buildError" class="build-error">
      <p>Failed to build migration plan: {{ buildError }}</p>
      <button @click="emit('back')" class="btn-back">← Go Back</button>
    </div>

    <template v-else-if="migrationPlan">
      <div class="plan-summary">
        <h3>Migration Plan</h3>
        <div v-for="step in migrationPlan.steps" :key="step.order" class="plan-step">
          <span class="step-order">#{{ step.order }}</span>
          <span class="step-tables">{{ step.tableMapping.originTable }} → {{ step.tableMapping.targetTable }}</span>
          <span class="step-rows">{{ step.originRowCount.toLocaleString() }} rows</span>
          <span v-if="step.isLargest" class="largest-badge">Keeps IDs</span>
        </div>
      </div>

      <div class="migration-controls">
        <button
          v-if="migrationStatus === 'idle'"
          @click="startMigration"
          class="btn-start"
        >
          Start Migration
        </button>
        <button
          v-if="migrationStatus === 'running'"
          @click="cancelMigration"
          class="btn-cancel"
        >
          Cancel
        </button>
        <div v-if="migrationStatus === 'completed'" class="status-complete">
          Migration completed successfully
        </div>
        <div v-if="migrationStatus === 'error'" class="error-actions">
          <p class="status-error">Migration halted with errors. Check logs below.</p>
          <div class="error-buttons">
            <button @click="retryMigration" class="btn-retry">Retry</button>
            <button @click="emit('back')" class="btn-go-back">Go Back</button>
            <button @click="emit('exit')" class="btn-exit">Exit</button>
          </div>
        </div>
      </div>

      <ProgressBar :progress="progress" />
      <LogPanel :logs="logs" />

      <div class="actions">
        <button
          v-if="migrationStatus === 'idle'"
          @click="emit('back')"
          class="btn-back"
        >
          ← Back
        </button>
      </div>
    </template>
  </div>
</template>

<style scoped>
.migration-page {
  max-width: 900px;
  margin: 0 auto;
}

h2 {
  color: var(--color-text-primary);
  margin: 0 0 24px 0;
}

h3 {
  color: var(--color-text-primary);
  margin: 0 0 12px 0;
}

.plan-summary {
  background: var(--color-bg-crust);
  border-radius: 8px;
  padding: 16px;
  margin-bottom: 16px;
}

.plan-step {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 8px 12px;
  background: var(--color-bg-surface-0);
  border-radius: 4px;
  margin-bottom: 4px;
}

.step-order {
  color: var(--color-accent-blue);
  font-weight: 700;
  min-width: 30px;
}

.step-tables {
  color: var(--color-text-primary);
  flex: 1;
}

.step-rows {
  color: var(--color-text-secondary);
  font-size: 13px;
}

.largest-badge {
  padding: 2px 8px;
  background: var(--color-accent-yellow);
  color: var(--color-on-accent);
  border-radius: 10px;
  font-size: 11px;
  font-weight: 600;
}

.migration-controls {
  margin-bottom: 16px;
}

.btn-start {
  padding: 14px 40px;
  background: var(--color-accent-green);
  color: var(--color-on-accent);
  border: none;
  border-radius: 8px;
  font-size: 18px;
  font-weight: 700;
  cursor: pointer;
  width: 100%;
}

.btn-start:hover {
  background: var(--color-accent-teal);
}

.btn-cancel {
  padding: 14px 40px;
  background: var(--color-accent-red);
  color: var(--color-on-accent);
  border: none;
  border-radius: 8px;
  font-size: 18px;
  font-weight: 700;
  cursor: pointer;
  width: 100%;
}

.status-complete {
  padding: 14px;
  background: rgba(166, 227, 161, 0.1);
  color: var(--color-accent-green);
  border-radius: 8px;
  text-align: center;
  font-weight: 600;
  font-size: 16px;
}

.status-error {
  padding: 14px;
  color: var(--color-accent-red);
  text-align: center;
  font-weight: 600;
  font-size: 16px;
  margin: 0;
}

.error-actions {
  background: rgba(243, 139, 168, 0.1);
  border-radius: 8px;
  padding: 16px;
}

.error-buttons {
  display: flex;
  gap: 12px;
  margin-top: 12px;
}

.btn-retry {
  flex: 1;
  padding: 12px 24px;
  background: var(--color-accent-blue);
  color: var(--color-on-accent);
  border: none;
  border-radius: 8px;
  font-size: 16px;
  font-weight: 700;
  cursor: pointer;
}

.btn-retry:hover {
  background: var(--color-accent-blue-hover);
}

.btn-go-back {
  flex: 1;
  padding: 12px 24px;
  background: var(--color-accent-yellow);
  color: var(--color-on-accent);
  border: none;
  border-radius: 8px;
  font-size: 16px;
  font-weight: 700;
  cursor: pointer;
}

.btn-go-back:hover {
  background: var(--color-accent-pink);
}

.btn-exit {
  flex: 1;
  padding: 12px 24px;
  background: var(--color-bg-surface-1);
  color: var(--color-text-primary);
  border: none;
  border-radius: 8px;
  font-size: 16px;
  font-weight: 700;
  cursor: pointer;
}

.btn-exit:hover {
  background: var(--color-bg-surface-2);
}

.validation-errors {
  background: rgba(243, 139, 168, 0.1);
  border-radius: 8px;
  padding: 16px;
}

.validation-errors h4 {
  color: var(--color-accent-red);
  margin: 0 0 8px 0;
}

.validation-errors ul {
  color: var(--color-accent-red);
  margin: 0;
  padding-left: 20px;
}

.validation-errors li {
  margin-bottom: 4px;
}

.build-error {
  color: var(--color-accent-red);
  background: rgba(243, 139, 168, 0.1);
  border-radius: 8px;
  padding: 16px;
}

.actions {
  margin-top: 16px;
}

.btn-back {
  padding: 12px 32px;
  background: var(--color-bg-surface-1);
  color: var(--color-text-primary);
  border: none;
  border-radius: 8px;
  font-size: 16px;
  cursor: pointer;
}
</style>
