<script setup lang="ts">
import { ref } from 'vue'
import ConnectionPage from './pages/ConnectionPage.vue'
import TableMappingPage from './pages/TableMappingPage.vue'
import ColumnMappingPage from './pages/ColumnMappingPage.vue'
import TransformRulesPage from './pages/TransformRulesPage.vue'
import MigrationPage from './pages/MigrationPage.vue'
import SettingsPanel from './components/SettingsPanel.vue'
import { useMigration } from './composables/useMigration'
import { useConfig } from './composables/useConfig'

const currentStep = ref(1)
const showSettings = ref(false)

function next() {
  currentStep.value++
}

function back() {
  currentStep.value--
}

function exit() {
  useMigration().reset()
  useConfig().resetConfig()
  currentStep.value = 1
}

const stepNames = ['Connect', 'Tables', 'Columns', 'Review', 'Migrate']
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
      <button class="btn-settings" @click="showSettings = true" title="Settings">
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="12" cy="12" r="3"/>
          <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.68a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/>
        </svg>
      </button>
    </nav>

    <SettingsPanel v-if="showSettings" @close="showSettings = false" />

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
  align-items: center;
  gap: 4px;
  padding: 16px 24px;
  background: #11111b;
  border-bottom: 1px solid #313244;
  position: relative;
}

.btn-settings {
  position: absolute;
  right: 24px;
  background: none;
  border: 1px solid #313244;
  color: #6c7086;
  cursor: pointer;
  padding: 8px;
  border-radius: 8px;
  display: flex;
  align-items: center;
  justify-content: center;
  transition: all 0.2s;
}

.btn-settings:hover {
  color: #89b4fa;
  border-color: #89b4fa;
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
