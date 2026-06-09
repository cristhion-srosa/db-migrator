<script setup lang="ts">
import { computed } from 'vue'
import { useLocale } from '../composables/useLocale'
import type { TriggerInfo } from '../composables/useSchema'

const props = defineProps<{
  triggers?: TriggerInfo[] | null
}>()

const { t, formatNumber } = useLocale()

const triggerItems = computed(() => props.triggers || [])

function triggerKey(trigger: TriggerInfo, index: number): string {
  return `${trigger.table}:${trigger.name}:${index}`
}

function hasText(value?: string | null): boolean {
  return Boolean(value && value.trim().length > 0)
}

function formatEvents(events?: string[] | null): string {
  return events && events.length > 0
    ? events.join(', ')
    : t('connectionPage.triggerInventory.emptyValue')
}

function formatFunction(trigger: TriggerInfo): string {
  if (hasText(trigger.functionSchema) && hasText(trigger.functionName)) {
    return `${trigger.functionSchema}.${trigger.functionName}`
  }

  if (hasText(trigger.functionName)) {
    return trigger.functionName ?? t('connectionPage.triggerInventory.emptyValue')
  }

  if (hasText(trigger.functionSchema)) {
    return trigger.functionSchema ?? t('connectionPage.triggerInventory.emptyValue')
  }

  return t('connectionPage.triggerInventory.emptyValue')
}
</script>

<template>
  <section class="trigger-preview" aria-label="Origin trigger inventory preview">
    <div class="trigger-preview__header">
      <div>
        <h3>{{ t('connectionPage.triggerInventory.title') }}</h3>
        <p>{{ t('connectionPage.triggerInventory.subtitle') }}</p>
      </div>
      <span class="trigger-preview__count">
        {{ t('connectionPage.triggerInventory.count', { count: formatNumber(triggerItems.length) }) }}
      </span>
    </div>

    <div v-if="triggerItems.length === 0" class="trigger-preview__empty">
      <strong>{{ t('connectionPage.triggerInventory.emptyTitle') }}</strong>
      <p>{{ t('connectionPage.triggerInventory.emptyBody') }}</p>
    </div>

    <div v-else class="trigger-preview__list">
      <article
        v-for="(trigger, index) in triggerItems"
        :key="triggerKey(trigger, index)"
        class="trigger-card"
      >
        <div class="trigger-card__heading">
          <div>
            <h4>{{ trigger.name }}</h4>
            <p>{{ trigger.table }}</p>
          </div>
          <div class="trigger-card__badges">
            <span class="trigger-badge">{{ trigger.timing }}</span>
            <span class="trigger-badge">{{ formatEvents(trigger.events) }}</span>
          </div>
        </div>

        <dl class="trigger-card__meta">
          <div>
            <dt>{{ t('connectionPage.triggerInventory.metadata.table') }}</dt>
            <dd>{{ trigger.table }}</dd>
          </div>
          <div>
            <dt>{{ t('connectionPage.triggerInventory.metadata.timing') }}</dt>
            <dd>{{ trigger.timing }}</dd>
          </div>
          <div>
            <dt>{{ t('connectionPage.triggerInventory.metadata.events') }}</dt>
            <dd>{{ formatEvents(trigger.events) }}</dd>
          </div>
          <div>
            <dt>{{ t('connectionPage.triggerInventory.metadata.level') }}</dt>
            <dd>{{ trigger.level }}</dd>
          </div>
          <div v-if="hasText(trigger.enabledMode)">
            <dt>{{ t('connectionPage.triggerInventory.metadata.enabledMode') }}</dt>
            <dd>{{ trigger.enabledMode }}</dd>
          </div>
          <div v-if="hasText(trigger.functionName) || hasText(trigger.functionSchema)">
            <dt>{{ t('connectionPage.triggerInventory.metadata.function') }}</dt>
            <dd>{{ formatFunction(trigger) }}</dd>
          </div>
          <div v-if="hasText(trigger.definer)">
            <dt>{{ t('connectionPage.triggerInventory.metadata.definer') }}</dt>
            <dd>{{ trigger.definer }}</dd>
          </div>
          <div v-if="typeof trigger.actionOrder === 'number'">
            <dt>{{ t('connectionPage.triggerInventory.metadata.actionOrder') }}</dt>
            <dd>{{ formatNumber(trigger.actionOrder) }}</dd>
          </div>
        </dl>

        <div class="trigger-card__sql">
          <span>{{ t('connectionPage.triggerInventory.sourceSql') }}</span>
          <pre>{{ trigger.definitionSQL || t('connectionPage.triggerInventory.emptyValue') }}</pre>
        </div>
      </article>
    </div>
  </section>
</template>

<style scoped>
.trigger-preview {
  margin-top: 20px;
  padding: 20px;
  background: var(--color-bg-crust);
  border: 1px solid var(--color-bg-surface-0);
  border-radius: 12px;
}

.trigger-preview__header {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  align-items: flex-start;
}

.trigger-preview__header h3 {
  margin: 0;
  color: var(--color-text-primary);
}

.trigger-preview__header p {
  margin: 6px 0 0;
  color: var(--color-text-secondary);
  max-width: 60ch;
}

.trigger-preview__count {
  white-space: nowrap;
  padding: 6px 10px;
  border-radius: 999px;
  background: var(--color-bg-surface-0);
  color: var(--color-accent-blue);
  font-size: 13px;
  font-weight: 600;
}

.trigger-preview__empty {
  margin-top: 16px;
  padding: 16px;
  border-radius: 10px;
  background: var(--color-bg-surface-0);
}

.trigger-preview__empty strong {
  display: block;
  color: var(--color-text-primary);
}

.trigger-preview__empty p {
  margin: 8px 0 0;
  color: var(--color-text-secondary);
}

.trigger-preview__list {
  display: grid;
  gap: 16px;
  margin-top: 16px;
}

.trigger-card {
  padding: 16px;
  border-radius: 10px;
  background: var(--color-bg-surface-0);
  border: 1px solid var(--color-bg-surface-1);
}

.trigger-card__heading {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  align-items: flex-start;
}

.trigger-card__heading h4 {
  margin: 0;
  color: var(--color-text-primary);
}

.trigger-card__heading p {
  margin: 6px 0 0;
  color: var(--color-text-secondary);
}

.trigger-card__badges {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  justify-content: flex-end;
}

.trigger-badge {
  padding: 4px 10px;
  border-radius: 999px;
  background: var(--color-bg-surface-1);
  color: var(--color-text-secondary);
  font-size: 12px;
  font-weight: 600;
}

.trigger-card__meta {
  margin: 16px 0 0;
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 12px;
}

.trigger-card__meta div {
  min-width: 0;
}

.trigger-card__meta dt {
  font-size: 12px;
  font-weight: 700;
  color: var(--color-text-tertiary);
  text-transform: uppercase;
  letter-spacing: 0.04em;
}

.trigger-card__meta dd {
  margin: 4px 0 0;
  color: var(--color-text-primary);
  word-break: break-word;
}

.trigger-card__sql {
  margin-top: 16px;
}

.trigger-card__sql > span {
  display: inline-block;
  margin-bottom: 8px;
  font-size: 12px;
  font-weight: 700;
  color: var(--color-text-tertiary);
  text-transform: uppercase;
  letter-spacing: 0.04em;
}

.trigger-card__sql pre {
  margin: 0;
  padding: 12px;
  border-radius: 8px;
  background: var(--color-bg-mantle);
  color: var(--color-text-secondary);
  font-size: 12px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-word;
  max-height: 220px;
  overflow: auto;
}

@media (max-width: 700px) {
  .trigger-preview__header,
  .trigger-card__heading {
    flex-direction: column;
  }

  .trigger-card__badges {
    justify-content: flex-start;
  }
}
</style>
