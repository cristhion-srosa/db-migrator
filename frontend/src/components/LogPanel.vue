<script setup lang="ts">
import { ref, watch, nextTick } from 'vue'
import type { LogEntry } from '../composables/useMigration'

const props = defineProps<{
  logs: LogEntry[]
}>()

const logContainer = ref<HTMLElement | null>(null)
const expandedRows = ref<Set<number>>(new Set())

watch(() => props.logs.length, async () => {
  await nextTick()
  if (logContainer.value) {
    logContainer.value.scrollTop = logContainer.value.scrollHeight
  }
})

function toggleExpand(index: number) {
  if (expandedRows.value.has(index)) {
    expandedRows.value.delete(index)
  } else {
    expandedRows.value.add(index)
  }
}

function formatTime(timestamp: string): string {
  try {
    return new Date(timestamp).toLocaleTimeString()
  } catch {
    return timestamp
  }
}
</script>

<template>
  <div class="log-panel" ref="logContainer">
    <div
      v-for="(entry, i) in logs"
      :key="i"
      class="log-entry"
      :class="'level-' + entry.level"
    >
      <span class="log-time">{{ formatTime(entry.timestamp) }}</span>
      <span class="log-level">{{ entry.level.toUpperCase() }}</span>
      <span class="log-table" v-if="entry.table">{{ entry.table }}</span>
      <span class="log-row" v-if="entry.row">Row #{{ entry.row }}</span>
      <span class="log-message">{{ entry.message }}</span>
      <button
        v-if="entry.data"
        @click="toggleExpand(i)"
        class="btn-expand"
      >
        {{ expandedRows.has(i) ? 'Hide data' : 'Show data' }}
      </button>
      <pre v-if="entry.data && expandedRows.has(i)" class="log-data">{{ entry.data }}</pre>
    </div>
    <div v-if="logs.length === 0" class="empty-log">
      Waiting for migration to start...
    </div>
  </div>
</template>

<style scoped>
.log-panel {
  background: var(--color-bg-mantle);
  border-radius: 8px;
  padding: 12px;
  max-height: 400px;
  overflow-y: auto;
  font-family: 'Courier New', monospace;
  font-size: 13px;
}

.log-entry {
  padding: 4px 8px;
  border-radius: 4px;
  margin-bottom: 2px;
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: baseline;
}

.level-info {
  color: var(--color-text-secondary);
}

.level-warn {
  color: var(--color-accent-yellow);
  background: rgba(249, 226, 175, 0.05);
}

.level-error {
  color: var(--color-accent-red);
  background: rgba(243, 139, 168, 0.1);
}

.log-time {
  color: var(--color-text-tertiary);
  min-width: 70px;
}

.log-level {
  font-weight: 700;
  min-width: 50px;
}

.log-table {
  color: var(--color-accent-blue);
}

.log-row {
  color: var(--color-accent-purple);
}

.log-message {
  flex: 1;
}

.btn-expand {
  padding: 2px 8px;
  background: var(--color-bg-surface-0);
  color: var(--color-accent-blue);
  border: none;
  border-radius: 3px;
  font-size: 11px;
  cursor: pointer;
}

.log-data {
  width: 100%;
  padding: 8px;
  background: var(--color-bg-crust);
  border-radius: 4px;
  color: var(--color-accent-green);
  font-size: 12px;
  overflow-x: auto;
  white-space: pre-wrap;
  word-break: break-all;
  margin: 4px 0 0 0;
}

.empty-log {
  color: var(--color-text-tertiary);
  text-align: center;
  padding: 40px;
}
</style>
