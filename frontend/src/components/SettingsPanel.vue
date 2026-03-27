<script setup lang="ts">
import { useConfig } from '../composables/useConfig'
import { useTheme } from '../composables/useTheme'

const emit = defineEmits<{ close: [] }>()
const { config } = useConfig()
const { theme, toggleTheme } = useTheme()
</script>

<template>
  <div class="overlay" @click.self="emit('close')">
    <aside class="panel">
      <div class="panel-header">
        <h3>Settings</h3>
        <button class="btn-close" @click="emit('close')">&times;</button>
      </div>

      <div class="panel-body">
        <label class="toggle-row">
          <span class="toggle-info">
            <span class="toggle-label">Light mode</span>
            <span class="toggle-desc">
              Switch between dark and light color themes.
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
            <span class="toggle-label">Wrap migration in transaction</span>
            <span class="toggle-desc">
              Recommended. Wraps the entire migration in a single transaction.
              If any step fails or you cancel the migration, all changes to the
              target database are rolled back, leaving it unchanged.
              Uses more memory on the database server for large migrations.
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
            <span class="toggle-label">Preserve origin IDs</span>
            <span class="toggle-desc">
              When enabled, rows migrated from a single origin table keep
              their original primary key values in the target. Disabled by
              default. Automatically regenerates IDs when multiple origin
              tables merge into one target, when the primary key column type
              differs, or when a UUID generation strategy is configured.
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
            <span class="field-label">Fetch batch size</span>
            <span class="field-desc">
              Rows read from the origin database per round trip. Increasing
              reduces network round trips but uses more memory. Decreasing uses
              less memory but is slower.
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
            <span class="field-label">Insert batch size</span>
            <span class="field-desc">
              Rows written to the target database per statement. Increasing is
              faster but uses more memory and creates larger transactions.
              Decreasing is safer for tables with large rows.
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
