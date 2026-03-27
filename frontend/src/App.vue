<script setup lang="ts">
import { computed, ref } from 'vue'
import ConnectionPage from './pages/ConnectionPage.vue'
import TableMappingPage from './pages/TableMappingPage.vue'
import ColumnMappingPage from './pages/ColumnMappingPage.vue'
import TransformRulesPage from './pages/TransformRulesPage.vue'
import MigrationPage from './pages/MigrationPage.vue'
import SettingsPanel from './components/SettingsPanel.vue'
import { useMigration } from './composables/useMigration'
import { useConfig } from './composables/useConfig'
import { useLocale } from './composables/useLocale'
import './composables/useTheme'

const currentStep = ref(1)
const showSettings = ref(false)
const { t } = useLocale()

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

const stepNames = computed(() => [
  t('app.steps.connect'),
  t('app.steps.tables'),
  t('app.steps.columns'),
  t('app.steps.review'),
  t('app.steps.migrate'),
])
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
      <button class="btn-settings" @click="showSettings = true" :title="t('app.settingsButtonTitle')">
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
:root {
  --color-bg-base: #181825;
  --color-bg-mantle: #11111b;
  --color-bg-crust: #1e1e2e;
  --color-bg-surface-0: #313244;
  --color-bg-surface-1: #45475a;
  --color-bg-surface-2: #585b70;
  --color-text-primary: #cdd6f4;
  --color-text-secondary: #a6adc8;
  --color-text-tertiary: #6c7086;
  --color-text-overlay: #bac2de;
  --color-accent-blue: #89b4fa;
  --color-accent-blue-hover: #74c7ec;
  --color-accent-green: #a6e3a1;
  --color-accent-teal: #94e2d5;
  --color-accent-red: #f38ba8;
  --color-accent-orange: #fab387;
  --color-accent-yellow: #f9e2af;
  --color-accent-purple: #cba6f7;
  --color-accent-purple-light: #b4befe;
  --color-accent-pink: #f5c2e7;
  --color-on-accent: #1e1e2e;
  --color-bg-input: #585b70;
  --color-border-subtle: #45475a;
}

[data-theme="light"] {
  --color-bg-base: #eff1f5;
  --color-bg-mantle: #e6e9ef;
  --color-bg-crust: #dce0e8;
  --color-bg-surface-0: #ccd0da;
  --color-bg-surface-1: #bcc0cc;
  --color-bg-surface-2: #acb0be;
  --color-text-primary: #4c4f69;
  --color-text-secondary: #5c5f77;
  --color-text-tertiary: #6c6f85;
  --color-text-overlay: #7c7f93;
  --color-accent-blue: #1e66f5;
  --color-accent-blue-hover: #04a5e5;
  --color-accent-green: #40a02b;
  --color-accent-teal: #209fb5;
  --color-accent-red: #d20f39;
  --color-accent-orange: #fe640b;
  --color-accent-yellow: #df8e1d;
  --color-accent-purple: #8839ef;
  --color-accent-purple-light: #7287fd;
  --color-accent-pink: #ea76cb;
  --color-on-accent: #eff1f5;
  --color-bg-input: #eff1f5;
  --color-border-subtle: #9ca0b0;
}

* {
  margin: 0;
  padding: 0;
  box-sizing: border-box;
}

body {
  background: var(--color-bg-base);
  color: var(--color-text-primary);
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
  background: var(--color-bg-mantle);
  border-bottom: 1px solid var(--color-bg-surface-0);
  position: relative;
}

.btn-settings {
  position: absolute;
  right: 24px;
  background: none;
  border: 1px solid var(--color-bg-surface-0);
  color: var(--color-text-tertiary);
  cursor: pointer;
  padding: 8px;
  border-radius: 8px;
  display: flex;
  align-items: center;
  justify-content: center;
  transition: all 0.2s;
}

.btn-settings:hover {
  color: var(--color-accent-blue);
  border-color: var(--color-accent-blue);
}

.step-indicator {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 16px;
  border-radius: 20px;
  color: var(--color-text-tertiary);
  font-size: 14px;
  transition: all 0.2s;
}

.step-indicator.active {
  background: var(--color-bg-surface-0);
  color: var(--color-accent-blue);
}

.step-indicator.completed {
  color: var(--color-accent-green);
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
  background: var(--color-bg-surface-0);
}

.step-indicator.active .step-number {
  background: var(--color-accent-blue);
  color: var(--color-on-accent);
}

.step-indicator.completed .step-number {
  background: var(--color-accent-green);
  color: var(--color-on-accent);
}

.step-name {
  font-weight: 500;
}

.content {
  flex: 1;
  padding: 32px 24px;
}
</style>
