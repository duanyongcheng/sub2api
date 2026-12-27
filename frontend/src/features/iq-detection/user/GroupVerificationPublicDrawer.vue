<template>
  <BaseDialog show variant="drawer" :title="verification.group.group_name + ' · ' + t('iqDetection.fingerprint.verify')" @close="emit('close')">
    <div class="space-y-4 text-xs text-ink-2">
      <div v-if="verification.benchmarks.includes('dubias_fingerprint') || verification.runs.length" class="space-y-3">
        <h4 class="text-sm font-semibold text-ink">{{ t('iqDetection.fingerprint.history') }}</h4>
        <p class="rounded-lg bg-surface-3 p-3 leading-relaxed">{{ t('iqDetection.fingerprint.closed') }}</p>
        <p v-if="verification.historyFailed" role="status">{{ t('iqDetection.public.trend.error') }}</p>
        <p v-else-if="!verification.runs.length">{{ t('iqDetection.public.trend.empty') }}</p>
        <ol class="divide-y divide-edge">
          <li v-for="run in verification.runs" :key="run.id" class="flex items-center justify-between gap-2 py-2">
            <div class="min-w-0 space-y-1">
              <p class="break-words font-medium text-ink">{{ run.requested_model }} → {{ run.fingerprint_prediction || run.fingerprint_family || '—' }}</p>
              <time class="tabular-nums">{{ formatDateTime(runTimestamp(run)) }}</time>
            </div>
            <div class="shrink-0 space-y-1 text-right">
              <div :class="fingerprintPassed(run) ? 'text-emerald-600' : 'text-amber-600'">{{ result(run) }}</div>
              <span class="font-mono">{{ formatProbability(run.fingerprint_probability) }}</span>
            </div>
          </li>
        </ol>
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
import { describePublicRunResult, fingerprintPassed, pickPublicArtifactHtml, runTimestamp } from './publicMeta'
import type { IQDetectionPublicRun, PublicGroupVerificationData } from './publicTypes'

const props = defineProps<{ verification: PublicGroupVerificationData }>()
const emit = defineEmits<{ close: []; gallery: [] }>()
const { t } = useI18n()
const iqBenchmarks = computed(() => props.verification.benchmarks.filter(key => key !== 'dubias_fingerprint'))
function result(run?: IQDetectionPublicRun) {
  if (!run) return t('iqDetection.verdict.untested')
  const description = describePublicRunResult(run)
  return description.key === 'none' ? t('iqDetection.public.legend.' + run.verdict)
    : t('iqDetection.public.result.' + description.key, description.params)
}
</script>
