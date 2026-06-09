<script setup lang="ts">
import { useLocale } from '../../shared/i18n/useLocale'
import { useTheme, type InterfaceStyle, type ThemeMode } from '../../shared/theme/useTheme'
import { entity } from '../../../wailsjs/go/models'

defineProps<{ config: entity.MigrationConfig }>()
const emit = defineEmits<{ close: [] }>()
const { t, locale, languageOptions } = useLocale()
const { theme, interfaceStyle, setTheme, setInterfaceStyle } = useTheme()
const styles: InterfaceStyle[] = ['operational', 'technical', 'industrial']
const themes: ThemeMode[] = ['dark', 'light']
</script>

<template>
  <div class="drawer-mask" @click.self="emit('close')">
    <aside class="settings-drawer">
      <header>
        <span>{{ t('actions.settings') }}</span>
        <button type="button" @click="emit('close')">×</button>
      </header>

      <section>
        <label>{{ t('settings.language') }}</label>
        <select v-model="locale">
          <option v-for="option in languageOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
        </select>
      </section>

      <section>
        <label>{{ t('settings.theme') }}</label>
        <div class="option-grid">
          <button v-for="item in themes" :key="item" :class="{ active: theme === item }" type="button" @click="setTheme(item)">
            {{ t(`theme.${item}`) }}
          </button>
        </div>
      </section>

      <section>
        <label>{{ t('settings.style') }}</label>
        <div class="style-grid">
          <button v-for="item in styles" :key="item" :class="{ active: interfaceStyle === item }" type="button" @click="setInterfaceStyle(item)">
            <strong>{{ t(`style.${item}.name`) }}</strong>
            <small>{{ t(`style.${item}.description`) }}</small>
          </button>
        </div>
      </section>

      <section class="settings-section">
        <label>{{ t('settings.execution') }}</label>
        <label class="setting-check">
          <input v-model="config.wrapInTransaction" type="checkbox" />
          <span>{{ t('settings.wrapInTransaction') }}</span>
        </label>
        <label class="setting-check">
          <input v-model="config.preserveOriginIDs" type="checkbox" />
          <span>{{ t('settings.preserveOriginIds') }}</span>
        </label>
      </section>

      <section class="settings-section">
        <label>{{ t('settings.batchSizes') }}</label>
        <div class="settings-grid">
          <label>
            {{ t('settings.fetchBatchSize') }}
            <input v-model.number="config.fetchBatchSize" min="1" type="number" />
          </label>
          <label>
            {{ t('settings.insertBatchSize') }}
            <input v-model.number="config.insertBatchSize" min="1" type="number" />
          </label>
        </div>
      </section>
    </aside>
  </div>
</template>
