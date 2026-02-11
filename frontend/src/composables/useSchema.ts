import { ref } from 'vue'
import { entity } from '../../wailsjs/go/models'

export type ColumnInfo = entity.ColumnInfo
export type FKInfo = entity.FKInfo
export type TableInfo = entity.TableInfo
export type SchemaInfo = entity.SchemaInfo

const originSchema = ref<SchemaInfo | null>(null)
const targetSchema = ref<SchemaInfo | null>(null)

export function useSchema() {
  return {
    originSchema,
    targetSchema,
  }
}
