import { ref } from 'vue'

export interface TransformRule {
  matchType: string
  originValue: string
  targetValue: string
}

export interface ColumnMapping {
  originColumn: string
  targetColumn: string
  originType: string
  targetType: string
  hasMismatch: boolean
  transformRules: TransformRule[]
}

export interface TableMapping {
  id: string
  originTable: string
  targetTable: string
  columnMappings: ColumnMapping[]
}

const tableMappings = ref<TableMapping[]>([])

export function useMapping() {
  function addTableMapping(mapping: TableMapping) {
    tableMappings.value.push(mapping)
  }

  function removeTableMapping(id: string) {
    tableMappings.value = tableMappings.value.filter(m => m.id !== id)
  }

  function updateTableMapping(id: string, mapping: Partial<TableMapping>) {
    const idx = tableMappings.value.findIndex(m => m.id === id)
    if (idx !== -1) {
      tableMappings.value[idx] = { ...tableMappings.value[idx], ...mapping }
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
