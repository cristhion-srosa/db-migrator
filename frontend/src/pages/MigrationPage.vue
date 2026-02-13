<script setup lang="ts">
import { ref } from 'vue'
import ProgressBar from '../components/ProgressBar.vue'
import LogPanel from '../components/LogPanel.vue'
import { useMapping } from '../composables/useMapping'
import { useMigration, type LogEntry, type MigrationProgress } from '../composables/useMigration'
import { BuildMigrationPlan, ExecuteMigration, CancelMigration, ValidateTableMappings, ValidateData, ApplyValidationResolutions } from '../../wailsjs/go/main/MigratorService'
import { entity } from '../../wailsjs/go/models'
import { EventsOn } from '../../wailsjs/runtime/runtime'

const { tableMappings } = useMapping()
const { migrationPlan, progress, logs, migrationStatus, addLog, clearLogs, reset } = useMigration()

const emit = defineEmits<{
  back: []
  exit: []
}>()

const validationErrors = ref<string[]>([])
const buildError = ref('')
const dataIssues = ref<entity.ValidationIssue[]>([])
const validatingData = ref(false)
const issuesResolved = ref(false)

async function buildPlan() {
  buildError.value = ''
  validationErrors.value = []
  dataIssues.value = []
  issuesResolved.value = false

  try {
    const errors = await ValidateTableMappings(tableMappings.value)
    if (errors && errors.length > 0) {
      validationErrors.value = errors
      return
    }

    const plan = await BuildMigrationPlan(tableMappings.value)
    migrationPlan.value = plan

    // Run data validation after plan is built
    await runDataValidation()
  } catch (e: any) {
    buildError.value = e.toString()
  }
}

async function runDataValidation() {
  validatingData.value = true
  clearLogs()

  // Register log listener so validation logs appear in real-time
  EventsOn('migration:log', (data: LogEntry) => {
    addLog(data)
  })

  try {
    const result = await ValidateData(tableMappings.value)
    if (result && result.issues && result.issues.length > 0) {
      dataIssues.value = result.issues.map(i => {
        i.resolution = 'ignore'
        return i
      })
    }
  } catch (e) {
    console.error('Data validation failed:', e)
  } finally {
    validatingData.value = false
  }
}

function issueLabel(issue: entity.ValidationIssue): string {
  const count = issue.affectedRows.toLocaleString()
  switch (issue.issueType) {
    case 'null_not_null':
      return `${count} rows with NULL in ${issue.originTable}.${issue.originColumn} → ${issue.targetTable}.${issue.targetColumn} (NOT NULL constraint)`
    case 'zero_date':
      return `${count} rows with zero date in ${issue.originTable}.${issue.originColumn} → ${issue.targetTable}.${issue.targetColumn}`
    case 'empty_numeric':
      return `${count} rows with empty string in ${issue.originTable}.${issue.originColumn} → ${issue.targetTable}.${issue.targetColumn} (numeric target)`
    case 'type_mismatch':
      return `${count} rows in ${issue.originTable}.${issue.originColumn} → ${issue.targetTable}.${issue.targetColumn} (type mismatch, no rules)`
    case 'unique_violation':
      return `${count} duplicate values across ${issue.originTable} on ${issue.originColumn} → ${issue.targetTable}.${issue.targetColumn} (unique constraint)`
    default:
      return `${count} rows with issues in ${issue.originTable}.${issue.originColumn}`
  }
}

function showNullOption(issue: entity.ValidationIssue): boolean {
  return issue.issueType !== 'null_not_null'
}

function setResolution(index: number, resolution: string) {
  dataIssues.value[index].resolution = resolution
  if (resolution !== 'default') {
    dataIssues.value[index].defaultValue = ''
  }
}

async function applyResolutions() {
  try {
    const updated = await ApplyValidationResolutions(tableMappings.value, dataIssues.value)
    if (updated) {
      tableMappings.value = updated
    }
    issuesResolved.value = true
  } catch (e) {
    console.error('Failed to apply resolutions:', e)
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
    await ExecuteMigration(migrationPlan.value)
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

      <!-- Data Validation Issues -->
      <div v-if="validatingData" class="validating">
        Validating data compatibility...
      </div>

      <div v-if="dataIssues.length > 0 && !issuesResolved" class="data-issues">
        <h3>Data Issues Found</h3>
        <p class="issues-subtitle">The following data problems may cause migration failures. Choose a resolution for each.</p>

        <div v-for="(issue, idx) in dataIssues" :key="idx" class="issue-row">
          <div class="issue-label">{{ issueLabel(issue) }}</div>
          <div class="issue-actions">
            <button
              @click="setResolution(idx, 'skip')"
              :class="{ active: issue.resolution === 'skip' }"
              class="btn-resolution"
            >Skip rows</button>
            <button
              @click="setResolution(idx, 'default')"
              :class="{ active: issue.resolution === 'default' }"
              class="btn-resolution"
            >Set default</button>
            <button
              v-if="showNullOption(issue)"
              @click="setResolution(idx, 'null')"
              :class="{ active: issue.resolution === 'null' }"
              class="btn-resolution"
            >Convert to NULL</button>
            <button
              @click="setResolution(idx, 'ignore')"
              :class="{ active: issue.resolution === 'ignore' }"
              class="btn-resolution btn-ignore"
            >Ignore</button>
          </div>
          <div v-if="issue.resolution === 'default'" class="default-input">
            <input
              v-model="issue.defaultValue"
              placeholder="Default value"
              class="value-input"
            />
          </div>
        </div>

        <button @click="applyResolutions" class="btn-apply">Apply & Continue</button>
      </div>

      <div class="migration-controls">
        <button
          v-if="migrationStatus === 'idle' && !validatingData && (dataIssues.length === 0 || issuesResolved)"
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
  color: #cdd6f4;
  margin: 0 0 24px 0;
}

h3 {
  color: #cdd6f4;
  margin: 0 0 12px 0;
}

.plan-summary {
  background: #1e1e2e;
  border-radius: 8px;
  padding: 16px;
  margin-bottom: 16px;
}

.plan-step {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 8px 12px;
  background: #313244;
  border-radius: 4px;
  margin-bottom: 4px;
}

.step-order {
  color: #89b4fa;
  font-weight: 700;
  min-width: 30px;
}

.step-tables {
  color: #cdd6f4;
  flex: 1;
}

.step-rows {
  color: #a6adc8;
  font-size: 13px;
}

.largest-badge {
  padding: 2px 8px;
  background: #f9e2af;
  color: #1e1e2e;
  border-radius: 10px;
  font-size: 11px;
  font-weight: 600;
}

.migration-controls {
  margin-bottom: 16px;
}

.btn-start {
  padding: 14px 40px;
  background: #a6e3a1;
  color: #1e1e2e;
  border: none;
  border-radius: 8px;
  font-size: 18px;
  font-weight: 700;
  cursor: pointer;
  width: 100%;
}

.btn-start:hover {
  background: #94e2d5;
}

.btn-cancel {
  padding: 14px 40px;
  background: #f38ba8;
  color: #1e1e2e;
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
  color: #a6e3a1;
  border-radius: 8px;
  text-align: center;
  font-weight: 600;
  font-size: 16px;
}

.status-error {
  padding: 14px;
  color: #f38ba8;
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
  background: #89b4fa;
  color: #1e1e2e;
  border: none;
  border-radius: 8px;
  font-size: 16px;
  font-weight: 700;
  cursor: pointer;
}

.btn-retry:hover {
  background: #74c7ec;
}

.btn-go-back {
  flex: 1;
  padding: 12px 24px;
  background: #f9e2af;
  color: #1e1e2e;
  border: none;
  border-radius: 8px;
  font-size: 16px;
  font-weight: 700;
  cursor: pointer;
}

.btn-go-back:hover {
  background: #f5c2e7;
}

.btn-exit {
  flex: 1;
  padding: 12px 24px;
  background: #45475a;
  color: #cdd6f4;
  border: none;
  border-radius: 8px;
  font-size: 16px;
  font-weight: 700;
  cursor: pointer;
}

.btn-exit:hover {
  background: #585b70;
}

.validation-errors {
  background: rgba(243, 139, 168, 0.1);
  border-radius: 8px;
  padding: 16px;
}

.validation-errors h4 {
  color: #f38ba8;
  margin: 0 0 8px 0;
}

.validation-errors ul {
  color: #f38ba8;
  margin: 0;
  padding-left: 20px;
}

.validation-errors li {
  margin-bottom: 4px;
}

.build-error {
  color: #f38ba8;
  background: rgba(243, 139, 168, 0.1);
  border-radius: 8px;
  padding: 16px;
}

.actions {
  margin-top: 16px;
}

.btn-back {
  padding: 12px 32px;
  background: #45475a;
  color: #cdd6f4;
  border: none;
  border-radius: 8px;
  font-size: 16px;
  cursor: pointer;
}

.validating {
  padding: 14px;
  background: rgba(137, 180, 250, 0.1);
  color: #89b4fa;
  border-radius: 8px;
  text-align: center;
  font-weight: 600;
  margin-bottom: 16px;
}

.data-issues {
  background: #1e1e2e;
  border: 1px solid #f9e2af;
  border-radius: 8px;
  padding: 16px;
  margin-bottom: 16px;
}

.data-issues h3 {
  color: #f9e2af;
  margin: 0 0 4px 0;
}

.issues-subtitle {
  color: #a6adc8;
  font-size: 13px;
  margin: 0 0 16px 0;
}

.issue-row {
  background: #313244;
  border-radius: 6px;
  padding: 12px;
  margin-bottom: 8px;
}

.issue-label {
  color: #cdd6f4;
  font-size: 14px;
  margin-bottom: 8px;
}

.issue-actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.btn-resolution {
  padding: 6px 14px;
  background: #45475a;
  color: #cdd6f4;
  border: 1px solid #585b70;
  border-radius: 6px;
  font-size: 13px;
  cursor: pointer;
}

.btn-resolution:hover {
  background: #585b70;
}

.btn-resolution.active {
  background: #89b4fa;
  color: #1e1e2e;
  border-color: #89b4fa;
  font-weight: 600;
}

.btn-resolution.btn-ignore.active {
  background: #6c7086;
  color: #cdd6f4;
  border-color: #6c7086;
}

.default-input {
  margin-top: 8px;
}

.default-input .value-input {
  width: 100%;
  padding: 8px 12px;
  background: #45475a;
  border: 1px solid #585b70;
  border-radius: 4px;
  color: #cdd6f4;
  font-size: 14px;
}

.btn-apply {
  margin-top: 12px;
  padding: 12px 32px;
  background: #a6e3a1;
  color: #1e1e2e;
  border: none;
  border-radius: 8px;
  font-size: 16px;
  font-weight: 700;
  cursor: pointer;
  width: 100%;
}

.btn-apply:hover {
  background: #94e2d5;
}
</style>
