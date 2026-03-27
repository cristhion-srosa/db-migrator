<script setup lang="ts">
import { computed, ref } from 'vue'
import ColumnMapper from '../components/ColumnMapper.vue'
import TargetTableEditor from '../components/TargetTableEditor.vue'
import { useLocale } from '../composables/useLocale'
import { useSchema } from '../composables/useSchema'
import { useMapping } from '../composables/useMapping'
import { AutoMapColumns, CloneOriginColumnDraft, DetectTypeMismatches } from '../../wailsjs/go/main/MigratorService'
import { entity } from '../../wailsjs/go/models'

const { originSchema, draftTargetSchema, targetColumnTypeOptions, addDraftColumn, replaceDraftTable } = useSchema()
const { tableMappings, updateTableMapping, renameTargetTable, renameTargetColumn } = useMapping()
const { t } = useLocale()

const emit = defineEmits<{
  next: []
  back: []
}>()

function getOriginColumns(tableName: string) {
  return originSchema.value?.tables?.find(t => t.name === tableName)?.columns || []
}

function getTargetColumns(tableName: string) {
  return draftTargetSchema.value?.tables?.find(t => t.name === tableName)?.columns || []
}

function updateColumns(mappingId: string, columnMappings: entity.ColumnMapping[]) {
  updateTableMapping(mappingId, { columnMappings })
}

async function autoMap(mappingId: string, originTable: string, targetTable: string) {
  try {
    const mapped = await AutoMapColumns(
      originTable,
      targetTable,
      draftTargetSchema.value || new entity.TargetSchemaDraft({ tables: [] }),
    )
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

const editingTargetTable = ref('')

const editedTable = computed(() =>
  draftTargetSchema.value?.tables?.find(table => table.name === editingTargetTable.value) || null
)

async function createTargetColumn(originTable: string, targetTable: string, originColumn: string) {
  try {
    const column = await CloneOriginColumnDraft(originTable, originColumn)
    const uniqueName = nextAvailableColumnName(targetTable, column.name)
    addDraftColumn(targetTable, new entity.TargetColumnDraft({
      ...column,
      name: uniqueName,
    }))
  } catch (e) {
    console.error('Create target column failed:', e)
  }
}

function openEditor(targetTable: string) {
  editingTargetTable.value = targetTable
}

function closeEditor() {
  editingTargetTable.value = ''
}

function saveEditedTable(updatedTable: entity.TargetTableDraft) {
  const previous = draftTargetSchema.value?.tables?.find(table => table.name === editingTargetTable.value)
  if (!previous) {
    closeEditor()
    return
  }

  replaceDraftTable(editingTargetTable.value, updatedTable)

  if (editingTargetTable.value !== updatedTable.name) {
    renameTargetTable(editingTargetTable.value, updatedTable.name)
  }

  const renamedColumns = buildColumnRenameMap(previous, updatedTable)
  Object.entries(renamedColumns).forEach(([oldName, newName]) => {
    renameTargetColumn(updatedTable.name, oldName, newName)
  })

  closeEditor()
}

function nextAvailableColumnName(tableName: string, baseName: string): string {
  const existing = new Set(getTargetColumns(tableName).map(column => column.name))
  if (!existing.has(baseName)) return baseName

  let suffix = 1
  while (existing.has(`${baseName}_${suffix}`)) {
    suffix++
  }
  return `${baseName}_${suffix}`
}

function buildColumnRenameMap(previous: entity.TargetTableDraft, next: entity.TargetTableDraft) {
  const renamed: Record<string, string> = {}
  const nextByLiveName = new Map((next.columns || []).filter(column => column.liveName).map(column => [column.liveName, column]))

  ;(previous.columns || []).forEach((column, index) => {
    const nextColumn = column.liveName
      ? nextByLiveName.get(column.liveName)
      : next.columns?.[index]
    if (nextColumn && nextColumn.name !== column.name) {
      renamed[column.name] = nextColumn.name
    }
  })

  return renamed
}

</script>

<template>
  <div class="column-mapping-page">
    <h2>{{ t('columnMappingPage.title') }}</h2>
    <p class="subtitle">{{ t('columnMappingPage.subtitle') }}</p>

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
      @create-target-column="(originColumn) => createTargetColumn(m.originTable, m.targetTable, originColumn)"
      @edit-target-table="openEditor(m.targetTable)"
    />

    <TargetTableEditor
      v-if="editedTable"
      :table="editedTable"
      :all-tables="draftTargetSchema?.tables || []"
      :type-options="targetColumnTypeOptions"
      @close="closeEditor"
      @save="saveEditedTable"
    />

    <div class="actions">
      <button @click="emit('back')" class="btn-back">{{ t('columnMappingPage.back') }}</button>
      <button @click="emit('next')" class="btn-next">{{ t('columnMappingPage.next') }}</button>
    </div>
  </div>
</template>

<style scoped>
.column-mapping-page {
  max-width: 900px;
  margin: 0 auto;
}

h2 {
  color: var(--color-text-primary);
  margin: 0;
}

.subtitle {
  color: var(--color-text-secondary);
  margin: 4px 0 24px 0;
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
</style>
