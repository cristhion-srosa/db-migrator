<script setup lang="ts">
import { ref } from 'vue'
import TableMapper from '../components/TableMapper.vue'
import { useSchema } from '../composables/useSchema'
import { useMapping } from '../composables/useMapping'
import { AutoMapColumns, AutoMapTables } from '../../wailsjs/go/main/MigratorService'
import { entity } from '../../wailsjs/go/models'

const { originSchema, targetSchema } = useSchema()
const { tableMappings, addTableMapping, removeTableMapping, updateTableMapping } = useMapping()

const emit = defineEmits<{
  next: []
  back: []
}>()

const autoMapLoading = ref(false)

let idCounter = 0

async function onAddMapping(data: { originTable: string; targetTable: string }) {
  idCounter++
  const id = `tm_${idCounter}`

  try {
    const autoMapped = await AutoMapColumns(data.originTable, data.targetTable)
    addTableMapping(new entity.TableMapping({
      id,
      originTable: data.originTable,
      targetTable: data.targetTable,
      columnMappings: autoMapped || [],
    }))
  } catch {
    addTableMapping(new entity.TableMapping({
      id,
      originTable: data.originTable,
      targetTable: data.targetTable,
      columnMappings: [],
    }))
  }
}

async function onAutoMapTables() {
  autoMapLoading.value = true
  try {
    const mapped = await AutoMapTables()
    if (mapped && mapped.length > 0) {
      for (const m of mapped) {
        // Skip if origin already mapped
        if (tableMappings.value.some(tm => tm.originTable === m.originTable)) continue
        idCounter++
        addTableMapping(new entity.TableMapping({
          ...m,
          id: `tm_${idCounter}`,
        }))
      }
    }
  } catch (e) {
    console.error('Auto-map tables failed:', e)
  } finally {
    autoMapLoading.value = false
  }
}
</script>

<template>
  <div class="table-mapping-page">
    <h2>Table Mappings</h2>
    <p class="subtitle">Map origin tables to target tables. Multiple origin tables can map to the same target.</p>

    <button @click="onAutoMapTables" :disabled="autoMapLoading" class="btn-automap">
      {{ autoMapLoading ? 'Mapping...' : 'Auto-map Tables' }}
    </button>

    <TableMapper
      :origin-tables="originSchema?.tables || []"
      :target-tables="targetSchema?.tables || []"
      :mappings="tableMappings"
      @add="onAddMapping"
      @remove="removeTableMapping"
    />

    <div class="actions">
      <button @click="emit('back')" class="btn-back">← Back</button>
      <button
        @click="emit('next')"
        :disabled="tableMappings.length === 0"
        class="btn-next"
      >
        Next: Map Columns →
      </button>
    </div>
  </div>
</template>

<style scoped>
.table-mapping-page {
  max-width: 900px;
  margin: 0 auto;
}

h2 {
  color: var(--color-text-primary);
  margin: 0;
}

.subtitle {
  color: var(--color-text-secondary);
  margin: 4px 0 16px 0;
}

.btn-automap {
  padding: 8px 20px;
  background: var(--color-accent-purple);
  color: var(--color-on-accent);
  border: none;
  border-radius: 6px;
  font-size: 14px;
  font-weight: 600;
  cursor: pointer;
  margin-bottom: 16px;
}

.btn-automap:hover:not(:disabled) {
  background: var(--color-accent-purple-light);
}

.btn-automap:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.actions {
  display: flex;
  justify-content: space-between;
  margin-top: 24px;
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

.btn-next {
  padding: 12px 32px;
  background: var(--color-accent-blue);
  color: var(--color-on-accent);
  border: none;
  border-radius: 8px;
  font-size: 16px;
  font-weight: 600;
  cursor: pointer;
}

.btn-next:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}
</style>
