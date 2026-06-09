<script setup lang="ts">
import { computed } from 'vue'
import { useLocale } from '../composables/useLocale'
import { entity } from '../../wailsjs/go/models'
import { SuggestTransformRules } from '../../wailsjs/go/main/MigratorService'

const props = defineProps<{
  columnMapping: entity.ColumnMapping
}>()

const emit = defineEmits<{
  'update:rules': [rules: entity.TransformRule[]]
  'update:expression': [expression: string]
}>()
const { t } = useLocale()

const rules = computed(() => props.columnMapping.transformRules || [])
const expression = computed(() => props.columnMapping.transformExpression || '')

const expressionSnippets = [
  'trim',
  'lower',
  'upper',
  'replace("old", "new")',
  'parse_date("02/01/2006")',
  'empty_to_null',
  'map(null, "s", true, "n", false)',
]

function addRule() {
  const newRules = [...rules.value, { matchType: 'exact', originValue: '', targetValue: '' }]
  emit('update:rules', newRules)
}

function removeRule(index: number) {
  const newRules = rules.value.filter((_, i) => i !== index)
  emit('update:rules', newRules)
}

function updateRule(index: number, field: 'matchType' | 'originValue' | 'targetValue', value: string) {
  const newRules = rules.value.map((r, i) => {
    if (i === index) {
      return { ...r, [field]: value }
    }
    return r
  })
  emit('update:rules', newRules)
}

function updateExpression(value: string) {
  emit('update:expression', value)
}

function appendExpressionSnippet(snippet: string) {
  const current = expression.value.trim()
  const next = current ? `${current} | ${snippet}` : snippet
  updateExpression(next)
}

function matchTypeLabel(matchType: string): string {
  switch (matchType) {
    case 'convert':
      return t('transformRuleEditor.matchTypes.convert')
    case 'regex':
      return t('transformRuleEditor.matchTypes.regex')
    case 'exact':
      return t('transformRuleEditor.matchTypes.exact')
    case 'prefix':
      return t('transformRuleEditor.matchTypes.prefix')
    case 'suffix':
      return t('transformRuleEditor.matchTypes.suffix')
    case 'contains':
      return t('transformRuleEditor.matchTypes.contains')
    case 'default':
      return t('transformRuleEditor.matchTypes.default')
    default:
      return matchType
  }
}

function setSpecialTarget(index: number, value: string) {
  updateRule(index, 'targetValue', value)
}

async function suggestRules() {
  try {
    const suggested = await SuggestTransformRules(
      props.columnMapping.originType,
      props.columnMapping.targetType
    )
    emit('update:rules', suggested || [])
  } catch (e) {
    console.error('Failed to get suggested rules:', e)
  }
}

// Detect conflicts: same matchType + originValue with different targetValue
const conflicts = computed(() => {
  const seen = new Map<string, string>()
  const conflictMsgs: string[] = []

  for (const r of rules.value) {
    if (r.matchType === 'convert') continue
    const key = `${r.matchType}:${r.originValue}`
    const existing = seen.get(key)
    if (existing !== undefined && existing !== r.targetValue) {
      conflictMsgs.push(
        t('transformRuleEditor.conflict', {
          matchType: matchTypeLabel(r.matchType),
          originValue: r.originValue,
          existing,
          next: r.targetValue,
        })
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
      <button @click="suggestRules" class="btn-suggest">{{ t('transformRuleEditor.suggestRules') }}</button>
    </div>

    <div class="expression-card">
      <div class="expression-label">{{ t('transformRuleEditor.expressionLabel') }}</div>
      <textarea
        :value="expression"
        :placeholder="t('transformRuleEditor.expressionPlaceholder')"
        class="expression-input"
        @input="updateExpression(($event.target as HTMLTextAreaElement).value)"
      />
      <div class="expression-snippets">
        <button
          v-for="snippet in expressionSnippets"
          :key="snippet"
          class="btn-snippet"
          @click="appendExpressionSnippet(snippet)"
        >{{ snippet }}</button>
      </div>
      <div class="expression-help">{{ t('transformRuleEditor.expressionHelp') }}</div>
    </div>

    <div v-for="(r, i) in rules" :key="i" class="rule-row">
      <select :value="r.matchType" @change="updateRule(i, 'matchType', ($event.target as HTMLSelectElement).value)">
        <option value="convert">{{ t('transformRuleEditor.matchTypes.convert') }}</option>
        <option value="regex">{{ t('transformRuleEditor.matchTypes.regex') }}</option>
        <option value="exact">{{ t('transformRuleEditor.matchTypes.exact') }}</option>
        <option value="prefix">{{ t('transformRuleEditor.matchTypes.prefix') }}</option>
        <option value="suffix">{{ t('transformRuleEditor.matchTypes.suffix') }}</option>
        <option value="contains">{{ t('transformRuleEditor.matchTypes.contains') }}</option>
        <option value="default">{{ t('transformRuleEditor.matchTypes.default') }}</option>
      </select>

      <template v-if="r.matchType === 'convert'">
        <span class="auto-label">{{ t('transformRuleEditor.autoConvert') }}</span>
      </template>
      <template v-else>
        <input
          v-if="r.matchType !== 'default'"
          :value="r.originValue"
          @input="updateRule(i, 'originValue', ($event.target as HTMLInputElement).value)"
          :placeholder="t('transformRuleEditor.originValue')"
          class="value-input"
        />
        <span v-else class="default-label">{{ t('transformRuleEditor.anyValue') }}</span>

        <span class="arrow">→</span>

        <div class="target-value-group">
          <input
            :value="r.targetValue"
            @input="updateRule(i, 'targetValue', ($event.target as HTMLInputElement).value)"
            :placeholder="t('transformRuleEditor.targetValue')"
            class="value-input"
            :class="{ 'is-null': r.targetValue === 'NULL' }"
          />
          <button
            @click="setSpecialTarget(i, r.targetValue === 'NULL' ? '' : 'NULL')"
            class="btn-null"
            :class="{ active: r.targetValue === 'NULL' }"
            :title="t('transformRuleEditor.setNullTitle')"
          >NULL</button>
          <button
            @click="setSpecialTarget(i, r.targetValue === 'KEEP' ? '' : 'KEEP')"
            class="btn-special"
            :class="{ active: r.targetValue === 'KEEP' }"
            :title="t('transformRuleEditor.keepValueTitle')"
          >KEEP</button>
          <button
            @click="setSpecialTarget(i, r.targetValue === 'SKIP_ROW' ? '' : 'SKIP_ROW')"
            class="btn-special"
            :class="{ active: r.targetValue === 'SKIP_ROW' }"
            :title="t('transformRuleEditor.skipRowTitle')"
          >SKIP</button>
        </div>
      </template>

      <button @click="removeRule(i)" class="btn-remove">×</button>
    </div>

    <div v-if="conflicts.length > 0" class="conflicts">
      <div v-for="c in conflicts" :key="c" class="conflict-msg">{{ c }}</div>
    </div>

    <button @click="addRule" class="btn-add-rule">{{ t('transformRuleEditor.addRule') }}</button>
  </div>
</template>

<style scoped>
.rule-editor {
  margin-top: 4px;
}

.rule-header {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 10px;
}

.expression-card {
  display: grid;
  gap: 8px;
  margin-bottom: 12px;
  padding: 10px;
  background: var(--color-bg-surface-1);
  border-radius: 6px;
}

.expression-label {
  color: var(--color-text-primary);
  font-size: 13px;
  font-weight: 600;
}

.expression-input {
  min-height: 72px;
  padding: 8px 10px;
  background: var(--color-bg-input);
  border: 1px solid var(--color-border-subtle);
  border-radius: 6px;
  color: var(--color-text-primary);
  font-size: 13px;
  resize: vertical;
}

.expression-snippets {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.btn-snippet {
  padding: 4px 8px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 999px;
  background: transparent;
  color: var(--color-text-secondary);
  font-size: 11px;
  cursor: pointer;
}

.btn-snippet:hover {
  background: var(--color-bg-surface-2);
}

.expression-help {
  color: var(--color-text-tertiary);
  font-size: 12px;
  line-height: 1.4;
}

.col-label {
  color: var(--color-text-primary);
  font-weight: 500;
  font-size: 14px;
}

.col-label .type {
  color: var(--color-text-tertiary);
  font-weight: normal;
  font-size: 12px;
}

.arrow {
  color: var(--color-accent-blue);
}

.btn-suggest {
  margin-left: auto;
  padding: 6px 14px;
  background: var(--color-bg-surface-1);
  color: var(--color-text-primary);
  border: 1px solid var(--color-border-subtle);
  border-radius: 6px;
  font-size: 13px;
  cursor: pointer;
}

.btn-suggest:hover {
  background: var(--color-bg-surface-2);
}

.rule-row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 6px;
  padding: 8px;
  background: var(--color-bg-surface-1);
  border-radius: 4px;
}

.rule-row select {
  padding: 6px 8px;
  background: var(--color-bg-input);
  border: 1px solid var(--color-border-subtle);
  border-radius: 4px;
  color: var(--color-text-primary);
  font-size: 13px;
  min-width: 120px;
}

.value-input {
  flex: 1;
  padding: 6px 8px;
  background: var(--color-bg-input);
  border: 1px solid var(--color-border-subtle);
  border-radius: 4px;
  color: var(--color-text-primary);
  font-size: 13px;
}

.default-label {
  flex: 1;
  padding: 6px 8px;
  color: var(--color-text-tertiary);
  font-style: italic;
}

.auto-label {
  flex: 1;
  padding: 6px 8px;
  color: var(--color-accent-green);
  font-style: italic;
  font-size: 13px;
}

.btn-remove {
  width: 28px;
  height: 28px;
  background: transparent;
  color: var(--color-accent-red);
  border: 1px solid var(--color-accent-red);
  border-radius: 4px;
  cursor: pointer;
  font-size: 14px;
  display: flex;
  align-items: center;
  justify-content: center;
}

.btn-remove:hover {
  background: rgba(243, 139, 168, 0.1);
}

.conflicts {
  margin: 8px 0;
}

.conflict-msg {
  color: var(--color-accent-red);
  font-size: 12px;
  padding: 4px 8px;
  background: rgba(243, 139, 168, 0.1);
  border-radius: 4px;
  margin-bottom: 4px;
}

.target-value-group {
  flex: 1;
  display: flex;
  gap: 4px;
}

.target-value-group .value-input {
  flex: 1;
}

.target-value-group .value-input.is-null {
  color: var(--color-accent-yellow);
  font-style: italic;
}

.btn-null {
  padding: 6px 10px;
  background: var(--color-bg-input);
  color: var(--color-text-secondary);
  border: 1px solid var(--color-border-subtle);
  border-radius: 4px;
  font-size: 11px;
  font-weight: 600;
  cursor: pointer;
  white-space: nowrap;
}

.btn-null.active {
  background: var(--color-accent-yellow);
  color: var(--color-on-accent);
  border-color: var(--color-accent-yellow);
}

.btn-null:hover:not(.active) {
  background: var(--color-text-tertiary);
}

.btn-special {
  padding: 6px 10px;
  background: var(--color-bg-input);
  color: var(--color-text-secondary);
  border: 1px solid var(--color-border-subtle);
  border-radius: 4px;
  font-size: 11px;
  font-weight: 600;
  cursor: pointer;
  white-space: nowrap;
}

.btn-special.active {
  background: rgba(166, 227, 161, 0.15);
  color: var(--color-accent-green);
  border-color: var(--color-accent-green);
}

.btn-special:hover:not(.active) {
  background: var(--color-text-tertiary);
}

.btn-add-rule {
  padding: 6px 14px;
  background: transparent;
  color: var(--color-accent-blue);
  border: 1px dashed var(--color-border-subtle);
  border-radius: 6px;
  font-size: 13px;
  cursor: pointer;
  margin-top: 4px;
}

.btn-add-rule:hover {
  background: rgba(137, 180, 250, 0.1);
  border-color: var(--color-accent-blue);
}
</style>
