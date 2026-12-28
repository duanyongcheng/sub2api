<template>
  <div class="divide-y divide-edge" :data-testid="`iq-editor-${benchmark}`">
    <div class="py-3.5">
      <div class="flex items-center justify-between gap-3 rounded-field border border-edge bg-surface-2 p-3">
        <div class="min-w-0">
          <div :id="`${uid}-enable`" class="text-[12.5px] font-semibold text-ink">{{ t('iqDetection.settings.editor.enable') }}</div>
          <p class="mt-0.5 text-[11px] text-ink-3">{{ t('iqDetection.settings.editor.enableHint') }}</p>
        </div>
        <Toggle
          :model-value="modelValue.enabled"
          data-testid="iq-editor-enabled"
          :aria-labelledby="`${uid}-enable`"
          @update:model-value="setEnabled"
        />
      </div>
    </div>

    <template v-if="modelValue.enabled">
      <!-- Probe models -->
      <div class="space-y-2 py-3.5">
        <div class="text-[12.5px] font-semibold text-ink">
          {{ t('iqDetection.settings.editor.models') }}
          <span class="ml-1.5 text-[11px] font-normal text-ink-3">{{ t('iqDetection.settings.editor.modelsHint') }}</span>
        </div>
        <p v-if="catalog?.loading" class="text-[11px] text-ink-3" role="status">
          {{ t('iqDetection.settings.editor.catalogLoading') }}
        </p>
        <p v-else-if="catalog?.failed" class="text-[11px] text-amber-700 dark:text-amber-300" role="status">
          {{ t('iqDetection.settings.editor.catalogFailed') }}
        </p>
        <div
          v-if="modelOptions.length > 0"
          class="grid max-h-[200px] grid-cols-1 gap-1 overflow-y-auto rounded-field border border-edge-strong p-1.5 sm:grid-cols-2"
          role="group"
          :aria-label="t('iqDetection.settings.editor.models')"
        >
          <label
            v-for="option in modelOptions"
            :key="option.model"
            class="flex cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 font-mono text-[11.5px] transition-colors"
            :class="isSelected(option.model) ? 'bg-primary-50 text-primary-700 dark:bg-primary-950/40 dark:text-primary-300' : 'text-ink-2 hover:bg-surface-2'"
          >
            <input
              type="checkbox"
              class="h-3.5 w-3.5 shrink-0 rounded border-edge-strong accent-primary-600"
              data-testid="iq-editor-model"
              :data-model="option.model"
              :checked="isSelected(option.model)"
              @change="toggleModel(option.model)"
            />
            <span class="min-w-0 flex-1 truncate" :title="option.model">{{ option.model }}</span>
            <em v-if="option.custom" class="shrink-0 font-sans text-[10px] not-italic text-ink-3">
              {{ t('iqDetection.settings.editor.custom') }}
            </em>
            <em v-else-if="option.isDefault" class="shrink-0 font-sans text-[10px] not-italic text-ink-3">
              {{ t('iqDetection.fingerprint.defaultModel') }}
            </em>
          </label>
        </div>
        <p v-else-if="catalog && !catalog.loading && !catalog.failed" class="text-[11px] text-ink-3">
          {{ t('iqDetection.settings.editor.catalogEmpty') }}
        </p>
        <div class="flex gap-1.5">
          <input
            v-model="customModel"
            type="text"
            maxlength="160"
            class="input h-8 flex-1 !py-1 font-mono !text-xs"
            data-testid="iq-editor-custom-model"
            :placeholder="t('iqDetection.settings.editor.customPlaceholder')"
            :aria-label="t('iqDetection.settings.editor.customPlaceholder')"
            @keydown.enter.prevent="addCustomModel"
          />
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            data-testid="iq-editor-add-model"
            :disabled="!customModel.trim()"
            @click="addCustomModel"
          >
            {{ t('iqDetection.settings.editor.add') }}
          </button>
        </div>
        <p v-if="modelError" class="text-[11px] text-red-700 dark:text-red-300" role="alert">{{ modelError }}</p>
        <p v-if="modelValue.models.length === 0 && defaultModelLabel" class="text-[11px] text-ink-3">
          {{ t('iqDetection.settings.editor.defaultHint', { model: defaultModelLabel }) }}
        </p>
        <p v-if="batch" class="text-[11px] text-ink-3">{{ t('iqDetection.settings.editor.batchHint') }}</p>
      </div>

      <!-- Frequency -->
      <div class="space-y-2 py-3.5">
        <div class="text-[12.5px] font-semibold text-ink">{{ t('iqDetection.settings.editor.frequency') }}</div>
        <div class="seg flex-wrap" role="group" :aria-label="t('iqDetection.settings.editor.frequency')">
          <button
            v-for="minutes in IQ_SCHEDULE_OPTIONS"
            :key="minutes"
            type="button"
            class="tabular-nums"
            :data-testid="`iq-editor-interval-${minutes}`"
            :class="{ on: modelValue.interval_minutes === minutes }"
            :aria-pressed="modelValue.interval_minutes === minutes"
            @click="patch({ interval_minutes: minutes })"
          >
            {{ formatScheduleShort(minutes) }}
          </button>
        </div>
      </div>

      <!-- Candy rounds -->
      <div v-if="benchmark === 'candy_logic'" class="space-y-2 py-3.5">
        <div class="text-[12.5px] font-semibold text-ink">
          {{ t('iqDetection.settings.editor.rounds') }}
          <span class="ml-1.5 text-[11px] font-normal text-ink-3">{{ t('iqDetection.settings.editor.roundsHint') }}</span>
        </div>
        <div class="seg flex-wrap" role="group" :aria-label="t('iqDetection.settings.editor.rounds')">
          <button
            v-for="n in IQ_CANDY_ROUND_OPTIONS"
            :key="n"
            type="button"
            class="tabular-nums"
            :data-testid="`iq-editor-rounds-${n}`"
            :class="{ on: (modelValue.tests_per_group ?? 1) === n }"
            :aria-pressed="(modelValue.tests_per_group ?? 1) === n"
            @click="patch({ tests_per_group: n })"
          >
            {{ t('iqDetection.settings.editor.roundUnit', { n }) }}
          </button>
        </div>
      </div>

      <!-- Fingerprint mode -->
      <div v-if="benchmark === 'dubias_fingerprint'" class="space-y-2 py-3.5">
        <div class="text-[12.5px] font-semibold text-ink">{{ t('iqDetection.settings.editor.runMode') }}</div>
        <div class="seg flex-wrap" role="group" :aria-label="t('iqDetection.settings.editor.runMode')">
          <button
            v-for="mode in RUN_MODES"
            :key="mode"
            type="button"
            :data-testid="`iq-editor-mode-${mode}`"
            :class="{ on: runMode === mode }"
            :aria-pressed="runMode === mode"
            @click="patch({ run_mode: mode })"
          >
            {{ t(mode === 'account_patrol' ? 'iqDetection.fingerprint.patrol' : 'iqDetection.fingerprint.sample') }}
          </button>
        </div>
        <p class="text-[11px] text-ink-3">
          {{ t(runMode === 'account_patrol' ? 'iqDetection.settings.editor.patrolHint' : 'iqDetection.settings.editor.sampleHint') }}
        </p>
      </div>

      <!-- Request cost -->
      <div class="py-3.5">
        <div class="flex items-center gap-2 rounded-field bg-surface-3 px-3 py-2.5 text-[11.5px] text-ink-2" data-testid="iq-editor-cost">
          <Icon name="infoCircle" size="sm" class="shrink-0 text-ink-3" />
          <span>{{ costText }}</span>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'
import type {
  IQDetectionBenchmarkType,
  IQDetectionRunMode,
  IQDetectionScheduleMinutes,
  IQGroupBenchmarkSetting
} from '../types'
import {
  IQ_CANDY_ROUND_OPTIONS,
  IQ_MAX_MODEL_LENGTH,
  IQ_MAX_SETTING_MODELS,
  IQ_SCHEDULE_OPTIONS,
  normalizeModelList
} from './groupBenchmarkSettings'
import type { ModelCatalogState } from './useIQSettingsDraft'

const RUN_MODES: readonly IQDetectionRunMode[] = ['account_patrol', 'group_sample']

const props = withDefaults(
  defineProps<{
    benchmark: IQDetectionBenchmarkType
    modelValue: IQGroupBenchmarkSetting
    catalog?: ModelCatalogState | null
    /** Extra catalog models (batch mode: union across groups). */
    extraModels?: readonly string[]
    accounts?: number | null
    batch?: boolean
  }>(),
  { catalog: null, extraModels: () => [], accounts: null, batch: false }
)

const emit = defineEmits<{ (e: 'update:modelValue', value: IQGroupBenchmarkSetting): void }>()

const { t } = useI18n()
const uid = `iq-editor-${Math.random().toString(36).slice(2, 8)}`
const customModel = ref('')
const modelError = ref('')

const runMode = computed<IQDetectionRunMode>(() => props.modelValue.run_mode ?? 'account_patrol')
const defaultModelLabel = computed(() => props.catalog?.defaultModel ?? '')

const modelOptions = computed(() => {
  const catalogModels = normalizeModelList([
    props.catalog?.defaultModel ?? '',
    ...(props.catalog?.models ?? []),
    ...props.extraModels
  ])
  const options = catalogModels.map((model) => ({
    model,
    custom: false,
    isDefault: model === props.catalog?.defaultModel
  }))
  for (const model of props.modelValue.models) {
    if (!catalogModels.includes(model)) options.push({ model, custom: true, isDefault: false })
  }
  return options
})

const costText = computed(() => {
  const models = Math.max(1, props.modelValue.models.length)
  if (props.benchmark === 'dubias_fingerprint') {
    return runMode.value === 'account_patrol'
      ? t('iqDetection.settings.editor.costFingerprintPatrol', { models, accounts: props.accounts ?? 'N' })
      : t('iqDetection.settings.editor.costFingerprintSample', { models })
  }
  if (props.benchmark === 'candy_logic') {
    return t('iqDetection.settings.editor.costCandy', { models, rounds: props.modelValue.tests_per_group ?? 1 })
  }
  return t('iqDetection.settings.editor.costPelican', { models })
})

function patch(next: Partial<IQGroupBenchmarkSetting>) {
  emit('update:modelValue', { ...props.modelValue, models: [...props.modelValue.models], ...next })
}

function setEnabled(enabled: boolean) {
  const interval = props.modelValue.interval_minutes
  patch({
    enabled,
    interval_minutes: enabled && interval === 0 && props.benchmark !== 'pelican_svg' ? 30 : interval
  })
}

function isSelected(model: string): boolean {
  return props.modelValue.models.includes(model)
}

function toggleModel(model: string) {
  modelError.value = ''
  if (isSelected(model)) {
    patch({ models: props.modelValue.models.filter((item) => item !== model) })
    return
  }
  if (props.modelValue.models.length >= IQ_MAX_SETTING_MODELS) {
    modelError.value = t('iqDetection.settings.editor.tooMany')
    return
  }
  patch({ models: [...props.modelValue.models, model] })
}

function addCustomModel() {
  const model = customModel.value.trim()
  modelError.value = ''
  if (!model) return
  if (model.length > IQ_MAX_MODEL_LENGTH) {
    modelError.value = t('iqDetection.settings.editor.tooLong')
    return
  }
  if (!isSelected(model)) {
    if (props.modelValue.models.length >= IQ_MAX_SETTING_MODELS) {
      modelError.value = t('iqDetection.settings.editor.tooMany')
      return
    }
    patch({ models: [...props.modelValue.models, model] })
  }
  customModel.value = ''
}

function formatScheduleShort(minutes: IQDetectionScheduleMinutes): string {
  if (minutes === 0) return t('iqDetection.settings.editor.manual')
  if (minutes < 60) return t('iqDetection.settings.editor.minutesShort', { n: minutes })
  return t('iqDetection.settings.editor.hoursShort', { n: minutes / 60 })
}
</script>
