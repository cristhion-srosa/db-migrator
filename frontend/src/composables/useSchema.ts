import { ref } from 'vue'

export interface ColumnInfo {
  name: string
  dataType: string
  isNullable: boolean
  isPrimaryKey: boolean
  defaultValue: string | null
  ordinalPosition: number
}

export interface FKInfo {
  constraintName: string
  columnName: string
  referencedTable: string
  referencedColumn: string
}

export interface TableInfo {
  name: string
  columns: ColumnInfo[]
  primaryKey: string[]
  foreignKeys: FKInfo[]
  rowCount: number
}

export interface SchemaInfo {
  tables: TableInfo[]
}

const originSchema = ref<SchemaInfo | null>(null)
const targetSchema = ref<SchemaInfo | null>(null)

export function useSchema() {
  return {
    originSchema,
    targetSchema,
  }
}
