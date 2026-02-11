<script setup lang="ts">
import { ref, computed } from 'vue'
import type { TableInfo } from '../composables/useSchema'
import type { TableMapping } from '../composables/useMapping'

const props = defineProps<{
  originTables: TableInfo[]
  targetTables: TableInfo[]
  mappings: TableMapping[]
}>()

const emit = defineEmits<{
  add: [mapping: { originTable: string; targetTable: string }]
  remove: [id: string]
}>()

const selectedOrigin = ref('')
const selectedTarget = ref('')

const mappedOriginTables = computed(() =>
  new Set(props.mappings.map(m => m.originTable))
)

const unmappedOriginTables = computed(() =>
  props.originTables.filter(t => !mappedOriginTables.value.has(t.name))
)

function addMapping() {
  if (selectedOrigin.value && selectedTarget.value) {
    emit('add', {
      originTable: selectedOrigin.value,
      targetTable: selectedTarget.value,
    })
    selectedOrigin.value = ''
    selectedTarget.value = ''
  }
}
</script>

<template>
  <div class="table-mapper">
    <div class="add-mapping">
      <div class="select-group">
        <label>Origin Table</label>
        <select v-model="selectedOrigin">
          <option value="">Select origin table...</option>
          <option v-for="t in unmappedOriginTables" :key="t.name" :value="t.name">
            {{ t.name }} ({{ t.rowCount }} rows)
          </option>
        </select>
      </div>

      <span class="arrow">→</span>

      <div class="select-group">
        <label>Target Table</label>
        <select v-model="selectedTarget">
          <option value="">Select target table...</option>
          <option v-for="t in targetTables" :key="t.name" :value="t.name">
            {{ t.name }}
          </option>
        </select>
      </div>

      <button @click="addMapping" :disabled="!selectedOrigin || !selectedTarget" class="btn-add">
        Add
      </button>
    </div>

    <div v-if="mappings.length > 0" class="mapping-list">
      <h4>Table Mappings</h4>
      <div v-for="m in mappings" :key="m.id" class="mapping-item">
        <span class="origin">{{ m.originTable }}</span>
        <span class="arrow">→</span>
        <span class="target">{{ m.targetTable }}</span>
        <span class="col-count">{{ m.columnMappings.length }} columns mapped</span>
        <button @click="emit('remove', m.id)" class="btn-remove">Remove</button>
      </div>
    </div>

    <div v-else class="empty-state">
      No table mappings yet. Select origin and target tables above.
    </div>
  </div>
</template>

<style scoped>
.table-mapper {
  background: #1e1e2e;
  border-radius: 8px;
  padding: 20px;
}

.add-mapping {
  display: flex;
  align-items: flex-end;
  gap: 12px;
  margin-bottom: 20px;
  flex-wrap: wrap;
}

.select-group {
  flex: 1;
  min-width: 200px;
}

.select-group label {
  display: block;
  font-size: 13px;
  color: #a6adc8;
  margin-bottom: 4px;
}

.select-group select {
  width: 100%;
  padding: 8px 12px;
  background: #313244;
  border: 1px solid #45475a;
  border-radius: 6px;
  color: #cdd6f4;
  font-size: 14px;
}

.arrow {
  color: #89b4fa;
  font-size: 20px;
  padding-bottom: 4px;
}

.btn-add {
  padding: 8px 20px;
  background: #a6e3a1;
  color: #1e1e2e;
  border: none;
  border-radius: 6px;
  font-weight: 600;
  cursor: pointer;
}

.btn-add:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}

.mapping-list h4 {
  color: #cdd6f4;
  margin: 0 0 12px 0;
}

.mapping-item {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 16px;
  background: #313244;
  border-radius: 6px;
  margin-bottom: 8px;
}

.mapping-item .origin,
.mapping-item .target {
  color: #cdd6f4;
  font-weight: 500;
}

.col-count {
  color: #a6adc8;
  font-size: 12px;
  margin-left: auto;
}

.btn-remove {
  padding: 4px 12px;
  background: #f38ba8;
  color: #1e1e2e;
  border: none;
  border-radius: 4px;
  font-size: 12px;
  cursor: pointer;
}

.empty-state {
  color: #6c7086;
  text-align: center;
  padding: 40px;
}
</style>
