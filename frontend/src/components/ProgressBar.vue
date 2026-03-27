<script setup lang="ts">
import { computed } from 'vue'
import { useLocale } from '../composables/useLocale'
import type { MigrationProgress } from '../composables/useMigration'

const props = defineProps<{
  progress: MigrationProgress | null
}>()
const { t, formatNumber } = useLocale()

const percentage = computed(() => {
  if (!props.progress || props.progress.totalRows === 0) return 0
  return Math.round((props.progress.rowsProcessed / props.progress.totalRows) * 100)
})
</script>

<template>
  <div class="progress-container" v-if="progress">
    <div class="progress-info">
      <span class="table-name">{{ progress.currentTable }}</span>
      <span class="step-info">{{ t('progressBar.step', { current: formatNumber(progress.currentStep), total: formatNumber(progress.totalSteps) }) }}</span>
      <span class="row-info">{{ t('progressBar.rows', { processed: formatNumber(progress.rowsProcessed), total: formatNumber(progress.totalRows) }) }}</span>
    </div>
    <div class="progress-bar">
      <div class="progress-fill" :style="{ width: percentage + '%' }"></div>
    </div>
    <span class="percentage">{{ percentage }}%</span>
  </div>
</template>

<style scoped>
.progress-container {
  background: var(--color-bg-crust);
  border-radius: 8px;
  padding: 16px;
}

.progress-info {
  display: flex;
  justify-content: space-between;
  margin-bottom: 8px;
}

.table-name {
  color: var(--color-text-primary);
  font-weight: 600;
}

.step-info {
  color: var(--color-text-secondary);
  font-size: 13px;
}

.row-info {
  color: var(--color-text-secondary);
  font-size: 13px;
}

.progress-bar {
  height: 8px;
  background: var(--color-bg-surface-0);
  border-radius: 4px;
  overflow: hidden;
  margin-bottom: 4px;
}

.progress-fill {
  height: 100%;
  background: var(--color-accent-blue);
  border-radius: 4px;
  transition: width 0.3s ease;
}

.percentage {
  color: var(--color-accent-blue);
  font-size: 13px;
  font-weight: 600;
}
</style>
