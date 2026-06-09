<script setup lang="ts">
import PageHeader from '../../shared/ui/PageHeader.vue'
import { useLocale } from '../../shared/i18n/useLocale'
import { entity } from '../../../wailsjs/go/models'

defineProps<{
  mappings: entity.TableMapping[]
}>()

const emit = defineEmits<{
  suggest: [mapping: entity.TableMapping, column: entity.ColumnMapping]
  updateTransform: [mapping: entity.TableMapping, columnIndex: number, patch: Partial<entity.ColumnMapping>]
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
          <textarea
            :value="column.transformExpression || ''"
            :placeholder="t('transforms.expression')"
            @input="emit('updateTransform', mapping, (mapping.columnMappings || []).indexOf(column), { transformExpression: ($event.target as HTMLTextAreaElement).value })"
          ></textarea>
          <div class="rule-list">
            <div v-for="(rule, index) in column.transformRules || []" :key="index" class="rule-row">
              <input :value="rule.matchType" @input="rule.matchType = ($event.target as HTMLInputElement).value; emit('updateTransform', mapping, (mapping.columnMappings || []).indexOf(column), { transformRules: column.transformRules })" />
              <input :value="rule.originValue" @input="rule.originValue = ($event.target as HTMLInputElement).value; emit('updateTransform', mapping, (mapping.columnMappings || []).indexOf(column), { transformRules: column.transformRules })" />
              <input :value="rule.targetValue" @input="rule.targetValue = ($event.target as HTMLInputElement).value; emit('updateTransform', mapping, (mapping.columnMappings || []).indexOf(column), { transformRules: column.transformRules })" />
            </div>
            <button type="button" @click="emit('updateTransform', mapping, (mapping.columnMappings || []).indexOf(column), { transformRules: [...(column.transformRules || []), new entity.TransformRule({ matchType: 'exact', originValue: '', targetValue: '' })] })">
              {{ t('transforms.addRule') }}
            </button>
          </div>
        </div>
      </article>
    </div>

    <footer class="screen-actions">
      <button type="button" @click="emit('back')">{{ t('actions.back') }}</button>
      <button class="primary-action" type="button" @click="emit('next')">{{ t('actions.continue') }}</button>
    </footer>
  </section>
</template>
