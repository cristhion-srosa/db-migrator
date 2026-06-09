<script setup lang="ts">
import PageHeader from '../../shared/ui/PageHeader.vue'
import { useLocale } from '../../shared/i18n/useLocale'
import { entity } from '../../../wailsjs/go/models'

defineProps<{
  mappings: entity.TableMapping[]
}>()

const emit = defineEmits<{
  suggest: [mapping: entity.TableMapping, column: entity.ColumnMapping]
  next: []
  back: []
}>()

const { t } = useLocale()
</script>

<template>
  <section class="module-screen transform-screen">
    <PageHeader :eyebrow="t('steps.transforms')" :title="t('transforms.title')" :description="t('transforms.description')" />

    <div class="transform-grid">
      <article v-for="mapping in mappings" :key="mapping.id" class="console-panel transform-table">
        <h2>{{ mapping.originTable }} → {{ mapping.targetTable }}</h2>
        <div
          v-for="column in mapping.columnMappings || []"
          :key="`${mapping.id}-${column.originColumn}-${column.targetColumn}`"
          class="transform-row"
          :class="{ mismatch: column.hasMismatch, active: column.transformsEnabled || column.transformRules?.length }"
        >
          <div>
            <strong>{{ column.originColumn }} → {{ column.targetColumn }}</strong>
            <small>{{ column.originType }} → {{ column.targetType }}</small>
          </div>
          <button type="button" @click="emit('suggest', mapping, column)">
            {{ column.transformRules?.length ? t('transforms.refresh') : t('transforms.suggest') }}
          </button>
        </div>
      </article>
    </div>

    <footer class="screen-actions">
      <button type="button" @click="emit('back')">{{ t('actions.back') }}</button>
      <button class="primary-action" type="button" @click="emit('next')">{{ t('actions.continue') }}</button>
    </footer>
  </section>
</template>
