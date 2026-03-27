<script setup lang="ts">
import { computed, ref } from 'vue'
import { useLocale } from '../composables/useLocale'
import type { ConnectionStatus } from '../composables/useConnection'
import { entity } from '../../wailsjs/go/models'

const props = defineProps<{
  label: string
  status: ConnectionStatus
  connected: boolean
  error: string
  loading: boolean
}>()

const emit = defineEmits<{
  connect: [config: entity.ConnectionConfig]
}>()
const { t } = useLocale()

const statusLabel = computed(() => {
  switch (props.status) {
    case 'connecting':
      return t('connectionForm.connecting')
    case 'loading_metadata':
      return t('connectionForm.loadingMetadata')
    case 'ready':
      return t('connectionForm.connected')
    default:
      return t('connectionForm.notConnected')
  }
})

const buttonLabel = computed(() => {
  switch (props.status) {
    case 'connecting':
      return t('connectionForm.connecting')
    case 'loading_metadata':
      return t('connectionForm.loadingMetadata')
    case 'ready':
      return t('connectionForm.connected')
    default:
      return t('connectionForm.connect')
  }
})

const config = ref(new entity.ConnectionConfig({
  host: 'localhost',
  port: 3306,
  user: '',
  password: '',
  database: '',
  driver: 'mysql',
}))

function onDriverChange() {
  if (config.value.driver === 'mysql') {
    config.value.port = 3306
  } else {
    config.value.port = 5432
  }
}

function onSubmit() {
  emit('connect', new entity.ConnectionConfig(config.value))
}
</script>

<template>
  <div class="connection-form">
    <h3>{{ label }}</h3>

    <div
      class="status-badge"
      :class="{
        connected: status === 'ready',
        pending: status === 'connecting' || status === 'loading_metadata',
      }"
    >
      {{ statusLabel }}
    </div>

    <div class="form-group">
      <label>{{ t('connectionForm.driver') }}</label>
      <select v-model="config.driver" @change="onDriverChange">
        <option value="mysql">MySQL</option>
        <option value="postgres">PostgreSQL</option>
      </select>
    </div>

    <div class="form-group">
      <label>{{ t('connectionForm.host') }}</label>
      <input v-model="config.host" type="text" placeholder="localhost" />
    </div>

    <div class="form-group">
      <label>{{ t('connectionForm.port') }}</label>
      <input v-model.number="config.port" type="number" />
    </div>

    <div class="form-group">
      <label>{{ t('connectionForm.user') }}</label>
      <input v-model="config.user" type="text" placeholder="root" />
    </div>

    <div class="form-group">
      <label>{{ t('connectionForm.password') }}</label>
      <input v-model="config.password" type="password" />
    </div>

    <div class="form-group">
      <label>{{ t('connectionForm.database') }}</label>
      <input v-model="config.database" type="text" placeholder="mydb" />
    </div>

    <div v-if="error" class="error-message">{{ error }}</div>

    <button @click="onSubmit" :disabled="loading || connected" class="btn-connect">
      {{ buttonLabel }}
    </button>
  </div>
</template>

<style scoped>
.connection-form {
  background: var(--color-bg-crust);
  border-radius: 8px;
  padding: 20px;
  min-width: 300px;
}

h3 {
  margin: 0 0 12px 0;
  color: var(--color-text-primary);
}

.status-badge {
  display: inline-block;
  padding: 4px 12px;
  border-radius: 12px;
  font-size: 12px;
  margin-bottom: 16px;
  background: var(--color-bg-surface-1);
  color: var(--color-text-overlay);
}

.status-badge.connected {
  background: var(--color-accent-green);
  color: var(--color-on-accent);
}

.status-badge.pending {
  background: rgba(137, 180, 250, 0.18);
  color: var(--color-accent-blue);
}

.form-group {
  margin-bottom: 12px;
}

.form-group label {
  display: block;
  font-size: 13px;
  color: var(--color-text-secondary);
  margin-bottom: 4px;
}

.form-group input,
.form-group select {
  width: 100%;
  padding: 8px 12px;
  background: var(--color-bg-input);
  border: 1px solid var(--color-border-subtle);
  border-radius: 6px;
  color: var(--color-text-primary);
  font-size: 14px;
  box-sizing: border-box;
}

.form-group input:focus,
.form-group select:focus {
  outline: none;
  border-color: var(--color-accent-blue);
}

.error-message {
  color: var(--color-accent-red);
  font-size: 13px;
  margin-bottom: 12px;
  padding: 8px;
  background: rgba(243, 139, 168, 0.1);
  border-radius: 4px;
}

.btn-connect {
  width: 100%;
  padding: 10px;
  background: var(--color-accent-blue);
  color: var(--color-on-accent);
  border: none;
  border-radius: 6px;
  font-size: 14px;
  font-weight: 600;
  cursor: pointer;
}

.btn-connect:hover:not(:disabled) {
  background: var(--color-accent-blue-hover);
}

.btn-connect:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}
</style>
