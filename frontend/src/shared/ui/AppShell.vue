<script setup lang="ts">
import type { StepID } from '../../modules/workbench/types'
import { useLocale } from '../i18n/useLocale'

defineProps<{
  steps: StepID[]
  current: StepID
  maxReachableIndex: number
  notice?: { kind: string; message: string } | null
}>()

const emit = defineEmits<{
  select: [step: StepID]
  settings: []
  importPlan: []
  exportPlan: []
}>()

const { t } = useLocale()
</script>

<template>
  <div class="shell">
    <aside class="rail">
      <div class="brand">
        <span class="brand-mark">DB</span>
        <div>
          <strong>{{ t('brand.name') }}</strong>
          <small>{{ t('brand.tagline') }}</small>
        </div>
      </div>

      <nav class="step-list" :aria-label="t('nav.workflow')">
        <button
          v-for="(step, index) in steps"
          :key="step"
          class="step-link"
          :class="{ active: current === step }"
          :disabled="index > maxReachableIndex && steps.indexOf(current) < index"
          type="button"
          @click="emit('select', step)"
        >
          <span class="step-index">{{ index + 1 }}</span>
          <span>{{ t(`steps.${step}`) }}</span>
        </button>
      </nav>

      <button class="settings-link" type="button" @click="emit('settings')">
        {{ t('actions.settings') }}
      </button>
    </aside>

    <main class="workspace">
      <div class="top-actions">
        <button type="button" @click="emit('importPlan')">{{ t('actions.importPlan') }}</button>
        <button type="button" @click="emit('exportPlan')">{{ t('actions.exportPlan') }}</button>
      </div>
      <div v-if="notice" class="notice" :class="notice.kind" role="status">
        {{ notice.message }}
      </div>
      <slot />
    </main>
  </div>
</template>
