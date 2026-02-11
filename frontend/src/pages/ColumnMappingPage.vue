<script setup lang="ts">
import ColumnMapper from '../components/ColumnMapper.vue'
import { useSchema } from '../composables/useSchema'
import { useMapping } from '../composables/useMapping'
import { AutoMapColumns, DetectTypeMismatches } from '../../wailsjs/go/main/MigratorService'
import { entity } from '../../wailsjs/go/models'

const { originSchema, targetSchema } = useSchema()
const { tableMappings, updateTableMapping } = useMapping()

const emit = defineEmits<{
  next: []
  back: []
}>()

function getOriginColumns(tableName: string) {
  return originSchema.value?.tables?.find(t => t.name === tableName)?.columns || []
}

function getTargetColumns(tableName: string) {
  return targetSchema.value?.tables?.find(t => t.name === tableName)?.columns || []
}

function updateColumns(mappingId: string, columnMappings: entity.ColumnMapping[]) {
  updateTableMapping(mappingId, { columnMappings })
}

async function autoMap(mappingId: string, originTable: string, targetTable: string) {
  try {
    const mapped = await AutoMapColumns(originTable, targetTable)
    if (mapped) {
      const withMismatchInfo = await DetectTypeMismatches(new entity.TableMapping({
        id: mappingId,
        originTable,
        targetTable,
        columnMappings: mapped,
      }))

      const enriched = mapped.map(cm => {
        const mismatch = withMismatchInfo?.find(
          (m: entity.ColumnMapping) => m.originColumn === cm.originColumn
        )
        return mismatch ? new entity.ColumnMapping({ ...cm, hasMismatch: true }) : cm
      })

      updateTableMapping(mappingId, { columnMappings: enriched })
    }
  } catch (e) {
    console.error('Auto-map failed:', e)
  }
}

const hasMismatches = () =>
  tableMappings.value.some(m =>
    m.columnMappings.some(cm => cm.hasMismatch)
  )
</script>

<template>
  <div class="column-mapping-page">
    <h2>Column Mappings</h2>
    <p class="subtitle">Map columns for each table pair. Use Auto-map for matching column names.</p>

    <ColumnMapper
      v-for="m in tableMappings"
      :key="m.id"
      :origin-columns="getOriginColumns(m.originTable)"
      :target-columns="getTargetColumns(m.targetTable)"
      :column-mappings="m.columnMappings"
      :origin-table="m.originTable"
      :target-table="m.targetTable"
      @update="(cols) => updateColumns(m.id, cols)"
      @auto-map="autoMap(m.id, m.originTable, m.targetTable)"
    />

    <div class="actions">
      <button @click="emit('back')" class="btn-back">← Back</button>
      <button @click="emit('next')" class="btn-next">
        {{ hasMismatches() ? 'Next: Transform Rules →' : 'Next: Review & Migrate →' }}
      </button>
    </div>
  </div>
</template>

<style scoped>
.column-mapping-page {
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
</style>
