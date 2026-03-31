<script setup lang="ts">
import { ref, computed, onUnmounted } from 'vue'
import TransformRuleEditor from '../components/TransformRuleEditor.vue'
import LogPanel from '../components/LogPanel.vue'
import { useLocale } from '../composables/useLocale'
import { useMapping } from '../composables/useMapping'
import { useSchema } from '../composables/useSchema'
import { useMigration } from '../composables/useMigration'
import { ValidateData, ApplyValidationResolutions } from '../../wailsjs/go/main/MigratorService'
import { entity } from '../../wailsjs/go/models'

const { tableMappings, updateTableMapping } = useMapping()
const { draftTargetSchema } = useSchema()
const { logs, clearLogs, subscribeRuntimeEvents, disposeRuntimeEvents } = useMigration()
const { t, formatNumber } = useLocale()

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
const validationError = ref('')

function errorMessage(error: unknown): string {
  if (typeof error === 'string' && error.trim()) return error
  if (error instanceof Error && error.message.trim()) return error.message
  if (error && typeof error === 'object' && 'message' in error) {
    const message = String((error as { message?: unknown }).message || '').trim()
    if (message) return message
  }
  return t('transformRulesPage.validationFailedGeneric')
}

async function runDataValidation() {
  validatingData.value = true
  dataIssues.value = []
  issuesResolved.value = false
  validationError.value = ''
  clearLogs()
  subscribeRuntimeEvents({ log: true })

  try {
    const result = await ValidateData(
      tableMappings.value,
      draftTargetSchema.value || new entity.TargetSchemaDraft({ tables: [] }),
    )
    if (result && result.issues && result.issues.length > 0) {
      dataIssues.value = result.issues.map(issue => new entity.ValidationIssue({
        ...issue,
        resolution: '',
        defaultValue: issue.defaultValue || '',
      }))
    }
    validationRun.value = true
  } catch (e) {
    console.error('Data validation failed:', e)
    validationError.value = errorMessage(e)
    validationRun.value = true
  } finally {
    disposeRuntimeEvents()
    validatingData.value = false
  }
}

function setResolution(index: number, resolution: string) {
  dataIssues.value[index].resolution = resolution
  if (resolution !== 'default') {
    dataIssues.value[index].defaultValue = ''
  }
}

const actionableIssues = computed(() =>
  dataIssues.value.filter(issue => (issue.allowedResolutions || []).length > 0)
)

const canApplyResolutions = computed(() =>
  actionableIssues.value.every(issue => {
    if (!issue.resolution) return false
    if (issue.resolution === 'default') return !!issue.defaultValue?.trim()
    return true
  })
)

async function applyResolutions() {
  if (actionableIssues.value.length === 0) {
    issuesResolved.value = true
    return
  }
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
  if (validationError.value) return false
  if (actionableIssues.value.length > 0 && !issuesResolved.value) return false
  return true
})

function issueMessage(issue: entity.ValidationIssue): string {
  if (issue.message?.trim()) return issue.message
  const count = formatNumber(issue.affectedRows)
  const origin = issue.originColumns?.join(', ') || issue.originColumn || ''
  const target = issue.targetColumns?.join(', ') || issue.targetColumn || ''
  return t('transformRulesPage.issueLabels.fallback', { count, originTable: issue.originTable, originColumn: origin, targetTable: issue.targetTable, targetColumn: target })
}

function resolutionLabel(resolution: string): string {
  switch (resolution) {
    case 'skip':
      return t('transformRulesPage.issueActions.skipRows')
    case 'default':
      return t('transformRulesPage.issueActions.setDefault')
    case 'null':
      return t('transformRulesPage.issueActions.convertToNull')
    case 'ignore':
      return t('transformRulesPage.issueActions.ignore')
    case 'skip_row':
      return t('transformRulesPage.issueActions.skipRow')
    case 'null_tuple':
      return t('transformRulesPage.issueActions.nullTuple')
    default:
      return resolution
  }
}

onUnmounted(() => {
  disposeRuntimeEvents()
})
</script>

<template>
  <div class="transform-rules-page">
    <h2>{{ t('transformRulesPage.title') }}</h2>
    <p class="subtitle">{{ t('transformRulesPage.subtitle') }}</p>

    <!-- Section 1: Transform Rules -->
    <div v-if="mismatchedMappings.length > 0" class="section">
      <h3>{{ t('transformRulesPage.transformRulesTitle') }}</h3>
      <p class="section-subtitle">{{ t('transformRulesPage.transformRulesSubtitle') }}</p>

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
      <h3>{{ t('transformRulesPage.dataValidationTitle') }}</h3>
      <p class="section-subtitle">{{ t('transformRulesPage.dataValidationSubtitle') }}</p>

      <button
        v-if="!validatingData && (!validationRun || !!validationError)"
        @click="runDataValidation"
        class="btn-validate"
      >
        {{ t('transformRulesPage.validateData') }}
      </button>

      <div v-if="validatingData" class="validating">
        {{ t('transformRulesPage.validating') }}
      </div>

      <div v-if="validationError && !validatingData" class="validation-error">
        {{ t('transformRulesPage.validationFailed', { error: validationError }) }}
      </div>

      <div v-if="dataIssues.length > 0 && !issuesResolved" class="issues-container">
        <div v-for="(issue, idx) in dataIssues" :key="idx" class="card">
          <div class="issue-label">{{ issueMessage(issue) }}</div>
          <div v-if="(issue.allowedResolutions || []).length > 0" class="issue-actions">
            <button
              v-for="resolution in issue.allowedResolutions || []"
              :key="resolution"
              @click="setResolution(idx, resolution)"
              :class="{ active: issue.resolution === resolution }"
              class="btn-action"
            >{{ resolutionLabel(resolution) }}</button>
          </div>
          <div v-else class="issue-hint">{{ t('transformRulesPage.noActionsNeeded') }}</div>
          <div v-if="issue.resolution === 'default'" class="default-input">
            <input
              v-model="issue.defaultValue"
              :placeholder="t('transformRulesPage.defaultValuePlaceholder')"
              class="value-input"
            />
          </div>
        </div>

        <button
          v-if="actionableIssues.length > 0"
          @click="applyResolutions"
          :disabled="!canApplyResolutions"
          class="btn-apply"
        >{{ t('transformRulesPage.issueActions.applyResolutions') }}</button>
      </div>

      <div v-if="validationRun && dataIssues.length === 0 && !validatingData && !validationError" class="validation-ok">
        {{ t('transformRulesPage.noIssues') }}
      </div>

      <div v-if="issuesResolved" class="validation-ok">
        {{ t('transformRulesPage.resolutionsApplied') }}
      </div>

      <LogPanel v-if="logs.length > 0" :logs="logs" />
    </div>

    <!-- Navigation -->
    <div class="actions">
      <button @click="emit('back')" class="btn-back">{{ t('transformRulesPage.back') }}</button>
      <button
        @click="emit('next')"
        :disabled="!canProceed"
        class="btn-next"
      >
        {{ t('transformRulesPage.next') }}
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

.validation-error {
  padding: 14px;
  background: rgba(243, 139, 168, 0.12);
  color: var(--color-accent-red);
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
