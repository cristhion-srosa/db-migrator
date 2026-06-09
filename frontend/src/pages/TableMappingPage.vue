<script setup lang="ts">
import { computed, ref } from 'vue'
import TableMapper from '../components/TableMapper.vue'
import TargetTableEditor from '../components/TargetTableEditor.vue'
import { useLocale } from '../composables/useLocale'
import { useSchema } from '../composables/useSchema'
import { useMapping } from '../composables/useMapping'
import { AutoCreateMissingSameNameTables, AutoMapColumns, AutoMapTables, CloneOriginTableDraft } from '../../wailsjs/go/main/MigratorService'
import { entity } from '../../wailsjs/go/models'

const { originSchema, draftTargetSchema, targetColumnTypeOptions, setDraftTargetSchema, replaceDraftTable, removeDraftTable } = useSchema()
const { tableMappings, addTableMapping, removeTableMapping, renameTargetTable, renameTargetColumn } = useMapping()
const { t } = useLocale()

const emit = defineEmits<{
  next: []
  back: []
}>()

const autoMapLoading = ref(false)
const autoCreateLoading = ref(false)
const editingTargetTable = ref('')

let idCounter = 0

const editedTable = computed(() =>
  draftTargetSchema.value?.tables?.find(table => table.name === editingTargetTable.value) || null
)

async function onAddMapping(data: { originTable: string; targetTable: string }) {
  idCounter++
  const id = `tm_${idCounter}`

  try {
    const autoMapped = await AutoMapColumns(
      data.originTable,
      data.targetTable,
      draftTargetSchema.value || new entity.TargetSchemaDraft({ tables: [] }),
    )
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
    const mapped = await AutoMapTables(draftTargetSchema.value || new entity.TargetSchemaDraft({ tables: [] }))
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

async function onCreateTarget(originTable: string) {
  try {
    const result = await CloneOriginTableDraft(
      originTable,
      draftTargetSchema.value || new entity.TargetSchemaDraft({ tables: [], enums: [] }),
    )
    setDraftTargetSchema(new entity.TargetSchemaDraft(result.draft))
    addTableMapping(new entity.TableMapping({
      id: `tm_${++idCounter}`,
      originTable,
      targetTable: result.table.name,
      columnMappings: await AutoMapColumns(
        originTable,
        result.table.name,
        new entity.TargetSchemaDraft(result.draft),
      ),
    }))
  } catch (e) {
    console.error('Create target table failed:', e)
  }
}

async function onAutoCreateSameNameTables() {
  autoCreateLoading.value = true
  try {
    const result = await AutoCreateMissingSameNameTables(
      draftTargetSchema.value || new entity.TargetSchemaDraft({ tables: [], enums: [] }),
      tableMappings.value || [],
    )
    setDraftTargetSchema(new entity.TargetSchemaDraft(result.draft))
    for (const mapping of result.createdMappings || []) {
      addTableMapping(new entity.TableMapping({
        ...mapping,
      }))
    }
  } catch (e) {
    console.error('Auto-create same-name tables failed:', e)
  } finally {
    autoCreateLoading.value = false
  }
}

function openEditor(targetTableName: string) {
  editingTargetTable.value = targetTableName
}

function closeEditor() {
  editingTargetTable.value = ''
}

function onRemoveMapping(id: string) {
  const mapping = tableMappings.value.find(item => item.id === id)
  if (!mapping) {
    removeTableMapping(id)
    return
  }

  const targetTable = draftTargetSchema.value?.tables?.find(table => table.name === mapping.targetTable) || null
  const stillMapped = tableMappings.value.some(item => item.id !== id && item.targetTable === mapping.targetTable)

  removeTableMapping(id)

  if (!targetTable || stillMapped || targetTable.liveName || !targetTable.originName) {
    return
  }

  removeDraftTable(mapping.targetTable)

  if (editingTargetTable.value === mapping.targetTable) {
    closeEditor()
  }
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
  <div class="table-mapping-page">
    <h2>{{ t('tableMappingPage.title') }}</h2>
    <p class="subtitle">{{ t('tableMappingPage.subtitle') }}</p>

    <div class="bulk-actions">
      <button @click="onAutoMapTables" :disabled="autoMapLoading" class="btn-automap">
        {{ autoMapLoading ? t('tableMappingPage.autoMapLoading') : t('tableMappingPage.autoMap') }}
      </button>
      <button @click="onAutoCreateSameNameTables" :disabled="autoCreateLoading" class="btn-automap btn-secondary">
        {{ autoCreateLoading ? t('tableMappingPage.autoCreateLoading') : t('tableMappingPage.autoCreate') }}
      </button>
    </div>

    <TableMapper
      :origin-tables="originSchema?.tables || []"
      :target-tables="draftTargetSchema?.tables || []"
      :mappings="tableMappings"
      @add="onAddMapping"
      @remove="onRemoveMapping"
      @create-target="onCreateTarget"
      @edit="openEditor"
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
      <button @click="emit('back')" class="btn-back">{{ t('tableMappingPage.back') }}</button>
      <button
        @click="emit('next')"
        :disabled="tableMappings.length === 0"
        class="btn-next"
      >
        {{ t('tableMappingPage.next') }}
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

.bulk-actions {
  display: flex;
  gap: 12px;
  flex-wrap: wrap;
  margin-bottom: 16px;
}

.btn-automap:hover:not(:disabled) {
  background: var(--color-accent-purple-light);
}

.btn-secondary {
  background: var(--color-accent-blue);
}

.btn-secondary:hover:not(:disabled) {
  background: var(--color-accent-blue-hover);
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
