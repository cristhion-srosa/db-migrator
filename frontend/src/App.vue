<script setup lang="ts">
import { ref, computed } from 'vue'
import ConnectionPage from './pages/ConnectionPage.vue'
import TableMappingPage from './pages/TableMappingPage.vue'
import ColumnMappingPage from './pages/ColumnMappingPage.vue'
import TransformRulesPage from './pages/TransformRulesPage.vue'
import MigrationPage from './pages/MigrationPage.vue'
import { useMapping } from './composables/useMapping'
import { useMigration } from './composables/useMigration'

const currentStep = ref(1)

const { tableMappings } = useMapping()

const hasMismatches = computed(() =>
  tableMappings.value.some(m =>
    m.columnMappings.some(cm => cm.hasMismatch)
  )
)

function next() {
  if (currentStep.value === 3 && !hasMismatches.value) {
    currentStep.value = 5
  } else {
    currentStep.value++
  }
}

function back() {
  if (currentStep.value === 5 && !hasMismatches.value) {
    currentStep.value = 3
  } else {
    currentStep.value--
  }
}

function exit() {
  useMigration().reset()
  currentStep.value = 1
}

const stepNames = ['Connect', 'Tables', 'Columns', 'Transforms', 'Migrate']
</script>

<template>
  <div class="app">
    <nav class="step-nav">
      <div
        v-for="(name, i) in stepNames"
        :key="i"
        class="step-indicator"
        :class="{
          active: currentStep === i + 1,
          completed: currentStep > i + 1,
        }"
      >
        <span class="step-number">{{ i + 1 }}</span>
        <span class="step-name">{{ name }}</span>
      </div>
    </nav>

    <main class="content">
      <ConnectionPage v-if="currentStep === 1" @next="next" />
      <TableMappingPage v-if="currentStep === 2" @next="next" @back="back" />
      <ColumnMappingPage v-if="currentStep === 3" @next="next" @back="back" />
      <TransformRulesPage v-if="currentStep === 4" @next="next" @back="back" />
      <MigrationPage v-if="currentStep === 5" @back="back" @exit="exit" />
    </main>
  </div>
</template>

<style>
* {
  margin: 0;
  padding: 0;
  box-sizing: border-box;
}

body {
  background: #181825;
  color: #cdd6f4;
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif;
}

.app {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
}

.step-nav {
  display: flex;
  justify-content: center;
  gap: 4px;
  padding: 16px 24px;
  background: #11111b;
  border-bottom: 1px solid #313244;
}

.step-indicator {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 16px;
  border-radius: 20px;
  color: #6c7086;
  font-size: 14px;
  transition: all 0.2s;
}

.step-indicator.active {
  background: #313244;
  color: #89b4fa;
}

.step-indicator.completed {
  color: #a6e3a1;
}

.step-number {
  width: 24px;
  height: 24px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 50%;
  font-size: 12px;
  font-weight: 700;
  background: #313244;
}

.step-indicator.active .step-number {
  background: #89b4fa;
  color: #1e1e2e;
}

.step-indicator.completed .step-number {
  background: #a6e3a1;
  color: #1e1e2e;
}

.step-name {
  font-weight: 500;
}

.content {
  flex: 1;
  padding: 32px 24px;
}
</style>
