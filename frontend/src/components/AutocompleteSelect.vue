<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import { useLocale } from '../composables/useLocale'

export interface SelectOption {
  value: string
  label: string
  detail?: string
}

const props = defineProps<{
  options: SelectOption[]
  modelValue: string
  placeholder?: string
  disabled?: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const query = ref('')
const open = ref(false)
const highlightIndex = ref(0)
const inputRef = ref<HTMLInputElement>()
const { t } = useLocale()

const selectedLabel = computed(() => {
  const opt = props.options.find(o => o.value === props.modelValue)
  return opt?.label ?? ''
})

// Show current selection label when not actively searching
watch(() => props.modelValue, () => {
  if (!open.value) {
    query.value = selectedLabel.value
  }
})

const filtered = computed(() => {
  const q = query.value.toLowerCase()
  if (!q) return props.options
  return props.options.filter(o =>
    o.label.toLowerCase().includes(q) ||
    (o.detail && o.detail.toLowerCase().includes(q))
  )
})

function onFocus() {
  open.value = true
  query.value = ''
  highlightIndex.value = 0
}

function onBlur() {
  // Delay to allow click on option
  setTimeout(() => {
    open.value = false
    query.value = selectedLabel.value
  }, 150)
}

function onInput(e: Event) {
  query.value = (e.target as HTMLInputElement).value
  highlightIndex.value = 0
  open.value = true
}

function selectOption(opt: SelectOption) {
  emit('update:modelValue', opt.value)
  query.value = opt.label
  open.value = false
}

function onKeydown(e: KeyboardEvent) {
  if (!open.value) return

  switch (e.key) {
    case 'ArrowDown':
      e.preventDefault()
      highlightIndex.value = Math.min(highlightIndex.value + 1, filtered.value.length - 1)
      break
    case 'ArrowUp':
      e.preventDefault()
      highlightIndex.value = Math.max(highlightIndex.value - 1, 0)
      break
    case 'Enter':
    case 'Tab':
      if (filtered.value[highlightIndex.value]) {
        e.preventDefault()
        selectOption(filtered.value[highlightIndex.value])
      }
      break
    case 'Escape':
      open.value = false
      query.value = selectedLabel.value
      break
  }
}
</script>

<template>
  <div class="autocomplete-select">
    <input
      ref="inputRef"
      type="text"
      :value="open ? query : selectedLabel"
      :placeholder="placeholder"
      :disabled="disabled"
      @focus="onFocus"
      @blur="onBlur"
      @input="onInput"
      @keydown="onKeydown"
      autocomplete="off"
    />
    <div v-if="open && filtered.length > 0" class="dropdown">
      <div
        v-for="(opt, i) in filtered"
        :key="opt.value"
        class="option"
        :class="{ highlighted: i === highlightIndex }"
        @mousedown.prevent="selectOption(opt)"
        @mouseenter="highlightIndex = i"
      >
        <span class="option-label">{{ opt.label }}</span>
        <span v-if="opt.detail" class="option-detail">{{ opt.detail }}</span>
      </div>
    </div>
    <div v-if="open && filtered.length === 0" class="dropdown">
      <div class="no-results">{{ t('autocompleteSelect.noMatches') }}</div>
    </div>
  </div>
</template>

<style scoped>
.autocomplete-select {
  position: relative;
  width: 100%;
}

.autocomplete-select input {
  width: 100%;
  padding: 8px 12px;
  background: var(--color-bg-input);
  border: 1px solid var(--color-border-subtle);
  border-radius: 6px;
  color: var(--color-text-primary);
  font-size: 14px;
  box-sizing: border-box;
}

.autocomplete-select input:focus {
  outline: none;
  border-color: var(--color-accent-blue);
}

.autocomplete-select input:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.dropdown {
  position: absolute;
  top: 100%;
  left: 0;
  right: 0;
  max-height: 200px;
  overflow-y: auto;
  background: var(--color-bg-input);
  border: 1px solid var(--color-border-subtle);
  border-top: none;
  border-radius: 0 0 6px 6px;
  z-index: 100;
}

.option {
  padding: 8px 12px;
  cursor: pointer;
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.option.highlighted {
  background: var(--color-bg-surface-1);
}

.option-label {
  color: var(--color-text-primary);
  font-size: 14px;
}

.option-detail {
  color: var(--color-text-tertiary);
  font-size: 12px;
  margin-left: 8px;
}

.no-results {
  padding: 8px 12px;
  color: var(--color-text-tertiary);
  font-style: italic;
  font-size: 13px;
}
</style>
