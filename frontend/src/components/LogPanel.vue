<script setup lang="ts">
import { computed, ref, watch, nextTick } from 'vue'
import { useLocale } from '../composables/useLocale'
import type { LogEntry } from '../composables/useMigration'

const props = defineProps<{
  logs: LogEntry[]
  stepLabels?: Record<string, string>
}>()

const logContainer = ref<HTMLElement | null>(null)
const expandedRows = ref<Set<number>>(new Set())
const { t, formatTime } = useLocale()

watch(() => props.logs.length, async () => {
  await nextTick()
  if (logContainer.value) {
    logContainer.value.scrollTop = logContainer.value.scrollHeight
  }
})

watch(
  () => props.logs.map(entry => entry.id),
  (ids) => {
    const validIDs = new Set(ids)
    const nextExpanded = new Set(
      [...expandedRows.value].filter(id => validIDs.has(id)),
    )

    if (nextExpanded.size !== expandedRows.value.size) {
      expandedRows.value = nextExpanded
    }
  },
  { immediate: true },
)

function toggleExpand(id: number) {
  const nextExpanded = new Set(expandedRows.value)
  if (nextExpanded.has(id)) {
    nextExpanded.delete(id)
  } else {
    nextExpanded.add(id)
  }
  expandedRows.value = nextExpanded
}

const hasStepGroups = computed(() =>
  props.logs.some(entry => !!entry.stepId),
)

const groupedLogs = computed(() => {
  if (!hasStepGroups.value) {
    return [{
      id: 'all',
      label: '',
      entries: props.logs,
    }]
  }

  const groups: Array<{ id: string; label: string; entries: LogEntry[] }> = []
  const groupMap = new Map<string, { id: string; label: string; entries: LogEntry[] }>()

  for (const entry of props.logs) {
    const groupID = entry.stepId || 'general'
    let group = groupMap.get(groupID)
    if (!group) {
      const label = entry.stepId
        ? props.stepLabels?.[entry.stepId] || entry.stepId
        : t('logPanel.general')
      group = { id: groupID, label, entries: [] }
      groupMap.set(groupID, group)
      groups.push(group)
    }
    group.entries.push(entry)
  }

  return groups
})

</script>

<template>
  <div class="log-panel" ref="logContainer">
    <div
      v-for="group in groupedLogs"
      :key="group.id"
      class="log-group"
    >
      <div v-if="hasStepGroups" class="log-group-title">{{ group.label }}</div>
      <div
        v-for="entry in group.entries"
        :key="entry.id"
        class="log-entry"
        :class="'level-' + entry.level"
      >
        <span class="log-time">{{ formatTime(entry.timestamp) }}</span>
        <span class="log-level">{{ entry.level.toUpperCase() }}</span>
        <span class="log-table" v-if="entry.table">{{ entry.table }}</span>
        <span class="log-row" v-if="entry.row">{{ t('logPanel.row', { row: entry.row }) }}</span>
        <span class="log-message">{{ entry.message }}</span>
        <button
          v-if="entry.data"
          @click="toggleExpand(entry.id)"
          class="btn-expand"
        >
          {{ expandedRows.has(entry.id) ? t('logPanel.hideData') : t('logPanel.showData') }}
        </button>
        <pre v-if="entry.data && expandedRows.has(entry.id)" class="log-data">{{ entry.data }}</pre>
      </div>
    </div>
    <div v-if="logs.length === 0" class="empty-log">
      {{ t('logPanel.waiting') }}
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

.log-group + .log-group {
  margin-top: 12px;
  padding-top: 12px;
  border-top: 1px solid var(--color-border-subtle);
}

.log-group-title {
  margin: 0 0 8px 4px;
  color: var(--color-text-primary);
  font-size: 12px;
  font-weight: 700;
  letter-spacing: 0.04em;
  text-transform: uppercase;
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
