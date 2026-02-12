import { ref } from 'vue'
import { entity } from '../../wailsjs/go/models'

export type TransformRule = entity.TransformRule
export type ColumnMapping = entity.ColumnMapping
export type TableMapping = entity.TableMapping

const tableMappings = ref<TableMapping[]>([])

export function useMapping() {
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

  return {
    tableMappings,
    addTableMapping,
    removeTableMapping,
    updateTableMapping,
    clearMappings,
  }
}
