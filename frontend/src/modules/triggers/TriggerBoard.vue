<script setup lang="ts">
import PageHeader from '../../shared/ui/PageHeader.vue'
import { useLocale } from '../../shared/i18n/useLocale'
import { entity } from '../../../wailsjs/go/models'

defineProps<{
  triggers: entity.TriggerMigration[]
  review: entity.TriggerReviewResult | null
  busy: boolean
}>()

const emit = defineEmits<{ review: []; next: []; back: [] }>()
const { t } = useLocale()
</script>

<template>
  <section class="module-screen trigger-screen">
    <PageHeader :eyebrow="t('steps.triggers')" :title="t('triggers.title')" :description="t('triggers.description')" />

    <div class="trigger-board">
      <label v-for="trigger in triggers" :key="trigger.id" class="trigger-card">
        <input v-model="trigger.keep" type="checkbox" />
        <span>{{ trigger.timing }} / {{ trigger.events?.join(', ') }}</span>
        <strong>{{ trigger.name }}</strong>
        <small>{{ trigger.originTable }}</small>
      </label>
    </div>

    <article v-if="review" class="console-panel">
      <h2>{{ t('triggers.review') }}</h2>
      <div v-for="item in review.reviews || []" :key="item.triggerId" class="review-row" :class="{ blocking: item.blocking }">
        <strong>{{ item.name }}</strong>
        <span>{{ item.originTable }} → {{ item.targetTable || '—' }}</span>
        <span class="proof-pill" :class="item.proofStatus">{{ item.proofStatus }}</span>
        <small>{{ item.proofMessage }}</small>
        <div v-if="item.issues?.length" class="trigger-issues">
          <p v-for="issue in item.issues" :key="`${item.triggerId}-${issue.code}-${issue.message}`" :class="issue.severity">
            <strong>{{ issue.severity }}</strong> {{ issue.message }}
          </p>
        </div>
      </div>
    </article>

    <footer class="screen-actions">
      <button type="button" @click="emit('back')">{{ t('actions.back') }}</button>
      <button type="button" @click="emit('review')">{{ busy ? t('actions.running') : t('triggers.review') }}</button>
      <button class="primary-action" type="button" @click="emit('next')">{{ t('actions.continue') }}</button>
    </footer>
  </section>
</template>
