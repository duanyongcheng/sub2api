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
            <li v-for="run in section.runs" :key="run.id" class="flex items-center justify-between gap-2 py-2">
              <div class="min-w-0 space-y-1">
                <p class="break-words font-medium text-ink">{{ run.requested_model }} → {{ run.fingerprint_prediction || run.fingerprint_family || '—' }}</p>
                <time class="tabular-nums">{{ formatDateTime(runTimestamp(run)) }}</time>
              </div>
              <div class="shrink-0 space-y-1 text-right">
                <div :class="resultClass(run)">{{ result(run) }}</div>
                <div class="font-mono tabular-nums" data-testid="verification-run-rates">{{ rates(run) }}</div>
              </div>
            </li>
          </ol>
        </section>
      </div>
      <div v-for="key in iqBenchmarks" :key="key" class="rounded-field border border-edge p-3">
        <h4 class="font-semibold text-ink">{{ t('iqDetection.public.benchmarks.' + key + '.name') }}</h4>
        <p class="mt-1">{{ result(verification.group.latest_runs_by_benchmark[key]) }}</p>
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
import { formatDateTime, formatProbability } from '../verdictMeta'
import {
  describePublicRunResult,
  fingerprintPassed,
  pickPublicArtifactHtml,
  publicFingerprintRates,
  runTimestamp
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
  return description.key === 'none' ? t('iqDetection.public.legend.' + run.verdict)
    : t('iqDetection.public.result.' + description.key, description.params)
}
function resultClass(run: IQDetectionPublicRun) {
  if (fingerprintPassed(run)) return 'text-emerald-600'
  if (run.verdict === 'degraded') return 'text-rose-600'
  return run.verdict === 'error' ? 'text-ink-3' : 'text-amber-600'
}
function rates(run: IQDetectionPublicRun) {
  const value = publicFingerprintRates(run)
  if (value.passRate == null && value.confidence == null) return '—'
  return t('iqDetection.fingerprint.rates', {
    passRate: formatProbability(value.passRate ?? undefined),
    confidence: formatProbability(value.confidence ?? undefined)
  })
}
</script>
