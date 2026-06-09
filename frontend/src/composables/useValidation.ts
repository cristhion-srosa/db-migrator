import { ref } from 'vue'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import { entity } from '../../wailsjs/go/models'

export interface ValidationStepProgress {
  stepId: string
  status: 'pending' | 'running' | 'completed' | 'skipped' | 'error'
  processed: number
  total: number
  unit: string
  detail: string
}

export interface ValidationProgress {
  currentStepId: string
  currentStepIndex: number
  totalSteps: number
  status: 'pending' | 'running' | 'completed' | 'error'
  steps: ValidationStepProgress[]
}

export interface TransformEditorFocus {
  mappingId: string
  colIndex: number
  issueId?: string
  issueMessage?: string
}

export type TransformIssueTrackerStatus = 'pending' | 'edited' | 'ignored'

export interface TransformIssueTrackerEntry {
  key: string
  issue: entity.ValidationIssue
  status: TransformIssueTrackerStatus
  changeCount: number
  lastChangeSummary: string
  lastTouchedAt: number
}

export interface TransformIssueTrackerChange {
  issueKey: string
  summary: string
  changedAt: number
}

export function validationIssueKey(issue: entity.ValidationIssue): string {
  const origin = issue.originColumns?.join(',') || issue.originColumn || ''
  const target = issue.targetColumns?.join(',') || issue.targetColumn || ''
  const suggestedRules = (issue.suggestedTransformRules || [])
    .map(rule => `${rule.matchType}:${rule.originValue}:${rule.targetValue}`)
    .join('|')

  return issue.issueId
    || `${issue.originTable}::${issue.targetTable}::${origin}::${target}::${issue.message || ''}::${suggestedRules}::${issue.suggestedTransformExpression || ''}`
}

const dataIssues = ref<entity.ValidationIssue[]>([])
const validatingData = ref(false)
const issuesResolved = ref(false)
const validationRun = ref(false)
const validationError = ref('')
const validationProgress = ref<ValidationProgress | null>(null)
const disabledValidationSteps = ref<string[]>([])
const validationStale = ref(false)
const transformEditorFocus = ref<TransformEditorFocus | null>(null)
const rerunValidationOnReturn = ref(false)
const transformIssueTracker = ref<TransformIssueTrackerEntry[]>([])
const transformIssueTrackerChanges = ref<TransformIssueTrackerChange[]>([])
let validationEventDisposers: Array<() => void> = []

export function useValidation() {
  function subscribeValidationEvents() {
    disposeValidationEvents()
    validationEventDisposers.push(
      EventsOn('validation:progress', (data: ValidationProgress) => {
        validationProgress.value = data
      }),
    )
  }

  function disposeValidationEvents() {
    for (const dispose of validationEventDisposers) {
      dispose()
    }
    validationEventDisposers = []
  }

  function markValidationStale() {
    if (!validationRun.value && !validationError.value && dataIssues.value.length === 0 && !issuesResolved.value) {
      return
    }

    validationProgress.value = null
    issuesResolved.value = false
    validationStale.value = true
  }

  function resetValidation() {
    dataIssues.value = []
    validatingData.value = false
    issuesResolved.value = false
    validationRun.value = false
    validationError.value = ''
    validationProgress.value = null
    validationStale.value = false
    transformEditorFocus.value = null
    rerunValidationOnReturn.value = false
    transformIssueTracker.value = []
    transformIssueTrackerChanges.value = []
  }

  function focusTransformEditor(focus: TransformEditorFocus) {
    transformEditorFocus.value = focus
  }

  function clearTransformEditorFocus() {
    transformEditorFocus.value = null
  }

  function requestValidationRerunOnReturn() {
    rerunValidationOnReturn.value = true
  }

  function consumeValidationRerunOnReturn(): boolean {
    if (!rerunValidationOnReturn.value) {
      return false
    }
    rerunValidationOnReturn.value = false
    return true
  }

  function syncTransformIssueTracker(issues: entity.ValidationIssue[]) {
    const previousStatus = new Map(
      transformIssueTracker.value.map(entry => [entry.key, entry]),
    )

    transformIssueTracker.value = issues.map(issue => {
      const key = validationIssueKey(issue)
      const previous = previousStatus.get(key)
      return {
        key,
        issue: new entity.ValidationIssue(issue),
        status: previous?.status === 'ignored' ? 'ignored' : 'pending',
        changeCount: previous?.status === 'ignored' ? previous.changeCount : 0,
        lastChangeSummary: previous?.status === 'ignored' ? previous.lastChangeSummary : '',
        lastTouchedAt: previous?.status === 'ignored' ? previous.lastTouchedAt : 0,
      }
    })
    transformIssueTrackerChanges.value = []
  }

  function recordTransformIssueChange(
    issueKeys: string[],
    status: TransformIssueTrackerStatus,
    summary: string,
  ) {
    if (!summary.trim() || issueKeys.length === 0) return

    const keys = new Set(issueKeys)
    const changedAt = Date.now()

    transformIssueTracker.value = transformIssueTracker.value.map(entry => {
      if (!keys.has(entry.key)) {
        return entry
      }

      const repeatedSummary = entry.status === status && entry.lastChangeSummary === summary

      return {
        ...entry,
        status,
        changeCount: repeatedSummary ? entry.changeCount : entry.changeCount + 1,
        lastChangeSummary: summary,
        lastTouchedAt: changedAt,
      }
    })

    const trackerKeys = new Set(transformIssueTracker.value.map(entry => entry.key))
    const nextChanges = transformIssueTrackerChanges.value.filter(change => trackerKeys.has(change.issueKey))

    for (const issueKey of keys) {
      if (!trackerKeys.has(issueKey)) continue
      const existingIndex = nextChanges.findIndex(change => change.issueKey === issueKey)
      if (existingIndex !== -1) {
        nextChanges.splice(existingIndex, 1)
      }
      nextChanges.unshift({
        issueKey,
        summary,
        changedAt,
      })
    }

    transformIssueTrackerChanges.value = nextChanges.slice(0, 8)
  }

  function markTransformIssuesEdited(issueKeys: string[], summary: string) {
    recordTransformIssueChange(issueKeys, 'edited', summary)
  }

  function markTransformIssuesIgnored(issueKeys: string[], summary: string) {
    recordTransformIssueChange(issueKeys, 'ignored', summary)
  }

  function setTransformIssueIgnored(issueKey: string, ignored: boolean) {
    transformIssueTracker.value = transformIssueTracker.value.map(entry => {
      if (entry.key !== issueKey) {
        return entry
      }

      return {
        ...entry,
        status: ignored ? 'ignored' : 'pending',
      }
    })
  }

  return {
    dataIssues,
    validatingData,
    issuesResolved,
    validationRun,
    validationError,
    validationProgress,
    disabledValidationSteps,
    validationStale,
    transformEditorFocus,
    rerunValidationOnReturn,
    transformIssueTracker,
    transformIssueTrackerChanges,
    subscribeValidationEvents,
    disposeValidationEvents,
    markValidationStale,
    focusTransformEditor,
    clearTransformEditorFocus,
    requestValidationRerunOnReturn,
    consumeValidationRerunOnReturn,
    syncTransformIssueTracker,
    recordTransformIssueChange,
    markTransformIssuesEdited,
    markTransformIssuesIgnored,
    setTransformIssueIgnored,
    resetValidation,
  }
}
