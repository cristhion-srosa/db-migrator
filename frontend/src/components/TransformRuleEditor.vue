<script setup lang="ts">
import { computed } from 'vue'
import { entity } from '../../wailsjs/go/models'

const props = defineProps<{
  columnMapping: entity.ColumnMapping
}>()

const emit = defineEmits<{
  update: [rules: entity.TransformRule[]]
}>()

const rules = computed(() => props.columnMapping.transformRules || [])

function addRule() {
  const newRules = [...rules.value, { matchType: 'exact', originValue: '', targetValue: '' }]
  emit('update', newRules)
}

function removeRule(index: number) {
  const newRules = rules.value.filter((_, i) => i !== index)
  emit('update', newRules)
}

function updateRule(index: number, field: 'matchType' | 'originValue' | 'targetValue', value: string) {
  const newRules = rules.value.map((r, i) => {
    if (i === index) {
      return { ...r, [field]: value }
    }
    return r
  })
  emit('update', newRules)
}

// Detect conflicts: same matchType + originValue with different targetValue
const conflicts = computed(() => {
  const seen = new Map<string, string>()
  const conflictMsgs: string[] = []

  for (const r of rules.value) {
    const key = `${r.matchType}:${r.originValue}`
    const existing = seen.get(key)
    if (existing !== undefined && existing !== r.targetValue) {
      conflictMsgs.push(
        `Conflict: ${r.matchType} "${r.originValue}" maps to both "${existing}" and "${r.targetValue}"`
      )
    } else {
      seen.set(key, r.targetValue)
    }
  }

  return conflictMsgs
})
</script>

<template>
  <div class="rule-editor">
    <div class="rule-header">
      <span class="col-label">
        {{ columnMapping.originColumn }}
        <span class="type">({{ columnMapping.originType }})</span>
      </span>
      <span class="arrow">→</span>
      <span class="col-label">
        {{ columnMapping.targetColumn }}
        <span class="type">({{ columnMapping.targetType }})</span>
      </span>
    </div>

    <div v-for="(r, i) in rules" :key="i" class="rule-row">
      <select :value="r.matchType" @change="updateRule(i, 'matchType', ($event.target as HTMLSelectElement).value)">
        <option value="exact">Exact</option>
        <option value="prefix">Prefix</option>
        <option value="suffix">Suffix</option>
        <option value="contains">Contains</option>
        <option value="default">Default (*)</option>
      </select>

      <input
        v-if="r.matchType !== 'default'"
        :value="r.originValue"
        @input="updateRule(i, 'originValue', ($event.target as HTMLInputElement).value)"
        placeholder="Origin value"
        class="value-input"
      />
      <span v-else class="default-label">Any value</span>

      <span class="arrow">→</span>

      <input
        :value="r.targetValue"
        @input="updateRule(i, 'targetValue', ($event.target as HTMLInputElement).value)"
        placeholder="Target value"
        class="value-input"
      />

      <button @click="removeRule(i)" class="btn-remove">×</button>
    </div>

    <div v-if="conflicts.length > 0" class="conflicts">
      <div v-for="c in conflicts" :key="c" class="conflict-msg">{{ c }}</div>
    </div>

    <button @click="addRule" class="btn-add-rule">+ Add Rule</button>
  </div>
</template>

<style scoped>
.rule-editor {
  background: #313244;
  border-radius: 6px;
  padding: 12px;
  margin-bottom: 12px;
}

.rule-header {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 12px;
}

.col-label {
  color: #cdd6f4;
  font-weight: 500;
}

.col-label .type {
  color: #6c7086;
  font-weight: normal;
  font-size: 12px;
}

.arrow {
  color: #89b4fa;
}

.rule-row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 6px;
}

.rule-row select {
  padding: 6px 8px;
  background: #45475a;
  border: 1px solid #585b70;
  border-radius: 4px;
  color: #cdd6f4;
  font-size: 13px;
  min-width: 100px;
}

.value-input {
  flex: 1;
  padding: 6px 8px;
  background: #45475a;
  border: 1px solid #585b70;
  border-radius: 4px;
  color: #cdd6f4;
  font-size: 13px;
}

.default-label {
  flex: 1;
  padding: 6px 8px;
  color: #6c7086;
  font-style: italic;
}

.btn-remove {
  width: 24px;
  height: 24px;
  background: transparent;
  color: #f38ba8;
  border: 1px solid #f38ba8;
  border-radius: 4px;
  cursor: pointer;
}

.conflicts {
  margin: 8px 0;
}

.conflict-msg {
  color: #f38ba8;
  font-size: 12px;
  padding: 4px 8px;
  background: rgba(243, 139, 168, 0.1);
  border-radius: 4px;
  margin-bottom: 4px;
}

.btn-add-rule {
  padding: 6px 16px;
  background: transparent;
  color: #89b4fa;
  border: 1px dashed #89b4fa;
  border-radius: 4px;
  font-size: 13px;
  cursor: pointer;
  margin-top: 8px;
}

.btn-add-rule:hover {
  background: rgba(137, 180, 250, 0.1);
}
</style>
