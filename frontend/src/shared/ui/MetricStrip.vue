<script setup lang="ts">
defineProps<{
  items: Array<{ label: string; value: string | number; tone?: string }>
}>()
</script>

<template>
  <section class="metric-strip">
    <div v-for="item in items" :key="item.label" class="metric" :class="item.tone">
      <span>{{ item.label }}</span>
      <strong>{{ item.value }}</strong>
    </div>
  </section>
</template>
