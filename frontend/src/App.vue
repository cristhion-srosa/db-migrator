<script setup lang="ts">
import { ref } from 'vue'
import AppShell from './shared/ui/AppShell.vue'
import ConnectionDesk from './modules/connection/ConnectionDesk.vue'
import MappingStudio from './modules/mapping/MappingStudio.vue'
import ValidationConsole from './modules/validation/ValidationConsole.vue'
import TransformLab from './modules/transforms/TransformLab.vue'
import TriggerBoard from './modules/triggers/TriggerBoard.vue'
import MigrationRunway from './modules/migration/MigrationRunway.vue'
import SettingsDrawer from './modules/settings/SettingsDrawer.vue'
import { useWorkbench } from './modules/workbench/useWorkbench'
import './styles/app.css'

const settingsOpen = ref(false)
const workbench = useWorkbench()
</script>

<template>
  <AppShell
    :steps="workbench.steps"
    :current="workbench.currentStep.value"
    :max-reachable-index="workbench.maxReachableIndex.value"
    :notice="workbench.notice.value"
    @select="workbench.go"
    @settings="settingsOpen = true"
    @import-plan="workbench.importPlan"
    @export-plan="workbench.exportPlan"
  >
    <ConnectionDesk
      v-if="workbench.currentStep.value === 'connect'"
      :origin="workbench.origin.value"
      :target="workbench.target.value"
      @connect="workbench.connect"
      @next="workbench.next"
    />

    <MappingStudio
      v-else-if="workbench.currentStep.value === 'tables' || workbench.currentStep.value === 'columns'"
      :origin-schema="workbench.origin.value.schema"
      :target-draft="workbench.draft.value"
      :mappings="workbench.mappings.value"
      :type-options="workbench.typeOptions.value"
      :table-count="workbench.tableCount.value"
      :column-count="workbench.columnCount.value"
      :mismatch-count="workbench.mismatchCount.value"
      @auto-map="workbench.autoMapTables"
      @create-targets="workbench.createSameNameTargets"
      @create-one="workbench.createTargetFromOrigin"
      @add-manual="workbench.addManualMapping"
      @remove-mapping="workbench.removeMapping"
      @auto-map-one="workbench.autoMapOne"
      @update-target-table="workbench.updateTargetTable"
      @back="workbench.back"
      @next="workbench.next"
    />

    <ValidationConsole
      v-else-if="workbench.currentStep.value === 'validation'"
      :issues="workbench.validationIssues.value"
      :busy="workbench.busy.value"
      :logs="workbench.logs.value"
      :progress="workbench.progress.value"
      @update-issue="workbench.updateValidationIssue"
      @apply-resolutions="workbench.applyValidationResolutions"
      @run="workbench.validate"
      @back="workbench.back"
      @next="workbench.next"
    />

    <TransformLab
      v-else-if="workbench.currentStep.value === 'transforms'"
      :mappings="workbench.mappings.value"
      @suggest="workbench.addSuggestedRules"
      @update-transform="workbench.updateColumnTransform"
      @back="workbench.back"
      @next="() => { workbench.markTransformsReviewed(); workbench.next() }"
    />

    <TriggerBoard
      v-else-if="workbench.currentStep.value === 'triggers'"
      :triggers="workbench.triggers.value"
      :review="workbench.triggerReview.value"
      :busy="workbench.busy.value"
      @review="workbench.reviewTriggers"
      @back="workbench.back"
      @next="workbench.next"
    />

    <MigrationRunway
      v-else
      :plan="workbench.migrationPlan.value"
      :schema-plan="workbench.schemaPlan.value"
      :run-state="workbench.runState.value"
      :ready="workbench.readyForMigration.value"
      :logs="workbench.logs.value"
      :progress="workbench.progress.value"
      @build="workbench.buildPlan"
      @run="workbench.runMigration"
      @cancel="workbench.cancelMigration"
      @back="workbench.back"
    />
  </AppShell>

  <SettingsDrawer
    v-if="settingsOpen"
    :config="workbench.config.value"
    @close="settingsOpen = false"
  />
</template>
