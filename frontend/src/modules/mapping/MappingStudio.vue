<script setup lang="ts">
import { computed, ref } from 'vue'
import PageHeader from '../../shared/ui/PageHeader.vue'
import MetricStrip from '../../shared/ui/MetricStrip.vue'
import { useLocale } from '../../shared/i18n/useLocale'
import { entity } from '../../../wailsjs/go/models'

const props = defineProps<{
  originSchema: entity.SchemaInfo | null
  targetDraft: entity.TargetSchemaDraft | null
  mappings: entity.TableMapping[]
  typeOptions: entity.ColumnTypeOption[]
  tableCount: number
  columnCount: number
  mismatchCount: number
}>()

const emit = defineEmits<{
  autoMap: []
  createTargets: []
  createOne: [table: string]
  addManual: [originTable: string, targetTable: string]
  removeMapping: [id: string]
  autoMapOne: [mapping: entity.TableMapping]
  updateTargetTable: [table: entity.TargetTableDraft]
  next: []
  back: []
}>()

const { t, formatNumber } = useLocale()
const selectedOrigin = ref('')
const selectedTarget = ref('')
const editingTableName = ref('')

const editingTable = computed(() =>
  props.targetDraft?.tables?.find(table => table.name === editingTableName.value) || null
)

function tableOptions(schema: entity.SchemaInfo | null) {
  return schema?.tables || []
}

function addManualMapping() {
  emit('addManual', selectedOrigin.value, selectedTarget.value)
  selectedOrigin.value = ''
  selectedTarget.value = ''
}

function updateTableName(table: entity.TargetTableDraft, name: string) {
  emit('updateTargetTable', new entity.TargetTableDraft({ ...table, name }))
  editingTableName.value = name
}

function updateColumn(table: entity.TargetTableDraft, index: number, patch: Partial<entity.TargetColumnDraft>) {
  const columns = [...(table.columns || [])]
  columns[index] = new entity.TargetColumnDraft({ ...columns[index], ...patch })
  emit('updateTargetTable', new entity.TargetTableDraft({ ...table, columns }))
}
</script>

<template>
  <section class="module-screen mapping-screen">
    <PageHeader :eyebrow="t('steps.tables')" :title="t('mapping.title')" :description="t('mapping.description')" />
    <MetricStrip :items="[
      { label: t('metrics.tables'), value: formatNumber(tableCount) },
      { label: t('metrics.columns'), value: formatNumber(columnCount) },
      { label: t('metrics.mismatches'), value: formatNumber(mismatchCount), tone: mismatchCount ? 'warn' : '' },
    ]" />

    <article class="console-panel manual-map">
      <h2>{{ t('mapping.manual') }}</h2>
      <select v-model="selectedOrigin">
        <option value="">{{ t('mapping.chooseOrigin') }}</option>
        <option v-for="table in tableOptions(originSchema)" :key="table.name" :value="table.name">{{ table.name }}</option>
      </select>
      <select v-model="selectedTarget">
        <option value="">{{ t('mapping.chooseTarget') }}</option>
        <option v-for="table in targetDraft?.tables || []" :key="table.name" :value="table.name">{{ table.name }}</option>
      </select>
      <button type="button" @click="addManualMapping">{{ t('mapping.addRoute') }}</button>
    </article>

    <div class="split-workspace">
      <article class="console-panel">
        <h2>{{ t('mapping.originInventory') }}</h2>
        <div class="inventory-list">
          <button v-for="table in originSchema?.tables || []" :key="table.name" type="button" @click="emit('createOne', table.name)">
            <span>{{ table.name }}</span>
            <small>{{ formatNumber(table.columns?.length || 0) }} {{ t('metrics.columns') }}</small>
          </button>
        </div>
      </article>

      <article class="console-panel">
        <h2>{{ t('mapping.activeMappings') }}</h2>
        <div class="mapping-list">
          <div v-for="mapping in mappings" :key="mapping.id" class="mapping-row mapping-row-edit">
            <strong>{{ mapping.originTable }}</strong>
            <span>→</span>
            <button type="button" @click="editingTableName = mapping.targetTable">{{ mapping.targetTable }}</button>
            <small>{{ formatNumber(mapping.columnMappings?.length || 0) }} {{ t('metrics.columns') }}</small>
            <button type="button" @click="emit('autoMapOne', mapping)">{{ t('mapping.autoColumns') }}</button>
            <button type="button" @click="emit('removeMapping', mapping.id)">{{ t('actions.remove') }}</button>
          </div>
        </div>
      </article>
    </div>

    <article v-if="editingTable" class="console-panel target-editor">
      <h2>{{ t('mapping.targetEditor') }}</h2>
      <label>
        {{ t('mapping.tableName') }}
        <input :value="editingTable.name" @input="updateTableName(editingTable, ($event.target as HTMLInputElement).value)" />
      </label>
      <div class="target-column-grid">
        <div v-for="(column, index) in editingTable.columns || []" :key="`${column.liveName || column.name}-${index}`" class="target-column-row">
          <input :value="column.name" @input="updateColumn(editingTable, index, { name: ($event.target as HTMLInputElement).value })" />
          <select :value="column.dataType" @change="updateColumn(editingTable, index, { dataType: ($event.target as HTMLSelectElement).value })">
            <option :value="column.dataType">{{ column.dataType }}</option>
            <option v-for="option in typeOptions" :key="option.value" :value="option.value">{{ option.label || option.value }}</option>
          </select>
          <label class="inline-check">
            <input :checked="column.isNullable" type="checkbox" @change="updateColumn(editingTable, index, { isNullable: ($event.target as HTMLInputElement).checked })" />
            {{ t('mapping.nullable') }}
          </label>
          <input :placeholder="t('mapping.defaultValue')" :value="column.defaultValue || ''" @input="updateColumn(editingTable, index, { defaultValue: ($event.target as HTMLInputElement).value })" />
          <select :value="column.generationStrategy || ''" @change="updateColumn(editingTable, index, { generationStrategy: ($event.target as HTMLSelectElement).value })">
            <option value="">{{ t('mapping.noGeneration') }}</option>
            <option value="uuidv7">UUID v7</option>
            <option value="uuidv4">UUID v4</option>
            <option value="database_default">{{ t('mapping.databaseDefault') }}</option>
          </select>
        </div>
      </div>
    </article>

    <footer class="screen-actions">
      <button type="button" @click="emit('back')">{{ t('actions.back') }}</button>
      <button type="button" @click="emit('autoMap')">{{ t('mapping.autoMap') }}</button>
      <button type="button" @click="emit('createTargets')">{{ t('mapping.createMissing') }}</button>
      <button class="primary-action" type="button" :disabled="mappings.length === 0" @click="emit('next')">{{ t('actions.continue') }}</button>
    </footer>
  </section>
</template>
