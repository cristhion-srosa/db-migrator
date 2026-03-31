import { ref } from 'vue'
import { entity } from '../../wailsjs/go/models'

export type TransformRule = entity.TransformRule
export type ColumnMapping = entity.ColumnMapping
export type TableMapping = entity.TableMapping

const tableMappings = ref<TableMapping[]>([])

export function useMapping() {
  function setMappings(mappings: TableMapping[]) {
    tableMappings.value = mappings.map(mapping => new entity.TableMapping(mapping))
  }

  function addTableMapping(mapping: TableMapping) {
    tableMappings.value = [mapping, ...tableMappings.value]
  }

  function removeTableMapping(id: string) {
    tableMappings.value = tableMappings.value.filter(m => m.id !== id)
  }

  function updateTableMapping(id: string, mapping: Partial<TableMapping>) {
    const idx = tableMappings.value.findIndex(m => m.id === id)
    if (idx !== -1) {
      tableMappings.value[idx] = { ...tableMappings.value[idx], ...mapping } as TableMapping
    }
  }

  function clearMappings() {
    tableMappings.value = []
  }

  function renameTargetTable(oldName: string, newName: string) {
    tableMappings.value = tableMappings.value.map(mapping => {
      if (mapping.targetTable !== oldName) return mapping
      return new entity.TableMapping({
        ...mapping,
        targetTable: newName,
      })
    })
  }

  function renameTargetColumn(tableName: string, oldName: string, newName: string) {
    tableMappings.value = tableMappings.value.map(mapping => {
      if (mapping.targetTable !== tableName) return mapping

      const columnMappings = mapping.columnMappings.map(columnMapping => {
        if (columnMapping.targetColumn !== oldName) return columnMapping
        return new entity.ColumnMapping({
          ...columnMapping,
          targetColumn: newName,
        })
      })

      return new entity.TableMapping({
        ...mapping,
        columnMappings,
      })
    })
  }

  return {
    tableMappings,
    setMappings,
    addTableMapping,
    removeTableMapping,
    updateTableMapping,
    clearMappings,
    renameTargetTable,
    renameTargetColumn,
  }
}
