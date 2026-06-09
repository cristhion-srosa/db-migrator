<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import StartPage from './pages/StartPage.vue'
import ConnectionPage from './pages/ConnectionPage.vue'
import TableMappingPage from './pages/TableMappingPage.vue'
import ColumnMappingPage from './pages/ColumnMappingPage.vue'
import TransformRulesPage from './pages/TransformRulesPage.vue'
import ValidationPage from './pages/ValidationPage.vue'
import TriggerReviewPage from './pages/TriggerReviewPage.vue'
import MigrationPage from './pages/MigrationPage.vue'
import SettingsPanel from './components/SettingsPanel.vue'
import { useMigration } from './composables/useMigration'
import { useConfig, defaultMigrationConfig, isDefaultMigrationConfig } from './composables/useConfig'
import {
  isDefaultConnectionConfig,
  useConnection,
} from './composables/useConnection'
import { useLocale } from './composables/useLocale'
import { useSchema } from './composables/useSchema'
import { useMapping } from './composables/useMapping'
import { useValidation } from './composables/useValidation'
import { useTriggers } from './composables/useTriggers'
import { usePlanExchange } from './composables/usePlanExchange'
import {
  DetectTypeMismatches,
  DisconnectAll,
  OpenPlanFileDialog,
  ReadTextFile,
  SavePlanFileDialog,
  WriteTextFile,
} from '../wailsjs/go/main/MigratorService'
import { entity } from '../wailsjs/go/models'
import {
  buildPlanFile,
  defaultPlanFilename,
  parsePlanFile,
  type ParsedMigrationPlanFile,
} from './lib/migrationPlanFile'
import './composables/useTheme'

const currentStep = ref(0)
const showSettings = ref(false)
const importBusy = ref(false)
const exportBusy = ref(false)
const resumeBusy = ref(false)

const { t } = useLocale()
const migration = useMigration()
const { config, setConfig, resetConfig } = useConfig()
const connection = useConnection()
const schema = useSchema()
const mapping = useMapping()
const validation = useValidation()
const triggers = useTriggers()
const {
  reconnectRequired,
  importedStepHint,
  notice,
  markImportedSession,
  completeImportedReconnect,
  clearImportedSession,
  setNotice,
  clearNotice,
} = usePlanExchange()

const stepNames = computed(() => [
  t('app.steps.connect'),
  t('app.steps.tables'),
  t('app.steps.columns'),
  t('app.steps.validation'),
  t('app.steps.transforms'),
  t('app.steps.triggers'),
  t('app.steps.migrate'),
])

const transferDisabled = computed(() =>
  migration.migrationStatus.value === 'running'
  || importBusy.value
  || exportBusy.value
  || resumeBusy.value
)

watch(
  () => connection.originConnected.value && connection.targetConnected.value && reconnectRequired.value,
  async (ready) => {
    if (ready) {
      await resumeImportedPlan()
    }
  },
)

function next() {
  currentStep.value = Math.min(currentStep.value + 1, 7)
}

function back() {
  currentStep.value = Math.max(currentStep.value - 1, 1)
}

async function exit() {
  await resetToBlankSession(false)
}

async function startNewMigration() {
  if (transferDisabled.value) return
  if (hasMeaningfulProgress() && !window.confirm(t('app.confirmDiscardSession'))) {
    return
  }
  await resetToBlankSession(true)
  currentStep.value = 1
}

async function exportPlan() {
  if (transferDisabled.value) return

  exportBusy.value = true
  try {
    const targetPath = await SavePlanFileDialog(defaultPlanFilename(
      connection.originConfig.value,
      connection.targetConfig.value,
    ))
    if (!targetPath) return

    const path = targetPath.endsWith('.dbmplan.json')
      ? targetPath
      : `${targetPath}.dbmplan.json`

    const payload = buildPlanFile({
      origin: connection.originConfig.value,
      target: connection.targetConfig.value,
      draftTargetSchema: schema.draftTargetSchema.value,
      tableMappings: mapping.tableMappings.value,
      triggerMigrations: triggers.triggerMigrations.value,
      config: config.value,
      lastStep: computeExportableStep(),
    })

    await WriteTextFile(path, JSON.stringify(payload, null, 2))
    setNotice('success', t('app.planExported', { path }))
  } catch (error) {
    setNotice('error', t('app.planExportFailed', { error: formatError(error) }))
  } finally {
    exportBusy.value = false
  }
}

async function importPlan() {
  if (transferDisabled.value) return

  importBusy.value = true
  try {
    const path = await OpenPlanFileDialog()
    if (!path) return

    const contents = await ReadTextFile(path)
    const parsed = parsePlanFile(contents)

    if (hasMeaningfulProgress() && !window.confirm(t('app.confirmReplacePlan'))) {
      return
    }

    await replaceSessionWithImportedPlan(parsed)
    setNotice('info', t('app.planImported'))
  } catch (error) {
    setNotice('error', t('app.planImportFailed', { error: formatError(error) }))
  } finally {
    importBusy.value = false
  }
}

async function replaceSessionWithImportedPlan(plan: ParsedMigrationPlanFile) {
  await safeDisconnectAll()
  clearSessionState({
    resetConnections: true,
    resetExecutionConfig: false,
    clearImported: true,
  })

  connection.setOriginConfig(plan.origin)
  connection.setTargetConfig(plan.target)
  setConfig(plan.config)
  schema.setDraftTargetSchema(plan.draftTargetSchema)
  mapping.setMappings(plan.tableMappings)
  triggers.setTriggerMigrations(plan.triggerMigrations)
  currentStep.value = 1

  markImportedSession({
    originSnapshot: plan.origin,
    targetSnapshot: plan.target,
    stepHint: plan.lastStep,
  })
}

async function resetToBlankSession(shouldClearNotice: boolean) {
  await safeDisconnectAll()
  clearSessionState({
    resetConnections: true,
    resetExecutionConfig: true,
    clearImported: true,
  })
  currentStep.value = 0
  if (shouldClearNotice) {
    clearNotice()
  }
}

function clearSessionState(options: {
  resetConnections: boolean
  resetExecutionConfig: boolean
  clearImported: boolean
}) {
  migration.reset()
  mapping.clearMappings()
  schema.reset()
  validation.resetValidation()
  triggers.resetTriggers()

  if (options.resetConnections) {
    connection.resetAll()
  } else {
    connection.resetOrigin()
    connection.resetTarget()
  }

  if (options.resetExecutionConfig) {
    resetConfig()
  } else {
    setConfig(defaultMigrationConfig())
  }

  if (options.clearImported) {
    clearImportedSession()
  }
}

async function resumeImportedPlan() {
  if (resumeBusy.value || !reconnectRequired.value) return

  resumeBusy.value = true
  try {
    const resumableStep = await computeImportedResumeStep(importedStepHint.value)
    currentStep.value = resumableStep
    completeImportedReconnect()

    if (resumableStep < importedStepHint.value) {
      setNotice('warning', t('app.planResumeDowngraded', { step: resumableStep }))
    } else {
      setNotice('success', t('app.planResumeReady', { step: resumableStep }))
    }
  } catch (error) {
    currentStep.value = 1
    setNotice('error', t('app.planResumeFailed', { error: formatError(error) }))
  } finally {
    resumeBusy.value = false
  }
}

async function computeImportedResumeStep(stepHint: number): Promise<number> {
  const cappedHint = Math.max(1, Math.min(stepHint, 6))
  if (cappedHint < 2) return 1
  if (!schema.draftTargetSchema.value) return 1

  if (mapping.tableMappings.value.length === 0) {
    return Math.min(cappedHint, 2)
  }

  const originTables = new Map(
    (schema.originSchema.value?.tables || []).map(table => [table.name, table]),
  )
  const targetTables = new Map(
    (schema.draftTargetSchema.value?.tables || []).map(table => [table.name, table]),
  )

  const tablesBroken = mapping.tableMappings.value.some(tableMapping =>
    !originTables.has(tableMapping.originTable) || !targetTables.has(tableMapping.targetTable),
  )
  if (tablesBroken) {
    return 2
  }

  if (cappedHint < 3) {
    return 2
  }

  const columnsBroken = mapping.tableMappings.value.some(tableMapping => {
    const originColumns = new Set(originTables.get(tableMapping.originTable)?.columns?.map(column => column.name) || [])
    const targetColumns = new Set(targetTables.get(tableMapping.targetTable)?.columns?.map(column => column.name) || [])

    return (tableMapping.columnMappings || []).some(columnMapping =>
      !originColumns.has(columnMapping.originColumn) || !targetColumns.has(columnMapping.targetColumn),
    )
  })
  if (columnsBroken) {
    return 3
  }

  mapping.setMappings(await refreshMappingsFromLiveSchemas())

  if (cappedHint < 4) {
    return 3
  }

  return cappedHint
}

async function refreshMappingsFromLiveSchemas(): Promise<entity.TableMapping[]> {
  const originTables = new Map(
    (schema.originSchema.value?.tables || []).map(table => [table.name, table]),
  )
  const targetTables = new Map(
    (schema.draftTargetSchema.value?.tables || []).map(table => [table.name, table]),
  )

  const refreshed = mapping.tableMappings.value.map(tableMapping => new entity.TableMapping({
    ...tableMapping,
    columnMappings: (tableMapping.columnMappings || []).map(columnMapping => {
      const originColumn = originTables.get(tableMapping.originTable)?.columns?.find(
        column => column.name === columnMapping.originColumn,
      )
      const targetColumn = targetTables.get(tableMapping.targetTable)?.columns?.find(
        column => column.name === columnMapping.targetColumn,
      )

      return new entity.ColumnMapping({
        ...columnMapping,
        originType: originColumn?.dataType || columnMapping.originType,
        targetType: targetColumn?.dataType || columnMapping.targetType,
      })
    }),
  }))

  const mismatches = await Promise.all(
    refreshed.map(tableMapping => DetectTypeMismatches(tableMapping)),
  )

  return refreshed.map((tableMapping, index) => {
    const mismatchKeys = new Set(
      (mismatches[index] || []).map(column => `${column.originColumn}->${column.targetColumn}`),
    )

    return new entity.TableMapping({
      ...tableMapping,
      columnMappings: (tableMapping.columnMappings || []).map(columnMapping => new entity.ColumnMapping({
        ...columnMapping,
        hasMismatch: mismatchKeys.has(`${columnMapping.originColumn}->${columnMapping.targetColumn}`),
      })),
    })
  })
}

function computeExportableStep(): number {
  let step = 1

  if (connection.originConnected.value && connection.targetConnected.value && schema.draftTargetSchema.value) {
    step = 2
  }
  if (step >= 2 && mapping.tableMappings.value.length > 0) {
    step = 3
  }
  if (step >= 3 && currentStep.value >= 4) {
    step = 4
  }
  if (step >= 4 && currentStep.value >= 5) {
    step = 5
  }
  if (step >= 5 && currentStep.value >= 6) {
    step = 6
  }

  return Math.min(step, 6)
}

function hasMeaningfulProgress(): boolean {
  return currentStep.value > 1
    || !isDefaultConnectionConfig(connection.originConfig.value)
    || !isDefaultConnectionConfig(connection.targetConfig.value)
    || connection.originConnected.value
    || connection.targetConnected.value
    || !!schema.draftTargetSchema.value
    || mapping.tableMappings.value.length > 0
    || triggers.triggerMigrations.value.length > 0
    || !isDefaultMigrationConfig(config.value)
    || migration.migrationStatus.value !== 'idle'
}

async function safeDisconnectAll() {
  try {
    await DisconnectAll()
  } catch {
    // Frontend state reset is the important fallback if the backend session is already gone.
  }
}

function closeNotice() {
  clearNotice()
}

function formatError(error: unknown): string {
  if (typeof error === 'string' && error.trim()) return error
  if (error instanceof Error && error.message.trim()) return error.message
  return String(error || 'Unknown error')
}
</script>

<template>
  <div class="app">
    <nav class="step-nav">
      <div v-if="currentStep > 0" class="step-track">
        <div
          v-for="(name, i) in stepNames"
          :key="i"
          class="step-indicator"
          :class="{
            active: currentStep === i + 1,
            completed: currentStep > i + 1,
          }"
        >
          <span class="step-number">{{ i + 1 }}</span>
          <span class="step-name">{{ name }}</span>
        </div>
      </div>
      <div v-else class="step-track step-track-idle">
        <span class="step-track-label">{{ t('startPage.navLabel') }}</span>
      </div>

      <div class="nav-actions">
        <span class="nav-actions-hint">{{ t('app.planSnapshotHint') }}</span>
        <button
          class="btn-nav"
          :disabled="transferDisabled"
          @click="importPlan"
        >
          {{ t('app.openPlan') }}
        </button>
        <button
          class="btn-nav"
          :disabled="transferDisabled"
          @click="exportPlan"
        >
          {{ t('app.exportPlan') }}
        </button>
        <button class="btn-settings" @click="showSettings = true" :title="t('app.settingsButtonTitle')">
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="12" cy="12" r="3"/>
            <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.68a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/>
          </svg>
        </button>
      </div>
    </nav>

    <div v-if="notice" class="plan-notice" :class="notice.kind">
      <span>{{ notice.message }}</span>
      <button class="btn-notice-close" @click="closeNotice">×</button>
    </div>

    <SettingsPanel v-if="showSettings" @close="showSettings = false" />

    <main class="content">
      <StartPage
        v-if="currentStep === 0"
        @start="startNewMigration"
        @import="importPlan"
      />
      <ConnectionPage
        v-else-if="currentStep === 1"
        @next="next"
      />
      <TableMappingPage v-else-if="currentStep === 2" @next="next" @back="back" />
      <ColumnMappingPage v-else-if="currentStep === 3" @next="next" @back="back" />
      <ValidationPage v-else-if="currentStep === 4" @next="next" @back="back" />
      <TransformRulesPage v-else-if="currentStep === 5" @next="next" @back="back" />
      <TriggerReviewPage v-else-if="currentStep === 6" @next="next" @back="back" />
      <MigrationPage v-else-if="currentStep === 7" @back="back" @exit="exit" />
    </main>
  </div>
</template>

<style>
:root {
  --color-bg-base: #181825;
  --color-bg-mantle: #11111b;
  --color-bg-crust: #1e1e2e;
  --color-bg-surface-0: #313244;
  --color-bg-surface-1: #45475a;
  --color-bg-surface-2: #585b70;
  --color-text-primary: #cdd6f4;
  --color-text-secondary: #a6adc8;
  --color-text-tertiary: #6c7086;
  --color-text-overlay: #bac2de;
  --color-accent-blue: #89b4fa;
  --color-accent-blue-hover: #74c7ec;
  --color-accent-green: #a6e3a1;
  --color-accent-teal: #94e2d5;
  --color-accent-red: #f38ba8;
  --color-accent-orange: #fab387;
  --color-accent-yellow: #f9e2af;
  --color-accent-purple: #cba6f7;
  --color-accent-purple-light: #b4befe;
  --color-accent-pink: #f5c2e7;
  --color-on-accent: #1e1e2e;
  --color-bg-input: #585b70;
  --color-border-subtle: #45475a;
}

[data-theme="light"] {
  --color-bg-base: #eff1f5;
  --color-bg-mantle: #e6e9ef;
  --color-bg-crust: #dce0e8;
  --color-bg-surface-0: #ccd0da;
  --color-bg-surface-1: #bcc0cc;
  --color-bg-surface-2: #acb0be;
  --color-text-primary: #4c4f69;
  --color-text-secondary: #5c5f77;
  --color-text-tertiary: #6c6f85;
  --color-text-overlay: #7c7f93;
  --color-accent-blue: #1e66f5;
  --color-accent-blue-hover: #04a5e5;
  --color-accent-green: #40a02b;
  --color-accent-teal: #209fb5;
  --color-accent-red: #d20f39;
  --color-accent-orange: #fe640b;
  --color-accent-yellow: #df8e1d;
  --color-accent-purple: #8839ef;
  --color-accent-purple-light: #7287fd;
  --color-accent-pink: #ea76cb;
  --color-on-accent: #eff1f5;
  --color-bg-input: #eff1f5;
  --color-border-subtle: #9ca0b0;
}

* {
  margin: 0;
  padding: 0;
  box-sizing: border-box;
}

body {
  background: var(--color-bg-base);
  color: var(--color-text-primary);
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif;
}

.app {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
}

.step-nav {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 20px;
  padding: 16px 24px;
  background: var(--color-bg-mantle);
  border-bottom: 1px solid var(--color-bg-surface-0);
}

.step-track {
  display: flex;
  justify-content: center;
  align-items: center;
  gap: 4px;
  flex-wrap: wrap;
}

.step-track-idle {
  justify-content: flex-start;
}

.step-track-label {
  color: var(--color-text-secondary);
  font-size: 14px;
  font-weight: 600;
}

.nav-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  justify-content: flex-end;
}

.nav-actions-hint {
  color: var(--color-text-tertiary);
  font-size: 12px;
}

.btn-nav,
.btn-settings {
  background: none;
  border: 1px solid var(--color-bg-surface-0);
  color: var(--color-text-tertiary);
  cursor: pointer;
  padding: 8px 12px;
  border-radius: 8px;
  display: flex;
  align-items: center;
  justify-content: center;
  transition: all 0.2s;
}

.btn-nav:hover:not(:disabled),
.btn-settings:hover {
  color: var(--color-accent-blue);
  border-color: var(--color-accent-blue);
}

.btn-nav:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.step-indicator {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 16px;
  border-radius: 20px;
  color: var(--color-text-tertiary);
  font-size: 14px;
  transition: all 0.2s;
}

.step-indicator.active {
  background: var(--color-bg-surface-0);
  color: var(--color-accent-blue);
}

.step-indicator.completed {
  color: var(--color-accent-green);
}

.step-number {
  width: 24px;
  height: 24px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 50%;
  font-size: 12px;
  font-weight: 700;
  background: var(--color-bg-surface-0);
}

.step-indicator.active .step-number {
  background: var(--color-accent-blue);
  color: var(--color-on-accent);
}

.step-indicator.completed .step-number {
  background: var(--color-accent-green);
  color: var(--color-on-accent);
}

.step-name {
  font-weight: 500;
}

.plan-notice {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin: 16px 24px 0;
  padding: 12px 14px;
  border-radius: 10px;
  border: 1px solid transparent;
  font-size: 14px;
}

.plan-notice.info {
  background: rgba(137, 180, 250, 0.12);
  border-color: rgba(137, 180, 250, 0.28);
  color: var(--color-accent-blue);
}

.plan-notice.success {
  background: rgba(166, 227, 161, 0.12);
  border-color: rgba(166, 227, 161, 0.28);
  color: var(--color-accent-green);
}

.plan-notice.warning {
  background: rgba(249, 226, 175, 0.12);
  border-color: rgba(249, 226, 175, 0.28);
  color: var(--color-accent-yellow);
}

.plan-notice.error {
  background: rgba(243, 139, 168, 0.12);
  border-color: rgba(243, 139, 168, 0.28);
  color: var(--color-accent-red);
}

.btn-notice-close {
  background: none;
  border: none;
  color: inherit;
  cursor: pointer;
  font-size: 18px;
  line-height: 1;
}

.content {
  flex: 1;
  padding: 32px 24px;
}
</style>
