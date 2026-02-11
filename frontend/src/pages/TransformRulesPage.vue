<script setup lang="ts">
import { computed } from 'vue'
import TransformRuleEditor from '../components/TransformRuleEditor.vue'
import { useMapping } from '../composables/useMapping'
import { entity } from '../../wailsjs/go/models'

const { tableMappings, updateTableMapping } = useMapping()

const emit = defineEmits<{
  next: []
  back: []
}>()

const mismatchedMappings = computed(() => {
  const result: { mappingId: string; originTable: string; targetTable: string; colIndex: number; columnMapping: any }[] = []

  for (const m of tableMappings.value) {
    for (let i = 0; i < m.columnMappings.length; i++) {
      if (m.columnMappings[i].hasMismatch) {
        result.push({
          mappingId: m.id,
          originTable: m.originTable,
          targetTable: m.targetTable,
          colIndex: i,
          columnMapping: m.columnMappings[i],
        })
      }
    }
  }

  return result
})

function updateRules(mappingId: string, colIndex: number, rules: entity.TransformRule[]) {
  const mapping = tableMappings.value.find(m => m.id === mappingId)
  if (!mapping) return

  const newColMappings = [...mapping.columnMappings]
  newColMappings[colIndex] = new entity.ColumnMapping({
    ...newColMappings[colIndex],
    transformRules: rules,
  })
  updateTableMapping(mappingId, { columnMappings: newColMappings })
}

const allMismatchesHaveRules = computed(() =>
  mismatchedMappings.value.every(m => m.columnMapping.transformRules?.length > 0)
)
</script>

<template>
  <div class="transform-rules-page">
    <h2>Transform Rules</h2>
    <p class="subtitle">
      Define transformation rules for columns with type mismatches.
      Each mismatched column needs at least one rule.
    </p>

    <div v-if="mismatchedMappings.length === 0" class="no-mismatches">
      No type mismatches detected. You can proceed to migration.
    </div>

    <div v-for="mm in mismatchedMappings" :key="`${mm.mappingId}-${mm.colIndex}`" class="mismatch-group">
      <div class="group-header">
        {{ mm.originTable }} → {{ mm.targetTable }}
      </div>
      <TransformRuleEditor
        :column-mapping="mm.columnMapping"
        @update="(rules) => updateRules(mm.mappingId, mm.colIndex, rules)"
      />
    </div>

    <div class="actions">
      <button @click="emit('back')" class="btn-back">← Back</button>
      <button
        @click="emit('next')"
        :disabled="!allMismatchesHaveRules && mismatchedMappings.length > 0"
        class="btn-next"
      >
        Next: Review & Migrate →
      </button>
    </div>
  </div>
</template>

<style scoped>
.transform-rules-page {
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

.no-mismatches {
  color: #a6e3a1;
  text-align: center;
  padding: 40px;
  background: #1e1e2e;
  border-radius: 8px;
}

.mismatch-group {
  margin-bottom: 16px;
}

.group-header {
  color: #89b4fa;
  font-weight: 600;
  margin-bottom: 8px;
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

.btn-next:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}
</style>
