<script setup lang="ts">
import PageHeader from '../../shared/ui/PageHeader.vue'
import MetricStrip from '../../shared/ui/MetricStrip.vue'
import { useLocale } from '../../shared/i18n/useLocale'
import { entity } from '../../../wailsjs/go/models'
import type { RunState } from '../workbench/types'
import type { RuntimeLog, RuntimeProgress } from '../workbench/types'

defineProps<{
  plan: entity.MigrationPlan | null
  schemaPlan: entity.SchemaChangePlan | null
  runState: RunState
  ready: boolean
  logs: RuntimeLog[]
  progress: RuntimeProgress | null
}>()

const emit = defineEmits<{ build: []; run: []; cancel: []; back: [] }>()
const { t, formatNumber } = useLocale()
</script>

<template>
  <section class="module-screen migration-screen">
    <PageHeader :eyebrow="t('steps.migrate')" :title="t('migration.title')" :description="t('migration.description')" />
    <MetricStrip :items="[
      { label: t('metrics.steps'), value: formatNumber(plan?.steps?.length || 0) },
      { label: t('metrics.schemaOps'), value: formatNumber(schemaPlan?.operations?.length || 0) },
      { label: t('metrics.status'), value: t(`runState.${runState}`) },
    ]" />

    <article class="runway">
      <div v-if="progress" class="progress-line">
        {{ progress.phase || progress.table || 'migration' }} · {{ formatNumber(progress.current || 0) }} / {{ formatNumber(progress.total || 0) }}
      </div>
      <div v-for="operation in schemaPlan?.operations || []" :key="`${operation.type}-${operation.table}-${operation.column}`" class="schema-op">
        <span>{{ operation.type }}</span>
        <strong>{{ operation.details || operation.table }}</strong>
      </div>
      <div v-for="step in plan?.steps || []" :key="step.order" class="run-step">
        <span>#{{ step.order }}</span>
        <strong>{{ step.tableMapping.originTable }} → {{ step.tableMapping.targetTable }}</strong>
        <small>{{ formatNumber(step.originRowCount) }} {{ t('metrics.rows') }}</small>
      </div>
      <div v-if="!plan" class="empty-state">{{ t('migration.empty') }}</div>
    </article>

    <article v-if="logs.length" class="console-panel log-console">
      <h2>{{ t('logs.title') }}</h2>
      <div v-for="log in logs" :key="`${log.timestamp}-${log.message}`" class="log-row" :class="log.level">
        <span>{{ log.level }}</span>
        <p>{{ log.message }}</p>
      </div>
    </article>

    <footer class="screen-actions">
      <button type="button" @click="emit('back')">{{ t('actions.back') }}</button>
      <button type="button" @click="emit('build')">{{ t('migration.build') }}</button>
      <button v-if="runState !== 'running'" class="primary-action" type="button" :disabled="!ready" @click="emit('run')">{{ t('migration.run') }}</button>
      <button v-else class="danger-action" type="button" @click="emit('cancel')">{{ t('actions.cancel') }}</button>
    </footer>
  </section>
</template>
