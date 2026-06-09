<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import TransformRuleEditor from '../components/TransformRuleEditor.vue'
import AutocompleteSelect, { type SelectOption } from '../components/AutocompleteSelect.vue'
import { useLocale } from '../composables/useLocale'
import { useMapping } from '../composables/useMapping'
import { useValidation, validationIssueKey } from '../composables/useValidation'
import { ApplyValidationResolutions } from '../../wailsjs/go/main/MigratorService'
import { entity } from '../../wailsjs/go/models'

type IssueViewFilter = 'all' | 'pending' | 'edited' | 'ignored'

interface ActiveMappingEntry {
  mappingId: string
  originTable: string
  targetTable: string
  colIndex: number
  columnMapping: entity.ColumnMapping
}

interface TrackedIssueView {
  key: string
  issue: entity.ValidationIssue
  status: 'pending' | 'edited' | 'ignored'
  changeCount: number
  lastChangeSummary: string
  lastTouchedAt: number
  mappingId: string | null
  originTable: string
  targetTable: string
  colIndex: number | null
  originColumn: string
  targetColumn: string
}

const { tableMappings, updateTableMapping, setMappings } = useMapping()
const {
  dataIssues,
  markValidationStale,
  validationRun,
  validationStale,
  transformEditorFocus,
  clearTransformEditorFocus,
  focusTransformEditor,
  requestValidationRerunOnReturn,
  transformIssueTracker,
  transformIssueTrackerChanges,
  markTransformIssuesEdited,
  markTransformIssuesIgnored,
  setTransformIssueIgnored,
} = useValidation()
const { t, formatNumber } = useLocale()

const emit = defineEmits<{
  next: []
  back: []
}>()

const selectedExtraColumn = ref('')
const selectedSuggestedTransformIds = ref<string[]>([])
const issueViewFilter = ref<IssueViewFilter>('pending')
const selectedIssueKey = ref('')
const focusedCardRefs = new Map<string, HTMLElement>()

function issueKey(issue: entity.ValidationIssue): string {
  return validationIssueKey(issue)
}

function findColumnEntry(mappingId: string, colIndex: number) {
  const mapping = tableMappings.value.find(item => item.id === mappingId)
  if (!mapping) return null

  const columnMapping = mapping.columnMappings[colIndex]
  if (!columnMapping) return null

  return {
    mapping,
    columnMapping,
  }
}

function findIssueMapping(issue: entity.ValidationIssue, mappings = tableMappings.value) {
  const originColumn = issue.originColumn || issue.originColumns?.[0]
  if (!originColumn) return null

  const mapping = mappings.find(item =>
    item.originTable === issue.originTable && item.targetTable === issue.targetTable,
  )
  if (!mapping) return null

  const colIndex = mapping.columnMappings.findIndex(column => column.originColumn === originColumn)
  if (colIndex === -1) return null

  return {
    mapping,
    colIndex,
    columnMapping: mapping.columnMappings[colIndex],
  }
}

function hasSuggestedTransform(issue: entity.ValidationIssue): boolean {
  return !!issue.suggestedTransformExpression?.trim() || (issue.suggestedTransformRules?.length || 0) > 0
}

function issueMessage(issue: entity.ValidationIssue): string {
  if (issue.message?.trim()) return issue.message
  const count = formatNumber(issue.affectedRows)
  const origin = issue.originColumns?.join(', ') || issue.originColumn || ''
  const target = issue.targetColumns?.join(', ') || issue.targetColumn || ''
  return t('validationPage.issueLabels.fallback', {
    count,
    originTable: issue.originTable,
    originColumn: origin,
    targetTable: issue.targetTable,
    targetColumn: target,
  })
}

function resolutionLabel(resolution: string): string {
  switch (resolution) {
    case 'skip':
      return t('validationPage.issueActions.skipRows')
    case 'default':
      return t('validationPage.issueActions.setDefault')
    case 'null':
      return t('validationPage.issueActions.convertToNull')
    case 'ignore':
      return t('validationPage.issueActions.ignore')
    case 'skip_row':
      return t('validationPage.issueActions.skipRow')
    case 'null_tuple':
      return t('validationPage.issueActions.nullTuple')
    default:
      return resolution
  }
}

function formatSampleValue(sample: string): string {
  return sample === '' ? '""' : sample
}

function sameRules(
  left: entity.TransformRule[] | undefined,
  right: entity.TransformRule[] | undefined,
): boolean {
  const current = left || []
  const next = right || []
  if (current.length !== next.length) {
    return false
  }

  return current.every((rule, index) => {
    const other = next[index]
    return !!other
      && rule.matchType === other.matchType
      && rule.originValue === other.originValue
      && rule.targetValue === other.targetValue
  })
}

function mergeRules(
  currentRules: entity.TransformRule[] | undefined,
  suggestedRules: entity.TransformRule[] | undefined,
) {
  const merged = [...(currentRules || [])]
  for (const rule of suggestedRules || []) {
    const exists = merged.some(current =>
      current.matchType === rule.matchType
      && current.originValue === rule.originValue
      && current.targetValue === rule.targetValue,
    )
    if (!exists) {
      merged.push(rule)
    }
  }
  return merged
}

const issuesByKey = computed(() =>
  new Map(dataIssues.value.map(issue => [issueKey(issue), issue])),
)

const selectedSuggestedTransformSet = computed(() =>
  new Set(selectedSuggestedTransformIds.value),
)

const trackedIssueViews = computed<TrackedIssueView[]>(() =>
  transformIssueTracker.value.map(entry => {
    const issue = issuesByKey.value.get(entry.key) || entry.issue
    const match = findIssueMapping(issue)
    const originColumn = match?.columnMapping.originColumn || issue.originColumn || issue.originColumns?.[0] || ''
    const targetColumn = match?.columnMapping.targetColumn || issue.targetColumn || issue.targetColumns?.[0] || ''

    return {
      ...entry,
      issue,
      mappingId: match?.mapping.id || null,
      originTable: issue.originTable,
      targetTable: issue.targetTable,
      colIndex: match?.colIndex ?? null,
      originColumn,
      targetColumn,
    }
  }),
)

const trackedIssueByKey = computed(() =>
  new Map(trackedIssueViews.value.map(entry => [entry.key, entry])),
)

const trackedIssuesByMappingKey = computed(() => {
  const result = new Map<string, TrackedIssueView[]>()
  for (const entry of trackedIssueViews.value) {
    if (!entry.mappingId || entry.colIndex === null) {
      continue
    }
    const key = `${entry.mappingId}:${entry.colIndex}`
    const current = result.get(key) || []
    current.push(entry)
    result.set(key, current)
  }
  return result
})

const trackedMappingKeys = computed(() =>
  new Set(trackedIssuesByMappingKey.value.keys()),
)

const recentTrackerChanges = computed(() =>
  transformIssueTrackerChanges.value
    .map(change => {
      const issue = trackedIssueByKey.value.get(change.issueKey)
      if (!issue) {
        return null
      }

      return {
        ...change,
        issue,
      }
    })
    .filter((change): change is { issueKey: string; summary: string; changedAt: number; issue: TrackedIssueView } => !!change),
)

const pendingTrackedIssues = computed(() =>
  trackedIssueViews.value.filter(entry => entry.status === 'pending'),
)

const editedTrackedIssues = computed(() =>
  trackedIssueViews.value.filter(entry => entry.status === 'edited'),
)

const ignoredTrackedIssues = computed(() =>
  trackedIssueViews.value.filter(entry => entry.status === 'ignored'),
)

const trackerVisible = computed(() =>
  trackedIssueViews.value.length > 0,
)

const selectedResolutionIssues = computed(() =>
  dataIssues.value.filter(issue => !!issue.resolution),
)

const selectedDecisionCount = computed(() =>
  selectedSuggestedTransformIds.value.length + selectedResolutionIssues.value.length,
)

const canApplySelectedDecisions = computed(() => {
  if (validationStale.value) return false
  if (selectedDecisionCount.value === 0) return false
  return selectedResolutionIssues.value.every(issue =>
    issue.resolution !== 'default' || !!issue.defaultValue?.trim(),
  )
})

const workspaceStats = computed(() => ([
  {
    key: 'pending',
    label: t('transformsPage.tracker.summary.pending'),
    value: formatNumber(pendingTrackedIssues.value.length),
    tone: 'pending',
  },
  {
    key: 'queued',
    label: t('transformsPage.tracker.summary.queued'),
    value: formatNumber(selectedDecisionCount.value),
    tone: 'queued',
  },
  {
    key: 'edited',
    label: t('transformsPage.tracker.summary.edited'),
    value: formatNumber(editedTrackedIssues.value.length),
    tone: 'edited',
  },
  {
    key: 'ignored',
    label: t('transformsPage.tracker.summary.ignored'),
    value: formatNumber(ignoredTrackedIssues.value.length),
    tone: 'ignored',
  },
]))

const issueFilterOptions = computed(() => ([
  {
    value: 'pending' as IssueViewFilter,
    label: t('transformsPage.tracker.filters.pending'),
    count: pendingTrackedIssues.value.length,
  },
  {
    value: 'edited' as IssueViewFilter,
    label: t('transformsPage.tracker.filters.edited'),
    count: editedTrackedIssues.value.length,
  },
  {
    value: 'ignored' as IssueViewFilter,
    label: t('transformsPage.tracker.filters.ignored'),
    count: ignoredTrackedIssues.value.length,
  },
  {
    value: 'all' as IssueViewFilter,
    label: t('transformsPage.tracker.filters.all'),
    count: trackedIssueViews.value.length,
  },
]))

const visibleTrackedIssues = computed(() => {
  if (issueViewFilter.value === 'all') {
    return trackedIssueViews.value
  }
  return trackedIssueViews.value.filter(entry => entry.status === issueViewFilter.value)
})

const selectedTrackedIssue = computed(() =>
  visibleTrackedIssues.value.find(entry => entry.key === selectedIssueKey.value)
  || visibleTrackedIssues.value[0]
  || null,
)

const applySelectionsLabel = computed(() =>
  selectedDecisionCount.value > 0
    ? t('transformsPage.tracker.applySelectionsCount', { count: formatNumber(selectedDecisionCount.value) })
    : t('transformsPage.tracker.applySelections'),
)

const activeMappings = computed<ActiveMappingEntry[]>(() => {
  const result: ActiveMappingEntry[] = []

  for (const mapping of tableMappings.value) {
    for (let index = 0; index < mapping.columnMappings.length; index++) {
      const columnMapping = mapping.columnMappings[index]
      const trackingKey = `${mapping.id}:${index}`
      const isTracked = trackedMappingKeys.value.has(trackingKey)

      if (
        !isTracked
        && !columnMapping.hasMismatch
        && !columnMapping.transformsEnabled
        && !columnMapping.transformExpression?.trim()
        && !(columnMapping.transformRules?.length || 0)
      ) {
        continue
      }

      result.push({
        mappingId: mapping.id,
        originTable: mapping.originTable,
        targetTable: mapping.targetTable,
        colIndex: index,
        columnMapping,
      })
    }
  }

  return result
})

const focusedMappingKey = computed(() => {
  if (!transformEditorFocus.value) return ''
  return `${transformEditorFocus.value.mappingId}:${transformEditorFocus.value.colIndex}`
})

const focusedMappingEntry = computed(() => {
  if (!focusedMappingKey.value) return null
  return activeMappings.value.find(entry => `${entry.mappingId}:${entry.colIndex}` === focusedMappingKey.value) || null
})

const extraColumnOptions = computed<SelectOption[]>(() => {
  const options: SelectOption[] = []
  for (const mapping of tableMappings.value) {
    for (let index = 0; index < mapping.columnMappings.length; index++) {
      const columnMapping = mapping.columnMappings[index]
      const trackingKey = `${mapping.id}:${index}`
      const alreadyActive = columnMapping.hasMismatch
        || !!columnMapping.transformsEnabled
        || !!columnMapping.transformExpression?.trim()
        || (columnMapping.transformRules?.length || 0) > 0
        || trackedMappingKeys.value.has(trackingKey)
      if (alreadyActive) continue
      options.push({
        value: `${mapping.id}:${index}`,
        label: `${mapping.originTable}.${columnMapping.originColumn} -> ${mapping.targetTable}.${columnMapping.targetColumn}`,
        detail: `${columnMapping.originType} -> ${columnMapping.targetType}`,
      })
    }
  }
  return options
})

const requiresValidationRerun = computed(() =>
  !validationRun.value || validationStale.value,
)

const nextActionLabel = computed(() =>
  requiresValidationRerun.value
    ? t('transformsPage.revalidate')
    : t('transformsPage.next'),
)

function updateColumnMapping(mappingId: string, colIndex: number, patch: Partial<entity.ColumnMapping>) {
  const mapping = tableMappings.value.find(item => item.id === mappingId)
  if (!mapping) return

  const current = mapping.columnMappings[colIndex]
  const next = new entity.ColumnMapping({
    ...current,
    ...patch,
  })
  const newColumnMappings = [...mapping.columnMappings]
  newColumnMappings[colIndex] = next
  updateTableMapping(mappingId, { columnMappings: newColumnMappings })
  markValidationStale()
}

function relatedTrackedIssueKeys(mappingId: string, colIndex: number): string[] {
  return (trackedIssuesByMappingKey.value.get(`${mappingId}:${colIndex}`) || []).map(entry => entry.key)
}

function recordTrackedIssueChange(mappingId: string, colIndex: number, summary: string) {
  const issueKeys = relatedTrackedIssueKeys(mappingId, colIndex)
  if (issueKeys.length === 0) return
  markTransformIssuesEdited(issueKeys, summary)
}

function updateRules(mappingId: string, colIndex: number, rules: entity.TransformRule[]) {
  const current = findColumnEntry(mappingId, colIndex)?.columnMapping.transformRules
  if (sameRules(current, rules)) return

  updateColumnMapping(mappingId, colIndex, {
    transformRules: rules,
    transformsEnabled: true,
  })
  recordTrackedIssueChange(
    mappingId,
    colIndex,
    rules.length > 0
      ? t('transformsPage.tracker.activity.rulesUpdated')
      : t('transformsPage.tracker.activity.rulesCleared'),
  )
}

function updateExpression(mappingId: string, colIndex: number, expression: string) {
  const currentExpression = findColumnEntry(mappingId, colIndex)?.columnMapping.transformExpression || ''
  if (currentExpression === expression) return

  updateColumnMapping(mappingId, colIndex, {
    transformExpression: expression,
    transformsEnabled: true,
  })
  recordTrackedIssueChange(
    mappingId,
    colIndex,
    expression.trim()
      ? t('transformsPage.tracker.activity.expressionUpdated')
      : t('transformsPage.tracker.activity.expressionCleared'),
  )
}

function enableExtraColumnTransform(value: string) {
  selectedExtraColumn.value = value
  if (!value) return
  const [mappingId, colIndexText] = value.split(':')
  const colIndex = Number(colIndexText)
  if (!mappingId || Number.isNaN(colIndex)) return
  updateColumnMapping(mappingId, colIndex, { transformsEnabled: true })
  selectedExtraColumn.value = ''
}

function trackedIssueLocation(entry: TrackedIssueView): string {
  if (entry.originColumn && entry.targetColumn) {
    return t('transformsPage.tracker.issueLocation', {
      originTable: entry.originTable,
      originColumn: entry.originColumn,
      targetTable: entry.targetTable,
      targetColumn: entry.targetColumn,
    })
  }

  return t('transformsPage.tracker.tableLocation', {
    originTable: entry.originTable,
    targetTable: entry.targetTable,
  })
}

function trackedIssueRowTitle(entry: TrackedIssueView): string {
  if (entry.originColumn && entry.targetColumn) {
    return `${entry.originColumn} -> ${entry.targetColumn}`
  }
  return `${entry.originTable} -> ${entry.targetTable}`
}

function trackedIssueRowMeta(entry: TrackedIssueView): string {
  return t('validationPage.issueLabels.fallback', {
    count: formatNumber(entry.issue.affectedRows),
    originTable: entry.originTable,
    originColumn: entry.originColumn || entry.issue.originColumns?.join(', ') || '',
    targetTable: entry.targetTable,
    targetColumn: entry.targetColumn || entry.issue.targetColumns?.join(', ') || '',
  })
}

function trackerStatusLabel(status: TrackedIssueView['status']): string {
  switch (status) {
    case 'edited':
      return t('transformsPage.tracker.statuses.edited')
    case 'ignored':
      return t('transformsPage.tracker.statuses.ignored')
    default:
      return t('transformsPage.tracker.statuses.pending')
  }
}

function isSuggestedTransformSelected(issue: entity.ValidationIssue): boolean {
  return selectedSuggestedTransformSet.value.has(issueKey(issue))
}

function toggleSuggestedTransform(issue: entity.ValidationIssue) {
  if (validationStale.value) return

  const key = issueKey(issue)
  if (selectedSuggestedTransformSet.value.has(key)) {
    selectedSuggestedTransformIds.value = selectedSuggestedTransformIds.value.filter(current => current !== key)
    return
  }

  selectedSuggestedTransformIds.value = [...selectedSuggestedTransformIds.value.filter(current => current !== key), key]
  issue.resolution = ''
  issue.defaultValue = ''
}

function setResolution(issue: entity.ValidationIssue, resolution: string) {
  if (validationStale.value) return

  selectedSuggestedTransformIds.value = selectedSuggestedTransformIds.value.filter(current => current !== issueKey(issue))
  issue.resolution = issue.resolution === resolution ? '' : resolution
  if (issue.resolution !== 'default') {
    issue.defaultValue = ''
  }
}

function clearQueuedSelection(issue: entity.ValidationIssue) {
  selectedSuggestedTransformIds.value = selectedSuggestedTransformIds.value.filter(current => current !== issueKey(issue))
  issue.resolution = ''
  issue.defaultValue = ''
}

function queuedSelectionLabel(issue: entity.ValidationIssue): string {
  if (isSuggestedTransformSelected(issue)) {
    return t('transformsPage.tracker.queuedSuggestedTransform')
  }
  if (issue.resolution) {
    return resolutionLabel(issue.resolution)
  }
  return ''
}

function canEditIssueDecision(entry: TrackedIssueView): boolean {
  return entry.status === 'pending' && !validationStale.value
}

function hasQueuedSelection(issue: entity.ValidationIssue): boolean {
  return isSuggestedTransformSelected(issue) || !!issue.resolution
}

function selectIssue(entryKey: string, filter: IssueViewFilter = issueViewFilter.value) {
  issueViewFilter.value = filter
  selectedIssueKey.value = entryKey
}

function openTrackedIssue(entry: TrackedIssueView) {
  if (!entry.mappingId || entry.colIndex === null) {
    return
  }

  focusTransformEditor({
    mappingId: entry.mappingId,
    colIndex: entry.colIndex,
    issueId: entry.issue.issueId,
    issueMessage: issueMessage(entry.issue),
  })

  void nextTick(() => {
    focusedCardRefs.get(`${entry.mappingId}:${entry.colIndex}`)?.scrollIntoView({
      behavior: 'smooth',
      block: 'center',
    })
  })
}

function openIssueFromActivity(entry: TrackedIssueView) {
  selectIssue(entry.key, entry.status === 'pending' ? 'pending' : 'all')
}

function restoreIgnoredIssue(entry: TrackedIssueView) {
  if (validationStale.value || entry.status !== 'ignored') {
    return
  }
  setTransformIssueIgnored(entry.key, false)
  selectIssue(entry.key, 'pending')
}

function issueStateTitle(entry: TrackedIssueView): string {
  switch (entry.status) {
    case 'edited':
      return t('transformsPage.tracker.stateTitles.edited')
    case 'ignored':
      return t('transformsPage.tracker.stateTitles.ignored')
    default:
      return t('transformsPage.tracker.stateTitles.pending')
  }
}

function issueStateBody(entry: TrackedIssueView): string {
  switch (entry.status) {
    case 'edited':
      return t('transformsPage.tracker.stateBodies.edited')
    case 'ignored':
      return t('transformsPage.tracker.stateBodies.ignored')
    default:
      return t('transformsPage.tracker.stateBodies.pending')
  }
}

function setFocusedCardRef(key: string, element: unknown) {
  if (!(element instanceof HTMLElement)) {
    focusedCardRefs.delete(key)
    return
  }
  focusedCardRefs.set(key, element)
}

function applySuggestedTransformToMappings(
  mappings: entity.TableMapping[],
  issue: entity.ValidationIssue,
) {
  const entry = findIssueMapping(issue, mappings)
  if (!entry) {
    return {
      mappings,
      focus: null,
    }
  }

  const currentExpression = entry.columnMapping.transformExpression?.trim() || ''
  const suggestedExpression = issue.suggestedTransformExpression?.trim() || ''
  let nextExpression = currentExpression
  if (suggestedExpression) {
    nextExpression = currentExpression
      ? `${currentExpression} | ${suggestedExpression}`
      : suggestedExpression
  }

  const nextRules = mergeRules(entry.columnMapping.transformRules, issue.suggestedTransformRules)
  const nextColumnMappings = [...entry.mapping.columnMappings]
  nextColumnMappings[entry.colIndex] = new entity.ColumnMapping({
    ...entry.columnMapping,
    transformsEnabled: true,
    transformExpression: nextExpression,
    transformRules: nextRules,
  })

  const nextMappings = [...mappings]
  const mappingIndex = nextMappings.findIndex(item => item.id === entry.mapping.id)
  if (mappingIndex === -1) {
    return {
      mappings,
      focus: null,
    }
  }

  nextMappings[mappingIndex] = new entity.TableMapping({
    ...entry.mapping,
    columnMappings: nextColumnMappings,
  })

  return {
    mappings: nextMappings,
    focus: {
      mappingId: entry.mapping.id,
      colIndex: entry.colIndex,
      issueId: issue.issueId,
      issueMessage: issueMessage(issue),
    },
  }
}

async function applySelectedDecisions() {
  if (!canApplySelectedDecisions.value) {
    return
  }

  let nextMappings = tableMappings.value
  let transformFocus: { mappingId: string; colIndex: number; issueId?: string; issueMessage?: string } | null = null
  const suggestedEditedKeys: string[] = []
  const manualEditedKeys: string[] = []
  const ignoredKeys: string[] = []

  for (const issue of dataIssues.value) {
    if (!isSuggestedTransformSelected(issue)) {
      continue
    }
    const result = applySuggestedTransformToMappings(nextMappings, issue)
    nextMappings = result.mappings
    suggestedEditedKeys.push(issueKey(issue))
    if (!transformFocus && result.focus) {
      transformFocus = result.focus
    }
  }

  const resolvedIssues = dataIssues.value.filter(issue => !!issue.resolution)
  if (resolvedIssues.length > 0) {
    const updated = await ApplyValidationResolutions(nextMappings, resolvedIssues)
    if (updated) {
      nextMappings = updated.map(mapping => new entity.TableMapping(mapping))
    }

    for (const issue of resolvedIssues) {
      if (issue.resolution === 'ignore') {
        ignoredKeys.push(issueKey(issue))
      } else {
        manualEditedKeys.push(issueKey(issue))
      }
    }
  }

  if (nextMappings !== tableMappings.value) {
    setMappings(nextMappings)
  }

  if (suggestedEditedKeys.length > 0) {
    markTransformIssuesEdited(suggestedEditedKeys, t('transformsPage.tracker.activity.suggestedApplied'))
  }
  if (manualEditedKeys.length > 0) {
    markTransformIssuesEdited(manualEditedKeys, t('transformsPage.tracker.activity.resolutionApplied'))
  }
  if (ignoredKeys.length > 0) {
    markTransformIssuesIgnored(ignoredKeys, t('transformsPage.tracker.activity.ignoredApplied'))
  }

  for (const issue of resolvedIssues) {
    issue.resolution = ''
    issue.defaultValue = ''
  }
  selectedSuggestedTransformIds.value = []

  if (suggestedEditedKeys.length > 0 || manualEditedKeys.length > 0) {
    markValidationStale()
  }

  if (transformFocus) {
    focusTransformEditor(transformFocus)
  }
}

function confirmAdvanceWithPendingIssues(): boolean {
  if (pendingTrackedIssues.value.length === 0) {
    return true
  }

  issueViewFilter.value = 'pending'
  if (pendingTrackedIssues.value[0]) {
    selectedIssueKey.value = pendingTrackedIssues.value[0].key
  }

  return window.confirm(t('transformsPage.pendingWarningConfirm', {
    count: pendingTrackedIssues.value.length,
  }))
}

function handleBack() {
  if (requiresValidationRerun.value) {
    requestValidationRerunOnReturn()
  }
  emit('back')
}

function handleNext() {
  if (!confirmAdvanceWithPendingIssues()) {
    return
  }

  if (requiresValidationRerun.value) {
    requestValidationRerunOnReturn()
    emit('back')
    return
  }
  emit('next')
}

watch(
  () => focusedMappingKey.value,
  async (key) => {
    if (!key) return
    await nextTick()
    focusedCardRefs.get(key)?.scrollIntoView({
      behavior: 'smooth',
      block: 'center',
    })
  },
  { immediate: true },
)

watch(
  () => visibleTrackedIssues.value.map(entry => entry.key).join('|'),
  () => {
    if (!selectedIssueKey.value && issueViewFilter.value === 'pending' && pendingTrackedIssues.value.length === 0 && trackedIssueViews.value.length > 0) {
      issueViewFilter.value = 'all'
      return
    }
    if (visibleTrackedIssues.value.some(entry => entry.key === selectedIssueKey.value)) {
      return
    }
    selectedIssueKey.value = visibleTrackedIssues.value[0]?.key || ''
  },
  { immediate: true },
)
</script>

<template>
  <div class="transform-rules-page">
    <h2>{{ t('transformsPage.title') }}</h2>
    <p class="subtitle">{{ t('transformsPage.subtitle') }}</p>

    <div v-if="trackerVisible" class="review-workspace">
      <div class="workspace-header">
        <div class="workspace-heading">
          <div class="workspace-kicker">{{ t('transformsPage.tracker.kicker') }}</div>
          <h3>{{ t('transformsPage.tracker.title') }}</h3>
          <p class="workspace-subtitle">{{ t('transformsPage.tracker.subtitle') }}</p>
        </div>
        <div class="workspace-header-actions">
          <div class="workspace-note" :class="{ warning: validationStale }">
            {{ validationStale ? t('transformsPage.tracker.staleSelectionsHint') : t('transformsPage.tracker.note') }}
          </div>
          <button
            class="btn-apply-workspace"
            :disabled="!canApplySelectedDecisions"
            @click="applySelectedDecisions"
          >
            {{ applySelectionsLabel }}
          </button>
        </div>
      </div>

      <div class="workspace-summary">
        <div
          v-for="stat in workspaceStats"
          :key="stat.key"
          class="workspace-stat"
          :class="`tone-${stat.tone}`"
        >
          <div class="workspace-stat-value">{{ stat.value }}</div>
          <div class="workspace-stat-label">{{ stat.label }}</div>
        </div>
      </div>

      <div v-if="recentTrackerChanges.length > 0" class="activity-strip">
        <div class="activity-title">{{ t('transformsPage.tracker.recentTitle') }}</div>
        <div class="activity-list">
          <button
            v-for="change in recentTrackerChanges"
            :key="`${change.issueKey}:${change.changedAt}`"
            class="activity-card"
            @click="openIssueFromActivity(change.issue)"
          >
            <div class="activity-summary">{{ change.summary }}</div>
            <div class="activity-location">{{ trackedIssueLocation(change.issue) }}</div>
          </button>
        </div>
      </div>

      <div class="workspace-grid">
        <div class="issue-list-panel">
          <div class="panel-header">
            <div class="panel-title">{{ t('transformsPage.tracker.issuesTitle') }}</div>
            <div class="filter-pills">
              <button
                v-for="filter in issueFilterOptions"
                :key="filter.value"
                class="filter-pill"
                :class="{ active: issueViewFilter === filter.value }"
                @click="issueViewFilter = filter.value"
              >
                <span>{{ filter.label }}</span>
                <span class="filter-count">{{ formatNumber(filter.count) }}</span>
              </button>
            </div>
          </div>

          <div v-if="visibleTrackedIssues.length === 0" class="panel-empty">
            <div class="panel-empty-title">{{ t('transformsPage.tracker.emptyFilteredTitle') }}</div>
            <div class="panel-empty-body">{{ t('transformsPage.tracker.emptyFilteredBody') }}</div>
          </div>

          <div v-else class="issue-list">
            <button
              v-for="entry in visibleTrackedIssues"
              :key="entry.key"
              class="issue-list-item"
              :class="{ active: selectedTrackedIssue?.key === entry.key }"
              @click="selectIssue(entry.key)"
            >
              <div class="issue-list-top">
                <span class="tracker-status-pill" :class="`status-${entry.status}`">
                  {{ trackerStatusLabel(entry.status) }}
                </span>
                <span v-if="hasQueuedSelection(entry.issue)" class="queued-pill">
                  {{ queuedSelectionLabel(entry.issue) }}
                </span>
              </div>
              <div class="issue-list-title">{{ trackedIssueRowTitle(entry) }}</div>
              <div class="issue-list-location">{{ trackedIssueLocation(entry) }}</div>
              <div class="issue-list-meta">{{ trackedIssueRowMeta(entry) }}</div>
            </button>
          </div>
        </div>

        <div v-if="selectedTrackedIssue" class="issue-detail-panel">
          <div class="panel-header">
            <div>
              <div class="panel-title">{{ t('transformsPage.tracker.detailTitle') }}</div>
              <div class="panel-subtitle">{{ trackedIssueLocation(selectedTrackedIssue) }}</div>
            </div>
            <div class="detail-header-actions">
              <span class="tracker-status-pill" :class="`status-${selectedTrackedIssue.status}`">
                {{ trackerStatusLabel(selectedTrackedIssue.status) }}
              </span>
              <button
                v-if="selectedTrackedIssue.mappingId && selectedTrackedIssue.colIndex !== null"
                class="btn-tracker-action"
                @click="openTrackedIssue(selectedTrackedIssue)"
              >
                {{ t('transformsPage.tracker.openTransform') }}
              </button>
            </div>
          </div>

          <div class="detail-message">
            {{ issueMessage(selectedTrackedIssue.issue) }}
          </div>

          <div class="detail-description-card">
            <div class="detail-description-title">{{ t('transformsPage.tracker.detailTitle') }}</div>
            <div class="detail-description-body">{{ trackedIssueRowMeta(selectedTrackedIssue) }}</div>
          </div>

          <div class="issue-state-card" :class="`status-${selectedTrackedIssue.status}`">
            <div class="issue-state-title">{{ issueStateTitle(selectedTrackedIssue) }}</div>
            <div class="issue-state-body">{{ issueStateBody(selectedTrackedIssue) }}</div>
          </div>

          <div v-if="hasQueuedSelection(selectedTrackedIssue.issue)" class="detail-banner">
            {{ t('transformsPage.tracker.selectionQueued', { selection: queuedSelectionLabel(selectedTrackedIssue.issue) }) }}
          </div>

          <div v-if="selectedTrackedIssue.issue.sampleValues?.length" class="sample-values">
            <span class="sample-label">{{ t('validationPage.sampleValues') }}</span>
            <span
              v-for="sample in selectedTrackedIssue.issue.sampleValues"
              :key="sample"
              class="sample-chip"
            >
              {{ formatSampleValue(sample) }}
            </span>
          </div>

          <div v-if="hasSuggestedTransform(selectedTrackedIssue.issue)" class="suggestion-card">
            <div class="suggestion-title">{{ t('validationPage.suggestedTransformTitle') }}</div>
            <div v-if="selectedTrackedIssue.issue.suggestedTransformExpression" class="suggestion-line">
              <code>{{ selectedTrackedIssue.issue.suggestedTransformExpression }}</code>
            </div>
            <div v-if="selectedTrackedIssue.issue.suggestedTransformRules?.length" class="suggestion-rules">
              <div
                v-for="(rule, ruleIndex) in selectedTrackedIssue.issue.suggestedTransformRules"
                :key="`${selectedTrackedIssue.key}-rule-${ruleIndex}`"
                class="suggestion-line"
              >
                <code>{{ rule.matchType }}</code>
                <span v-if="rule.originValue"> {{ rule.originValue }} </span>
                <span>→ {{ rule.targetValue }}</span>
              </div>
            </div>
            <button
              v-if="canEditIssueDecision(selectedTrackedIssue)"
              class="btn-suggested"
              :class="{ active: isSuggestedTransformSelected(selectedTrackedIssue.issue) }"
              @click="toggleSuggestedTransform(selectedTrackedIssue.issue)"
            >
              {{
                isSuggestedTransformSelected(selectedTrackedIssue.issue)
                  ? t('validationPage.selectedSuggestedTransform')
                  : t('validationPage.applySuggestedTransform')
              }}
            </button>
          </div>

          <div v-if="(selectedTrackedIssue.issue.allowedResolutions || []).length > 0" class="decision-panel">
            <div class="decision-title">{{ t('transformsPage.tracker.decisionsTitle') }}</div>
            <div class="decision-buttons">
              <button
                v-for="resolution in selectedTrackedIssue.issue.allowedResolutions || []"
                :key="resolution"
                :disabled="!canEditIssueDecision(selectedTrackedIssue)"
                @click="setResolution(selectedTrackedIssue.issue, resolution)"
                :class="{ active: selectedTrackedIssue.issue.resolution === resolution && !isSuggestedTransformSelected(selectedTrackedIssue.issue) }"
                class="btn-action"
              >
                {{ resolutionLabel(resolution) }}
              </button>
            </div>
            <div v-if="selectedTrackedIssue.issue.resolution === 'default' && canEditIssueDecision(selectedTrackedIssue)" class="default-input">
              <input
                v-model="selectedTrackedIssue.issue.defaultValue"
                :placeholder="t('validationPage.defaultValuePlaceholder')"
                class="value-input"
              />
            </div>
          </div>

          <div v-if="selectedTrackedIssue.lastChangeSummary" class="detail-meta">
            {{ t('transformsPage.tracker.lastChange', { summary: selectedTrackedIssue.lastChangeSummary }) }}
          </div>

          <div class="detail-actions">
            <button
              v-if="hasQueuedSelection(selectedTrackedIssue.issue) && canEditIssueDecision(selectedTrackedIssue)"
              class="btn-tracker-action secondary"
              @click="clearQueuedSelection(selectedTrackedIssue.issue)"
            >
              {{ t('transformsPage.tracker.clearSelection') }}
            </button>
            <button
              v-else-if="selectedTrackedIssue.status === 'ignored' && !validationStale"
              class="btn-tracker-action secondary"
              @click="restoreIgnoredIssue(selectedTrackedIssue)"
            >
              {{ t('transformsPage.tracker.keepPending') }}
            </button>
          </div>
        </div>
      </div>
    </div>

    <div class="section">
      <h3>{{ t('transformsPage.activeTitle') }}</h3>
      <p class="section-subtitle">{{ t('transformsPage.activeSubtitle') }}</p>

      <div v-if="focusedMappingEntry" class="focus-banner">
        <div class="focus-banner-title">{{ t('transformsPage.focusBannerTitle') }}</div>
        <div class="focus-banner-body">
          {{ transformEditorFocus?.issueMessage || t('transformsPage.focusBannerFallback') }}
        </div>
        <button class="btn-focus-dismiss" @click="clearTransformEditorFocus">
          {{ t('transformsPage.focusBannerDismiss') }}
        </button>
      </div>

      <div v-if="requiresValidationRerun" class="validation-warning">
        {{ t('transformsPage.validationRequiredWarning') }}
      </div>

      <div class="add-column-row">
        <label class="add-column-label">{{ t('transformsPage.addAnyColumn') }}</label>
        <AutocompleteSelect
          :options="extraColumnOptions"
          :model-value="selectedExtraColumn"
          :placeholder="t('transformsPage.addAnyColumnPlaceholder')"
          @update:model-value="enableExtraColumnTransform"
        />
      </div>

      <div v-if="activeMappings.length === 0" class="empty-state">
        {{ t('transformsPage.emptyState') }}
      </div>

      <div
        v-for="mm in activeMappings"
        :key="`${mm.mappingId}-${mm.colIndex}`"
        :ref="(element) => setFocusedCardRef(`${mm.mappingId}:${mm.colIndex}`, element)"
        class="card"
        :class="{ 'card-focused': focusedMappingKey === `${mm.mappingId}:${mm.colIndex}` }"
      >
        <div class="card-header">
          <span>{{ mm.originTable }} → {{ mm.targetTable }}</span>
          <span
            v-if="(trackedIssuesByMappingKey.get(`${mm.mappingId}:${mm.colIndex}`) || []).length > 0"
            class="card-tracker-count"
          >
            {{ t('transformsPage.tracker.columnIssueCount', { count: (trackedIssuesByMappingKey.get(`${mm.mappingId}:${mm.colIndex}`) || []).length }) }}
          </span>
        </div>
        <TransformRuleEditor
          :column-mapping="mm.columnMapping"
          @update:rules="(rules) => updateRules(mm.mappingId, mm.colIndex, rules)"
          @update:expression="(expression) => updateExpression(mm.mappingId, mm.colIndex, expression)"
        />
      </div>
    </div>

    <div class="actions">
      <button @click="handleBack" class="btn-back">{{ t('transformsPage.back') }}</button>
      <button @click="handleNext" class="btn-next">{{ nextActionLabel }}</button>
    </div>
  </div>
</template>

<style scoped>
.transform-rules-page {
  max-width: 1360px;
  margin: 0 auto;
  padding: 24px;
}

.subtitle {
  color: var(--color-text-secondary);
  margin-top: 8px;
  margin-bottom: 24px;
}

.review-workspace,
.card,
.focus-banner,
.add-column-row {
  border-radius: 18px;
  border: 1px solid var(--color-border-subtle);
}

.review-workspace {
  display: grid;
  gap: 18px;
  margin-bottom: 28px;
  padding: 20px;
  background:
    linear-gradient(180deg, rgba(137, 180, 250, 0.08), rgba(137, 180, 250, 0) 180px),
    var(--color-bg-crust);
  box-shadow: 0 18px 40px rgba(0, 0, 0, 0.12);
}

.workspace-header,
.panel-header,
.detail-header-actions,
.detail-actions,
.actions {
  display: flex;
  gap: 12px;
  justify-content: space-between;
  flex-wrap: wrap;
  align-items: flex-start;
}

.workspace-heading h3,
.panel-title,
.suggestion-title,
.decision-title,
.activity-title,
.issue-state-title {
  color: var(--color-text-primary);
  font-weight: 700;
}

.workspace-kicker {
  font-size: 11px;
  letter-spacing: 0.12em;
  text-transform: uppercase;
  color: var(--color-accent-blue);
  margin-bottom: 6px;
}

.workspace-subtitle,
.workspace-note,
.workspace-stat-label,
.activity-location,
.issue-list-location,
.panel-subtitle,
.detail-meta,
.issue-state-body,
.sample-label,
.section-subtitle,
.focus-banner-body,
.add-column-label,
.panel-empty-body {
  color: var(--color-text-secondary);
  font-size: 13px;
  line-height: 1.5;
}

.workspace-header-actions {
  display: grid;
  gap: 10px;
  justify-items: end;
  min-width: min(100%, 320px);
}

.workspace-note {
  max-width: 320px;
  padding: 10px 12px;
  border-radius: 12px;
  background: rgba(137, 180, 250, 0.08);
  border: 1px solid rgba(137, 180, 250, 0.18);
}

.workspace-note.warning,
.validation-warning {
  background: rgba(249, 226, 175, 0.08);
  border: 1px solid rgba(249, 226, 175, 0.24);
  color: var(--color-accent-yellow);
}

.workspace-summary {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(140px, 1fr));
  gap: 12px;
}

.workspace-stat {
  display: grid;
  gap: 4px;
  padding: 14px;
  border-radius: 14px;
  background: var(--color-bg-surface-0);
  border: 1px solid var(--color-border-subtle);
}

.workspace-stat-value {
  color: var(--color-text-primary);
  font-size: 22px;
  font-weight: 700;
}

.workspace-stat.tone-pending {
  border-color: rgba(249, 226, 175, 0.22);
}

.workspace-stat.tone-queued {
  border-color: rgba(137, 180, 250, 0.22);
}

.workspace-stat.tone-edited {
  border-color: rgba(137, 180, 250, 0.28);
}

.workspace-stat.tone-ignored {
  border-color: rgba(166, 227, 161, 0.24);
}

.activity-strip {
  display: grid;
  gap: 10px;
}

.activity-list {
  display: flex;
  gap: 10px;
  overflow-x: auto;
  padding-bottom: 4px;
}

.activity-card {
  min-width: 220px;
  display: grid;
  gap: 6px;
  padding: 12px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 14px;
  background: var(--color-bg-surface-0);
  text-align: left;
  cursor: pointer;
  color: inherit;
}

.activity-summary,
.issue-list-title,
.issue-list-meta,
.detail-message,
.detail-banner,
.suggestion-line {
  color: var(--color-text-primary);
  line-height: 1.5;
}

.workspace-grid {
  display: grid;
  gap: 16px;
  grid-template-columns: minmax(280px, 360px) minmax(0, 1fr);
  align-items: start;
}

.issue-list-panel,
.issue-detail-panel {
  display: grid;
  gap: 14px;
  padding: 16px;
  border-radius: 16px;
  background: rgba(17, 17, 27, 0.28);
  border: 1px solid var(--color-border-subtle);
}

[data-theme="light"] .issue-list-panel,
[data-theme="light"] .issue-detail-panel {
  background: rgba(255, 255, 255, 0.42);
}

.filter-pills,
.decision-buttons,
.sample-values,
.detail-header-actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.filter-pill,
.btn-tracker-action,
.btn-action,
.btn-suggested,
.btn-focus-dismiss,
.btn-apply-workspace {
  border: none;
  border-radius: 999px;
  cursor: pointer;
  padding: 9px 14px;
  font-size: 13px;
}

.filter-pill,
.btn-tracker-action,
.btn-action,
.btn-suggested,
.btn-focus-dismiss {
  background: var(--color-bg-surface-1);
  color: var(--color-text-primary);
}

.filter-pill {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.filter-pill.active,
.btn-action.active,
.btn-suggested.active {
  background: rgba(137, 180, 250, 0.18);
  color: var(--color-accent-blue);
  box-shadow: inset 0 0 0 1px rgba(137, 180, 250, 0.28);
}

.filter-count {
  padding: 2px 7px;
  border-radius: 999px;
  background: rgba(0, 0, 0, 0.12);
  font-size: 11px;
}

.panel-empty {
  display: grid;
  gap: 6px;
  min-height: 220px;
  place-content: center;
  text-align: center;
  padding: 18px;
  border-radius: 14px;
  border: 1px dashed var(--color-border-subtle);
}

.panel-empty-title {
  color: var(--color-text-primary);
  font-weight: 600;
}

.issue-list {
  display: grid;
  gap: 10px;
  max-height: 640px;
  overflow: auto;
  padding-right: 2px;
}

.issue-list-item {
  display: grid;
  gap: 6px;
  padding: 12px 14px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 14px;
  background: var(--color-bg-surface-0);
  text-align: left;
  cursor: pointer;
  color: inherit;
}

.issue-list-title {
  font-weight: 700;
}

.issue-list-meta {
  color: var(--color-text-secondary);
  font-size: 12px;
}

.issue-list-item.active {
  border-color: rgba(137, 180, 250, 0.42);
  box-shadow: 0 0 0 1px rgba(137, 180, 250, 0.26);
  background: rgba(137, 180, 250, 0.08);
}

.issue-list-top {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  align-items: center;
  flex-wrap: wrap;
}

.tracker-status-pill,
.queued-pill,
.sample-chip {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 999px;
  padding: 5px 10px;
  font-size: 12px;
  font-weight: 700;
}

.tracker-status-pill.status-pending {
  color: var(--color-accent-yellow);
  background: rgba(249, 226, 175, 0.16);
}

.tracker-status-pill.status-edited {
  color: var(--color-accent-blue);
  background: rgba(137, 180, 250, 0.16);
}

.tracker-status-pill.status-ignored {
  color: var(--color-accent-green);
  background: rgba(166, 227, 161, 0.16);
}

.queued-pill {
  color: var(--color-accent-blue);
  background: rgba(137, 180, 250, 0.12);
}

.issue-detail-panel {
  min-height: 420px;
}

.detail-message {
  font-size: 18px;
  font-weight: 600;
}

.issue-state-card,
.detail-description-card,
.suggestion-card,
.decision-panel,
.detail-banner,
.default-input {
  display: grid;
  gap: 10px;
  padding: 14px;
  border-radius: 14px;
  background: var(--color-bg-surface-0);
  border: 1px solid var(--color-border-subtle);
}

.detail-description-title {
  color: var(--color-text-primary);
  font-weight: 700;
}

.detail-description-body {
  color: var(--color-text-secondary);
  line-height: 1.5;
}

.issue-state-card.status-pending {
  border-color: rgba(249, 226, 175, 0.24);
}

.issue-state-card.status-edited {
  border-color: rgba(137, 180, 250, 0.24);
}

.issue-state-card.status-ignored {
  border-color: rgba(166, 227, 161, 0.24);
}

.detail-banner {
  background: rgba(137, 180, 250, 0.08);
  border-color: rgba(137, 180, 250, 0.22);
}

.suggestion-rules {
  display: grid;
  gap: 6px;
}

.sample-chip {
  background: var(--color-bg-surface-1);
  color: var(--color-text-primary);
}

.detail-actions {
  margin-top: auto;
}

.btn-apply-workspace {
  background: linear-gradient(135deg, var(--color-accent-blue), var(--color-accent-blue-hover));
  color: var(--color-on-accent);
  font-weight: 700;
}

.btn-tracker-action.secondary,
.btn-action {
  background: transparent;
  border: 1px solid var(--color-border-subtle);
}

.section {
  display: grid;
  gap: 16px;
}

.focus-banner {
  display: grid;
  gap: 8px;
  padding: 14px 16px;
  background: rgba(137, 180, 250, 0.08);
  border-color: rgba(137, 180, 250, 0.28);
}

.focus-banner-title {
  font-size: 13px;
  font-weight: 700;
  color: var(--color-text-primary);
}

.add-column-row {
  display: grid;
  gap: 8px;
  padding: 12px;
  background: var(--color-bg-surface-0);
}

.empty-state {
  padding: 16px;
  border: 1px dashed var(--color-border-subtle);
  border-radius: 12px;
  color: var(--color-text-secondary);
}

.validation-warning {
  padding: 12px 14px;
  border-radius: 12px;
  font-size: 13px;
  line-height: 1.5;
}

.card {
  padding: 16px;
  background: var(--color-bg-crust);
}

.card-focused {
  border-color: rgba(137, 180, 250, 0.55);
  box-shadow: 0 0 0 1px rgba(137, 180, 250, 0.35);
}

.card-header {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  align-items: center;
  margin-bottom: 12px;
  font-weight: 600;
  color: var(--color-text-primary);
}

.card-tracker-count {
  padding: 4px 10px;
  border-radius: 999px;
  background: rgba(137, 180, 250, 0.12);
  color: var(--color-accent-blue);
  font-size: 12px;
  font-weight: 600;
}

.value-input {
  width: 100%;
  padding: 10px 12px;
  border-radius: 10px;
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-input);
  color: var(--color-text-primary);
}

.actions {
  margin-top: 24px;
}

.btn-back,
.btn-next {
  padding: 10px 16px;
  border: none;
  border-radius: 10px;
  cursor: pointer;
  font-size: 14px;
}

.btn-back {
  background: var(--color-bg-surface-1);
  color: var(--color-text-primary);
}

.btn-next {
  background: var(--color-accent-blue);
  color: var(--color-on-accent);
}

@media (max-width: 1080px) {
  .workspace-grid {
    grid-template-columns: 1fr;
  }

  .issue-list {
    max-height: 320px;
  }

  .workspace-header-actions {
    justify-items: start;
    min-width: 0;
  }
}

@media (max-width: 720px) {
  .transform-rules-page {
    padding: 18px;
  }

  .review-workspace {
    padding: 16px;
  }

  .workspace-summary {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
