<script setup lang="ts">
import { useLocale } from '../composables/useLocale'

const { t } = useLocale()

const emit = defineEmits<{
  start: []
  import: []
}>()
</script>

<template>
  <section class="start-page">
    <div class="hero">
      <p class="eyebrow">{{ t('startPage.eyebrow') }}</p>
      <h1>{{ t('startPage.title') }}</h1>
      <p class="subtitle">{{ t('startPage.subtitle') }}</p>

      <div class="actions">
        <button class="btn-primary" @click="emit('start')">
          {{ t('startPage.startNew') }}
        </button>
        <button class="btn-secondary" @click="emit('import')">
          {{ t('startPage.importPlan') }}
        </button>
      </div>

      <p class="hint">{{ t('startPage.hint') }}</p>
    </div>
  </section>
</template>

<style scoped>
.start-page {
  min-height: calc(100vh - 120px);
  display: grid;
  place-items: center;
}

.hero {
  width: min(760px, 100%);
  background:
    radial-gradient(circle at top right, rgba(137, 180, 250, 0.18), transparent 36%),
    radial-gradient(circle at bottom left, rgba(166, 227, 161, 0.12), transparent 32%),
    var(--color-bg-crust);
  border: 1px solid var(--color-bg-surface-0);
  border-radius: 20px;
  padding: 40px;
  box-shadow: 0 20px 60px rgba(0, 0, 0, 0.18);
}

.eyebrow {
  color: var(--color-accent-blue);
  font-size: 12px;
  font-weight: 700;
  letter-spacing: 0.08em;
  text-transform: uppercase;
  margin-bottom: 12px;
}

h1 {
  font-size: clamp(32px, 5vw, 52px);
  line-height: 1.02;
  margin: 0;
  max-width: 12ch;
}

.subtitle {
  color: var(--color-text-secondary);
  font-size: 18px;
  line-height: 1.5;
  margin-top: 16px;
  max-width: 44ch;
}

.actions {
  display: flex;
  gap: 14px;
  flex-wrap: wrap;
  margin-top: 28px;
}

.btn-primary,
.btn-secondary {
  border: none;
  border-radius: 12px;
  cursor: pointer;
  font-size: 15px;
  font-weight: 700;
  padding: 14px 22px;
}

.btn-primary {
  background: var(--color-accent-green);
  color: var(--color-on-accent);
}

.btn-secondary {
  background: var(--color-bg-surface-1);
  color: var(--color-text-primary);
}

.hint {
  color: var(--color-text-tertiary);
  font-size: 13px;
  margin-top: 18px;
}

@media (max-width: 640px) {
  .hero {
    padding: 28px 22px;
    border-radius: 16px;
  }

  .actions {
    flex-direction: column;
  }
}
</style>
