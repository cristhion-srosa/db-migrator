<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useLocale } from '../composables/useLocale'
import { entity } from '../../wailsjs/go/models'
import AutocompleteSelect from './AutocompleteSelect.vue'
import type { SelectOption } from './AutocompleteSelect.vue'

const props = defineProps<{
  table: entity.TargetTableDraft
  allTables: entity.TargetTableDraft[]
  typeOptions: entity.ColumnTypeOption[]
}>()

const emit = defineEmits<{
  close: []
  save: [table: entity.TargetTableDraft]
}>()

const { t } = useLocale()
const form = ref(cloneTable(props.table))
const allTables = computed(() => props.allTables || [])

watch(() => props.table, (value) => {
  form.value = cloneTable(value)
}, { deep: true })

const availableColumns = computed(() => (form.value.columns || []).map(column => column.name))
const generationOptions = computed(() => [
  { value: 'uuidv7', label: t('targetTableEditor.generationOptions.uuidv7') },
  { value: 'uuidv4', label: t('targetTableEditor.generationOptions.uuidv4') },
  { value: 'database_default', label: t('targetTableEditor.generationOptions.databaseDefault') },
])

const baseTypeOptions = computed<SelectOption[]>(() =>
  (props.typeOptions || []).map(option => ({
    value: option.value,
    label: option.label,
    detail: option.detail,
  }))
)

function updateColumn(index: number, patch: Partial<entity.TargetColumnDraft>) {
  const columns = [...(form.value.columns || [])]
  const nextColumn = new entity.TargetColumnDraft({
    ...columns[index],
    ...patch,
  })
  nextColumn.generationStrategy = normalizedGenerationStrategy(nextColumn, form.value.primaryKey || [])
  columns[index] = nextColumn
  form.value = new entity.TargetTableDraft({
    ...form.value,
    columns,
  })
}

function togglePrimaryKey(columnName: string, checked: boolean) {
  const primaryKey = new Set(form.value.primaryKey || [])
  if (checked) {
    primaryKey.add(columnName)
  } else {
    primaryKey.delete(columnName)
  }
  const nextPrimaryKey = Array.from(primaryKey)
  const columns = (form.value.columns || []).map(column => new entity.TargetColumnDraft({
    ...column,
    isPrimaryKey: nextPrimaryKey.includes(column.name),
    generationStrategy: normalizedGenerationStrategy(column, nextPrimaryKey),
  }))
  form.value = new entity.TargetTableDraft({
    ...form.value,
    primaryKey: nextPrimaryKey,
    columns,
  })
}

function addUniqueConstraint() {
  const constraints = [...(form.value.uniqueConstraints || [])]
  constraints.push(new entity.TargetUniqueConstraintDraft({
    name: `${form.value.name || 'table'}_unique_${constraints.length + 1}`,
    liveName: '',
    columns: [],
  }))
  form.value = new entity.TargetTableDraft({
    ...form.value,
    uniqueConstraints: constraints,
  })
}

function updateUniqueConstraint(index: number, csvColumns: string) {
  const uniqueConstraints = [...(form.value.uniqueConstraints || [])]
  uniqueConstraints[index] = new entity.TargetUniqueConstraintDraft({
    ...uniqueConstraints[index],
    columns: parseCsv(csvColumns),
  })
  form.value = new entity.TargetTableDraft({
    ...form.value,
    uniqueConstraints,
  })
}

function addForeignKey() {
  const foreignKeys = [...(form.value.foreignKeys || [])]
  const referencedTable = props.allTables.find(table => table.name !== form.value.name)?.name || props.allTables[0]?.name || ''
  const referencedPK = referencedPrimaryKey(referencedTable)
  const localColumns = availableColumns.value.length > 0 ? [availableColumns.value[0]] : []
  foreignKeys.push(new entity.TargetFKDraft({
    name: `${form.value.name || 'table'}_fk_${foreignKeys.length + 1}`,
    liveName: '',
    columns: localColumns,
    columnName: localColumns[0] || '',
    referencedTable,
    referencedColumns: referencedPK,
    referencedColumn: referencedPK[0] || '',
  }))
  form.value = new entity.TargetTableDraft({
    ...form.value,
    foreignKeys,
  })
}

function updateForeignKey(index: number, patch: Partial<entity.TargetFKDraft>) {
  const foreignKeys = [...(form.value.foreignKeys || [])]
  const next = new entity.TargetFKDraft({
    ...foreignKeys[index],
    ...patch,
  })

  if (patch.referencedTable) {
    const referencedPK = referencedPrimaryKey(patch.referencedTable)
    next.referencedColumns = referencedPK
    next.referencedColumn = referencedPK[0] || ''
  }
  if (patch.columns) {
    next.columnName = patch.columns[0] || ''
  }
  if (patch.referencedColumns) {
    next.referencedColumn = patch.referencedColumns[0] || ''
  }

  foreignKeys[index] = next
  form.value = new entity.TargetTableDraft({
    ...form.value,
    foreignKeys,
  })
}

function removeForeignKey(index: number) {
  const foreignKeys = [...(form.value.foreignKeys || [])]
  foreignKeys.splice(index, 1)
  form.value = new entity.TargetTableDraft({
    ...form.value,
    foreignKeys,
  })
}

function addPseudoForeignKey() {
  const pseudoForeignKeys = [...(form.value.pseudoForeignKeys || [])]
  const referencedTable = props.allTables.find(table => table.name !== form.value.name)?.name || ''
  const localColumns = availableColumns.value.length > 0 ? [availableColumns.value[0]] : []
  pseudoForeignKeys.push(new entity.TargetPseudoFKDraft({
    name: `${form.value.name || 'table'}_pseudo_fk_${pseudoForeignKeys.length + 1}`,
    columns: localColumns,
    referencedTable,
    onMissingAction: 'keep_old',
    createRealConstraint: false,
  }))
  form.value = new entity.TargetTableDraft({
    ...form.value,
    pseudoForeignKeys,
  })
}

function updatePseudoForeignKey(index: number, patch: Partial<entity.TargetPseudoFKDraft>) {
  const pseudoForeignKeys = [...(form.value.pseudoForeignKeys || [])]
  const next = new entity.TargetPseudoFKDraft({
    ...pseudoForeignKeys[index],
    ...patch,
  })

  if (patch.createRealConstraint) {
    next.onMissingAction = 'set_null'
  }

  pseudoForeignKeys[index] = next
  form.value = new entity.TargetTableDraft({
    ...form.value,
    pseudoForeignKeys,
  })
}

function removePseudoForeignKey(index: number) {
  const pseudoForeignKeys = [...(form.value.pseudoForeignKeys || [])]
  pseudoForeignKeys.splice(index, 1)
  form.value = new entity.TargetTableDraft({
    ...form.value,
    pseudoForeignKeys,
  })
}

function updateOrderedColumns<T extends entity.TargetFKDraft | entity.TargetPseudoFKDraft>(
  item: T,
  columns: string[],
  field: 'columns' | 'referencedColumns',
): T {
  if (field === 'referencedColumns' && item instanceof entity.TargetFKDraft) {
    return new entity.TargetFKDraft({
      ...item,
      referencedColumns: columns,
      referencedColumn: columns[0] || '',
    }) as T
  }
  if (item instanceof entity.TargetFKDraft) {
    return new entity.TargetFKDraft({
      ...item,
      columns,
      columnName: columns[0] || '',
    }) as T
  }
  return new entity.TargetPseudoFKDraft({
    ...item,
    columns,
  }) as T
}

function setForeignKeyColumns(index: number, field: 'columns' | 'referencedColumns', columns: string[]) {
  const foreignKeys = [...(form.value.foreignKeys || [])]
  foreignKeys[index] = updateOrderedColumns(foreignKeys[index], columns, field)
  form.value = new entity.TargetTableDraft({
    ...form.value,
    foreignKeys,
  })
}

function setPseudoForeignKeyColumns(index: number, columns: string[]) {
  const pseudoForeignKeys = [...(form.value.pseudoForeignKeys || [])]
  pseudoForeignKeys[index] = updateOrderedColumns(pseudoForeignKeys[index], columns, 'columns')
  form.value = new entity.TargetTableDraft({
    ...form.value,
    pseudoForeignKeys,
  })
}

function updateTupleEntry(columns: string[], tupleIndex: number, value: string): string[] {
  const next = [...columns]
  next[tupleIndex] = value
  return next.filter(Boolean)
}

function addTupleEntry(columns: string[], fallback: string): string[] {
  return [...columns, fallback]
}

function removeTupleEntry(columns: string[], tupleIndex: number): string[] {
  const next = [...columns]
  next.splice(tupleIndex, 1)
  return next
}

function moveTupleEntry(columns: string[], tupleIndex: number, direction: -1 | 1): string[] {
  const next = [...columns]
  const targetIndex = tupleIndex + direction
  if (targetIndex < 0 || targetIndex >= next.length) return next
  const [value] = next.splice(tupleIndex, 1)
  next.splice(targetIndex, 0, value)
  return next
}

function referencedColumns(tableName: string): string[] {
  return props.allTables.find(table => table.name === tableName)?.columns?.map(column => column.name) || []
}

function referencedPrimaryKey(tableName: string): string[] {
  return props.allTables.find(table => table.name === tableName)?.primaryKey || []
}

function save() {
  emit('save', normalizeBeforeSave(props.table, form.value))
}

function cloneTable(table: entity.TargetTableDraft) {
  return new entity.TargetTableDraft({
    ...table,
    columns: (table.columns || []).map(column => new entity.TargetColumnDraft({ ...column })),
    uniqueConstraints: (table.uniqueConstraints || []).map(constraint => new entity.TargetUniqueConstraintDraft({ ...constraint })),
    foreignKeys: (table.foreignKeys || []).map(fk => new entity.TargetFKDraft({ ...fk })),
    pseudoForeignKeys: (table.pseudoForeignKeys || []).map(pseudo => new entity.TargetPseudoFKDraft({ ...pseudo })),
    primaryKey: [...(table.primaryKey || [])],
  })
}

function normalizeBeforeSave(previous: entity.TargetTableDraft, next: entity.TargetTableDraft) {
  const renameMap = new Map<string, string>()
  const nextByLiveName = new Map((next.columns || []).filter(column => column.liveName).map(column => [column.liveName, column]))

  ;(previous.columns || []).forEach((column, index) => {
    const nextColumn = column.liveName
      ? nextByLiveName.get(column.liveName)
      : next.columns?.[index]
    if (nextColumn && column.name !== nextColumn.name) {
      renameMap.set(column.name, nextColumn.name)
    }
  })

  const columns = (next.columns || []).map((column, index) => new entity.TargetColumnDraft({
    ...column,
    ordinalPosition: index + 1,
    isPrimaryKey: (next.primaryKey || []).includes(column.name),
    generationStrategy: normalizedGenerationStrategy(column, next.primaryKey || []),
  }))

  const primaryKey = (next.primaryKey || []).map(column => renameMap.get(column) || column)
  const uniqueConstraints = (next.uniqueConstraints || []).map(constraint => new entity.TargetUniqueConstraintDraft({
    ...constraint,
    columns: (constraint.columns || []).map(column => renameMap.get(column) || column),
  }))
  const foreignKeys = (next.foreignKeys || []).map(fk => {
    const localColumns = (fk.columns || []).map(column => renameMap.get(column) || column)
    const referencedColumns = fk.referencedTable === previous.name
      ? (fk.referencedColumns || []).map(column => renameMap.get(column) || column)
      : (fk.referencedColumns || [])
    return new entity.TargetFKDraft({
      ...fk,
      columns: localColumns,
      columnName: localColumns[0] || '',
      referencedTable: fk.referencedTable === previous.name ? next.name : fk.referencedTable,
      referencedColumns,
      referencedColumn: referencedColumns[0] || '',
    })
  })
  const pseudoForeignKeys = (next.pseudoForeignKeys || []).map(pseudo => new entity.TargetPseudoFKDraft({
    ...pseudo,
    columns: (pseudo.columns || []).map(column => renameMap.get(column) || column),
    referencedTable: pseudo.referencedTable === previous.name ? next.name : pseudo.referencedTable,
  }))

  return new entity.TargetTableDraft({
    ...next,
    columns,
    primaryKey,
    uniqueConstraints,
    foreignKeys,
    pseudoForeignKeys,
  })
}

function parseCsv(value: string): string[] {
  return value
    .split(',')
    .map(part => part.trim())
    .filter(Boolean)
}

function columnTypeOptions(column: entity.TargetColumnDraft): SelectOption[] {
  const current = column.dataType?.trim()
  if (!current) return baseTypeOptions.value
  if (baseTypeOptions.value.some(option => option.value === current)) return baseTypeOptions.value
  return [
    { value: current, label: current, detail: t('targetTableEditor.currentCustomType') },
    ...baseTypeOptions.value,
  ]
}

function columnEditorKey(column: entity.TargetColumnDraft, index: number): string {
  if (column.liveName) return `live:${column.liveName}`
  if (column.ordinalPosition) return `draft:${column.ordinalPosition}`
  return `draft-index:${index}`
}

function isUUIDPrimaryKeyColumn(column: entity.TargetColumnDraft): boolean {
  return (form.value.primaryKey || []).includes(column.name) && normalizeBaseType(column.dataType) === 'uuid'
}

function displayedGenerationStrategy(column: entity.TargetColumnDraft): string {
  return normalizedGenerationStrategy(column, form.value.primaryKey || [])
}

function normalizedGenerationStrategy(column: entity.TargetColumnDraft, primaryKey: string[]): string {
  const isUUIDPrimaryKey = primaryKey.includes(column.name) && normalizeBaseType(column.dataType) === 'uuid'
  if (!isUUIDPrimaryKey) return ''

  const current = (column.generationStrategy || '').trim().toLowerCase()
  if (current === 'uuidv4' || current === 'uuidv7' || current === 'database_default') {
    return current
  }
  if ((column.defaultValue || '').trim()) {
    return 'database_default'
  }
  return 'uuidv7'
}

function normalizeBaseType(dataType: string): string {
  return (dataType || '')
    .trim()
    .toLowerCase()
    .replace(/\s+unsigned$/, '')
    .replace(/\(.*/, '')
}
</script>

<template>
  <div class="editor-overlay">
    <div class="editor-modal">
      <div class="editor-header">
        <h3>{{ t('targetTableEditor.title') }}</h3>
        <button class="btn-close" @click="emit('close')">×</button>
      </div>

      <div class="editor-section">
        <label>{{ t('targetTableEditor.tableName') }}</label>
        <input v-model="form.name" class="text-input" />
      </div>

      <div class="editor-section">
        <div class="section-header">
          <h4>{{ t('targetTableEditor.columns') }}</h4>
          <span class="section-hint">{{ t('targetTableEditor.sectionHint') }}</span>
        </div>
        <div class="columns-grid header">
          <span>{{ t('targetTableEditor.columnHeaders.name') }}</span>
          <span>{{ t('targetTableEditor.columnHeaders.type') }}</span>
          <span>{{ t('targetTableEditor.columnHeaders.pkGeneration') }}</span>
          <span>{{ t('targetTableEditor.columnHeaders.nullable') }}</span>
          <span>{{ t('targetTableEditor.columnHeaders.default') }}</span>
        </div>
        <div v-for="(column, index) in form.columns" :key="columnEditorKey(column, index)" class="columns-grid">
          <input :value="column.name" class="text-input" @input="updateColumn(index, { name: ($event.target as HTMLInputElement).value })" />
          <AutocompleteSelect
            :model-value="column.dataType"
            :options="columnTypeOptions(column)"
            :placeholder="t('targetTableEditor.filterTargetTypes')"
            @update:model-value="updateColumn(index, { dataType: $event, typeIssue: '' })"
          />
          <select
            :value="displayedGenerationStrategy(column)"
            :disabled="!isUUIDPrimaryKeyColumn(column)"
            class="select-input"
            @change="updateColumn(index, { generationStrategy: ($event.target as HTMLSelectElement).value })"
          >
            <option v-for="option in generationOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
          </select>
          <label class="checkbox-cell">
            <input :checked="column.isNullable" type="checkbox" @change="updateColumn(index, { isNullable: ($event.target as HTMLInputElement).checked })" />
          </label>
          <input
            :value="column.defaultValue || ''"
            class="text-input"
            :placeholder="t('targetTableEditor.noDefault')"
            @input="updateColumn(index, { defaultValue: ($event.target as HTMLInputElement).value || undefined })"
          />
          <div v-if="column.typeIssue" class="column-warning">{{ column.typeIssue }}</div>
        </div>
      </div>

      <div class="editor-section">
        <div class="section-header">
          <h4>{{ t('targetTableEditor.primaryKey') }}</h4>
        </div>
        <div class="checkbox-list">
          <label v-for="(column, index) in form.columns" :key="`pk-${columnEditorKey(column, index)}`" class="checkbox-item">
            <input
              :checked="(form.primaryKey || []).includes(column.name)"
              type="checkbox"
              @change="togglePrimaryKey(column.name, ($event.target as HTMLInputElement).checked)"
            />
            <span>{{ column.name }}</span>
          </label>
        </div>
      </div>

      <div class="editor-section">
        <div class="section-header">
          <h4>{{ t('targetTableEditor.uniqueConstraints') }}</h4>
          <button class="btn-inline" @click="addUniqueConstraint">{{ t('targetTableEditor.addUnique') }}</button>
        </div>
        <div v-for="(constraint, index) in form.uniqueConstraints" :key="constraint.liveName || constraint.name" class="constraint-row">
          <div class="constraint-name">{{ constraint.name }}</div>
          <input
            :value="(constraint.columns || []).join(', ')"
            class="text-input"
            :placeholder="t('targetTableEditor.uniquePlaceholder')"
            @input="updateUniqueConstraint(index, ($event.target as HTMLInputElement).value)"
          />
        </div>
      </div>

      <div class="editor-section">
        <div class="section-header">
          <h4>{{ t('targetTableEditor.foreignKeys') }}</h4>
          <button class="btn-inline" @click="addForeignKey">{{ t('targetTableEditor.addFk') }}</button>
        </div>
        <div v-for="(fk, index) in form.foreignKeys" :key="fk.liveName || fk.name" class="constraint-card">
          <div class="constraint-card-header">
            <input
              :value="fk.name"
              class="text-input"
              :placeholder="t('targetTableEditor.constraintName')"
              @input="updateForeignKey(index, { name: ($event.target as HTMLInputElement).value })"
            />
            <button class="btn-link danger" @click="removeForeignKey(index)">{{ t('targetTableEditor.removeConstraint') }}</button>
          </div>

          <div class="constraint-field">
            <label>{{ t('targetTableEditor.localColumns') }}</label>
            <div v-for="(column, tupleIndex) in fk.columns || []" :key="`fk-local-${index}-${tupleIndex}`" class="tuple-row">
              <select
                :value="column"
                class="select-input"
                @change="setForeignKeyColumns(index, 'columns', updateTupleEntry(fk.columns || [], tupleIndex, ($event.target as HTMLSelectElement).value))"
              >
                <option v-for="option in availableColumns" :key="option" :value="option">{{ option }}</option>
              </select>
              <div class="tuple-actions">
                <button class="btn-mini" @click="setForeignKeyColumns(index, 'columns', moveTupleEntry(fk.columns || [], tupleIndex, -1))">↑</button>
                <button class="btn-mini" @click="setForeignKeyColumns(index, 'columns', moveTupleEntry(fk.columns || [], tupleIndex, 1))">↓</button>
                <button class="btn-mini danger" @click="setForeignKeyColumns(index, 'columns', removeTupleEntry(fk.columns || [], tupleIndex))">×</button>
              </div>
            </div>
            <button class="btn-inline btn-small" @click="setForeignKeyColumns(index, 'columns', addTupleEntry(fk.columns || [], availableColumns[0] || ''))">{{ t('targetTableEditor.addColumnToTuple') }}</button>
          </div>

          <div class="constraint-field">
            <label>{{ t('targetTableEditor.referencedTable') }}</label>
            <select :value="fk.referencedTable" class="select-input" @change="updateForeignKey(index, { referencedTable: ($event.target as HTMLSelectElement).value })">
              <option v-for="table in allTables" :key="table.name" :value="table.name">{{ table.name }}</option>
            </select>
          </div>

          <div class="constraint-field">
            <label>{{ t('targetTableEditor.referencedColumns') }}</label>
            <div v-for="(column, tupleIndex) in fk.referencedColumns || []" :key="`fk-remote-${index}-${tupleIndex}`" class="tuple-row">
              <select
                :value="column"
                class="select-input"
                @change="setForeignKeyColumns(index, 'referencedColumns', updateTupleEntry(fk.referencedColumns || [], tupleIndex, ($event.target as HTMLSelectElement).value))"
              >
                <option v-for="option in referencedColumns(fk.referencedTable)" :key="option" :value="option">{{ option }}</option>
              </select>
              <div class="tuple-actions">
                <button class="btn-mini" @click="setForeignKeyColumns(index, 'referencedColumns', moveTupleEntry(fk.referencedColumns || [], tupleIndex, -1))">↑</button>
                <button class="btn-mini" @click="setForeignKeyColumns(index, 'referencedColumns', moveTupleEntry(fk.referencedColumns || [], tupleIndex, 1))">↓</button>
                <button class="btn-mini danger" @click="setForeignKeyColumns(index, 'referencedColumns', removeTupleEntry(fk.referencedColumns || [], tupleIndex))">×</button>
              </div>
            </div>
            <button class="btn-inline btn-small" @click="setForeignKeyColumns(index, 'referencedColumns', addTupleEntry(fk.referencedColumns || [], referencedColumns(fk.referencedTable)[0] || ''))">{{ t('targetTableEditor.addColumnToTuple') }}</button>
          </div>
        </div>
      </div>

      <div class="editor-section">
        <div class="section-header">
          <h4>{{ t('targetTableEditor.pseudoForeignKeys') }}</h4>
          <button class="btn-inline" @click="addPseudoForeignKey">{{ t('targetTableEditor.addPseudoFk') }}</button>
        </div>
        <p class="scope-note">{{ t('targetTableEditor.pseudoScopeHint') }}</p>
        <div v-for="(pseudo, index) in form.pseudoForeignKeys" :key="`${pseudo.name}-${index}`" class="constraint-card">
          <div class="constraint-card-header">
            <input
              :value="pseudo.name"
              class="text-input"
              :placeholder="t('targetTableEditor.constraintName')"
              @input="updatePseudoForeignKey(index, { name: ($event.target as HTMLInputElement).value })"
            />
            <button class="btn-link danger" @click="removePseudoForeignKey(index)">{{ t('targetTableEditor.removeConstraint') }}</button>
          </div>

          <div class="constraint-field">
            <label>{{ t('targetTableEditor.localColumns') }}</label>
            <div v-for="(column, tupleIndex) in pseudo.columns || []" :key="`pseudo-local-${index}-${tupleIndex}`" class="tuple-row">
              <select
                :value="column"
                class="select-input"
                @change="setPseudoForeignKeyColumns(index, updateTupleEntry(pseudo.columns || [], tupleIndex, ($event.target as HTMLSelectElement).value))"
              >
                <option v-for="option in availableColumns" :key="option" :value="option">{{ option }}</option>
              </select>
              <div class="tuple-actions">
                <button class="btn-mini" @click="setPseudoForeignKeyColumns(index, moveTupleEntry(pseudo.columns || [], tupleIndex, -1))">↑</button>
                <button class="btn-mini" @click="setPseudoForeignKeyColumns(index, moveTupleEntry(pseudo.columns || [], tupleIndex, 1))">↓</button>
                <button class="btn-mini danger" @click="setPseudoForeignKeyColumns(index, removeTupleEntry(pseudo.columns || [], tupleIndex))">×</button>
              </div>
            </div>
            <button class="btn-inline btn-small" @click="setPseudoForeignKeyColumns(index, addTupleEntry(pseudo.columns || [], availableColumns[0] || ''))">{{ t('targetTableEditor.addColumnToTuple') }}</button>
          </div>

          <div class="constraint-field">
            <label>{{ t('targetTableEditor.referencedTable') }}</label>
            <select :value="pseudo.referencedTable" class="select-input" @change="updatePseudoForeignKey(index, { referencedTable: ($event.target as HTMLSelectElement).value })">
              <option v-for="table in allTables.filter(table => table.name !== form.name)" :key="table.name" :value="table.name">{{ table.name }}</option>
            </select>
          </div>

          <div class="constraint-field">
            <label>{{ t('targetTableEditor.referencedPrimaryKey') }}</label>
            <div class="read-only-field">{{ referencedPrimaryKey(pseudo.referencedTable).join(', ') || t('targetTableEditor.noPrimaryKey') }}</div>
          </div>

          <div class="constraint-field">
            <label>{{ t('targetTableEditor.onMissingAction') }}</label>
            <select
              :value="pseudo.onMissingAction"
              class="select-input"
              :disabled="!!pseudo.createRealConstraint"
              @change="updatePseudoForeignKey(index, { onMissingAction: ($event.target as HTMLSelectElement).value })"
            >
              <option value="keep_old">{{ t('targetTableEditor.onMissingOptions.keepOld') }}</option>
              <option value="set_null">{{ t('targetTableEditor.onMissingOptions.setNull') }}</option>
            </select>
          </div>

          <label class="toggle-row">
            <input
              :checked="!!pseudo.createRealConstraint"
              type="checkbox"
              @change="updatePseudoForeignKey(index, { createRealConstraint: ($event.target as HTMLInputElement).checked })"
            />
            <span>{{ t('targetTableEditor.createRealConstraint') }}</span>
          </label>
        </div>
      </div>

      <div class="editor-actions">
        <button class="btn-secondary" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button class="btn-primary" @click="save">{{ t('common.save') }}</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.editor-overlay {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.55);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  z-index: 40;
}

.editor-modal {
  width: min(980px, 100%);
  max-height: 88vh;
  overflow-y: auto;
  background: var(--color-bg-mantle);
  border: 1px solid var(--color-bg-surface-0);
  border-radius: 12px;
  padding: 20px;
}

.editor-header,
.section-header,
.editor-actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.editor-header {
  margin-bottom: 16px;
}

.editor-section {
  margin-bottom: 20px;
}

.editor-section label,
.section-hint,
.constraint-name,
.scope-note {
  color: var(--color-text-secondary);
  font-size: 13px;
}

.editor-section h4,
.editor-header h3 {
  margin: 0;
  color: var(--color-text-primary);
}

.columns-grid {
  display: grid;
  grid-template-columns: 1.2fr 1.1fr 180px 120px 1fr;
  gap: 8px;
  margin-top: 8px;
  align-items: center;
}

.columns-grid.header {
  color: var(--color-text-tertiary);
  font-size: 12px;
}

.constraint-row {
  display: grid;
  grid-template-columns: 220px 1fr;
  gap: 8px;
  margin-top: 8px;
  align-items: center;
}

.constraint-card {
  margin-top: 12px;
  padding: 12px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 10px;
  background: var(--color-bg-surface-0);
}

.constraint-card-header {
  display: flex;
  gap: 12px;
  align-items: center;
}

.constraint-field {
  margin-top: 12px;
}

.tuple-row {
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 8px;
  margin-top: 8px;
  align-items: center;
}

.tuple-actions {
  display: flex;
  gap: 6px;
}

.checkbox-list {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  margin-top: 10px;
}

.checkbox-item,
.checkbox-cell,
.toggle-row {
  display: flex;
  align-items: center;
  gap: 6px;
}

.toggle-row {
  margin-top: 12px;
}

.text-input,
.select-input,
.read-only-field {
  width: 100%;
  background: var(--color-bg-input);
  color: var(--color-text-primary);
  border: 1px solid var(--color-border-subtle);
  border-radius: 8px;
  padding: 10px 12px;
}

.read-only-field {
  opacity: 0.8;
}

.column-warning {
  grid-column: 1 / -1;
  color: var(--color-accent-orange);
  font-size: 12px;
}

.btn-close,
.btn-inline,
.btn-secondary,
.btn-primary,
.btn-mini,
.btn-link {
  border: none;
  border-radius: 8px;
  cursor: pointer;
}

.btn-close {
  background: transparent;
  color: var(--color-text-secondary);
  font-size: 20px;
}

.btn-inline {
  padding: 8px 12px;
  background: var(--color-bg-surface-1);
  color: var(--color-text-primary);
}

.btn-small {
  margin-top: 8px;
}

.btn-secondary,
.btn-primary {
  padding: 10px 16px;
}

.btn-secondary {
  background: var(--color-bg-surface-0);
  color: var(--color-text-primary);
}

.btn-primary {
  background: var(--color-accent-blue);
  color: var(--color-on-accent);
}

.btn-mini {
  width: 32px;
  height: 32px;
  background: var(--color-bg-surface-1);
  color: var(--color-text-primary);
}

.btn-link {
  background: transparent;
  color: var(--color-text-secondary);
}

.danger {
  color: var(--color-accent-red);
}

@media (max-width: 860px) {
  .columns-grid,
  .constraint-row,
  .constraint-card-header,
  .tuple-row {
    grid-template-columns: 1fr;
  }
}
</style>
