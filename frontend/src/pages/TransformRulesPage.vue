<script setup lang="ts">
import { ref, computed, onUnmounted } from 'vue'
import TransformRuleEditor from '../components/TransformRuleEditor.vue'
import LogPanel from '../components/LogPanel.vue'
import { useMapping } from '../composables/useMapping'
import { useSchema } from '../composables/useSchema'
import { useMigration } from '../composables/useMigration'
import { ValidateData, ApplyValidationResolutions } from '../../wailsjs/go/main/MigratorService'
import { entity } from '../../wailsjs/go/models'

const { tableMappings, updateTableMapping } = useMapping()
const { draftTargetSchema } = useSchema()
const { logs, clearLogs, subscribeRuntimeEvents, disposeRuntimeEvents } = useMigration()

const emit = defineEmits<{
  next: []
  back: []
}>()

// --- Transform Rules ---

const mismatchedMappings = computed(() => {
  const result: { mappingId: string; originTable: string; targetTable: string; colIndex: number; columnMapping: any }[] = []

  for (const m of tableMappings.value) {
    for (let i = 0; i < m.columnMappings.length; i++) {
      if (m.columnMappings[i].hasMismatch) {
        result.push({
          mappingId: m.id,
          originTable: m.originTable,
          targetTable: m.targetTable,
          colIndex: i,
          columnMapping: m.columnMappings[i],
        })
      }
    }
  }

  return result
})

function updateRules(mappingId: string, colIndex: number, rules: entity.TransformRule[]) {
  const mapping = tableMappings.value.find(m => m.id === mappingId)
  if (!mapping) return

  const newColMappings = [...mapping.columnMappings]
  newColMappings[colIndex] = new entity.ColumnMapping({
    ...newColMappings[colIndex],
    transformRules: rules,
  })
  updateTableMapping(mappingId, { columnMappings: newColMappings })
}

const allMismatchesHaveRules = computed(() =>
  mismatchedMappings.value.every(m => m.columnMapping.transformRules?.length > 0)
)

// --- Data Validation ---

const dataIssues = ref<entity.ValidationIssue[]>([])
const validatingData = ref(false)
const issuesResolved = ref(false)
const validationRun = ref(false)

async function runDataValidation() {
  validatingData.value = true
  dataIssues.value = []
  issuesResolved.value = false
  clearLogs()
  subscribeRuntimeEvents({ log: true })

  try {
    const result = await ValidateData(
      tableMappings.value,
      draftTargetSchema.value || new entity.TargetSchemaDraft({ tables: [] }),
    )
    if (result && result.issues && result.issues.length > 0) {
      dataIssues.value = result.issues.map(i => {
        i.resolution = 'ignore'
        return i
      })
    }
    validationRun.value = true
  } catch (e) {
    console.error('Data validation failed:', e)
    validationRun.value = true
  } finally {
    disposeRuntimeEvents()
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

const canProceed = computed(() => {
  if (mismatchedMappings.value.length > 0 && !allMismatchesHaveRules.value) return false
  if (!validationRun.value) return false
  if (dataIssues.value.length > 0 && !issuesResolved.value) return false
  return true
})

onUnmounted(() => {
  disposeRuntimeEvents()
})
</script>

<template>
  <div class="transform-rules-page">
    <h2>Transforms & Validation</h2>
    <p class="subtitle">Configure transform rules for type mismatches and validate data compatibility.</p>

    <!-- Section 1: Transform Rules -->
    <div v-if="mismatchedMappings.length > 0" class="section">
      <h3>Transform Rules</h3>
      <p class="section-subtitle">Define rules to convert values between incompatible column types.</p>

      <div v-for="mm in mismatchedMappings" :key="`${mm.mappingId}-${mm.colIndex}`" class="card">
        <div class="card-header">
          {{ mm.originTable }} → {{ mm.targetTable }}
        </div>
        <TransformRuleEditor
          :column-mapping="mm.columnMapping"
          @update="(rules) => updateRules(mm.mappingId, mm.colIndex, rules)"
        />
      </div>
    </div>

    <!-- Section 2: Data Validation -->
    <div class="section">
      <h3>Data Validation</h3>
      <p class="section-subtitle">Check origin data for issues that may cause migration failures.</p>

      <button
        v-if="!validatingData && !validationRun"
        @click="runDataValidation"
        class="btn-validate"
      >
        Validate Data
      </button>

      <div v-if="validatingData" class="validating">
        Validating data compatibility...
      </div>

      <div v-if="dataIssues.length > 0 && !issuesResolved" class="issues-container">
        <div v-for="(issue, idx) in dataIssues" :key="idx" class="card">
          <div class="issue-label">{{ issueLabel(issue) }}</div>
          <div class="issue-actions">
            <button
              @click="setResolution(idx, 'skip')"
              :class="{ active: issue.resolution === 'skip' }"
              class="btn-action"
            >Skip rows</button>
            <button
              @click="setResolution(idx, 'default')"
              :class="{ active: issue.resolution === 'default' }"
              class="btn-action"
            >Set default</button>
            <button
              v-if="showNullOption(issue)"
              @click="setResolution(idx, 'null')"
              :class="{ active: issue.resolution === 'null' }"
              class="btn-action"
            >Convert to NULL</button>
            <button
              @click="setResolution(idx, 'ignore')"
              :class="{ active: issue.resolution === 'ignore' }"
              class="btn-action btn-ignore"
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

        <button @click="applyResolutions" class="btn-apply">Apply Resolutions</button>
      </div>

      <div v-if="validationRun && dataIssues.length === 0 && !validatingData" class="validation-ok">
        No data issues found.
      </div>

      <div v-if="issuesResolved" class="validation-ok">
        Resolutions applied.
      </div>

      <LogPanel v-if="logs.length > 0" :logs="logs" />
    </div>

    <!-- Navigation -->
    <div class="actions">
      <button @click="emit('back')" class="btn-back">← Back</button>
      <button
        @click="emit('next')"
        :disabled="!canProceed"
        class="btn-next"
      >
        Next: Migrate →
      </button>
    </div>
  </div>
</template>

<style scoped>
.transform-rules-page {
  max-width: 900px;
  margin: 0 auto;
}

h2 {
  color: var(--color-text-primary);
  margin: 0;
}

h3 {
  color: var(--color-text-primary);
  margin: 0 0 4px 0;
}

.subtitle {
  color: var(--color-text-secondary);
  margin: 4px 0 24px 0;
}

.section {
  background: var(--color-bg-crust);
  border-radius: 8px;
  padding: 16px;
  margin-bottom: 16px;
}

.section-subtitle {
  color: var(--color-text-secondary);
  font-size: 13px;
  margin: 0 0 16px 0;
}

.card {
  background: var(--color-bg-surface-0);
  border-radius: 6px;
  padding: 12px;
  margin-bottom: 8px;
}

.card-header {
  color: var(--color-accent-blue);
  font-weight: 600;
  margin-bottom: 8px;
}

.issue-label {
  color: var(--color-text-primary);
  font-size: 14px;
  margin-bottom: 8px;
}

.issue-actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.btn-action {
  padding: 6px 14px;
  background: var(--color-bg-input);
  color: var(--color-text-primary);
  border: 1px solid var(--color-border-subtle);
  border-radius: 6px;
  font-size: 13px;
  cursor: pointer;
}

.btn-action:hover {
  background: var(--color-bg-surface-2);
}

.btn-action.active {
  background: var(--color-accent-blue);
  color: var(--color-on-accent);
  border-color: var(--color-accent-blue);
  font-weight: 600;
}

.btn-action.btn-ignore.active {
  background: var(--color-bg-surface-2);
  color: var(--color-on-accent);
  border-color: var(--color-bg-surface-2);
}

.default-input {
  margin-top: 8px;
}

.default-input .value-input {
  width: 100%;
  padding: 8px 12px;
  background: var(--color-bg-input);
  border: 1px solid var(--color-border-subtle);
  border-radius: 4px;
  color: var(--color-text-primary);
  font-size: 14px;
}

.btn-validate {
  padding: 12px 32px;
  background: var(--color-accent-blue);
  color: var(--color-on-accent);
  border: none;
  border-radius: 8px;
  font-size: 16px;
  font-weight: 700;
  cursor: pointer;
  width: 100%;
}

.btn-validate:hover {
  background: var(--color-accent-blue-hover);
}

.validating {
  padding: 14px;
  background: rgba(137, 180, 250, 0.1);
  color: var(--color-accent-blue);
  border-radius: 8px;
  text-align: center;
  font-weight: 600;
}

.validation-ok {
  padding: 14px;
  background: rgba(166, 227, 161, 0.1);
  color: var(--color-accent-green);
  border-radius: 8px;
  text-align: center;
  font-weight: 600;
  margin-top: 8px;
}

.issues-container {
  margin-top: 8px;
}

.btn-apply {
  margin-top: 12px;
  padding: 12px 32px;
  background: var(--color-accent-green);
  color: var(--color-on-accent);
  border: none;
  border-radius: 8px;
  font-size: 16px;
  font-weight: 700;
  cursor: pointer;
  width: 100%;
}

.btn-apply:hover {
  background: var(--color-accent-teal);
}

.actions {
  display: flex;
  justify-content: space-between;
  margin-top: 24px;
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

.btn-next {
  padding: 12px 32px;
  background: var(--color-accent-blue);
  color: var(--color-on-accent);
  border: none;
  border-radius: 8px;
  font-size: 16px;
  font-weight: 600;
  cursor: pointer;
}

.btn-next:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}
</style>
