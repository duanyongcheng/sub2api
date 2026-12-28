<template>
  <BaseDialog show variant="drawer" :title="verification.group.group_name + ' · ' + t('iqDetection.fingerprint.verify')" @close="emit('close')">
    <div class="space-y-4 text-xs text-ink-2">
      <div v-if="verification.benchmarks.includes('dubias_fingerprint') || verification.runs.length" class="space-y-3">
        <h4 class="text-sm font-semibold text-ink">{{ t('iqDetection.fingerprint.history') }}</h4>
        <p class="rounded-lg bg-surface-3 p-3 leading-relaxed">{{ t('iqDetection.fingerprint.closed') }}</p>
        <p v-if="verification.historyFailed" role="status">{{ t('iqDetection.public.trend.error') }}</p>
        <p v-else-if="!verification.runs.length">{{ t('iqDetection.public.trend.empty') }}</p>
        <section v-for="section in sections" :key="section.model || '-'" class="space-y-1" data-testid="verification-model-section">
          <h5 v-if="sections.length > 1" class="break-words pt-1 font-mono text-[12px] font-semibold text-ink">{{ section.model }}</h5>
          <ol class="divide-y divide-edge">
            <li v-for="run in section.runs" :key="run.id" class="flex flex-wrap items-center justify-between gap-x-2 gap-y-1 py-2">
              <div class="min-w-[140px] flex-1 space-y-1">
                <p class="break-words font-medium text-ink">{{ run.requested_model }} → {{ run.fingerprint_prediction || run.fingerprint_family || '—' }}</p>
                <time class="tabular-nums">{{ formatDateTime(runTimestamp(run)) }}</time>
              </div>
              <div class="ml-auto shrink-0 space-y-1 text-right">
                <div class="font-semibold" :class="resultClass(run)">{{ result(run) }}</div>
                <div class="font-mono tabular-nums" data-testid="verification-run-rates">{{ rates(run) }}</div>
              </div>
            </li>
          </ol>
        </section>
      </div>
      <div v-for="key in iqBenchmarks" :key="key" class="rounded-field border border-edge p-3" :data-testid="`verification-iq-card-${key}`">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h4 class="font-semibold text-ink">{{ t('iqDetection.public.benchmarks.' + key + '.name') }}</h4>
          <span
            class="inline-flex items-center gap-1.5 font-semibold"
            :class="iqVerdictTextClass(verification.group.latest_runs_by_benchmark[key])"
            :data-testid="`verification-iq-verdict-${key}`"
          >
            <span
              class="h-1.5 w-1.5 rounded-full"
              :class="verdictDotClasses(iqVerdict(verification.group.latest_runs_by_benchmark[key]))"
              aria-hidden="true"
            />
            {{ t('iqDetection.verdict.' + iqVerdict(verification.group.latest_runs_by_benchmark[key])) }}
          </span>
        </div>
        <p v-if="verification.group.latest_runs_by_benchmark[key]" class="mt-1">
          {{ result(verification.group.latest_runs_by_benchmark[key]) }}
        </p>
      </div>
      <button v-if="pickPublicArtifactHtml(verification.group.latest_runs_by_benchmark.pelican_svg)" class="btn btn-secondary" @click="emit('gallery')">
        {{ t('iqDetection.public.gallery.tabTitle') }} ›
      </button>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { formatDateTime, verdictDotClasses } from '../verdictMeta'
import type { DisplayVerdict } from '../verdictMeta'
import {
  describePublicRunResult,
  fingerprintTextClasses,
  formatFingerprintRate,
  pickPublicArtifactHtml,
  publicFingerprintRates,
  publicFingerprintTier,
  runTimestamp,
  toDisplayVerdict
} from './publicMeta'
import type { IQDetectionPublicRun, PublicGroupVerificationData } from './publicTypes'

const props = defineProps<{ verification: PublicGroupVerificationData }>()
const emit = defineEmits<{ close: []; gallery: [] }>()
const { t } = useI18n()
const iqBenchmarks = computed(() => props.verification.benchmarks.filter(key => key !== 'dubias_fingerprint'))
const sections = computed(() => props.verification.models?.length
  ? props.verification.models.filter(item => item.runs.length > 0)
  : [{ model: '', runs: props.verification.runs }])

function result(run?: IQDetectionPublicRun) {
  if (!run) return t('iqDetection.verdict.untested')
  const description = describePublicRunResult(run)
  if (description.key === 'none') {
    if (run.benchmark_type === 'dubias_fingerprint') {
      return t('iqDetection.fingerprint.errorLabel')
    }
    const verdict = toDisplayVerdict(run.verdict)
    return t('iqDetection.public.legend.' + (verdict === 'untested' || verdict === 'inFlight' ? 'error' : verdict))
  }
  return t('iqDetection.public.result.' + description.key, description.params)
}
function resultClass(run: IQDetectionPublicRun) {
  return fingerprintTextClasses[publicFingerprintTier(run)]
}
function iqVerdict(run?: IQDetectionPublicRun): DisplayVerdict {
  return run ? toDisplayVerdict(run.verdict) : 'untested'
}
function iqVerdictTextClass(run?: IQDetectionPublicRun): string {
  switch (iqVerdict(run)) {
    case 'normal': return 'text-emerald-700 dark:text-emerald-300'
    case 'warning': return 'text-amber-700 dark:text-amber-400'
    case 'degraded': return 'text-rose-600 dark:text-rose-400'
    case 'error': return 'text-red-600 dark:text-red-400'
    default: return 'text-ink-3'
  }
}
function rates(run: IQDetectionPublicRun) {
  const value = publicFingerprintRates(run)
  if (value.passRate == null && value.confidence == null) return '—'
  return t('iqDetection.fingerprint.rates', {
    passRate: formatFingerprintRate(value.passRate),
    confidence: formatFingerprintRate(value.confidence)
  })
}
</script>
