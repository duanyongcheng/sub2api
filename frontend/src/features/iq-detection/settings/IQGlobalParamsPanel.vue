<template>
  <div v-if="draft" class="grid grid-cols-1 gap-4 xl:grid-cols-2 xl:items-start" data-testid="iq-global-params">
    <!-- Scheduled patrol master switch -->
    <section class="overflow-hidden rounded-card border border-edge bg-surface shadow-xs">
      <div class="flex items-center justify-between gap-4 bg-surface-2 px-4 py-3 sm:px-5">
        <div class="min-w-0">
          <h3 id="iq-schedule-title" class="text-[13.5px] font-semibold text-ink">{{ t('iqDetection.settings.scheduleSectionTitle') }}</h3>
          <p class="mt-0.5 text-xs leading-relaxed text-ink-2">{{ t('iqDetection.settings.global.scheduleHint') }}</p>
        </div>
        <Toggle v-model="draft.enabled" data-testid="iq-schedule-toggle" aria-labelledby="iq-schedule-title" />
      </div>
      <p class="border-t border-edge px-4 py-2.5 font-mono text-[11px] tabular-nums text-ink-3 sm:px-5">
        {{
          draft.last_scheduled_at
            ? t('iqDetection.settings.lastScheduledAt', { time: formatDateTime(draft.last_scheduled_at) })
            : t('iqDetection.settings.neverScheduled')
        }}
      </p>
    </section>

    <!-- Reasoning effort per benchmark -->
    <section class="overflow-hidden rounded-card border border-edge bg-surface shadow-xs">
      <div class="bg-surface-2 px-4 py-3 sm:px-5">
        <h3 class="text-[13.5px] font-semibold text-ink">{{ t('iqDetection.settings.global.effortTitle') }}</h3>
        <p class="mt-0.5 text-xs leading-relaxed text-ink-2">{{ t('iqDetection.settings.effortHint') }}</p>
      </div>
      <div class="divide-y divide-edge border-t border-edge">
        <div v-for="bench in IQ_DETECTION_BENCHMARK_OPTIONS" :key="bench" class="flex flex-wrap items-center justify-between gap-2 px-4 py-3 sm:px-5">
          <span class="text-[13px] font-semibold text-ink">{{ t(`iqDetection.benchmark.${bench}`) }}</span>
          <div class="seg flex-wrap" role="group" :aria-label="t(`iqDetection.benchmark.${bench}`)">
            <button
              v-for="eff in IQ_EFFORT_OPTIONS"
              :key="eff"
              type="button"
              class="font-mono uppercase"
              :data-testid="`iq-effort-${bench}-${eff}`"
              :class="{ on: draft.benchmark_efforts[bench] === eff }"
              :aria-pressed="draft.benchmark_efforts[bench] === eff"
              @click="draft.benchmark_efforts[bench] = eff"
            >
              {{ eff }}
            </button>
          </div>
        </div>
      </div>
    </section>

    <!-- Fingerprint judgement -->
    <section class="overflow-hidden rounded-card border border-edge bg-surface shadow-xs xl:col-span-2">
      <h3 class="border-b border-edge bg-surface-2 px-4 py-3 text-[13.5px] font-semibold text-ink sm:px-5">
        {{ t('iqDetection.fingerprint.settings') }}
      </h3>
      <div class="grid gap-3 p-4 text-xs font-medium text-ink-2 sm:grid-cols-2 sm:px-5 lg:grid-cols-4">
        <label>{{ t('iqDetection.fingerprint.matchMode') }}
          <select v-model="draft.fingerprint_match_mode" class="input mt-1 w-full" data-testid="iq-match-mode">
            <option value="family">{{ t('iqDetection.fingerprint.family') }}</option>
            <option value="exact">{{ t('iqDetection.fingerprint.exact') }}</option>
          </select>
        </label>
        <label>{{ t('iqDetection.fingerprint.threshold') }}
          <input v-model.number="draft.fingerprint_confidence_threshold" type="number" min="0" max="100" required
            class="input mt-1 w-full invalid:border-rose-500" data-testid="iq-confidence" />
        </label>
        <label>{{ t('iqDetection.settings.global.passRatio') }}
          <input v-model.number="draft.fingerprint_pass_ratio" type="number" min="0" max="100" required
            class="input mt-1 w-full invalid:border-rose-500" data-testid="iq-pass-ratio" aria-describedby="iq-pass-ratio-hint" />
        </label>
        <label>{{ t('iqDetection.fingerprint.streak') }}
          <input v-model.number="draft.fingerprint_fail_streak" type="number" min="1" max="10" required
            class="input mt-1 w-full invalid:border-rose-500" data-testid="iq-fail-streak" />
        </label>
        <p id="iq-pass-ratio-hint" class="text-[11px] font-normal leading-relaxed text-ink-3 sm:col-span-2 lg:col-span-4">
          {{ t('iqDetection.settings.global.passRatioHint') }}
        </p>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Toggle from '@/components/common/Toggle.vue'
import { formatDateTime, IQ_DETECTION_BENCHMARK_OPTIONS } from '../verdictMeta'
import { IQ_EFFORT_OPTIONS } from './groupBenchmarkSettings'
import { useIQSettingsContext } from './useIQSettingsDraft'

const { t } = useI18n()
const { draft } = useIQSettingsContext()
</script>
