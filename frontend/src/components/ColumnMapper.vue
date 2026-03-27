<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import { useLocale } from '../composables/useLocale'
import { entity } from '../../wailsjs/go/models'
import AutocompleteSelect from './AutocompleteSelect.vue'
import type { SelectOption } from './AutocompleteSelect.vue'

const props = defineProps<{
  originColumns: entity.ColumnInfo[]
  targetColumns: Array<entity.ColumnInfo | entity.TargetColumnDraft>
  columnMappings: entity.ColumnMapping[]
  originTable: string
  targetTable: string
}>()

const emit = defineEmits<{
  update: [mappings: entity.ColumnMapping[]]
  autoMap: []
  createTargetColumn: [originColumn: string]
  editTargetTable: []
}>()

const collapsed = ref(false)
const selectedOriginCol = ref('')
const selectedTargetCol = ref('')
const { t, formatNumber } = useLocale()

const mappedOriginCols = computed(() =>
  new Set(props.columnMappings.map(m => m.originColumn))
)

const mappedTargetCols = computed(() =>
  new Set(props.columnMappings.map(m => m.targetColumn))
)

const originOptions = computed<SelectOption[]>(() =>
  props.originColumns
    .filter(c => !mappedOriginCols.value.has(c.name))
    .map(c => ({
      value: c.name,
      label: c.name,
      detail: c.dataType,
    }))
)

const targetOptions = computed<SelectOption[]>(() =>
  props.targetColumns
    .filter(c => !mappedTargetCols.value.has(c.name))
    .map(c => ({
      value: c.name,
      label: c.name,
      detail: c.dataType,
    }))
)

const mismatchCount = computed(() =>
  props.columnMappings.filter(cm => cm.hasMismatch).length
)

// Auto-add when both selections are made
watch([selectedOriginCol, selectedTargetCol], ([origin, target]) => {
  if (!origin || !target) return

  const oc = props.originColumns.find(c => c.name === origin)
  const tc = props.targetColumns.find(c => c.name === target)
  if (!oc || !tc) return

  const newMapping = new entity.ColumnMapping({
    originColumn: oc.name,
    targetColumn: tc.name,
    originType: oc.dataType,
    targetType: tc.dataType,
    hasMismatch: false,
    transformRules: [],
  })

  emit('update', [newMapping, ...props.columnMappings])
  selectedOriginCol.value = ''
  selectedTargetCol.value = ''
}, { flush: 'post' })

function removeColumnMapping(originCol: string) {
  emit('update', props.columnMappings.filter(m => m.originColumn !== originCol))
}

function createTargetColumnFromOrigin() {
  if (!selectedOriginCol.value) return
  emit('createTargetColumn', selectedOriginCol.value)
  selectedOriginCol.value = ''
}
</script>

<template>
  <div class="column-mapper">
    <div class="mapper-header" @click="collapsed = !collapsed">
      <div class="header-left">
        <span class="toggle-arrow">{{ collapsed ? '>' : 'v' }}</span>
        <h4>{{ originTable }} → {{ targetTable }}</h4>
        <span class="summary">
          {{ t('columnMapper.columns', { count: formatNumber(columnMappings.length) }) }}
          <span v-if="mismatchCount > 0" class="mismatch-count">{{ t('columnMapper.mismatches', { count: formatNumber(mismatchCount) }) }}</span>
        </span>
      </div>
      <button @click.stop="emit('autoMap')" class="btn-auto">{{ t('columnMapper.autoMap') }}</button>
    </div>

    <div v-if="!collapsed" class="mapper-body">
      <div class="target-actions">
        <button class="btn-secondary" @click="emit('editTargetTable')">{{ t('columnMapper.editTargetTable') }}</button>
        <button
          class="btn-secondary"
          :disabled="!selectedOriginCol"
          @click="createTargetColumnFromOrigin"
        >
          {{ t('columnMapper.createTargetColumn') }}
        </button>
      </div>

      <div class="add-col-mapping">
        <AutocompleteSelect
          v-model="selectedOriginCol"
          :options="originOptions"
          :placeholder="t('columnMapper.originPlaceholder')"
        />
        <span class="arrow">→</span>
        <AutocompleteSelect
          v-model="selectedTargetCol"
          :options="targetOptions"
          :placeholder="t('columnMapper.targetPlaceholder')"
        />
      </div>

      <div class="col-mapping-list">
        <table v-if="columnMappings.length > 0" class="mapping-table">
          <thead>
            <tr>
              <th>{{ t('columnMapper.headers.origin') }}</th>
              <th></th>
              <th>{{ t('columnMapper.headers.target') }}</th>
              <th>{{ t('columnMapper.headers.status') }}</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="cm in columnMappings" :key="cm.originColumn">
              <td>
                <span class="col-name">{{ cm.originColumn }}</span>
                <span class="col-type">{{ cm.originType }}</span>
              </td>
              <td class="arrow-cell">→</td>
              <td>
                <span class="col-name">{{ cm.targetColumn }}</span>
                <span class="col-type">{{ cm.targetType }}</span>
              </td>
              <td>
                <span v-if="cm.hasMismatch" class="mismatch-badge">{{ t('columnMapper.mismatch') }}</span>
                <span v-if="cm.hasMismatch && (cm.transformRules?.length ?? 0) > 0" class="rules-badge">
                  {{ t('columnMapper.rules', { count: formatNumber(cm.transformRules?.length ?? 0) }) }}
                </span>
              </td>
              <td>
                <button @click="removeColumnMapping(cm.originColumn)" class="btn-remove">×</button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</template>

<style scoped>
.column-mapper {
  background: var(--color-bg-crust);
  border-radius: 8px;
  padding: 16px;
  margin-bottom: 12px;
}

.mapper-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  cursor: pointer;
  user-select: none;
}

.header-left {
  display: flex;
  align-items: center;
  gap: 8px;
}

.toggle-arrow {
  color: var(--color-text-tertiary);
  font-family: monospace;
  font-size: 14px;
  width: 16px;
}

.mapper-header h4 {
  margin: 0;
  color: var(--color-text-primary);
}

.summary {
  color: var(--color-text-secondary);
  font-size: 12px;
}

.mismatch-count {
  color: var(--color-accent-orange);
  font-weight: 600;
}

.btn-auto {
  padding: 6px 16px;
  background: var(--color-accent-blue);
  color: var(--color-on-accent);
  border: none;
  border-radius: 4px;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
}

.btn-secondary {
  padding: 6px 12px;
  background: var(--color-bg-surface-0);
  color: var(--color-text-primary);
  border: none;
  border-radius: 4px;
  font-size: 12px;
  cursor: pointer;
}

.btn-secondary:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.mapper-body {
  margin-top: 12px;
}

.target-actions {
  display: flex;
  gap: 8px;
  margin-bottom: 12px;
}

.add-col-mapping {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}

.arrow {
  color: var(--color-accent-blue);
}

.col-mapping-list {
  max-height: 300px;
  overflow-y: auto;
}

.mapping-table {
  width: 100%;
  border-collapse: collapse;
}

.mapping-table th {
  text-align: left;
  color: var(--color-text-tertiary);
  font-size: 11px;
  font-weight: 500;
  padding: 4px 8px;
  border-bottom: 1px solid var(--color-bg-surface-0);
}

.mapping-table td {
  padding: 6px 8px;
  border-bottom: 1px solid var(--color-bg-surface-0);
}

.arrow-cell {
  color: var(--color-accent-blue);
  text-align: center;
  width: 24px;
}

.col-name {
  color: var(--color-text-primary);
  font-size: 13px;
  font-weight: 500;
}

.col-type {
  color: var(--color-text-tertiary);
  font-size: 11px;
  margin-left: 6px;
}

.mismatch-badge {
  padding: 2px 8px;
  background: var(--color-accent-orange);
  color: var(--color-on-accent);
  border-radius: 10px;
  font-size: 11px;
  font-weight: 600;
}

.rules-badge {
  padding: 2px 8px;
  background: var(--color-accent-green);
  color: var(--color-on-accent);
  border-radius: 10px;
  font-size: 11px;
  margin-left: 4px;
}

.btn-remove {
  width: 24px;
  height: 24px;
  background: transparent;
  color: var(--color-accent-red);
  border: 1px solid var(--color-accent-red);
  border-radius: 4px;
  font-size: 14px;
  cursor: pointer;
}
</style>
