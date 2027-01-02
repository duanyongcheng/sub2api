<template>
  <BaseDialog
    :show="!!state"
    variant="drawer"
    drawer-width="560px"
    :title="title"
    @close="emit('close')"
  >
    <div v-if="state" class="-mt-1 space-y-1" data-testid="iq-benchmark-drawer">
      <p class="text-xs text-ink-3" data-testid="iq-drawer-subtitle">{{ subtitle }}</p>

      <!-- Cell mode: 3 benchmark tabs + group settings -->
      <template v-if="state.mode === 'cell'">
        <div class="flex flex-wrap gap-1 border-b border-edge" role="tablist" :aria-label="t('iqDetection.settings.drawer.tabsAria')">
          <button
            v-for="tab in tabs"
            :key="tab.key"
            type="button"
            role="tab"
            :data-testid="`iq-drawer-tab-${tab.key}`"
            :aria-selected="state.tab === tab.key"
            class="relative inline-flex h-9 items-center gap-1.5 px-2.5 text-[12.5px] font-semibold transition-colors"
            :class="state.tab === tab.key
              ? 'text-primary-700 after:absolute after:inset-x-1.5 after:-bottom-px after:h-0.5 after:rounded-full after:bg-primary-500 dark:text-primary-300'
              : 'text-ink-3 hover:text-ink'"
            @click="state.tab = tab.key"
          >
            <span v-if="tab.dot" class="h-1.5 w-1.5 rounded-full" :class="tab.dot" aria-hidden="true" />
            {{ tab.label }}
          </button>
        </div>

        <IQBenchmarkEditor
          v-if="state.tab !== 'group'"
          :key="state.tab"
          v-model="state.settings[state.tab]"
          :benchmark="state.tab"
          :catalog="ctx.modelCatalogs.value[state.groupId] ?? null"
          :accounts="accounts"
        />

        <div v-else class="divide-y divide-edge" data-testid="iq-drawer-group-settings">
          <p v-if="!enrolledLocally" class="py-3 text-[11px] text-amber-700 dark:text-amber-300">
            {{ t('iqDetection.settings.drawer.notEnrolledHint') }}
          </p>
          <div class="py-3.5">
            <div class="flex items-center justify-between gap-3 rounded-field border border-edge bg-surface-2 p-3">
              <div class="min-w-0">
                <div id="iq-drawer-visible-label" class="text-[12.5px] font-semibold text-ink">
                  {{ t('iqDetection.settings.drawer.visibleTitle') }}
                </div>
                <p class="mt-0.5 text-[11px] text-ink-3">
                  {{
                    isPoolGroup
                      ? t('iqDetection.settings.drawer.visiblePoolLockedHint')
                      : userVisibleEnabled
                        ? t('iqDetection.settings.drawer.visibleHint')
                        : t('iqDetection.settings.drawer.visibleDisabledHint')
                  }}
                </p>
              </div>
              <Toggle
                class="disabled:cursor-not-allowed disabled:opacity-40"
                :model-value="!isPoolGroup && userVisibleEnabled && state.visible"
                :disabled="isPoolGroup || !userVisibleEnabled"
                aria-labelledby="iq-drawer-visible-label"
                data-testid="iq-drawer-visible"
                @update:model-value="state.visible = $event"
              />
            </div>
          </div>
          <label class="block space-y-1.5 py-3.5 text-[12.5px] font-semibold text-ink">
            <span>{{ t('iqDetection.settings.drawer.targetTitle') }}</span>
            <select
              class="input w-full !py-1.5 !text-xs font-normal"
              data-testid="iq-drawer-target"
              :value="state.target ?? ''"
              @change="onTargetChange"
            >
              <option value="">{{ t('iqDetection.settings.matrix.inheritTarget') }}</option>
              <option v-for="target in targets" :key="target.id" :value="target.id">
                {{ target.name }} · #{{ target.id }}
              </option>
            </select>
          </label>
        </div>
      </template>

      <!-- Batch mode: one benchmark for many groups -->
      <IQBenchmarkEditor
        v-else
        v-model="state.setting"
        :benchmark="state.benchmark"
        :catalog="batchCatalog"
        batch
      />
    </div>

    <template #footer>
      <div class="flex justify-end gap-2">
        <button type="button" class="btn btn-secondary btn-sm" data-testid="iq-drawer-cancel" @click="emit('close')">
          {{ t('iqDetection.settings.drawer.cancel') }}
        </button>
        <button type="button" class="btn btn-primary btn-sm" data-testid="iq-drawer-apply" @click="apply">
          {{ state?.mode === 'batch'
            ? t('iqDetection.settings.drawer.applyBatch', { count: state.groupIds.length })
            : t('iqDetection.settings.drawer.done') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Toggle from '@/components/common/Toggle.vue'
import { platformLabel } from '@/utils/platformColors'
import type { IQDetectionBenchmarkType, IQGroupBenchmarkSetting } from '../types'
import { IQ_DETECTION_BENCHMARK_OPTIONS } from '../verdictMeta'
import IQBenchmarkEditor from './IQBenchmarkEditor.vue'
import {
  cloneGroupSettings,
  cloneSetting,
  isGroupEnrolled,
  normalizeModelList,
  type FullGroupBenchmarkSettings,
  type IQDrawerRequest,
  type IQDrawerTab
} from './groupBenchmarkSettings'
import { useIQSettingsContext, type ModelCatalogState } from './useIQSettingsDraft'

type DrawerState =
  | {
      mode: 'cell'
      groupId: number
      tab: IQDrawerTab
      settings: FullGroupBenchmarkSettings
      visible: boolean
      target: number | null
      initialVisible: boolean
      initialTarget: number | null
    }
  | { mode: 'batch'; benchmark: IQDetectionBenchmarkType; groupIds: number[]; setting: IQGroupBenchmarkSetting }

const props = defineProps<{ request: IQDrawerRequest | null }>()
const emit = defineEmits<{
  (e: 'close'): void
  (e: 'applied', payload: { mode: 'cell' | 'batch'; count: number }): void
}>()

const { t } = useI18n()
const ctx = useIQSettingsContext()
const state = ref<DrawerState | null>(null)

const userVisibleEnabled = computed(() => ctx.draft.value?.user_visible === true)
const isPoolGroup = computed(() =>
  state.value?.mode === 'cell' && ctx.groupById.value.get(state.value.groupId)?.kind === 'pool'
)

watch(
  () => props.request,
  (request) => {
    if (!request || !ctx.draft.value) {
      state.value = null
      return
    }
    if (request.mode === 'cell') {
      const key = String(request.groupId)
      const isPool = ctx.groupById.value.get(request.groupId)?.kind === 'pool'
      const visible = !isPool && ctx.draft.value.group_user_visible[key] !== false
      const target = ctx.draft.value.group_quarantine_groups[key] ?? null
      state.value = {
        mode: 'cell',
        groupId: request.groupId,
        tab: request.tab,
        settings: cloneGroupSettings(ctx.getGroupSettings(request.groupId)),
        visible,
        target,
        initialVisible: visible,
        initialTarget: target
      }
      void ctx.ensureModelCatalog(request.groupId)
    } else {
      const first = request.groupIds[0]
      state.value = {
        mode: 'batch',
        benchmark: request.benchmark,
        groupIds: [...request.groupIds],
        setting: cloneSetting(ctx.getGroupSettings(first)[request.benchmark])
      }
      request.groupIds.forEach((id) => void ctx.ensureModelCatalog(id))
    }
  },
  { immediate: true }
)

function groupName(id: number): string {
  return ctx.groupById.value.get(id)?.name ?? t('iqDetection.settings.matrix.staleName', { id })
}

const title = computed(() => {
  const current = state.value
  if (!current) return ''
  if (current.mode === 'batch') {
    return t('iqDetection.settings.drawer.batchTitle', { benchmark: t(`iqDetection.benchmark.${current.benchmark}`) })
  }
  return groupName(current.groupId)
})

const accounts = computed(() => {
  const current = state.value
  if (!current || current.mode !== 'cell') return null
  const group = ctx.groupById.value.get(current.groupId)
  return group ? group.active_account_count ?? group.account_count ?? 0 : null
})

const subtitle = computed(() => {
  const current = state.value
  if (!current) return ''
  if (current.mode === 'batch') {
    return t('iqDetection.settings.drawer.batchSubtitle', {
      count: current.groupIds.length,
      names: current.groupIds.map(groupName).join('、')
    })
  }
  const group = ctx.groupById.value.get(current.groupId)
  return t('iqDetection.settings.drawer.groupSubtitle', {
    id: current.groupId,
    platform: group ? platformLabel(group.platform) : '—',
    accounts: accounts.value ?? '—'
  })
})

const enrolledLocally = computed(() => state.value?.mode === 'cell' && isGroupEnrolled(state.value.settings))

const tabs = computed(() => {
  const current = state.value
  if (!current || current.mode !== 'cell') return []
  const benchTabs = IQ_DETECTION_BENCHMARK_OPTIONS.map((bench) => {
    const setting = current.settings[bench]
    const dot = !setting.enabled ? 'bg-edge-strong' : setting.interval_minutes === 0 ? 'bg-sky-500' : 'bg-primary-500'
    return { key: bench as IQDrawerTab, label: t(`iqDetection.benchmark.${bench}`), dot }
  })
  return [...benchTabs, { key: 'group' as IQDrawerTab, label: t('iqDetection.settings.matrix.groupSettings'), dot: '' }]
})

const targets = computed(() => {
  const current = state.value
  if (!current || current.mode !== 'cell') return []
  const group = ctx.groupById.value.get(current.groupId)
  return group ? ctx.targetOptions(group) : []
})

/** Batch editor: union of every selected group's catalog. */
const batchCatalog = computed<ModelCatalogState | null>(() => {
  const current = state.value
  if (!current || current.mode !== 'batch') return null
  const states = current.groupIds.map((id) => ctx.modelCatalogs.value[id]).filter(Boolean)
  if (states.length === 0) return null
  const models = normalizeModelList(states.flatMap((item) => [item.defaultModel, ...item.models]))
  return {
    loading: states.some((item) => item.loading),
    failed: states.every((item) => item.failed),
    defaultModel: '',
    models
  }
})

function onTargetChange(event: Event) {
  if (!state.value || state.value.mode !== 'cell') return
  const value = (event.target as HTMLSelectElement).value
  state.value.target = value === '' ? null : Number(value)
}

function apply() {
  const current = state.value
  if (!current) return
  if (current.mode === 'cell') {
    ctx.setGroupSettings(current.groupId, current.settings)
    if (isPoolGroup.value) {
      ctx.setGroupVisible(current.groupId, false)
    } else if (current.visible !== current.initialVisible) {
      ctx.setGroupVisible(current.groupId, current.visible)
    }
    if (current.target !== current.initialTarget) ctx.setGroupTarget(current.groupId, current.target)
    emit('applied', { mode: 'cell', count: 1 })
  } else {
    ctx.applyBatchSetting(current.benchmark, current.setting, current.groupIds)
    emit('applied', { mode: 'batch', count: current.groupIds.length })
  }
  emit('close')
}
</script>
