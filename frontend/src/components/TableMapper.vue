<script setup lang="ts">
import { ref, computed, watch } from 'vue'
import { useLocale } from '../composables/useLocale'
import { entity } from '../../wailsjs/go/models'
import AutocompleteSelect from './AutocompleteSelect.vue'
import type { SelectOption } from './AutocompleteSelect.vue'

const props = defineProps<{
  originTables: entity.TableInfo[]
  targetTables: Array<entity.TableInfo | entity.TargetTableDraft>
  mappings: entity.TableMapping[]
}>()

const emit = defineEmits<{
  add: [mapping: { originTable: string; targetTable: string }]
  remove: [id: string]
  createTarget: [originTable: string]
  edit: [targetTable: string]
}>()

const selectedOrigin = ref('')
const selectedTarget = ref('')
const { t, formatNumber } = useLocale()

const mappedOriginTables = computed(() =>
  new Set(props.mappings.map(m => m.originTable))
)

const originOptions = computed<SelectOption[]>(() =>
  props.originTables
    .filter(table => !mappedOriginTables.value.has(table.name))
    .map(table => ({
      value: table.name,
      label: table.name,
      detail: t('tableMapper.rows', { count: formatNumber(table.rowCount) }),
    }))
)

const targetOptions = computed<SelectOption[]>(() =>
  props.targetTables.map(table => ({
    value: table.name,
    label: table.name,
  }))
)

function createTargetFromOrigin() {
  if (!selectedOrigin.value) return
  emit('createTarget', selectedOrigin.value)
  selectedOrigin.value = ''
  selectedTarget.value = ''
}

// Auto-add when both selections are made
watch([selectedOrigin, selectedTarget], ([origin, target]) => {
  if (origin && target) {
    emit('add', { originTable: origin, targetTable: target })
    selectedOrigin.value = ''
    selectedTarget.value = ''
  }
}, { flush: 'post' })
</script>

<template>
  <div class="table-mapper">
    <div class="add-mapping">
      <div class="select-group">
        <label>{{ t('tableMapper.originTable') }}</label>
        <AutocompleteSelect
          v-model="selectedOrigin"
          :options="originOptions"
          :placeholder="t('tableMapper.originPlaceholder')"
        />
      </div>

      <span class="arrow">→</span>

      <div class="select-group">
        <label>{{ t('tableMapper.targetTable') }}</label>
        <AutocompleteSelect
          v-model="selectedTarget"
          :options="targetOptions"
          :placeholder="t('tableMapper.targetPlaceholder')"
        />
      </div>

      <button
        class="btn-create-target"
        :disabled="!selectedOrigin"
        @click="createTargetFromOrigin"
      >
        {{ t('tableMapper.createTargetFromOrigin') }}
      </button>
    </div>

    <div v-if="mappings.length > 0" class="mapping-list">
      <h4>{{ t('tableMapper.mappingsTitle') }}</h4>
      <div v-for="m in mappings" :key="m.id" class="mapping-item">
        <span class="origin">{{ m.originTable }}</span>
        <span class="arrow">→</span>
        <span class="target">{{ m.targetTable }}</span>
        <span class="col-count">{{ t('tableMapper.columnsMapped', { count: formatNumber(m.columnMappings.length) }) }}</span>
        <button @click="emit('edit', m.targetTable)" class="btn-edit">{{ t('tableMapper.editTarget') }}</button>
        <button @click="emit('remove', m.id)" class="btn-remove">{{ t('common.remove') }}</button>
      </div>
    </div>

    <div v-else class="empty-state">
      {{ t('tableMapper.empty') }}
    </div>
  </div>
</template>

<style scoped>
.table-mapper {
  background: var(--color-bg-crust);
  border-radius: 8px;
  padding: 20px;
}

.add-mapping {
  display: flex;
  align-items: flex-end;
  gap: 12px;
  margin-bottom: 20px;
  flex-wrap: wrap;
}

.select-group {
  flex: 1;
  min-width: 200px;
}

.select-group label {
  display: block;
  font-size: 13px;
  color: var(--color-text-secondary);
  margin-bottom: 4px;
}

.arrow {
  color: var(--color-accent-blue);
  font-size: 20px;
  padding-bottom: 4px;
}

.mapping-list h4 {
  color: var(--color-text-primary);
  margin: 0 0 12px 0;
}

.mapping-item {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 16px;
  background: var(--color-bg-surface-0);
  border-radius: 6px;
  margin-bottom: 8px;
}

.btn-create-target,
.btn-edit {
  padding: 8px 14px;
  background: var(--color-bg-surface-0);
  color: var(--color-text-primary);
  border: none;
  border-radius: 6px;
  cursor: pointer;
}

.btn-create-target:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.mapping-item .origin,
.mapping-item .target {
  color: var(--color-text-primary);
  font-weight: 500;
}

.col-count {
  color: var(--color-text-secondary);
  font-size: 12px;
  margin-left: auto;
}

.btn-remove {
  padding: 4px 12px;
  background: var(--color-accent-red);
  color: var(--color-on-accent);
  border: none;
  border-radius: 4px;
  font-size: 12px;
  cursor: pointer;
}

.empty-state {
  color: var(--color-text-tertiary);
  text-align: center;
  padding: 40px;
}
</style>
