<script setup lang="ts">
import { ref, computed } from 'vue'
import type { ColumnInfo } from '../composables/useSchema'
import type { ColumnMapping } from '../composables/useMapping'

const props = defineProps<{
  originColumns: ColumnInfo[]
  targetColumns: ColumnInfo[]
  columnMappings: ColumnMapping[]
  originTable: string
  targetTable: string
}>()

const emit = defineEmits<{
  update: [mappings: ColumnMapping[]]
  autoMap: []
}>()

const selectedOriginCol = ref('')
const selectedTargetCol = ref('')

const mappedOriginCols = computed(() =>
  new Set(props.columnMappings.map(m => m.originColumn))
)

const mappedTargetCols = computed(() =>
  new Set(props.columnMappings.map(m => m.targetColumn))
)

const unmappedOriginCols = computed(() =>
  props.originColumns.filter(c => !mappedOriginCols.value.has(c.name))
)

const unmappedTargetCols = computed(() =>
  props.targetColumns.filter(c => !mappedTargetCols.value.has(c.name))
)

function addColumnMapping() {
  if (!selectedOriginCol.value || !selectedTargetCol.value) return

  const oc = props.originColumns.find(c => c.name === selectedOriginCol.value)
  const tc = props.targetColumns.find(c => c.name === selectedTargetCol.value)
  if (!oc || !tc) return

  const newMapping: ColumnMapping = {
    originColumn: oc.name,
    targetColumn: tc.name,
    originType: oc.dataType,
    targetType: tc.dataType,
    hasMismatch: false,
    transformRules: [],
  }

  emit('update', [...props.columnMappings, newMapping])
  selectedOriginCol.value = ''
  selectedTargetCol.value = ''
}

function removeColumnMapping(originCol: string) {
  emit('update', props.columnMappings.filter(m => m.originColumn !== originCol))
}
</script>

<template>
  <div class="column-mapper">
    <div class="mapper-header">
      <h4>{{ originTable }} → {{ targetTable }}</h4>
      <button @click="emit('autoMap')" class="btn-auto">Auto-map</button>
    </div>

    <div class="add-col-mapping">
      <select v-model="selectedOriginCol">
        <option value="">Origin column...</option>
        <option v-for="c in unmappedOriginCols" :key="c.name" :value="c.name">
          {{ c.name }} ({{ c.dataType }})
        </option>
      </select>
      <span class="arrow">→</span>
      <select v-model="selectedTargetCol">
        <option value="">Target column...</option>
        <option v-for="c in unmappedTargetCols" :key="c.name" :value="c.name">
          {{ c.name }} ({{ c.dataType }})
        </option>
      </select>
      <button @click="addColumnMapping" :disabled="!selectedOriginCol || !selectedTargetCol" class="btn-add">
        +
      </button>
    </div>

    <div class="col-mapping-list">
      <div v-for="cm in columnMappings" :key="cm.originColumn" class="col-mapping-item">
        <div class="col-info">
          <span class="col-name">{{ cm.originColumn }}</span>
          <span class="col-type">{{ cm.originType }}</span>
        </div>
        <span class="arrow">→</span>
        <div class="col-info">
          <span class="col-name">{{ cm.targetColumn }}</span>
          <span class="col-type">{{ cm.targetType }}</span>
        </div>
        <span v-if="cm.hasMismatch" class="mismatch-badge">Mismatch</span>
        <span v-if="cm.hasMismatch && cm.transformRules.length > 0" class="rules-badge">
          {{ cm.transformRules.length }} rules
        </span>
        <button @click="removeColumnMapping(cm.originColumn)" class="btn-remove">×</button>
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
  margin-bottom: 12px;
}

.mapper-header h4 {
  margin: 0;
  color: #cdd6f4;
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

.add-col-mapping {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}

.add-col-mapping select {
  flex: 1;
  padding: 6px 10px;
  background: #313244;
  border: 1px solid #45475a;
  border-radius: 4px;
  color: #cdd6f4;
  font-size: 13px;
}

.btn-add {
  width: 32px;
  height: 32px;
  background: #a6e3a1;
  color: #1e1e2e;
  border: none;
  border-radius: 4px;
  font-size: 18px;
  cursor: pointer;
}

.btn-add:disabled {
  opacity: 0.4;
}

.arrow {
  color: #89b4fa;
}

.col-mapping-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  background: #313244;
  border-radius: 4px;
  margin-bottom: 4px;
}

.col-info {
  display: flex;
  flex-direction: column;
  min-width: 120px;
}

.col-name {
  color: #cdd6f4;
  font-size: 13px;
  font-weight: 500;
}

.col-type {
  color: #6c7086;
  font-size: 11px;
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
}

.btn-remove {
  margin-left: auto;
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
