import { ref } from 'vue'
import { entity } from '../../wailsjs/go/models'

export type ColumnInfo = entity.ColumnInfo
export type FKInfo = entity.FKInfo
export type TableInfo = entity.TableInfo
export type TriggerInfo = entity.TriggerInfo
export type SchemaInfo = entity.SchemaInfo
export type TargetSchemaDraft = entity.TargetSchemaDraft
export type TargetTableDraft = entity.TargetTableDraft
export type TargetColumnDraft = entity.TargetColumnDraft
export type TargetUniqueConstraintDraft = entity.TargetUniqueConstraintDraft
export type TargetFKDraft = entity.TargetFKDraft
export type TargetPseudoFKDraft = entity.TargetPseudoFKDraft
export type ColumnTypeOption = entity.ColumnTypeOption

const originSchema = ref<SchemaInfo | null>(null)
const liveTargetSchema = ref<SchemaInfo | null>(null)
const draftTargetSchema = ref<TargetSchemaDraft | null>(null)
const targetColumnTypeOptions = ref<ColumnTypeOption[]>([])

export function useSchema() {
  function setOriginSchema(schema: SchemaInfo | null) {
    originSchema.value = schema
  }

  function setLiveTargetSchema(schema: SchemaInfo | null) {
    liveTargetSchema.value = schema
  }

  function setDraftTargetSchema(schema: TargetSchemaDraft | null) {
    draftTargetSchema.value = schema
  }

  function setTargetColumnTypeOptions(options: ColumnTypeOption[]) {
    targetColumnTypeOptions.value = options
  }

  function upsertDraftTable(table: TargetTableDraft) {
    if (!draftTargetSchema.value) {
      draftTargetSchema.value = new entity.TargetSchemaDraft({ tables: [table] })
      return
    }

    const tables = [...(draftTargetSchema.value.tables || [])]
    const index = tables.findIndex(t => t.name === table.name)
    if (index === -1) {
      tables.push(syncPrimaryKeyFlags(table))
    } else {
      tables[index] = syncPrimaryKeyFlags(table)
    }

    draftTargetSchema.value = new entity.TargetSchemaDraft({
      ...draftTargetSchema.value,
      tables,
    })
  }

  function replaceDraftTable(previousName: string, nextTable: TargetTableDraft) {
    if (!draftTargetSchema.value) return

    const tables = [...(draftTargetSchema.value.tables || [])]
    const currentIndex = tables.findIndex(t => t.name === previousName)
    if (currentIndex === -1) return

    const previousTable = tables[currentIndex]
    const normalizedNext = normalizeTable(previousTable, nextTable)

    const renamedColumns = buildColumnRenameMap(previousTable, normalizedNext)

    const updatedTables = tables.map(table => {
      if (table.name === previousName) {
        return normalizedNext
      }

      const foreignKeys = (table.foreignKeys || []).map(fk => {
        const isTargetedTable = fk.referencedTable === previousName
        const referencedTable = isTargetedTable ? normalizedNext.name : fk.referencedTable
        const referencedColumn = isTargetedTable ? (renamedColumns[fk.referencedColumn] || fk.referencedColumn) : fk.referencedColumn
        return new entity.TargetFKDraft({
          ...fk,
          referencedTable,
          referencedColumn,
        })
      })
      const pseudoForeignKeys = (table.pseudoForeignKeys || []).map(pseudo => new entity.TargetPseudoFKDraft({
        ...pseudo,
        referencedTable: pseudo.referencedTable === previousName ? normalizedNext.name : pseudo.referencedTable,
      }))

      return new entity.TargetTableDraft({
        ...table,
        foreignKeys,
        pseudoForeignKeys,
      })
    })

    draftTargetSchema.value = new entity.TargetSchemaDraft({
      ...draftTargetSchema.value,
      tables: updatedTables,
    })
  }

  function addDraftColumn(tableName: string, column: TargetColumnDraft) {
    if (!draftTargetSchema.value) return

    const tables = (draftTargetSchema.value.tables || []).map(table => {
      if (table.name !== tableName) return table

      const nextColumn = new entity.TargetColumnDraft({
        ...column,
        ordinalPosition: (table.columns?.length || 0) + 1,
      })

      return new entity.TargetTableDraft({
        ...table,
        columns: [...(table.columns || []), nextColumn],
      })
    })

    draftTargetSchema.value = new entity.TargetSchemaDraft({
      ...draftTargetSchema.value,
      tables,
    })
  }

  function removeDraftTable(tableName: string) {
    if (!draftTargetSchema.value) return

    const tables = (draftTargetSchema.value.tables || [])
      .filter(table => table.name !== tableName)
      .map(table => new entity.TargetTableDraft({
        ...table,
        foreignKeys: (table.foreignKeys || []).filter(fk => fk.referencedTable !== tableName),
        pseudoForeignKeys: (table.pseudoForeignKeys || []).filter(pseudo => pseudo.referencedTable !== tableName),
      }))

    draftTargetSchema.value = new entity.TargetSchemaDraft({
      ...draftTargetSchema.value,
      tables,
    })
  }

  function reset() {
    originSchema.value = null
    liveTargetSchema.value = null
    draftTargetSchema.value = null
    targetColumnTypeOptions.value = []
  }

  return {
    originSchema,
    liveTargetSchema,
    draftTargetSchema,
    targetColumnTypeOptions,
    setOriginSchema,
    setLiveTargetSchema,
    setDraftTargetSchema,
    setTargetColumnTypeOptions,
    upsertDraftTable,
    replaceDraftTable,
    addDraftColumn,
    removeDraftTable,
    reset,
  }
}

function normalizeTable(previousTable: TargetTableDraft, nextTable: TargetTableDraft): TargetTableDraft {
  const nextName = nextTable.name || previousTable.name
  const columns = (nextTable.columns || []).map((column, index) => {
    const previous = previousTable.columns?.[index]
    return new entity.TargetColumnDraft({
      ...column,
      ordinalPosition: index + 1,
      liveName: column.liveName || previous?.liveName || '',
    })
  })

  const primaryKey = [...(nextTable.primaryKey || [])]
  const foreignKeys = (nextTable.foreignKeys || []).map(fk => new entity.TargetFKDraft({
    ...fk,
    referencedTable: fk.referencedTable === previousTable.name ? nextName : fk.referencedTable,
  }))
  const pseudoForeignKeys = (nextTable.pseudoForeignKeys || []).map(pseudo => new entity.TargetPseudoFKDraft({
    ...pseudo,
    referencedTable: pseudo.referencedTable === previousTable.name ? nextName : pseudo.referencedTable,
  }))

  return syncPrimaryKeyFlags(new entity.TargetTableDraft({
    ...nextTable,
    name: nextName,
    columns,
    primaryKey,
    foreignKeys,
    pseudoForeignKeys,
    rowCount: previousTable.rowCount,
  }))
}

function syncPrimaryKeyFlags(table: TargetTableDraft): TargetTableDraft {
  const primaryKey = new Set(table.primaryKey || [])
  const columns = (table.columns || []).map(column => new entity.TargetColumnDraft({
    ...column,
    isPrimaryKey: primaryKey.has(column.name),
  }))

  return new entity.TargetTableDraft({
    ...table,
    columns,
  })
}

function buildColumnRenameMap(previousTable: TargetTableDraft, nextTable: TargetTableDraft): Record<string, string> {
  const renamed: Record<string, string> = {}
  const nextByLiveName = new Map((nextTable.columns || []).filter(c => c.liveName).map(c => [c.liveName, c]))

  ;(previousTable.columns || []).forEach((previousColumn, index) => {
    const nextColumn = previousColumn.liveName
      ? nextByLiveName.get(previousColumn.liveName)
      : nextTable.columns?.[index]

    if (nextColumn && previousColumn.name !== nextColumn.name) {
      renamed[previousColumn.name] = nextColumn.name
    }
  })

  return renamed
}
