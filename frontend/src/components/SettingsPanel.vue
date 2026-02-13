<script setup lang="ts">
import { useConfig } from '../composables/useConfig'

const emit = defineEmits<{ close: [] }>()
const { config } = useConfig()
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
  width: 380px;
  background: #1e1e2e;
  border-left: 1px solid #313244;
  display: flex;
  flex-direction: column;
  height: 100%;
}

.panel-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px 20px;
  border-bottom: 1px solid #313244;
}

.panel-header h3 {
  margin: 0;
  color: #cdd6f4;
  font-size: 18px;
}

.btn-close {
  background: none;
  border: none;
  color: #6c7086;
  font-size: 24px;
  cursor: pointer;
  padding: 0 4px;
  line-height: 1;
}

.btn-close:hover {
  color: #cdd6f4;
}

.panel-body {
  padding: 20px;
  overflow-y: auto;
  flex: 1;
}

.toggle-row {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  cursor: pointer;
  padding: 12px;
  border-radius: 8px;
  background: #313244;
}

.toggle-row:hover {
  background: #45475a;
}

.toggle-info {
  display: flex;
  flex-direction: column;
  gap: 4px;
  flex: 1;
}

.toggle-label {
  color: #cdd6f4;
  font-weight: 600;
  font-size: 14px;
}

.toggle-desc {
  color: #a6adc8;
  font-size: 12px;
  line-height: 1.4;
}

.toggle-input {
  width: 18px;
  height: 18px;
  accent-color: #89b4fa;
  cursor: pointer;
  flex-shrink: 0;
  margin-top: 2px;
}
</style>
