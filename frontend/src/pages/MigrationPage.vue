<script setup lang="ts">
import { computed, ref, onUnmounted } from 'vue'
import ProgressBar from '../components/ProgressBar.vue'
import LogPanel from '../components/LogPanel.vue'
import { useLocale } from '../composables/useLocale'
import { useMapping } from '../composables/useMapping'
import { useSchema } from '../composables/useSchema'
import { useMigration } from '../composables/useMigration'
import { useConfig } from '../composables/useConfig'
import { useTriggers } from '../composables/useTriggers'
import { BuildMigrationPlan, ExecuteMigration, CancelMigration, PreviewSchemaChanges, ValidateTableMappings } from '../../wailsjs/go/main/MigratorService'
import { entity } from '../../wailsjs/go/models'

const { tableMappings } = useMapping()
const { draftTargetSchema } = useSchema()
const { config } = useConfig()
const { triggerMigrations } = useTriggers()
const { migrationPlan, progress, logs, migrationStatus, addLog, clearLogs, subscribeRuntimeEvents, disposeRuntimeEvents } = useMigration()
const { t, formatNumber } = useLocale()

const emit = defineEmits<{
  back: []
  exit: []
}>()

const validationErrors = ref<string[]>([])
const buildError = ref('')
const schemaPlan = ref<entity.SchemaChangePlan | null>(null)
const schemaApproved = ref(false)

async function buildPlan() {
  buildError.value = ''
  validationErrors.value = []
  schemaPlan.value = null
  schemaApproved.value = false

  try {
    const draft = draftTargetSchema.value || new entity.TargetSchemaDraft({ tables: [] })
    const errors = await ValidateTableMappings(tableMappings.value, draft)
    if (errors && errors.length > 0) {
      validationErrors.value = errors
      return
    }

    schemaPlan.value = await PreviewSchemaChanges(draft)
    schemaApproved.value = (schemaPlan.value.operations?.length || 0) === 0 && !schemaPlan.value.blocked

    const plan = await BuildMigrationPlan(tableMappings.value, draft, triggerMigrations.value)
    migrationPlan.value = plan
  } catch (e: any) {
    buildError.value = e.toString()
  }
}

async function startMigration() {
  if (!migrationPlan.value || !schemaPlan.value) return

  clearLogs()
  migrationStatus.value = 'running'
  subscribeRuntimeEvents({
    log: true,
    progress: true,
    complete: true,
  })

  try {
    await ExecuteMigration(migrationPlan.value, schemaPlan.value, config.value)
    migrationStatus.value = 'completed'
  } catch (e: any) {
    migrationStatus.value = 'error'
    addLog({
      timestamp: new Date().toISOString(),
      level: 'error',
      table: '',
      row: 0,
      message: t('migrationPage.migrationHalted', { error: e.toString() }),
      data: '',
    })
  } finally {
    disposeRuntimeEvents()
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
  if (migrationPlan.value && schemaPlan.value) {
    await startMigration()
  }
}

const canStart = computed(() => {
  if (!migrationPlan.value || !schemaPlan.value) return false
  if (schemaPlan.value.blocked) return false
  return schemaApproved.value
})

// Build plan on mount
buildPlan()

onUnmounted(() => {
  disposeRuntimeEvents()
})
</script>

<template>
  <div class="migration-page">
    <h2>{{ t('migrationPage.title') }}</h2>

    <div v-if="validationErrors.length > 0" class="validation-errors">
      <h4>{{ t('migrationPage.validationErrors') }}</h4>
      <ul>
        <li v-for="err in validationErrors" :key="err">{{ err }}</li>
      </ul>
      <button @click="emit('back')" class="btn-back">{{ t('migrationPage.goBackAndFix') }}</button>
    </div>

    <div v-else-if="buildError" class="build-error">
      <p>{{ t('migrationPage.failedToBuild', { error: buildError }) }}</p>
      <button @click="emit('back')" class="btn-back">{{ t('migrationPage.goBack') }}</button>
    </div>

    <template v-else-if="migrationPlan">
      <div class="plan-summary">
        <h3>{{ t('migrationPage.planTitle') }}</h3>
        <div v-for="step in migrationPlan.steps" :key="step.order" class="plan-step">
          <span class="step-order">#{{ step.order }}</span>
          <span class="step-tables">{{ step.tableMapping.originTable }} → {{ step.tableMapping.targetTable }}</span>
          <span class="step-rows">{{ t('migrationPage.rows', { count: formatNumber(step.originRowCount) }) }}</span>
          <span v-if="step.isLargest" class="largest-badge">{{ t('migrationPage.keepsIds') }}</span>
        </div>
      </div>

      <div v-if="migrationPlan.triggers?.length" class="plan-summary">
        <h3>{{ t('migrationPage.triggerPlanTitle') }}</h3>
        <div
          v-for="trigger in migrationPlan.triggers"
          :key="`${trigger.originTable}-${trigger.name}`"
          class="plan-step"
        >
          <span class="step-order">TRG</span>
          <span class="step-tables">{{ trigger.originTable }} → {{ trigger.targetTable || trigger.originTable }}</span>
          <span class="step-rows">{{ trigger.name }}</span>
        </div>
      </div>

      <div v-if="schemaPlan" class="plan-summary">
        <h3>{{ t('migrationPage.targetSchemaReview') }}</h3>
        <p class="review-copy">
          {{ t('migrationPage.schemaOperations', { count: formatNumber(schemaPlan.operations?.length || 0) }) }}
        </p>

        <div v-if="schemaPlan.warnings?.length" class="schema-warnings">
          <div v-for="warning in schemaPlan.warnings" :key="`${warning.code}-${warning.table}-${warning.column}-${warning.message}`" class="schema-warning" :class="{ blocking: warning.blocking }">
            {{ warning.message }}
          </div>
        </div>

        <div v-if="schemaPlan.operations?.length" class="schema-operations">
          <div v-for="operation in schemaPlan.operations" :key="`${operation.type}-${operation.table}-${operation.column}-${operation.constraintName}`" class="plan-step">
            <span class="step-order">{{ operation.type }}</span>
            <span class="step-tables">{{ operation.details || `${operation.table}${operation.column ? `.${operation.column}` : ''}` }}</span>
          </div>
        </div>

        <details v-if="schemaPlan.forwardSQL?.length" class="sql-preview">
          <summary>{{ t('migrationPage.previewSql') }}</summary>
          <pre>{{ schemaPlan.forwardSQL.join('\n') }}</pre>
        </details>

        <button
          v-if="!schemaApproved && !schemaPlan.blocked"
          class="btn-approve"
          @click="schemaApproved = true"
        >
          {{ t('migrationPage.approveSchemaPlan') }}
        </button>

        <div v-if="schemaApproved && !schemaPlan.blocked" class="schema-approved">
          {{ t('migrationPage.schemaApproved') }}
        </div>
      </div>

      <div class="migration-controls">
        <button
          v-if="migrationStatus === 'idle'"
          @click="startMigration"
          :disabled="!canStart"
          class="btn-start"
        >
          {{ t('migrationPage.startMigration') }}
        </button>
        <button
          v-if="migrationStatus === 'running'"
          @click="cancelMigration"
          class="btn-cancel"
        >
          {{ t('migrationPage.cancel') }}
        </button>
        <div v-if="migrationStatus === 'completed'" class="status-complete">
          {{ t('migrationPage.completed') }}
        </div>
        <div v-if="migrationStatus === 'error'" class="error-actions">
          <p class="status-error">{{ t('migrationPage.halted') }}</p>
          <div class="error-buttons">
            <button @click="retryMigration" class="btn-retry">{{ t('migrationPage.retry') }}</button>
            <button @click="emit('back')" class="btn-go-back">{{ t('migrationPage.goBack') }}</button>
            <button @click="emit('exit')" class="btn-exit">{{ t('migrationPage.exit') }}</button>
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
          {{ t('migrationPage.back') }}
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

.btn-start:disabled {
  opacity: 0.5;
  cursor: not-allowed;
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

.review-copy {
  color: var(--color-text-secondary);
  margin-bottom: 12px;
}

.schema-warnings {
  display: grid;
  gap: 8px;
  margin-bottom: 12px;
}

.schema-warning {
  padding: 10px 12px;
  background: rgba(249, 226, 175, 0.15);
  border-radius: 8px;
  color: var(--color-accent-yellow);
}

.schema-warning.blocking {
  background: rgba(243, 139, 168, 0.12);
  color: var(--color-accent-red);
}

.schema-operations {
  margin-bottom: 12px;
}

.sql-preview {
  margin-top: 12px;
}

.sql-preview summary {
  cursor: pointer;
  color: var(--color-accent-blue);
  margin-bottom: 8px;
}

.sql-preview pre {
  white-space: pre-wrap;
  background: var(--color-bg-mantle);
  border-radius: 8px;
  padding: 12px;
  color: var(--color-text-secondary);
  overflow-x: auto;
}

.btn-approve {
  padding: 10px 14px;
  background: var(--color-accent-yellow);
  color: var(--color-on-accent);
  border: none;
  border-radius: 8px;
  font-weight: 600;
  cursor: pointer;
}

.schema-approved {
  margin-top: 12px;
  color: var(--color-accent-green);
  font-weight: 600;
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
