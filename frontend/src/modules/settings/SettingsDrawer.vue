<script setup lang="ts">
import { ref } from 'vue'
import { useLocale } from '../../shared/i18n/useLocale'
import { useTheme, type InterfaceStyle, type ThemeMode } from '../../shared/theme/useTheme'
import { entity } from '../../../wailsjs/go/models'

defineProps<{ config: entity.MigrationConfig }>()
const emit = defineEmits<{ close: [] }>()
const { t, locale, languageOptions } = useLocale()
const { theme, interfaceStyle, setTheme, setInterfaceStyle } = useTheme()
const styles: InterfaceStyle[] = ['operational', 'technical', 'industrial']
const themes: ThemeMode[] = ['dark', 'light']
type SettingsTab = 'design' | 'migration'
const storageKey = 'settings-active-tab'
const savedTab = window.localStorage.getItem(storageKey)
const activeTab = ref<SettingsTab>(savedTab === 'migration' ? 'migration' : 'design')

function selectTab(tab: SettingsTab) {
  activeTab.value = tab
  window.localStorage.setItem(storageKey, tab)
}
</script>

<template>
  <div class="drawer-mask" @click.self="emit('close')">
    <aside class="settings-drawer">
      <header>
        <span>{{ t('actions.settings') }}</span>
        <button type="button" @click="emit('close')">×</button>
      </header>

      <nav class="settings-tabs" :aria-label="t('settings.tabs.label')">
        <button type="button" :class="{ active: activeTab === 'design' }" @click="selectTab('design')">
          {{ t('settings.tabs.design') }}
        </button>
        <button type="button" :class="{ active: activeTab === 'migration' }" @click="selectTab('migration')">
          {{ t('settings.tabs.migration') }}
        </button>
      </nav>

      <div v-if="activeTab === 'design'" class="settings-tab-panel">
        <section>
          <label>{{ t('settings.language') }}</label>
          <p class="setting-description">{{ t('settings.languageDescription') }}</p>
          <select v-model="locale">
            <option v-for="option in languageOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
          </select>
        </section>

        <section>
          <label>{{ t('settings.theme') }}</label>
          <p class="setting-description">{{ t('settings.themeDescription') }}</p>
          <div class="option-grid">
            <button v-for="item in themes" :key="item" :class="{ active: theme === item }" type="button" @click="setTheme(item)">
              {{ t(`theme.${item}`) }}
            </button>
          </div>
        </section>

        <section>
          <label>{{ t('settings.style') }}</label>
          <p class="setting-description">{{ t('settings.styleDescription') }}</p>
          <div class="style-grid">
            <button v-for="item in styles" :key="item" :class="{ active: interfaceStyle === item }" type="button" @click="setInterfaceStyle(item)">
              <strong>{{ t(`style.${item}.name`) }}</strong>
              <small>{{ t(`style.${item}.description`) }}</small>
            </button>
          </div>
        </section>
      </div>

      <div v-else class="settings-tab-panel">
        <section class="settings-section">
          <label>{{ t('settings.execution') }}</label>
          <label class="setting-check setting-card">
            <input v-model="config.wrapInTransaction" type="checkbox" />
            <span>
              <strong>{{ t('settings.wrapInTransaction') }}</strong>
              <small>{{ t('settings.wrapInTransactionDescription') }}</small>
            </span>
          </label>
          <label class="setting-check setting-card">
            <input v-model="config.preserveOriginIDs" type="checkbox" />
            <span>
              <strong>{{ t('settings.preserveOriginIds') }}</strong>
              <small>{{ t('settings.preserveOriginIdsDescription') }}</small>
            </span>
          </label>
        </section>

        <section class="settings-section">
          <label>{{ t('settings.batchSizes') }}</label>
          <div class="settings-grid">
            <label class="setting-card">
              <strong>{{ t('settings.fetchBatchSize') }}</strong>
              <small>{{ t('settings.fetchBatchSizeDescription') }}</small>
              <input v-model.number="config.fetchBatchSize" min="1" type="number" />
            </label>
            <label class="setting-card">
              <strong>{{ t('settings.insertBatchSize') }}</strong>
              <small>{{ t('settings.insertBatchSizeDescription') }}</small>
              <input v-model.number="config.insertBatchSize" min="1" type="number" />
            </label>
          </div>
        </section>
      </div>
    </aside>
  </div>
</template>
