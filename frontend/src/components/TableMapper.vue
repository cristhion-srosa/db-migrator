<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import { entity } from '../../wailsjs/go/models'
import AutocompleteSelect from './AutocompleteSelect.vue'
import type { SelectOption } from './AutocompleteSelect.vue'

const props = defineProps<{
  originTables: entity.TableInfo[]
  targetTables: entity.TableInfo[]
  mappings: entity.TableMapping[]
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

const originOptions = computed<SelectOption[]>(() =>
  props.originTables
    .filter(t => !mappedOriginTables.value.has(t.name))
    .map(t => ({
      value: t.name,
      label: t.name,
      detail: `${t.rowCount} rows`,
    }))
)

const targetOptions = computed<SelectOption[]>(() =>
  props.targetTables.map(t => ({
    value: t.name,
    label: t.name,
  }))
)

// Auto-add when both selections are made
watch([selectedOrigin, selectedTarget], ([origin, target]) => {
  if (origin && target) {
    emit('add', { originTable: origin, targetTable: target })
    selectedOrigin.value = ''
    selectedTarget.value = ''
  }
}, { flush: 'post' })
</script>

<template>
  <div class="table-mapper">
    <div class="add-mapping">
      <div class="select-group">
        <label>Origin Table</label>
        <AutocompleteSelect
          v-model="selectedOrigin"
          :options="originOptions"
          placeholder="Type to search origin tables..."
        />
      </div>

      <span class="arrow">→</span>

      <div class="select-group">
        <label>Target Table</label>
        <AutocompleteSelect
          v-model="selectedTarget"
          :options="targetOptions"
          placeholder="Type to search target tables..."
        />
      </div>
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

.arrow {
  color: #89b4fa;
  font-size: 20px;
  padding-bottom: 4px;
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
