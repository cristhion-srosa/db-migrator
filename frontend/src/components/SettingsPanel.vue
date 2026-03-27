<script setup lang="ts">
import { useConfig } from '../composables/useConfig'
import { useLocale } from '../composables/useLocale'
import { useTheme } from '../composables/useTheme'

const emit = defineEmits<{ close: [] }>()
const { config } = useConfig()
const { locale, languageOptions, t } = useLocale()
const { theme, toggleTheme } = useTheme()
</script>

<template>
  <div class="overlay" @click.self="emit('close')">
    <aside class="panel">
      <div class="panel-header">
        <h3>{{ t('settings.title') }}</h3>
        <button class="btn-close" @click="emit('close')">&times;</button>
      </div>

      <div class="panel-body">
        <div class="field-row">
          <label class="field-info">
            <span class="field-label">{{ t('settings.language.label') }}</span>
            <span class="field-desc">
              {{ t('settings.language.description') }}
            </span>
          </label>
          <select v-model="locale" class="field-input">
            <option
              v-for="option in languageOptions"
              :key="option.value"
              :value="option.value"
            >
              {{ option.label }}
            </option>
          </select>
        </div>

        <label class="toggle-row">
          <span class="toggle-info">
            <span class="toggle-label">{{ t('settings.theme.label') }}</span>
            <span class="toggle-desc">
              {{ t('settings.theme.description') }}
            </span>
          </span>
          <input
            type="checkbox"
            :checked="theme === 'light'"
            @change="toggleTheme()"
            class="toggle-input"
          />
        </label>

        <div class="separator"></div>

        <label class="toggle-row">
          <span class="toggle-info">
            <span class="toggle-label">{{ t('settings.wrapInTransaction.label') }}</span>
            <span class="toggle-desc">
              {{ t('settings.wrapInTransaction.description') }}
            </span>
          </span>
          <input
            type="checkbox"
            v-model="config.wrapInTransaction"
            class="toggle-input"
          />
        </label>

        <label class="toggle-row">
          <span class="toggle-info">
            <span class="toggle-label">{{ t('settings.preserveOriginIds.label') }}</span>
            <span class="toggle-desc">
              {{ t('settings.preserveOriginIds.description') }}
            </span>
          </span>
          <input
            type="checkbox"
            v-model="config.preserveOriginIDs"
            class="toggle-input"
          />
        </label>

        <div class="field-row">
          <label class="field-info">
            <span class="field-label">{{ t('settings.fetchBatchSize.label') }}</span>
            <span class="field-desc">
              {{ t('settings.fetchBatchSize.description') }}
            </span>
          </label>
          <input
            type="number"
            v-model.number="config.fetchBatchSize"
            class="field-input"
            min="1"
          />
        </div>

        <div class="field-row">
          <label class="field-info">
            <span class="field-label">{{ t('settings.insertBatchSize.label') }}</span>
            <span class="field-desc">
              {{ t('settings.insertBatchSize.description') }}
            </span>
          </label>
          <input
            type="number"
            v-model.number="config.insertBatchSize"
            class="field-input"
            min="1"
          />
        </div>
      </div>
    </aside>
  </div>
</template>

<style scoped>
.overlay {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.5);
  z-index: 100;
  display: flex;
  justify-content: flex-end;
}

.panel {
  width: min(420px, 100vw);
  background: var(--color-bg-crust);
  border-left: 1px solid var(--color-bg-surface-0);
  display: flex;
  flex-direction: column;
  height: 100%;
}

.panel-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px 20px;
  border-bottom: 1px solid var(--color-bg-surface-0);
}

.panel-header h3 {
  margin: 0;
  color: var(--color-text-primary);
  font-size: 18px;
}

.btn-close {
  background: none;
  border: none;
  color: var(--color-text-tertiary);
  font-size: 24px;
  cursor: pointer;
  padding: 0 4px;
  line-height: 1;
}

.btn-close:hover {
  color: var(--color-text-primary);
}

.panel-body {
  padding: 20px;
  overflow-y: auto;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.separator {
  height: 1px;
  background: var(--color-bg-surface-0);
}

.toggle-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: start;
  gap: 12px;
  cursor: pointer;
  padding: 12px;
  border-radius: 8px;
  background: var(--color-bg-surface-0);
}

.toggle-row:hover {
  background: var(--color-bg-surface-1);
}

.toggle-info {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.toggle-label {
  color: var(--color-text-primary);
  font-weight: 600;
  font-size: 14px;
}

.toggle-desc {
  color: var(--color-text-secondary);
  font-size: 12px;
  line-height: 1.4;
}

.toggle-input {
  width: 18px;
  height: 18px;
  accent-color: var(--color-accent-blue);
  cursor: pointer;
  flex-shrink: 0;
  margin-top: 2px;
}

.field-row {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px;
  border-radius: 8px;
  background: var(--color-bg-surface-0);
}

.field-info {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.field-label {
  color: var(--color-text-primary);
  font-weight: 600;
  font-size: 14px;
}

.field-desc {
  color: var(--color-text-secondary);
  font-size: 12px;
  line-height: 1.4;
}

.field-input {
  width: 100%;
  padding: 8px 10px;
  border-radius: 6px;
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-input);
  color: var(--color-text-primary);
  font-size: 14px;
  outline: none;
  box-sizing: border-box;
}

.field-input:focus {
  border-color: var(--color-accent-blue);
}
</style>
