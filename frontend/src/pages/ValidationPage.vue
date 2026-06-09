<script setup lang="ts">
import { computed, onMounted, onUnmounted } from 'vue'
import LogPanel from '../components/LogPanel.vue'
import { useLocale } from '../composables/useLocale'
import { useMapping } from '../composables/useMapping'
import { useSchema } from '../composables/useSchema'
import { useMigration } from '../composables/useMigration'
import { useValidation } from '../composables/useValidation'
import { ValidateData } from '../../wailsjs/go/main/MigratorService'
import { entity } from '../../wailsjs/go/models'

type ValidationStepID =
  | 'compatibility'
  | 'mapped_values'
  | 'real_foreign_keys'
  | 'unique_constraints'
  | 'pseudo_foreign_keys'

const { tableMappings } = useMapping()
const { draftTargetSchema } = useSchema()
const { logs, clearLogs, subscribeRuntimeEvents, disposeRuntimeEvents } = useMigration()
const { t, formatNumber } = useLocale()
const {
  dataIssues,
  validatingData,
  issuesResolved,
  validationRun,
  validationError,
  validationProgress,
  disabledValidationSteps,
  validationStale,
  subscribeValidationEvents,
  disposeValidationEvents,
  markValidationStale,
  consumeValidationRerunOnReturn,
  syncTransformIssueTracker,
} = useValidation()

const emit = defineEmits<{
  next: []
  back: []
}>()

const validationSteps = computed(() => ([
  {
    id: 'compatibility' as ValidationStepID,
    title: t('validationPage.steps.compatibility.title'),
    description: t('validationPage.steps.compatibility.description'),
    warning: t('validationPage.steps.compatibility.warning'),
  },
  {
    id: 'mapped_values' as ValidationStepID,
    title: t('validationPage.steps.mappedValues.title'),
    description: t('validationPage.steps.mappedValues.description'),
    warning: t('validationPage.steps.mappedValues.warning'),
  },
  {
    id: 'real_foreign_keys' as ValidationStepID,
    title: t('validationPage.steps.realForeignKeys.title'),
    description: t('validationPage.steps.realForeignKeys.description'),
    warning: t('validationPage.steps.realForeignKeys.warning'),
  },
  {
    id: 'unique_constraints' as ValidationStepID,
    title: t('validationPage.steps.uniqueConstraints.title'),
    description: t('validationPage.steps.uniqueConstraints.description'),
    warning: t('validationPage.steps.uniqueConstraints.warning'),
  },
  {
    id: 'pseudo_foreign_keys' as ValidationStepID,
    title: t('validationPage.steps.pseudoForeignKeys.title'),
    description: t('validationPage.steps.pseudoForeignKeys.description'),
    warning: t('validationPage.steps.pseudoForeignKeys.warning'),
  },
]))

const validationStepLabels = computed<Record<string, string>>(() =>
  Object.fromEntries(validationSteps.value.map(step => [step.id, step.title])),
)

const disabledStepSet = computed(() => new Set(disabledValidationSteps.value))

const stepProgressCards = computed(() => validationSteps.value.map(step => {
  const progressStep = validationProgress.value?.steps.find(item => item.stepId === step.id)
  const processed = progressStep?.processed || 0
  const total = progressStep?.total || 0
  const status = progressStep?.status || 'pending'
  const percent = total > 0 ? Math.min(100, Math.round((processed / total) * 100)) : status === 'completed' ? 100 : 0

  return {
    ...step,
    status,
    processed,
    total,
    unit: progressStep?.unit || '',
    detail: progressStep?.detail || '',
    percent,
    selectedDisabled: disabledStepSet.value.has(step.id),
  }
}))

const currentProgressStep = computed(() =>
  stepProgressCards.value.find(step => step.id === validationProgress.value?.currentStepId) || null,
)

const hasStartedValidation = computed(() =>
  validatingData.value || validationRun.value,
)

const actionableIssueCount = computed(() =>
  dataIssues.value.filter(issue => (issue.allowedResolutions || []).length > 0).length,
)

const suggestedTransformCount = computed(() =>
  dataIssues.value.filter(issue => hasSuggestedTransform(issue)).length,
)

const blockingIssueCount = computed(() =>
  dataIssues.value.filter(issue => !!issue.blocking).length,
)

const canProceed = computed(() => {
  if (validatingData.value) return false
  if (!validationRun.value) return false
  if (validationStale.value) return false
  if (validationError.value) return false
  return true
})

const findingSummaries = computed(() => {
  const grouped = new Map<string, { issueType: string; count: number; affectedRows: number; example: string }>()

  for (const issue of dataIssues.value) {
    const current = grouped.get(issue.issueType)
    const example = issue.message?.trim() || issueSummaryFallback(issue)

    if (!current) {
      grouped.set(issue.issueType, {
        issueType: issue.issueType,
        count: 1,
        affectedRows: issue.affectedRows || 0,
        example,
      })
      continue
    }

    current.count += 1
    current.affectedRows += issue.affectedRows || 0
  }

  return [...grouped.values()].sort((left, right) => right.count - left.count)
})

function hasSuggestedTransform(issue: entity.ValidationIssue): boolean {
  return !!issue.suggestedTransformExpression?.trim() || (issue.suggestedTransformRules?.length || 0) > 0
}

function issueSummaryFallback(issue: entity.ValidationIssue): string {
  const origin = issue.originColumns?.join(', ') || issue.originColumn || ''
  const target = issue.targetColumns?.join(', ') || issue.targetColumn || ''
  return t('validationPage.issueLabels.fallback', {
    count: formatNumber(issue.affectedRows),
    originTable: issue.originTable,
    originColumn: origin,
    targetTable: issue.targetTable,
    targetColumn: target,
  })
}

function issueTypeLabel(issueType: string): string {
  switch (issueType) {
    case 'null_not_null':
      return t('validationPage.issueTypeLabels.nullNotNull')
    case 'zero_date':
      return t('validationPage.issueTypeLabels.zeroDate')
    case 'empty_numeric':
      return t('validationPage.issueTypeLabels.emptyNumeric')
    case 'type_mismatch':
      return t('validationPage.issueTypeLabels.typeMismatch')
    case 'transform_invalid':
      return t('validationPage.issueTypeLabels.transformInvalid')
    case 'invalid_uuid':
      return t('validationPage.issueTypeLabels.invalidUuid')
    case 'invalid_enum':
      return t('validationPage.issueTypeLabels.invalidEnum')
    case 'value_too_long':
      return t('validationPage.issueTypeLabels.valueTooLong')
    case 'unique_violation':
      return t('validationPage.issueTypeLabels.uniqueViolation')
    case 'fk_missing_reference':
      return t('validationPage.issueTypeLabels.fkMissingReference')
    case 'pseudo_fk_partial_tuple':
      return t('validationPage.issueTypeLabels.pseudoFkPartialTuple')
    case 'pseudo_fk_missing_reference':
      return t('validationPage.issueTypeLabels.pseudoFkMissingReference')
    default:
      return issueType
  }
}

function errorMessage(error: unknown): string {
  if (typeof error === 'string' && error.trim()) return error
  if (error instanceof Error && error.message.trim()) return error.message
  if (error && typeof error === 'object' && 'message' in error) {
    const message = String((error as { message?: unknown }).message || '').trim()
    if (message) return message
  }
  return t('validationPage.validationFailedGeneric')
}

function toggleValidationStep(stepID: ValidationStepID, enabled: boolean) {
  if (enabled) {
    disabledValidationSteps.value = disabledValidationSteps.value.filter(id => id !== stepID)
    markValidationStale()
    return
  }

  if (!disabledValidationSteps.value.includes(stepID)) {
    disabledValidationSteps.value = [...disabledValidationSteps.value, stepID]
    markValidationStale()
  }
}

function handleValidationStepToggle(stepID: ValidationStepID, event: Event) {
  const target = event.target as HTMLInputElement | null
  toggleValidationStep(stepID, !!target?.checked)
}

async function runDataValidation() {
  validatingData.value = true
  dataIssues.value = []
  issuesResolved.value = false
  validationError.value = ''
  validationProgress.value = null
  validationStale.value = false
  clearLogs()
  subscribeRuntimeEvents({ log: true })
  subscribeValidationEvents()

  try {
    const result = await ValidateData(
      tableMappings.value,
      draftTargetSchema.value || new entity.TargetSchemaDraft({ tables: [] }),
      new entity.ValidationOptions({ disabledSteps: disabledValidationSteps.value }),
    )
    const nextIssues = (result?.issues || []).map(issue => new entity.ValidationIssue({
      ...issue,
      resolution: '',
      defaultValue: issue.defaultValue || '',
    }))

    dataIssues.value = nextIssues
    syncTransformIssueTracker(nextIssues)
    validationRun.value = true
  } catch (error) {
    validationError.value = errorMessage(error)
    validationRun.value = true
  } finally {
    disposeRuntimeEvents()
    disposeValidationEvents()
    validatingData.value = false
  }
}

function stepStatusLabel(status: string): string {
  switch (status) {
    case 'running':
      return t('validationPage.stepStatuses.running')
    case 'completed':
      return t('validationPage.stepStatuses.completed')
    case 'skipped':
      return t('validationPage.stepStatuses.skipped')
    case 'error':
      return t('validationPage.stepStatuses.error')
    default:
      return t('validationPage.stepStatuses.pending')
  }
}

function progressUnitLabel(unit: string): string {
  switch (unit) {
    case 'rows':
      return t('validationPage.units.rows')
    case 'columns':
      return t('validationPage.units.columns')
    case 'comparisons':
      return t('validationPage.units.comparisons')
    default:
      return unit
  }
}

function stepProgressText(processed: number, total: number, unit: string): string {
  if (total > 0) {
    return t('validationPage.stepProgress', {
      processed: formatNumber(processed),
      total: formatNumber(total),
      unit: progressUnitLabel(unit),
    })
  }
  if (processed > 0) {
    return t('validationPage.stepProgressCurrentOnly', {
      processed: formatNumber(processed),
      unit: progressUnitLabel(unit),
    })
  }
  return ''
}

onMounted(() => {
  if (!consumeValidationRerunOnReturn()) {
    return
  }
  void runDataValidation()
})

onUnmounted(() => {
  disposeRuntimeEvents()
  disposeValidationEvents()
})
</script>

<template>
  <div class="validation-page">
    <h2>{{ t('validationPage.title') }}</h2>
    <p class="subtitle">{{ t('validationPage.subtitle') }}</p>

    <div v-if="!hasStartedValidation" class="section">
      <h3>{{ t('validationPage.stepSelectionTitle') }}</h3>
      <p class="section-subtitle">{{ t('validationPage.stepSelectionSubtitle') }}</p>

      <div class="step-grid">
        <label
          v-for="step in stepProgressCards"
          :key="step.id"
          class="step-card"
          :class="{ 'step-card-disabled': step.selectedDisabled }"
        >
          <div class="step-card-header">
            <input
              type="checkbox"
              :checked="!step.selectedDisabled"
              :disabled="validatingData"
              @change="handleValidationStepToggle(step.id, $event)"
            />
            <div>
              <div class="step-title">{{ step.title }}</div>
              <div class="step-description">{{ step.description }}</div>
            </div>
          </div>
          <div v-if="step.selectedDisabled" class="step-warning">{{ step.warning }}</div>
        </label>
      </div>

      <div v-if="disabledValidationSteps.length > 0" class="validation-warning">
        {{ t('validationPage.disabledStepsWarning') }}
      </div>

      <button @click="runDataValidation" class="btn-validate">
        {{ t('validationPage.validateData') }}
      </button>
    </div>

    <div v-else class="section">
      <h3>{{ t('validationPage.dataValidationTitle') }}</h3>
      <p class="section-subtitle">{{ t('validationPage.dataValidationSubtitle') }}</p>

      <button
        v-if="!validatingData && (validationError || validationStale)"
        @click="runDataValidation"
        class="btn-validate"
      >
        {{ t('validationPage.validateData') }}
      </button>

      <div v-if="validatingData" class="validating">
        {{ t('validationPage.validating') }}
      </div>

      <div v-if="validationStale" class="validation-warning">
        {{ t('validationPage.validationStaleWarning') }}
      </div>

      <div v-if="validationProgress" class="progress-card">
        <div class="progress-header">
          <div>
            <div class="progress-title">
              {{ currentProgressStep?.title || t('validationPage.progressOverview') }}
            </div>
            <div class="progress-subtitle">
              {{ t('progressBar.step', { current: formatNumber(validationProgress.currentStepIndex || 0), total: formatNumber(validationProgress.totalSteps || validationSteps.length) }) }}
            </div>
          </div>
          <div v-if="currentProgressStep" class="progress-current">
            <div>{{ stepStatusLabel(currentProgressStep.status) }}</div>
            <div v-if="stepProgressText(currentProgressStep.processed, currentProgressStep.total, currentProgressStep.unit)" class="progress-subtitle">
              {{ stepProgressText(currentProgressStep.processed, currentProgressStep.total, currentProgressStep.unit) }}
            </div>
          </div>
        </div>

        <div class="progress-steps">
          <div
            v-for="step in stepProgressCards"
            :key="step.id"
            class="progress-step"
            :class="`status-${step.status}`"
          >
            <div class="progress-step-header">
              <span>{{ step.title }}</span>
              <span>{{ stepStatusLabel(step.status) }}</span>
            </div>
            <div v-if="step.detail" class="progress-step-detail">{{ step.detail }}</div>
            <div v-if="stepProgressText(step.processed, step.total, step.unit)" class="progress-step-detail">
              {{ stepProgressText(step.processed, step.total, step.unit) }}
            </div>
            <div v-if="step.total > 0" class="mini-progress">
              <div class="mini-progress-fill" :style="{ width: `${step.percent}%` }"></div>
            </div>
          </div>
        </div>
      </div>

      <div v-if="validationError && !validatingData" class="validation-error">
        {{ t('validationPage.validationFailed', { error: validationError }) }}
      </div>

      <div
        v-if="dataIssues.length > 0 && !validatingData && !validationError"
        class="results-section"
      >
        <div class="results-card">
          <div class="results-title">{{ t('validationPage.findingsSummaryTitle') }}</div>
          <div class="results-subtitle">{{ t('validationPage.findingsSummarySubtitle') }}</div>

          <div class="summary-grid">
            <div class="summary-stat">
              <div class="summary-value">{{ formatNumber(dataIssues.length) }}</div>
              <div class="summary-label">{{ t('validationPage.summaryTotal') }}</div>
            </div>
            <div class="summary-stat">
              <div class="summary-value">{{ formatNumber(actionableIssueCount) }}</div>
              <div class="summary-label">{{ t('validationPage.summaryActionable') }}</div>
            </div>
            <div class="summary-stat">
              <div class="summary-value">{{ formatNumber(suggestedTransformCount) }}</div>
              <div class="summary-label">{{ t('validationPage.summarySuggested') }}</div>
            </div>
            <div class="summary-stat">
              <div class="summary-value">{{ formatNumber(blockingIssueCount) }}</div>
              <div class="summary-label">{{ t('validationPage.summaryBlocking') }}</div>
            </div>
          </div>

          <div class="results-hint">
            {{ t('validationPage.applyOnTransformsHint') }}
          </div>
        </div>

        <div class="finding-grid">
          <div v-for="finding in findingSummaries" :key="finding.issueType" class="finding-card">
            <div class="finding-title">{{ issueTypeLabel(finding.issueType) }}</div>
            <div class="finding-meta">
              {{ t('validationPage.findingIssues', { count: formatNumber(finding.count) }) }}
              ·
              {{ t('validationPage.findingAffectedRows', { count: formatNumber(finding.affectedRows) }) }}
            </div>
            <div class="finding-example">
              {{ finding.example }}
            </div>
          </div>
        </div>
      </div>

      <div v-if="validationRun && dataIssues.length === 0 && !validatingData && !validationError && !validationStale" class="validation-ok">
        {{ t('validationPage.noIssues') }}
      </div>

      <LogPanel v-if="logs.length > 0" :logs="logs" :step-labels="validationStepLabels" />
    </div>

    <div class="actions">
      <button @click="emit('back')" :disabled="validatingData" class="btn-back">{{ t('validationPage.back') }}</button>
      <button @click="emit('next')" :disabled="validatingData || !canProceed" class="btn-next">{{ t('validationPage.next') }}</button>
    </div>
  </div>
</template>

<style scoped>
.validation-page {
  max-width: 1120px;
  margin: 0 auto;
  padding: 24px;
}

.subtitle {
  color: var(--color-text-secondary);
  margin-top: 8px;
  margin-bottom: 24px;
}

.section {
  display: grid;
  gap: 16px;
}

.section-subtitle {
  color: var(--color-text-secondary);
  margin-top: -8px;
}

.step-grid,
.finding-grid,
.summary-grid {
  display: grid;
  gap: 12px;
}

.step-grid,
.finding-grid {
  grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
}

.summary-grid {
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
}

.step-card,
.progress-card,
.results-card,
.finding-card {
  display: grid;
  gap: 12px;
  padding: 16px;
  border-radius: 10px;
  background: var(--color-bg-crust);
  border: 1px solid var(--color-border-subtle);
}

.step-card {
  cursor: pointer;
}

.step-card-header {
  display: flex;
  gap: 12px;
  align-items: flex-start;
}

.step-card-header input {
  margin-top: 2px;
}

.step-card-disabled {
  border-color: rgba(250, 179, 135, 0.45);
  background: rgba(250, 179, 135, 0.08);
}

.step-title,
.progress-title,
.results-title,
.finding-title,
.summary-value {
  font-weight: 700;
  color: var(--color-text-primary);
}

.step-description,
.progress-subtitle,
.progress-step-detail,
.results-subtitle,
.summary-label,
.results-hint,
.finding-meta,
.finding-example {
  color: var(--color-text-secondary);
  font-size: 13px;
  line-height: 1.5;
}

.step-warning,
.validation-warning {
  color: var(--color-accent-yellow);
  font-size: 13px;
  line-height: 1.5;
}

.progress-header,
.progress-step-header,
.actions {
  display: flex;
  gap: 12px;
  flex-wrap: wrap;
  justify-content: space-between;
}

.progress-steps,
.results-section {
  display: grid;
  gap: 12px;
}

.progress-step {
  display: grid;
  gap: 8px;
  padding: 12px;
  border-radius: 8px;
  background: var(--color-bg-surface-0);
  border: 1px solid var(--color-border-subtle);
}

.progress-step.status-running {
  border-color: rgba(137, 180, 250, 0.45);
}

.progress-step.status-completed {
  border-color: rgba(166, 227, 161, 0.4);
}

.progress-step.status-skipped {
  border-color: rgba(250, 179, 135, 0.4);
}

.progress-step.status-error {
  border-color: rgba(243, 139, 168, 0.5);
}

.mini-progress {
  height: 6px;
  border-radius: 999px;
  overflow: hidden;
  background: var(--color-bg-surface-1);
}

.mini-progress-fill {
  height: 100%;
  background: var(--color-accent-blue);
}

.results-hint,
.validation-warning,
.validation-error,
.validation-ok,
.validating {
  padding: 12px 14px;
  border-radius: 8px;
}

.results-hint,
.validation-ok {
  background: rgba(166, 227, 161, 0.08);
  border: 1px solid rgba(166, 227, 161, 0.24);
}

.validation-warning {
  border: 1px solid rgba(249, 226, 175, 0.28);
  background: rgba(249, 226, 175, 0.08);
}

.validation-error {
  background: rgba(243, 139, 168, 0.08);
  border: 1px solid rgba(243, 139, 168, 0.24);
  color: var(--color-accent-red);
}

.validation-ok {
  color: var(--color-accent-green);
}

.validating {
  background: rgba(137, 180, 250, 0.08);
  border: 1px solid rgba(137, 180, 250, 0.24);
  color: var(--color-accent-blue);
}

.summary-stat {
  display: grid;
  gap: 4px;
  padding: 12px;
  border-radius: 8px;
  background: var(--color-bg-surface-0);
}

.actions {
  margin-top: 24px;
}

.btn-back,
.btn-next,
.btn-validate {
  padding: 10px 16px;
  border: none;
  border-radius: 8px;
  cursor: pointer;
  font-size: 14px;
}

.btn-back {
  background: var(--color-bg-surface-1);
  color: var(--color-text-primary);
}

.btn-next,
.btn-validate {
  background: var(--color-accent-blue);
  color: var(--color-on-accent);
}
</style>
