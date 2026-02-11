<script setup lang="ts">
import { computed } from 'vue'
import type { MigrationProgress } from '../composables/useMigration'

const props = defineProps<{
  progress: MigrationProgress | null
}>()

const percentage = computed(() => {
  if (!props.progress || props.progress.totalRows === 0) return 0
  return Math.round((props.progress.rowsProcessed / props.progress.totalRows) * 100)
})
</script>

<template>
  <div class="progress-container" v-if="progress">
    <div class="progress-info">
      <span class="table-name">{{ progress.currentTable }}</span>
      <span class="step-info">Step {{ progress.currentStep }} / {{ progress.totalSteps }}</span>
      <span class="row-info">{{ progress.rowsProcessed.toLocaleString() }} / {{ progress.totalRows.toLocaleString() }} rows</span>
    </div>
    <div class="progress-bar">
      <div class="progress-fill" :style="{ width: percentage + '%' }"></div>
    </div>
    <span class="percentage">{{ percentage }}%</span>
  </div>
</template>

<style scoped>
.progress-container {
  background: #1e1e2e;
  border-radius: 8px;
  padding: 16px;
}

.progress-info {
  display: flex;
  justify-content: space-between;
  margin-bottom: 8px;
}

.table-name {
  color: #cdd6f4;
  font-weight: 600;
}

.step-info {
  color: #a6adc8;
  font-size: 13px;
}

.row-info {
  color: #a6adc8;
  font-size: 13px;
}

.progress-bar {
  height: 8px;
  background: #313244;
  border-radius: 4px;
  overflow: hidden;
  margin-bottom: 4px;
}

.progress-fill {
  height: 100%;
  background: #89b4fa;
  border-radius: 4px;
  transition: width 0.3s ease;
}

.percentage {
  color: #89b4fa;
  font-size: 13px;
  font-weight: 600;
}
</style>
