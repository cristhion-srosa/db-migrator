<script setup lang="ts">
import { entity } from '../../../wailsjs/go/models'
import PageHeader from '../../shared/ui/PageHeader.vue'
import type { ConnectionSlot } from '../workbench/types'
import { useLocale } from '../../shared/i18n/useLocale'

defineProps<{
  origin: ConnectionSlot
  target: ConnectionSlot
}>()

const emit = defineEmits<{
  connect: [slot: 'origin' | 'target']
  next: []
}>()

const { t, formatNumber } = useLocale()

function updateDriver(slot: ConnectionSlot, driver: string) {
  slot.config = new entity.ConnectionConfig({
    ...slot.config,
    driver,
    port: driver === 'postgres' ? 5432 : 3306,
  })
}
</script>

<template>
  <section class="module-screen connection-screen">
    <PageHeader :eyebrow="t('steps.connect')" :title="t('connection.title')" :description="t('connection.description')" />

    <div class="connection-grid">
      <article v-for="slotName in ['origin', 'target']" :key="slotName" class="console-panel connection-card">
        <h2>{{ t(`connection.${slotName}`) }}</h2>
        <div class="driver-switch">
          <button
            v-for="driver in ['mysql', 'postgres']"
            :key="driver"
            type="button"
            :class="{ active: (slotName === 'origin' ? origin : target).config.driver === driver }"
            @click="updateDriver(slotName === 'origin' ? origin : target, driver)"
          >
            {{ driver }}
          </button>
        </div>
        <div class="form-grid">
          <label>{{ t('fields.host') }}<input v-model="(slotName === 'origin' ? origin : target).config.host" /></label>
          <label>{{ t('fields.port') }}<input v-model.number="(slotName === 'origin' ? origin : target).config.port" type="number" /></label>
          <label>{{ t('fields.user') }}<input v-model="(slotName === 'origin' ? origin : target).config.user" /></label>
          <label>{{ t('fields.password') }}<input v-model="(slotName === 'origin' ? origin : target).config.password" type="password" /></label>
          <label class="wide">{{ t('fields.database') }}<input v-model="(slotName === 'origin' ? origin : target).config.database" /></label>
        </div>
        <button class="primary-action" type="button" @click="emit('connect', slotName as 'origin' | 'target')">
          {{ (slotName === 'origin' ? origin : target).busy ? t('actions.connecting') : t('actions.connect') }}
        </button>
        <p v-if="(slotName === 'origin' ? origin : target).error" class="error-line">
          {{ (slotName === 'origin' ? origin : target).error }}
        </p>
        <p v-if="(slotName === 'origin' ? origin : target).connected" class="success-line">
          {{ t('connection.tables', { count: formatNumber((slotName === 'origin' ? origin : target).schema?.tables?.length || 0) }) }}
        </p>
      </article>
    </div>

    <footer class="screen-actions">
      <button class="primary-action" type="button" :disabled="!origin.connected || !target.connected" @click="emit('next')">
        {{ t('actions.continue') }}
      </button>
    </footer>
  </section>
</template>
