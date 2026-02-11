<script setup lang="ts">
import TableMapper from '../components/TableMapper.vue'
import { useSchema } from '../composables/useSchema'
import { useMapping } from '../composables/useMapping'
import { AutoMapColumns } from '../../wailsjs/go/main/MigratorService'
import { entity } from '../../wailsjs/go/models'

const { originSchema, targetSchema } = useSchema()
const { tableMappings, addTableMapping, removeTableMapping, updateTableMapping } = useMapping()

const emit = defineEmits<{
  next: []
  back: []
}>()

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
</script>

<template>
  <div class="table-mapping-page">
    <h2>Table Mappings</h2>
    <p class="subtitle">Map origin tables to target tables. Multiple origin tables can map to the same target.</p>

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
  color: #cdd6f4;
  margin: 0;
}

.subtitle {
  color: #a6adc8;
  margin: 4px 0 24px 0;
}

.actions {
  display: flex;
  justify-content: space-between;
  margin-top: 24px;
}

.btn-back {
  padding: 12px 32px;
  background: #45475a;
  color: #cdd6f4;
  border: none;
  border-radius: 8px;
  font-size: 16px;
  cursor: pointer;
}

.btn-next {
  padding: 12px 32px;
  background: #89b4fa;
  color: #1e1e2e;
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
