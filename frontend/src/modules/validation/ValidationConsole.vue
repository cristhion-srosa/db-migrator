<script setup lang="ts">
import PageHeader from '../../shared/ui/PageHeader.vue'
import MetricStrip from '../../shared/ui/MetricStrip.vue'
import { useLocale } from '../../shared/i18n/useLocale'
import { entity } from '../../../wailsjs/go/models'

defineProps<{
  issues: entity.ValidationIssue[]
  busy: boolean
}>()

const emit = defineEmits<{ run: []; next: []; back: [] }>()
const { t, formatNumber } = useLocale()
</script>

<template>
  <section class="module-screen validation-screen">
    <PageHeader :eyebrow="t('steps.validation')" :title="t('validation.title')" :description="t('validation.description')" />
    <MetricStrip :items="[
      { label: t('metrics.issues'), value: formatNumber(issues.length), tone: issues.length ? 'warn' : '' },
      { label: t('metrics.blocking'), value: formatNumber(issues.filter(issue => issue.blocking).length), tone: issues.some(issue => issue.blocking) ? 'danger' : '' },
      { label: t('metrics.actionable'), value: formatNumber(issues.filter(issue => issue.allowedResolutions?.length).length) },
    ]" />

    <article class="console-panel validation-ledger">
      <div v-if="issues.length === 0" class="empty-state">{{ t('validation.empty') }}</div>
      <div v-for="issue in issues" :key="issue.issueId" class="issue-row" :class="{ blocking: issue.blocking }">
        <span class="issue-type">{{ issue.issueType }}</span>
        <strong>{{ issue.originTable }} → {{ issue.targetTable }}</strong>
        <p>{{ issue.message }}</p>
        <small>{{ formatNumber(issue.affectedRows) }} {{ t('metrics.rows') }}</small>
      </div>
    </article>

    <footer class="screen-actions">
      <button type="button" @click="emit('back')">{{ t('actions.back') }}</button>
      <button type="button" @click="emit('run')">{{ busy ? t('actions.running') : t('validation.run') }}</button>
      <button class="primary-action" type="button" :disabled="issues.some(issue => issue.blocking)" @click="emit('next')">{{ t('actions.continue') }}</button>
    </footer>
  </section>
</template>
