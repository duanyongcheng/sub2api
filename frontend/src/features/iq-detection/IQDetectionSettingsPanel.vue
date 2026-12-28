<template>
  <section class="w-full space-y-4">
    <div
      v-if="ctx.loading.value && !draft"
      class="flex min-h-[220px] items-center justify-center rounded-card border border-edge bg-surface text-sm text-ink-3 shadow-xs"
    >
      <span class="animate-pulse">{{ t('common.loading') }}</span>
    </div>

    <template v-else-if="draft">
      <!-- Sticky save bar -->
      <div
        class="sticky top-16 z-20 flex flex-wrap items-center gap-3 rounded-card border border-edge bg-surface/95 px-3.5 py-2.5 shadow-xs backdrop-blur"
        data-testid="iq-settings-savebar"
      >
        <h2 class="text-[13.5px] font-semibold text-ink">{{ t('iqDetection.settings.title') }}</h2>
        <span
          v-if="ctx.dirty.value"
          class="inline-flex items-center gap-1.5 rounded-full bg-amber-500/10 px-2.5 py-0.5 text-[11.5px] font-semibold text-amber-700 ring-1 ring-inset ring-amber-600/25 dark:bg-amber-500/15 dark:text-amber-300"
          data-testid="iq-unsaved-badge"
        >
          <span class="h-1.5 w-1.5 rounded-full bg-amber-500" />
          {{
            ctx.dirtyGroupCount.value > 0
              ? t('iqDetection.settings.unsavedGroups', { count: ctx.dirtyGroupCount.value })
              : t('iqDetection.settings.unsavedBadge')
          }}
        </span>
        <div class="seg flex-wrap" role="tablist" :aria-label="t('iqDetection.settings.nav.aria')">
          <button
            v-for="view in VIEWS"
            :id="`iq-settings-nav-${view}`"
            :key="view"
            type="button"
            role="tab"
            :data-testid="`iq-settings-nav-${view}`"
            :aria-selected="activeView === view"
            :aria-controls="`iq-settings-view-${view}`"
            :class="{ on: activeView === view }"
            @click="activeView = view"
          >
            {{ t(`iqDetection.settings.nav.${view}`) }}
          </button>
        </div>
        <span class="flex-1" />
        <button
          type="button"
          class="btn btn-secondary btn-sm"
          data-testid="iq-discard-btn"
          :disabled="!ctx.dirty.value || ctx.saving.value"
          @click="ctx.discardChanges()"
        >
          {{ t('iqDetection.settings.discard') }}
        </button>
        <button
          type="button"
          class="btn btn-secondary btn-sm"
          data-testid="iq-save-and-run-btn"
          :disabled="ctx.saveBlocked.value || running || draft.group_ids.length === 0"
          @click="handleSaveAndRun"
        >
          <Icon name="play" size="xs" />
          {{ t('iqDetection.settings.saveAndRunShort') }}
        </button>
        <button
          type="button"
          class="btn btn-primary btn-sm"
          data-testid="iq-save-config-btn"
          :disabled="ctx.saveBlocked.value || !ctx.dirty.value"
          @click="handleSave"
        >
          <Icon name="check" size="sm" />
          {{ ctx.saving.value ? t('iqDetection.settings.saving') : t('iqDetection.settings.save') }}
        </button>
        <div v-if="ctx.conflict.value" class="strip strip-warn w-full text-xs" role="alert">
          {{ t('iqDetection.settings.conflictError') }}
          <button type="button" class="btn btn-secondary btn-sm" :disabled="ctx.loading.value" @click="ctx.loadConfig(true)">
            {{ t('iqDetection.settings.reloadConfig') }}
          </button>
        </div>
      </div>

      <div :inert="ctx.saving.value || (ctx.loading.value && ctx.conflict.value)">
        <div v-show="activeView === 'groups'" id="iq-settings-view-groups" role="tabpanel" aria-labelledby="iq-settings-nav-groups">
          <IQSettingsMatrix ref="matrixRef" @open-cell="openCell" @open-batch="openBatch" @disabled="onBatchDisabled" />
        </div>
        <div v-show="activeView === 'global'" id="iq-settings-view-global" role="tabpanel" aria-labelledby="iq-settings-nav-global">
          <IQGlobalParamsPanel />
        </div>
        <div v-show="activeView === 'quarantine'" id="iq-settings-view-quarantine" role="tabpanel" aria-labelledby="iq-settings-nav-quarantine">
          <IQQuarantineSettings />
        </div>
        <div v-show="activeView === 'visibility'" id="iq-settings-view-visibility" role="tabpanel" aria-labelledby="iq-settings-nav-visibility">
          <IQUserVisibilitySettings />
        </div>
        <div v-show="activeView === 'methodology'" id="iq-settings-view-methodology" role="tabpanel" aria-labelledby="iq-settings-nav-methodology">
          <IQMethodologyPanel />
        </div>
      </div>

      <IQBenchmarkEditorDrawer :request="drawerRequest" @close="drawerRequest = null" @applied="onDrawerApplied" />
    </template>
    <button v-else type="button" class="btn btn-secondary" @click="ctx.loadConfig()">
      {{ t('common.tryAgain') }}
    </button>
  </section>
</template>

<script setup lang="ts">
import { onActivated, onMounted, onUnmounted, provide, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import Icon from '@/components/icons/Icon.vue'
import type { IQDetectionBenchmarkType, IQDetectionConfig } from './types'
import type { IQDrawerRequest, IQDrawerTab } from './settings/groupBenchmarkSettings'
import { IQ_SETTINGS_CONTEXT, useIQSettingsDraft } from './settings/useIQSettingsDraft'
import IQSettingsMatrix from './settings/IQSettingsMatrix.vue'
import IQBenchmarkEditorDrawer from './settings/IQBenchmarkEditorDrawer.vue'
import IQGlobalParamsPanel from './settings/IQGlobalParamsPanel.vue'
import IQQuarantineSettings from './settings/IQQuarantineSettings.vue'
import IQUserVisibilitySettings from './settings/IQUserVisibilitySettings.vue'
import IQMethodologyPanel from './settings/IQMethodologyPanel.vue'

const VIEWS = ['groups', 'global', 'quarantine', 'visibility', 'methodology'] as const
type SettingsView = (typeof VIEWS)[number]

const props = withDefaults(
  defineProps<{
    initialConfig?: IQDetectionConfig | null
    running?: boolean
  }>(),
  {
    initialConfig: null,
    running: false
  }
)

const emit = defineEmits<{
  (e: 'saved', cfg: IQDetectionConfig): void
  (e: 'saved-and-run', cfg: IQDetectionConfig): void
}>()

const { t } = useI18n()
const appStore = useAppStore()
const ctx = useIQSettingsDraft()
provide(IQ_SETTINGS_CONTEXT, ctx)

const draft = ctx.draft
const activeView = ref<SettingsView>('groups')
const drawerRequest = ref<IQDrawerRequest | null>(null)
const matrixRef = ref<InstanceType<typeof IQSettingsMatrix> | null>(null)

function openCell(groupId: number, tab: IQDrawerTab) {
  drawerRequest.value = { mode: 'cell', groupId, tab }
}

function openBatch(benchmark: IQDetectionBenchmarkType, groupIds: number[]) {
  if (groupIds.length === 0) return
  drawerRequest.value = { mode: 'batch', benchmark, groupIds }
}

function onDrawerApplied(payload: { mode: 'cell' | 'batch'; count: number }) {
  if (payload.mode !== 'batch') return
  matrixRef.value?.clearChecked()
  appStore.showSuccess(t('iqDetection.settings.matrix.batchApplied', { count: payload.count }))
}

function onBatchDisabled(count: number) {
  appStore.showSuccess(t('iqDetection.settings.matrix.batchDisabled', { count }))
}

async function handleSave() {
  if (!ctx.dirty.value) return
  const updated = await ctx.persistDraft()
  if (updated) emit('saved', updated)
}

async function handleSaveAndRun() {
  if (!draft.value || draft.value.group_ids.length === 0) return
  const updated = await ctx.persistDraft()
  if (updated) emit('saved-and-run', updated)
}

watch(
  () => props.initialConfig,
  (next) => {
    if (next && !ctx.saving.value && !ctx.dirty.value && next.version >= (draft.value?.version ?? 0)) {
      ctx.applyServerConfig(next)
    }
  },
  { immediate: true }
)

onMounted(() => {
  if (!draft.value) void ctx.loadConfig()
  void ctx.loadGroups()
})

onActivated(() => {
  if (!ctx.loadingGroups.value) void ctx.loadGroups()
})

onUnmounted(() => ctx.dispose())
</script>
