<script setup lang="ts">
import PageHeader from '../../shared/ui/PageHeader.vue'
import MetricStrip from '../../shared/ui/MetricStrip.vue'
import { useLocale } from '../../shared/i18n/useLocale'
import { entity } from '../../../wailsjs/go/models'
import type { RuntimeLog, RuntimeProgress } from '../workbench/types'

defineProps<{
  issues: entity.ValidationIssue[]
  busy: boolean
  logs: RuntimeLog[]
  progress: RuntimeProgress | null
}>()

const emit = defineEmits<{
  run: []
  next: []
  back: []
  updateIssue: [issueID: string, patch: Partial<entity.ValidationIssue>]
  applyResolutions: []
}>()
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
      <div v-if="progress" class="progress-line">
        {{ progress.phase || progress.table || 'validation' }} · {{ formatNumber(progress.current || 0) }} / {{ formatNumber(progress.total || 0) }}
      </div>
      <div v-if="issues.length === 0" class="empty-state">{{ t('validation.empty') }}</div>
      <div v-for="issue in issues" :key="issue.issueId" class="issue-row" :class="{ blocking: issue.blocking }">
        <span class="issue-type">{{ issue.issueType }}</span>
        <strong>{{ issue.originTable }} → {{ issue.targetTable }}</strong>
        <p>{{ issue.message }}</p>
        <small>{{ formatNumber(issue.affectedRows) }} {{ t('metrics.rows') }}</small>
        <div v-if="issue.allowedResolutions?.length" class="resolution-row">
          <select :value="issue.resolution" @change="emit('updateIssue', issue.issueId, { resolution: ($event.target as HTMLSelectElement).value })">
            <option value="">{{ t('validation.chooseResolution') }}</option>
            <option v-for="resolution in issue.allowedResolutions" :key="resolution" :value="resolution">{{ resolution }}</option>
          </select>
          <input
            v-if="issue.resolution === 'default_value'"
            :placeholder="t('validation.defaultValue')"
            :value="issue.defaultValue"
            @input="emit('updateIssue', issue.issueId, { defaultValue: ($event.target as HTMLInputElement).value })"
          />
        </div>
      </div>
    </article>

    <article v-if="logs.length" class="console-panel log-console">
      <h2>{{ t('logs.title') }}</h2>
      <div v-for="log in logs" :key="`${log.timestamp}-${log.message}`" class="log-row" :class="log.level">
        <span>{{ log.level }}</span>
        <p>{{ log.message }}</p>
      </div>
    </article>

    <footer class="screen-actions">
      <button type="button" @click="emit('back')">{{ t('actions.back') }}</button>
      <button type="button" @click="emit('run')">{{ busy ? t('actions.running') : t('validation.run') }}</button>
      <button type="button" :disabled="!issues.some(issue => issue.resolution)" @click="emit('applyResolutions')">{{ t('validation.apply') }}</button>
      <button class="primary-action" type="button" :disabled="issues.some(issue => issue.blocking)" @click="emit('next')">{{ t('actions.continue') }}</button>
    </footer>
  </section>
</template>
