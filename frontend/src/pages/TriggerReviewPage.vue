<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { ReviewTriggers } from '../../wailsjs/go/main/MigratorService'
import { entity } from '../../wailsjs/go/models'
import { useLocale } from '../composables/useLocale'
import { useMapping } from '../composables/useMapping'
import { useSchema } from '../composables/useSchema'
import { useTriggers } from '../composables/useTriggers'

const { t, formatNumber } = useLocale()
const { tableMappings } = useMapping()
const { draftTargetSchema } = useSchema()
const {
  triggerMigrations,
  triggerReviews,
  reviewingTriggers,
  triggerReviewRun,
  triggerReviewError,
  triggerReviewStale,
  updateTriggerMigration,
  resetTriggerSQL,
  setTriggerReviewResult,
  setTriggerReviewError,
} = useTriggers()

const emit = defineEmits<{
  next: []
  back: []
}>()

const selectedTriggerID = ref('')

const reviewsByID = computed(() =>
  new Map(triggerReviews.value.map(review => [review.triggerId, review])),
)

const selectedTrigger = computed(() =>
  triggerMigrations.value.find(trigger => trigger.id === selectedTriggerID.value) || null,
)

const selectedReview = computed(() => {
  if (!selectedTrigger.value) return null
  return reviewsByID.value.get(selectedTrigger.value.id) || null
})

const summaryCards = computed(() => {
  const total = triggerMigrations.value.length
  const kept = triggerMigrations.value.filter(trigger => trigger.keep).length
  const ready = triggerMigrations.value.filter(trigger => {
    const review = reviewsByID.value.get(trigger.id)
    return trigger.keep && !!review && review.compatible
  }).length
  const blocked = triggerMigrations.value.filter(trigger => {
    const review = reviewsByID.value.get(trigger.id)
    return trigger.keep && !!review?.blocking
  }).length

  return [
    { key: 'total', label: t('triggerReviewPage.summary.total'), value: formatNumber(total) },
    { key: 'kept', label: t('triggerReviewPage.summary.kept'), value: formatNumber(kept) },
    { key: 'ready', label: t('triggerReviewPage.summary.ready'), value: formatNumber(ready) },
    { key: 'blocked', label: t('triggerReviewPage.summary.blocked'), value: formatNumber(blocked) },
  ]
})

const blockingKeptTriggers = computed(() =>
  triggerMigrations.value.filter(trigger => {
    const review = reviewsByID.value.get(trigger.id)
    return trigger.keep && !!review?.blocking
  }),
)

const canProceed = computed(() => {
  if (reviewingTriggers.value) return false
  if (triggerMigrations.value.length === 0) return true
  if (!triggerReviewRun.value) return false
  if (!!triggerReviewError.value.trim()) return false
  if (triggerReviewStale.value) return false
  return blockingKeptTriggers.value.length === 0
})

watch(
  () => triggerMigrations.value.map(trigger => trigger.id),
  (ids) => {
    if (ids.length === 0) {
      selectedTriggerID.value = ''
      return
    }
    if (!ids.includes(selectedTriggerID.value)) {
      selectedTriggerID.value = ids[0]
    }
  },
  { immediate: true },
)

onMounted(() => {
  if (triggerMigrations.value.length > 0 && !triggerReviewRun.value) {
    void runTriggerReview()
  }
})

async function runTriggerReview() {
  reviewingTriggers.value = true

  try {
    const result = await ReviewTriggers(
      triggerMigrations.value,
      tableMappings.value,
      draftTargetSchema.value || new entity.TargetSchemaDraft({ tables: [] }),
    )
    setTriggerReviewResult(result)
  } catch (error) {
    setTriggerReviewError(formatError(error))
  } finally {
    reviewingTriggers.value = false
  }
}

function statusLabel(trigger: entity.TriggerMigration): string {
  const review = reviewsByID.value.get(trigger.id)
  if (!trigger.keep) return t('triggerReviewPage.statuses.excluded')
  if (triggerReviewStale.value && review) return t('triggerReviewPage.statuses.stale')
  if (!review) return t('triggerReviewPage.statuses.pending')
  if (review.blocking) return t('triggerReviewPage.statuses.blocked')
  return t('triggerReviewPage.statuses.ready')
}

function statusTone(trigger: entity.TriggerMigration): string {
  const review = reviewsByID.value.get(trigger.id)
  if (!trigger.keep) return 'excluded'
  if (triggerReviewStale.value && review) return 'stale'
  if (!review) return 'pending'
  if (review.blocking) return 'blocked'
  return 'ready'
}

function proofLabel(review: entity.TriggerReview | null): string {
  switch (review?.proofStatus) {
    case 'passed':
      return t('triggerReviewPage.proofStatuses.passed')
    case 'failed':
      return t('triggerReviewPage.proofStatuses.failed')
    default:
      return t('triggerReviewPage.proofStatuses.skipped')
  }
}

function formatFunction(trigger: entity.TriggerMigration): string {
  if (trigger.functionSchema && trigger.functionName) {
    return `${trigger.functionSchema}.${trigger.functionName}`
  }
  return trigger.functionName || trigger.functionSchema || t('triggerReviewPage.emptyValue')
}

function onKeepChange(id: string, event: Event) {
  const input = event.target as HTMLInputElement | null
  updateTriggerMigration(id, { keep: !!input?.checked })
}

function onSQLInput(id: string, event: Event) {
  const input = event.target as HTMLTextAreaElement | null
  updateTriggerMigration(id, { sql: input?.value || '' })
}

function formatError(error: unknown): string {
  if (typeof error === 'string' && error.trim()) return error
  if (error instanceof Error && error.message.trim()) return error.message
  if (error && typeof error === 'object' && 'message' in error) {
    const message = String((error as { message?: unknown }).message || '').trim()
    if (message) return message
  }
  return t('triggerReviewPage.reviewFailedGeneric')
}
</script>

<template>
  <div class="trigger-review-page">
    <div class="trigger-review-page__header">
      <div>
        <h2>{{ t('triggerReviewPage.title') }}</h2>
        <p>{{ t('triggerReviewPage.subtitle') }}</p>
      </div>

      <button
        class="btn-review"
        :disabled="reviewingTriggers"
        @click="runTriggerReview"
      >
        {{ reviewingTriggers ? t('triggerReviewPage.reviewing') : t('triggerReviewPage.runReview') }}
      </button>
    </div>

    <div class="trigger-review-page__summary">
      <article
        v-for="card in summaryCards"
        :key="card.key"
        class="summary-card"
      >
        <span>{{ card.label }}</span>
        <strong>{{ card.value }}</strong>
      </article>
    </div>

    <div v-if="triggerMigrations.length === 0" class="empty-state">
      <strong>{{ t('triggerReviewPage.emptyTitle') }}</strong>
      <p>{{ t('triggerReviewPage.emptyBody') }}</p>
    </div>

    <template v-else>
      <div v-if="triggerReviewStale && triggerReviewRun" class="review-banner review-banner--warning">
        {{ t('triggerReviewPage.staleNotice') }}
      </div>

      <div v-if="triggerReviewError" class="review-banner review-banner--error">
        {{ triggerReviewError }}
      </div>

      <div class="trigger-workspace">
        <aside class="trigger-list">
          <button
            v-for="trigger in triggerMigrations"
            :key="trigger.id"
            type="button"
            class="trigger-list__item"
            :class="{
              'is-selected': selectedTriggerID === trigger.id,
              [`tone-${statusTone(trigger)}`]: true,
            }"
            @click="selectedTriggerID = trigger.id"
          >
            <div class="trigger-list__title-row">
              <strong>{{ trigger.name }}</strong>
              <span class="trigger-list__status">{{ statusLabel(trigger) }}</span>
            </div>
            <span>{{ trigger.originTable }}</span>
          </button>
        </aside>

        <section v-if="selectedTrigger" class="trigger-detail">
          <div class="trigger-detail__header">
            <div>
              <h3>{{ selectedTrigger.name }}</h3>
              <p>{{ selectedTrigger.originTable }}</p>
            </div>

            <label class="keep-toggle">
              <input
                type="checkbox"
                :checked="selectedTrigger.keep"
                @change="onKeepChange(selectedTrigger.id, $event)"
              >
              <span>{{ t('triggerReviewPage.keepLabel') }}</span>
            </label>
          </div>

          <dl class="trigger-metadata">
            <div>
              <dt>{{ t('triggerReviewPage.metadata.originTable') }}</dt>
              <dd>{{ selectedTrigger.originTable }}</dd>
            </div>
            <div>
              <dt>{{ t('triggerReviewPage.metadata.targetTable') }}</dt>
              <dd>{{ selectedReview?.targetTable || selectedTrigger.targetTable || t('triggerReviewPage.emptyValue') }}</dd>
            </div>
            <div>
              <dt>{{ t('triggerReviewPage.metadata.timing') }}</dt>
              <dd>{{ selectedTrigger.timing }}</dd>
            </div>
            <div>
              <dt>{{ t('triggerReviewPage.metadata.events') }}</dt>
              <dd>{{ (selectedTrigger.events || []).join(', ') || t('triggerReviewPage.emptyValue') }}</dd>
            </div>
            <div>
              <dt>{{ t('triggerReviewPage.metadata.level') }}</dt>
              <dd>{{ selectedTrigger.level }}</dd>
            </div>
            <div v-if="selectedTrigger.functionName || selectedTrigger.functionSchema">
              <dt>{{ t('triggerReviewPage.metadata.function') }}</dt>
              <dd>{{ formatFunction(selectedTrigger) }}</dd>
            </div>
            <div v-if="selectedTrigger.definer">
              <dt>{{ t('triggerReviewPage.metadata.definer') }}</dt>
              <dd>{{ selectedTrigger.definer }}</dd>
            </div>
            <div v-if="typeof selectedTrigger.actionOrder === 'number'">
              <dt>{{ t('triggerReviewPage.metadata.actionOrder') }}</dt>
              <dd>{{ formatNumber(selectedTrigger.actionOrder) }}</dd>
            </div>
            <div v-if="selectedTrigger.enabledMode">
              <dt>{{ t('triggerReviewPage.metadata.enabledMode') }}</dt>
              <dd>{{ selectedTrigger.enabledMode }}</dd>
            </div>
          </dl>

          <div class="trigger-editor">
            <div class="trigger-editor__header">
              <div>
                <h4>{{ t('triggerReviewPage.editorTitle') }}</h4>
                <p>{{ t('triggerReviewPage.editorHint') }}</p>
              </div>
              <button class="btn-secondary" @click="resetTriggerSQL(selectedTrigger.id)">
                {{ t('triggerReviewPage.resetSql') }}
              </button>
            </div>

            <textarea
              :value="selectedTrigger.sql"
              class="trigger-editor__textarea"
              spellcheck="false"
              @input="onSQLInput(selectedTrigger.id, $event)"
            />
          </div>

          <div class="trigger-review-panel">
            <div class="trigger-review-panel__section">
              <div class="trigger-review-panel__heading">
                <h4>{{ t('triggerReviewPage.proofTitle') }}</h4>
                <span class="proof-badge" :class="`proof-badge--${selectedReview?.proofStatus || 'skipped'}`">
                  {{ proofLabel(selectedReview) }}
                </span>
              </div>
              <p>{{ selectedReview?.proofMessage || t('triggerReviewPage.proofStatuses.notRun') }}</p>
            </div>

            <div class="trigger-review-panel__section">
              <h4>{{ t('triggerReviewPage.reviewTitle') }}</h4>
              <ul v-if="selectedReview?.issues?.length" class="issue-list">
                <li
                  v-for="issue in selectedReview.issues"
                  :key="`${issue.code}-${issue.message}`"
                  class="issue-item"
                  :class="`severity-${issue.severity}`"
                >
                  <strong>{{ issue.severity.toUpperCase() }}</strong>
                  <span>{{ issue.message }}</span>
                </li>
              </ul>
              <p v-else>{{ t('triggerReviewPage.noIssues') }}</p>
            </div>
          </div>
        </section>
      </div>
    </template>

    <div class="actions">
      <button class="btn-secondary" @click="emit('back')">
        {{ t('triggerReviewPage.back') }}
      </button>
      <button class="btn-next" :disabled="!canProceed" @click="emit('next')">
        {{ t('triggerReviewPage.next') }}
      </button>
    </div>
  </div>
</template>

<style scoped>
.trigger-review-page {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.trigger-review-page__header {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  align-items: flex-start;
}

.trigger-review-page__header h2 {
  margin: 0;
}

.trigger-review-page__header p {
  margin-top: 6px;
  color: var(--color-text-secondary);
  max-width: 760px;
}

.trigger-review-page__summary {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
}

.summary-card {
  padding: 16px;
  border-radius: 12px;
  background: var(--color-bg-crust);
  border: 1px solid var(--color-border-subtle);
}

.summary-card span {
  display: block;
  color: var(--color-text-secondary);
  font-size: 13px;
}

.summary-card strong {
  display: block;
  margin-top: 8px;
  font-size: 28px;
}

.review-banner,
.empty-state {
  border-radius: 12px;
  padding: 14px 16px;
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-crust);
}

.review-banner--warning {
  border-color: rgba(249, 226, 175, 0.38);
  color: var(--color-accent-yellow);
}

.review-banner--error {
  border-color: rgba(243, 139, 168, 0.38);
  color: var(--color-accent-red);
}

.empty-state strong {
  display: block;
  margin-bottom: 6px;
}

.empty-state p {
  color: var(--color-text-secondary);
}

.trigger-workspace {
  display: grid;
  grid-template-columns: minmax(260px, 320px) minmax(0, 1fr);
  gap: 18px;
  min-height: 560px;
}

.trigger-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.trigger-list__item {
  width: 100%;
  text-align: left;
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-crust);
  color: inherit;
  border-radius: 12px;
  padding: 14px;
  cursor: pointer;
}

.trigger-list__item.is-selected {
  border-color: var(--color-accent-blue);
  box-shadow: 0 0 0 1px rgba(137, 180, 250, 0.28);
}

.trigger-list__item span {
  display: block;
  margin-top: 6px;
  color: var(--color-text-secondary);
  font-size: 13px;
}

.trigger-list__title-row {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  align-items: center;
}

.trigger-list__status {
  font-size: 12px;
  color: var(--color-text-tertiary);
}

.trigger-list__item.tone-ready .trigger-list__status {
  color: var(--color-accent-green);
}

.trigger-list__item.tone-blocked .trigger-list__status {
  color: var(--color-accent-red);
}

.trigger-list__item.tone-stale .trigger-list__status {
  color: var(--color-accent-yellow);
}

.trigger-list__item.tone-excluded .trigger-list__status {
  color: var(--color-text-secondary);
}

.trigger-detail {
  display: flex;
  flex-direction: column;
  gap: 18px;
  padding: 18px;
  border-radius: 16px;
  background: var(--color-bg-crust);
  border: 1px solid var(--color-border-subtle);
}

.trigger-detail__header {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  align-items: flex-start;
}

.trigger-detail__header h3 {
  margin: 0;
}

.trigger-detail__header p {
  margin-top: 4px;
  color: var(--color-text-secondary);
}

.keep-toggle {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 14px;
}

.trigger-metadata {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}

.trigger-metadata div {
  padding: 12px;
  border-radius: 10px;
  background: rgba(49, 50, 68, 0.64);
}

.trigger-metadata dt {
  font-size: 12px;
  text-transform: uppercase;
  letter-spacing: 0.04em;
  color: var(--color-text-tertiary);
}

.trigger-metadata dd {
  margin-top: 6px;
  color: var(--color-text-primary);
}

.trigger-editor,
.trigger-review-panel__section {
  padding: 16px;
  border-radius: 12px;
  background: rgba(49, 50, 68, 0.64);
  border: 1px solid var(--color-border-subtle);
}

.trigger-editor__header,
.trigger-review-panel__heading {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  align-items: flex-start;
}

.trigger-editor__header h4,
.trigger-review-panel__section h4 {
  margin: 0;
}

.trigger-editor__header p,
.trigger-review-panel__section p {
  margin-top: 6px;
  color: var(--color-text-secondary);
}

.trigger-editor__textarea {
  width: 100%;
  min-height: 280px;
  margin-top: 14px;
  padding: 14px;
  border-radius: 10px;
  border: 1px solid var(--color-border-subtle);
  background: var(--color-bg-mantle);
  color: var(--color-text-primary);
  font-family: 'SFMono-Regular', 'Menlo', 'Monaco', monospace;
  font-size: 13px;
  line-height: 1.5;
  resize: vertical;
}

.trigger-review-panel {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}

.proof-badge {
  display: inline-flex;
  align-items: center;
  padding: 4px 10px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 600;
}

.proof-badge--passed {
  background: rgba(166, 227, 161, 0.16);
  color: var(--color-accent-green);
}

.proof-badge--failed {
  background: rgba(243, 139, 168, 0.16);
  color: var(--color-accent-red);
}

.proof-badge--skipped {
  background: rgba(249, 226, 175, 0.16);
  color: var(--color-accent-yellow);
}

.issue-list {
  list-style: none;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.issue-item {
  display: flex;
  gap: 12px;
  align-items: flex-start;
  padding: 10px 12px;
  border-radius: 10px;
}

.issue-item strong {
  font-size: 11px;
  letter-spacing: 0.04em;
}

.issue-item.severity-error {
  background: rgba(243, 139, 168, 0.12);
  color: var(--color-accent-red);
}

.issue-item.severity-warning {
  background: rgba(249, 226, 175, 0.12);
  color: var(--color-accent-yellow);
}

.issue-item.severity-info {
  background: rgba(137, 180, 250, 0.12);
  color: var(--color-accent-blue);
}

.actions {
  display: flex;
  justify-content: space-between;
  gap: 12px;
}

.btn-review,
.btn-next,
.btn-secondary {
  border: none;
  border-radius: 10px;
  padding: 12px 18px;
  cursor: pointer;
  font-weight: 600;
}

.btn-review,
.btn-next {
  background: var(--color-accent-blue);
  color: var(--color-on-accent);
}

.btn-secondary {
  background: var(--color-bg-surface-0);
  color: var(--color-text-primary);
}

.btn-next:disabled,
.btn-review:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

@media (max-width: 1080px) {
  .trigger-workspace {
    grid-template-columns: 1fr;
  }

  .trigger-review-panel,
  .trigger-review-page__summary,
  .trigger-metadata {
    grid-template-columns: 1fr;
  }
}
</style>
