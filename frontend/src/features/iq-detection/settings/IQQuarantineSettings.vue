<template>
  <section
    v-if="draft"
    aria-labelledby="iq-quarantine-heading"
    class="overflow-hidden rounded-card border border-edge bg-surface shadow-xs"
    data-testid="iq-quarantine-settings"
  >
    <div class="bg-surface-2 px-4 py-3 sm:px-5">
      <h3 id="iq-quarantine-heading" class="text-[13.5px] font-semibold text-ink">
        {{ t('iqDetection.quarantine.title') }}
      </h3>
      <p id="iq-quarantine-hint" class="mt-0.5 text-xs leading-relaxed text-ink-2">
        {{ t('iqDetection.quarantine.hint') }}
      </p>
    </div>
    <div class="space-y-3.5 border-t border-edge px-4 py-3.5 sm:px-5">
      <div class="flex items-center justify-between gap-3">
        <label for="iq-quarantine-toggle" class="cursor-pointer text-[13px] font-semibold text-ink">
          {{ t('iqDetection.quarantine.enable') }}
        </label>
        <Toggle
          id="iq-quarantine-toggle"
          data-testid="iq-quarantine-toggle"
          :model-value="draft.auto_quarantine_enabled"
          aria-describedby="iq-quarantine-hint"
          @update:model-value="ctx.toggleQuarantine"
        />
      </div>
      <template v-if="draft.auto_quarantine_enabled">
        <div class="space-y-1.5">
          <label for="iq-quarantine-group" class="text-xs font-semibold text-ink">
            {{ t('iqDetection.quarantine.group') }} <span v-if="!ctx.allTargetsSet.value">· {{ t('common.required') }}</span>
          </label>
          <Select
            id="iq-quarantine-group"
            data-testid="iq-quarantine-group"
            :model-value="draft.quarantine_group_id"
            :options="ctx.quarantineOptions.value"
            :disabled="!ctx.groupsReady.value"
            :error="ctx.invalidQuarantineGroup.value"
            :placeholder="t('common.selectOption')"
            :empty-text="t('common.noGroupsAvailable')"
            :aria-label="ctx.groupSelectLabel(t('iqDetection.quarantine.group'), ctx.quarantineGroup.value)"
            aria-describedby="iq-quarantine-group-hint"
            @update:model-value="ctx.setQuarantineGroup"
          />
          <p id="iq-quarantine-group-hint" class="text-xs leading-relaxed text-ink-2">
            {{ t('iqDetection.quarantine.groupHint') }}
            <span v-if="ctx.invalidQuarantineGroup.value" class="block text-red-700 dark:text-red-300" role="alert">
              {{ t('iqDetection.quarantine.groupRequired') }}
            </span>
          </p>
        </div>
        <div class="space-y-1.5">
          <label for="iq-recovery-group" class="text-xs font-semibold text-ink">
            {{ t('iqDetection.quarantine.recovery') }}
          </label>
          <Select
            id="iq-recovery-group"
            v-model="draft.recovery_group_id"
            data-testid="iq-recovery-group"
            :options="ctx.recoveryOptions.value"
            :disabled="!ctx.groupsReady.value || (!ctx.quarantineGroup.value && !ctx.allTargetsSet.value)"
            :error="ctx.invalidRecoveryGroup.value"
            :aria-label="ctx.groupSelectLabel(t('iqDetection.quarantine.recovery'), ctx.recoveryGroup.value)"
            aria-describedby="iq-recovery-group-hint"
          />
          <p id="iq-recovery-group-hint" class="text-xs leading-relaxed text-ink-2">
            {{ t('iqDetection.quarantine.recoveryHint') }}
            <span v-if="ctx.invalidRecoveryGroup.value" class="block text-red-700 dark:text-red-300" role="alert">
              {{ t('iqDetection.quarantine.recoveryInvalid') }}
            </span>
          </p>
        </div>
        <div class="grid gap-x-3 gap-y-1.5 sm:grid-cols-2">
          <div class="grid gap-y-1.5 sm:row-span-3 sm:grid-rows-subgrid">
            <label for="iq-quarantine-min-available" class="block text-xs font-semibold text-ink">
              {{ t('iqDetection.quarantine.minimum') }}
            </label>
            <input
              id="iq-quarantine-min-available"
              v-model.number="draft.quarantine_min_available"
              data-testid="iq-quarantine-min-available"
              class="input font-mono tabular-nums"
              type="number"
              min="0"
              max="1000"
              step="1"
              required
              :aria-invalid="!ctx.validMinimum.value"
              aria-describedby="iq-quarantine-min-hint"
            />
            <p id="iq-quarantine-min-hint" class="text-xs leading-relaxed text-ink-2">
              {{ t('iqDetection.quarantine.minimumHint') }}
              <span v-if="!ctx.validMinimum.value" class="block text-red-700 dark:text-red-300" role="alert">
                {{ t('iqDetection.quarantine.rangeError', { min: 0, max: 1000 }) }}
              </span>
            </p>
          </div>
          <div class="mt-2 grid gap-y-1.5 sm:row-span-3 sm:mt-0 sm:grid-rows-subgrid">
            <label for="iq-quarantine-duration" class="block text-xs font-semibold text-ink">
              {{ t('iqDetection.quarantine.duration') }}
            </label>
            <input
              id="iq-quarantine-duration"
              v-model.number="draft.quarantine_duration_minutes"
              data-testid="iq-quarantine-duration"
              class="input font-mono tabular-nums"
              type="number"
              min="15"
              max="1440"
              step="1"
              required
              :aria-invalid="!ctx.validDuration.value"
              aria-describedby="iq-quarantine-duration-hint"
            />
            <p id="iq-quarantine-duration-hint" class="text-xs leading-relaxed text-ink-2">
              {{ t('iqDetection.quarantine.durationHint') }}
              <span v-if="!ctx.validDuration.value" class="block text-red-700 dark:text-red-300" role="alert">
                {{ t('iqDetection.quarantine.rangeError', { min: 15, max: 1440 }) }}
              </span>
            </p>
          </div>
        </div>
      </template>
      <label class="flex items-center justify-between gap-3 border-t border-edge pt-3 text-xs font-semibold text-ink">
        {{ t('iqDetection.fingerprint.keep') }}
        <Toggle v-model="draft.quarantine_keep_schedulable" data-testid="iq-keep-schedulable" :aria-label="t('iqDetection.fingerprint.keep')" />
      </label>
      <label class="flex items-center justify-between gap-3 text-xs font-semibold text-ink">
        {{ t('iqDetection.fingerprint.auto') }}
        <Toggle v-model="draft.quarantine_recheck_enabled" data-testid="iq-auto-recheck" :aria-label="t('iqDetection.fingerprint.auto')" />
      </label>
      <div v-if="draft.quarantine_recheck_enabled" class="grid grid-cols-2 gap-3 text-xs font-medium text-ink-2">
        <label>{{ t('iqDetection.fingerprint.recheckInterval') }}
          <input v-model.number="draft.quarantine_recheck_interval_minutes" type="number" min="5" max="1440" required list="iq-recheck-options" class="input mt-1 w-full invalid:border-rose-500" data-testid="iq-recheck-interval" />
          <datalist id="iq-recheck-options"><option v-for="minutes in IQ_DETECTION_INTERVAL_OPTIONS" :key="minutes" :value="minutes" /></datalist>
        </label>
        <label>{{ t('iqDetection.fingerprint.passes') }}
          <input v-model.number="draft.quarantine_recheck_required_passes" type="number" min="1" max="10" required class="input mt-1 w-full invalid:border-rose-500" data-testid="iq-recheck-passes" />
        </label>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Toggle from '@/components/common/Toggle.vue'
import Select from '@/components/common/Select.vue'
import { IQ_DETECTION_INTERVAL_OPTIONS } from '../verdictMeta'
import { useIQSettingsContext } from './useIQSettingsDraft'

const { t } = useI18n()
const ctx = useIQSettingsContext()
const draft = ctx.draft
</script>
