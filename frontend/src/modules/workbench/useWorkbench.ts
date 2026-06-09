import { computed, ref } from 'vue'
import {
  OpenPlanFileDialog,
  ReadTextFile,
  SavePlanFileDialog,
  WriteTextFile,
  AutoCreateMissingSameNameTables,
  AutoMapColumns,
  AutoMapTables,
  ApplyValidationResolutions,
  BuildMigrationPlan,
  CancelMigration,
  CloneOriginTableDraft,
  ConnectOrigin,
  ConnectTarget,
  ExecuteMigration,
  GetOriginSchema,
  GetTargetColumnTypeOptions,
  GetTargetSchema,
  GetTargetSchemaDraft,
  PreviewSchemaChanges,
  ReviewTriggers,
  SuggestTransformRules,
  ValidateData,
  ValidateTableMappings,
} from '../../../wailsjs/go/main/MigratorService'
import { EventsOn } from '../../../wailsjs/runtime/runtime'
import { entity } from '../../../wailsjs/go/models'
import type { ConnectionSlot, Notice, RunState, StepID, RuntimeLog, RuntimeProgress } from './types'
import { buildPlanFile, parsePlanFile } from './planFile'

const steps: StepID[] = ['connect', 'tables', 'columns', 'validation', 'transforms', 'triggers', 'migrate']

const currentStep = ref<StepID>('connect')
const notice = ref<Notice | null>(null)
const origin = ref<ConnectionSlot>(slot('mysql'))
const target = ref<ConnectionSlot>(slot('postgres'))
const draft = ref<entity.TargetSchemaDraft | null>(null)
const typeOptions = ref<entity.ColumnTypeOption[]>([])
const mappings = ref<entity.TableMapping[]>([])
const validationIssues = ref<entity.ValidationIssue[]>([])
const triggers = ref<entity.TriggerMigration[]>([])
const triggerReview = ref<entity.TriggerReviewResult | null>(null)
const migrationPlan = ref<entity.MigrationPlan | null>(null)
const schemaPlan = ref<entity.SchemaChangePlan | null>(null)
const runState = ref<RunState>('idle')
const busy = ref(false)
const logs = ref<RuntimeLog[]>([])
const progress = ref<RuntimeProgress | null>(null)
const validationRun = ref(false)
const transformsReviewed = ref(false)
const config = ref(new entity.MigrationConfig({
  wrapInTransaction: true,
  preserveOriginIDs: false,
  fetchBatchSize: 10000,
  insertBatchSize: 500,
}))

function slot(driver: string): ConnectionSlot {
  return {
    config: new entity.ConnectionConfig({
      driver,
      host: 'localhost',
      port: driver === 'postgres' ? 5432 : 3306,
      user: '',
      password: '',
      database: '',
    }),
    connected: false,
    busy: false,
    error: '',
    schema: null,
  }
}

function readableError(error: unknown): string {
  if (typeof error === 'string') return error
  if (error instanceof Error) return error.message
  return String(error || 'Unknown error')
}

function tableByName(schema: entity.SchemaInfo | null, name: string) {
  return schema?.tables?.find(table => table.name === name) || null
}

function targetTableByName(name: string) {
  return draft.value?.tables?.find(table => table.name === name) || null
}

function setNotice(kind: Notice['kind'], message: string) {
  notice.value = { kind, message }
}

function subscribeRuntimeEvents() {
  const offLog = EventsOn('migration:log', (entry: RuntimeLog) => {
    logs.value = [entry, ...logs.value].slice(0, 500)
  })
  const offProgress = EventsOn('migration:progress', (entry: RuntimeProgress) => {
    progress.value = entry
  })
  const offValidation = EventsOn('validation:progress', (entry: RuntimeProgress) => {
    progress.value = entry
  })
  return () => {
    offLog()
    offProgress()
    offValidation()
  }
}

function useWorkbench() {
  const stepIndex = computed(() => steps.indexOf(currentStep.value))
  const canGoBack = computed(() => stepIndex.value > 0 && runState.value !== 'running')
  const connected = computed(() => origin.value.connected && target.value.connected)
  const tableCount = computed(() => mappings.value.length)
  const columnCount = computed(() => mappings.value.reduce((sum, item) => sum + (item.columnMappings?.length || 0), 0))
  const mismatchCount = computed(() => mappings.value.flatMap(item => item.columnMappings || []).filter(col => col.hasMismatch).length)
  const blockingIssues = computed(() => validationIssues.value.filter(issue => issue.blocking).length)
  const readyForMigration = computed(() => !!migrationPlan.value && !!schemaPlan.value && !schemaPlan.value.blocked)
  const hasColumnMappings = computed(() => mappings.value.length > 0 && mappings.value.every(item => (item.columnMappings || []).length > 0))
  const triggerReviewRequired = computed(() => triggers.value.some(trigger => trigger.keep))
  const stepComplete = computed<Record<StepID, boolean>>(() => ({
    connect: connected.value,
    tables: mappings.value.length > 0,
    columns: hasColumnMappings.value,
    validation: validationRun.value && blockingIssues.value === 0,
    transforms: transformsReviewed.value,
    triggers: !triggerReviewRequired.value || !!triggerReview.value,
    migrate: readyForMigration.value || runState.value === 'done',
  }))
  const maxReachableIndex = computed(() => {
    let reachable = 0
    for (let index = 0; index < steps.length - 1; index++) {
      if (!stepComplete.value[steps[index]]) break
      reachable = index + 1
    }
    return reachable
  })

  function go(step: StepID) {
    const targetIndex = steps.indexOf(step)
    if (targetIndex <= maxReachableIndex.value || targetIndex <= stepIndex.value) {
      currentStep.value = step
    }
  }

  function next() {
    if (!stepComplete.value[currentStep.value]) {
      setNotice('warning', 'Complete the current step before continuing.')
      return
    }
    currentStep.value = steps[Math.min(stepIndex.value + 1, steps.length - 1)]
  }

  function back() {
    currentStep.value = steps[Math.max(stepIndex.value - 1, 0)]
  }

  async function connect(which: 'origin' | 'target') {
    const state = which === 'origin' ? origin.value : target.value
    state.busy = true
    state.error = ''
    try {
      if (which === 'origin') {
        await ConnectOrigin(state.config)
        state.schema = await GetOriginSchema()
        triggers.value = (state.schema.triggers || []).map((trigger, index) => new entity.TriggerMigration({
          id: `${trigger.table}-${trigger.name}-${index}`,
          name: trigger.name,
          originTable: trigger.table,
          timing: trigger.timing,
          events: trigger.events || [],
          level: trigger.level,
          keep: false,
          sourceSQL: trigger.definitionSQL,
          sql: trigger.definitionSQL,
          functionSQL: trigger.functionDefinitionSQL,
          actionOrder: trigger.actionOrder,
        }))
      } else {
        await ConnectTarget(state.config)
        state.schema = await GetTargetSchema()
        draft.value = await GetTargetSchemaDraft()
        typeOptions.value = await GetTargetColumnTypeOptions()
      }
      state.connected = true
      migrationPlan.value = null
      schemaPlan.value = null
    } catch (error) {
      state.connected = false
      state.error = readableError(error)
    } finally {
      state.busy = false
    }
  }

  async function exportPlan() {
    const path = await SavePlanFileDialog('db-migration.dbmplan.json')
    if (!path) return
    const targetPath = path.endsWith('.dbmplan.json') ? path : `${path}.dbmplan.json`
    await WriteTextFile(targetPath, JSON.stringify(buildPlanFile({
      origin: origin.value.config,
      target: target.value.config,
      draftTargetSchema: draft.value,
      tableMappings: mappings.value,
      triggerMigrations: triggers.value,
      config: config.value,
    }), null, 2))
    setNotice('success', 'Plan exported.')
  }

  async function importPlan() {
    const path = await OpenPlanFileDialog()
    if (!path) return
    const imported = parsePlanFile(await ReadTextFile(path))
    origin.value.config = new entity.ConnectionConfig({ ...origin.value.config, ...imported.origin, password: '' })
    target.value.config = new entity.ConnectionConfig({ ...target.value.config, ...imported.target, password: '' })
    draft.value = imported.draftTargetSchema
    mappings.value = imported.tableMappings
    triggers.value = imported.triggerMigrations
    config.value = imported.config
    validationRun.value = false
    transformsReviewed.value = false
    currentStep.value = 'connect'
    setNotice('info', 'Plan imported. Re-enter passwords and reconnect.')
  }

  async function autoMapTables() {
    if (!draft.value) return
    busy.value = true
    try {
      mappings.value = await AutoMapTables(draft.value)
      validationRun.value = false
      transformsReviewed.value = false
      migrationPlan.value = null
      schemaPlan.value = null
      setNotice('success', 'Tables mapped from schema names.')
    } catch (error) {
      setNotice('error', readableError(error))
    } finally {
      busy.value = false
    }
  }

  async function createSameNameTargets() {
    if (!draft.value) return
    busy.value = true
    try {
      const result = await AutoCreateMissingSameNameTables(draft.value, mappings.value)
      draft.value = new entity.TargetSchemaDraft(result.draft)
      mappings.value = [...mappings.value, ...(result.createdMappings || [])]
      validationRun.value = false
      transformsReviewed.value = false
    } finally {
      busy.value = false
    }
  }

  async function createTargetFromOrigin(originTable: string) {
    if (!draft.value) return
    const result = await CloneOriginTableDraft(originTable, draft.value)
    draft.value = new entity.TargetSchemaDraft(result.draft)
    const mapped = await AutoMapColumns(originTable, result.table.name, draft.value)
    mappings.value = [new entity.TableMapping({
      id: `map-${Date.now()}`,
      originTable,
      targetTable: result.table.name,
      columnMappings: mapped || [],
    }), ...mappings.value]
    validationRun.value = false
    transformsReviewed.value = false
  }

  function addManualMapping(originTable: string, targetTable: string) {
    if (!originTable || !targetTable) return
    mappings.value = [new entity.TableMapping({
      id: `map-${Date.now()}`,
      originTable,
      targetTable,
      columnMappings: [],
    }), ...mappings.value]
    validationRun.value = false
    transformsReviewed.value = false
  }

  function removeMapping(id: string) {
    mappings.value = mappings.value.filter(item => item.id !== id)
    validationRun.value = false
    transformsReviewed.value = false
  }

  async function autoMapOne(mapping: entity.TableMapping) {
    if (!draft.value) return
    const mapped = await AutoMapColumns(mapping.originTable, mapping.targetTable, draft.value)
    mappings.value = mappings.value.map(item => item.id === mapping.id
      ? new entity.TableMapping({ ...mapping, columnMappings: mapped || [] })
      : item)
    validationRun.value = false
    transformsReviewed.value = false
  }

  function updateTargetTable(table: entity.TargetTableDraft) {
    if (!draft.value) return
    draft.value = new entity.TargetSchemaDraft({
      ...draft.value,
      tables: (draft.value.tables || []).map(item => item.name === table.name || item.liveName === table.liveName
        ? new entity.TargetTableDraft(table)
        : item),
    })
    validationRun.value = false
  }

  async function validate() {
    if (!draft.value) return
    busy.value = true
    validationIssues.value = []
    progress.value = null
    const unsubscribe = subscribeRuntimeEvents()
    try {
      const result = await ValidateData(mappings.value, draft.value, new entity.ValidationOptions({ disabledSteps: [] }))
      validationIssues.value = result.issues || []
      validationRun.value = true
      setNotice(validationIssues.value.length ? 'warning' : 'success', validationIssues.value.length ? 'Validation found data issues.' : 'Validation passed.')
    } catch (error) {
      setNotice('error', readableError(error))
    } finally {
      unsubscribe()
      busy.value = false
    }
  }

  function updateValidationIssue(issueID: string, patch: Partial<entity.ValidationIssue>) {
    validationIssues.value = validationIssues.value.map(issue => issue.issueId === issueID
      ? new entity.ValidationIssue({ ...issue, ...patch })
      : issue)
  }

  async function applyValidationResolutions() {
    mappings.value = await ApplyValidationResolutions(mappings.value, validationIssues.value)
    validationRun.value = false
    transformsReviewed.value = true
    migrationPlan.value = null
    schemaPlan.value = null
    setNotice('success', 'Validation resolutions applied. Rerun validation before migrating.')
  }

  async function addSuggestedRules(mapping: entity.TableMapping, column: entity.ColumnMapping) {
    const rules = await SuggestTransformRules(column.originType, column.targetType)
    column.transformsEnabled = true
    column.transformRules = rules || []
    mappings.value = mappings.value.map(item => item.id === mapping.id ? new entity.TableMapping(mapping) : item)
    transformsReviewed.value = true
    validationRun.value = false
    migrationPlan.value = null
    schemaPlan.value = null
  }

  function updateColumnTransform(mapping: entity.TableMapping, columnIndex: number, patch: Partial<entity.ColumnMapping>) {
    const nextColumns = [...(mapping.columnMappings || [])]
    nextColumns[columnIndex] = new entity.ColumnMapping({ ...nextColumns[columnIndex], ...patch, transformsEnabled: true })
    mappings.value = mappings.value.map(item => item.id === mapping.id
      ? new entity.TableMapping({ ...mapping, columnMappings: nextColumns })
      : item)
    transformsReviewed.value = true
    validationRun.value = false
    migrationPlan.value = null
    schemaPlan.value = null
  }

  function markTransformsReviewed() {
    transformsReviewed.value = true
  }

  async function reviewTriggers() {
    if (!draft.value) return
    busy.value = true
    try {
      triggerReview.value = await ReviewTriggers(triggers.value, mappings.value, draft.value)
      migrationPlan.value = null
      schemaPlan.value = null
    } catch (error) {
      setNotice('error', readableError(error))
    } finally {
      busy.value = false
    }
  }

  async function buildPlan() {
    if (!draft.value) return
    busy.value = true
    try {
      const errors = await ValidateTableMappings(mappings.value, draft.value)
      if (errors.length) {
        setNotice('error', errors[0])
        return
      }
      schemaPlan.value = await PreviewSchemaChanges(draft.value)
      migrationPlan.value = await BuildMigrationPlan(mappings.value, draft.value, triggers.value)
      setNotice('success', 'Migration plan is ready.')
    } catch (error) {
      setNotice('error', readableError(error))
    } finally {
      busy.value = false
    }
  }

  async function runMigration() {
    if (!migrationPlan.value || !schemaPlan.value) return
    runState.value = 'running'
    logs.value = []
    progress.value = null
    const unsubscribe = subscribeRuntimeEvents()
    try {
      await ExecuteMigration(migrationPlan.value, schemaPlan.value, config.value)
      runState.value = 'done'
    } catch (error) {
      runState.value = 'error'
      setNotice('error', readableError(error))
    } finally {
      unsubscribe()
    }
  }

  function cancelMigration() {
    CancelMigration()
    runState.value = 'error'
  }

  return {
    steps,
    currentStep,
    notice,
    origin,
    target,
    draft,
    typeOptions,
    logs,
    progress,
    mappings,
    validationIssues,
    triggers,
    triggerReview,
    migrationPlan,
    schemaPlan,
    config,
    runState,
    busy,
    validationRun,
    transformsReviewed,
    canGoBack,
    connected,
    tableCount,
    columnCount,
    mismatchCount,
    blockingIssues,
    stepComplete,
    maxReachableIndex,
    readyForMigration,
    go,
    next,
    back,
    connect,
    exportPlan,
    importPlan,
    autoMapTables,
    createSameNameTargets,
    createTargetFromOrigin,
    addManualMapping,
    removeMapping,
    autoMapOne,
    updateTargetTable,
    validate,
    updateValidationIssue,
    applyValidationResolutions,
    addSuggestedRules,
    updateColumnTransform,
    markTransformsReviewed,
    reviewTriggers,
    buildPlan,
    runMigration,
    cancelMigration,
    tableByName,
    targetTableByName,
  }
}

export { useWorkbench }
