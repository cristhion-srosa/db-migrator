<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import { entity } from '../../wailsjs/go/models'
import AutocompleteSelect from './AutocompleteSelect.vue'
import type { SelectOption } from './AutocompleteSelect.vue'

const props = defineProps<{
  originColumns: entity.ColumnInfo[]
  targetColumns: entity.ColumnInfo[]
  columnMappings: entity.ColumnMapping[]
  originTable: string
  targetTable: string
}>()

const emit = defineEmits<{
  update: [mappings: entity.ColumnMapping[]]
  autoMap: []
}>()

const collapsed = ref(false)
const selectedOriginCol = ref('')
const selectedTargetCol = ref('')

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
</script>

<template>
  <div class="column-mapper">
    <div class="mapper-header" @click="collapsed = !collapsed">
      <div class="header-left">
        <span class="toggle-arrow">{{ collapsed ? '>' : 'v' }}</span>
        <h4>{{ originTable }} → {{ targetTable }}</h4>
        <span class="summary">
          {{ columnMappings.length }} columns
          <span v-if="mismatchCount > 0" class="mismatch-count">{{ mismatchCount }} mismatches</span>
        </span>
      </div>
      <button @click.stop="emit('autoMap')" class="btn-auto">Auto-map</button>
    </div>

    <div v-if="!collapsed" class="mapper-body">
      <div class="add-col-mapping">
        <AutocompleteSelect
          v-model="selectedOriginCol"
          :options="originOptions"
          placeholder="Origin column..."
        />
        <span class="arrow">→</span>
        <AutocompleteSelect
          v-model="selectedTargetCol"
          :options="targetOptions"
          placeholder="Target column..."
        />
      </div>

      <div class="col-mapping-list">
        <table v-if="columnMappings.length > 0" class="mapping-table">
          <thead>
            <tr>
              <th>Origin</th>
              <th></th>
              <th>Target</th>
              <th>Status</th>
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
                <span v-if="cm.hasMismatch" class="mismatch-badge">Mismatch</span>
                <span v-if="cm.hasMismatch && (cm.transformRules?.length ?? 0) > 0" class="rules-badge">
                  {{ cm.transformRules?.length ?? 0 }} rules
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
  background: #1e1e2e;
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
  color: #6c7086;
  font-family: monospace;
  font-size: 14px;
  width: 16px;
}

.mapper-header h4 {
  margin: 0;
  color: #cdd6f4;
}

.summary {
  color: #a6adc8;
  font-size: 12px;
}

.mismatch-count {
  color: #fab387;
  font-weight: 600;
}

.btn-auto {
  padding: 6px 16px;
  background: #89b4fa;
  color: #1e1e2e;
  border: none;
  border-radius: 4px;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
}

.mapper-body {
  margin-top: 12px;
}

.add-col-mapping {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}

.arrow {
  color: #89b4fa;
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
  color: #6c7086;
  font-size: 11px;
  font-weight: 500;
  padding: 4px 8px;
  border-bottom: 1px solid #313244;
}

.mapping-table td {
  padding: 6px 8px;
  border-bottom: 1px solid #313244;
}

.arrow-cell {
  color: #89b4fa;
  text-align: center;
  width: 24px;
}

.col-name {
  color: #cdd6f4;
  font-size: 13px;
  font-weight: 500;
}

.col-type {
  color: #6c7086;
  font-size: 11px;
  margin-left: 6px;
}

.mismatch-badge {
  padding: 2px 8px;
  background: #fab387;
  color: #1e1e2e;
  border-radius: 10px;
  font-size: 11px;
  font-weight: 600;
}

.rules-badge {
  padding: 2px 8px;
  background: #a6e3a1;
  color: #1e1e2e;
  border-radius: 10px;
  font-size: 11px;
  margin-left: 4px;
}

.btn-remove {
  width: 24px;
  height: 24px;
  background: transparent;
  color: #f38ba8;
  border: 1px solid #f38ba8;
  border-radius: 4px;
  font-size: 14px;
  cursor: pointer;
}
</style>
