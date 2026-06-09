<script setup lang="ts">
import PageHeader from '../../shared/ui/PageHeader.vue'
import MetricStrip from '../../shared/ui/MetricStrip.vue'
import { useLocale } from '../../shared/i18n/useLocale'
import { entity } from '../../../wailsjs/go/models'

defineProps<{
  originSchema: entity.SchemaInfo | null
  targetDraft: entity.TargetSchemaDraft | null
  mappings: entity.TableMapping[]
  tableCount: number
  columnCount: number
  mismatchCount: number
}>()

const emit = defineEmits<{
  autoMap: []
  createTargets: []
  createOne: [table: string]
  next: []
  back: []
}>()

const { t, formatNumber } = useLocale()
</script>

<template>
  <section class="module-screen mapping-screen">
    <PageHeader :eyebrow="t('steps.tables')" :title="t('mapping.title')" :description="t('mapping.description')" />
    <MetricStrip :items="[
      { label: t('metrics.tables'), value: formatNumber(tableCount) },
      { label: t('metrics.columns'), value: formatNumber(columnCount) },
      { label: t('metrics.mismatches'), value: formatNumber(mismatchCount), tone: mismatchCount ? 'warn' : '' },
    ]" />

    <div class="split-workspace">
      <article class="console-panel">
        <h2>{{ t('mapping.originInventory') }}</h2>
        <div class="inventory-list">
          <button
            v-for="table in originSchema?.tables || []"
            :key="table.name"
            type="button"
            @click="emit('createOne', table.name)"
          >
            <span>{{ table.name }}</span>
            <small>{{ formatNumber(table.columns?.length || 0) }} {{ t('metrics.columns') }}</small>
          </button>
        </div>
      </article>

      <article class="console-panel">
        <h2>{{ t('mapping.activeMappings') }}</h2>
        <div class="mapping-list">
          <div v-for="mapping in mappings" :key="mapping.id" class="mapping-row">
            <strong>{{ mapping.originTable }}</strong>
            <span>→</span>
            <strong>{{ mapping.targetTable }}</strong>
            <small>{{ formatNumber(mapping.columnMappings?.length || 0) }} {{ t('metrics.columns') }}</small>
          </div>
        </div>
      </article>
    </div>

    <footer class="screen-actions">
      <button type="button" @click="emit('back')">{{ t('actions.back') }}</button>
      <button type="button" @click="emit('autoMap')">{{ t('mapping.autoMap') }}</button>
      <button type="button" @click="emit('createTargets')">{{ t('mapping.createMissing') }}</button>
      <button class="primary-action" type="button" :disabled="mappings.length === 0" @click="emit('next')">{{ t('actions.continue') }}</button>
    </footer>
  </section>
</template>
