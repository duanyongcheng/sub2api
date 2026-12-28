<template>
  <button v-if="hasFingerprint" type="button" data-testid="verification-fingerprint"
    class="relative block w-full border-t border-edge text-left text-xs focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary-500"
    :class="embeddedCard ? 'mt-3.5 px-0 pb-0 pt-3 hover:opacity-95' : 'px-4 py-3 hover:bg-surface-2'"
    @click.stop="open" @keydown.enter.prevent.stop="open" @keydown.space.prevent.stop="open" @mouseleave="hovered = null">
    <span class="flex items-center justify-between gap-2">
      <strong class="text-[13px] text-ink">{{ t('iqDetection.benchmark.dubias_fingerprint') }}</strong>
      <span class="inline-flex items-center gap-1.5 font-semibold" :class="statusTextClass" data-testid="fingerprint-status">
        <span class="h-1.5 w-1.5 rounded-full" :class="statusDotClass" />{{ status }}
      </span>
    </span>
    <span class="mt-1 block break-words text-[11px] text-ink-2">{{ subtitle }}</span>
    <span v-for="strip in strips" :key="strip.model || '-'" class="mt-2 block" data-testid="fingerprint-strip" :data-model="strip.model">
      <span class="flex flex-wrap items-baseline justify-between gap-x-2 text-[10.5px] tabular-nums text-ink-2">
        <span v-if="strips.length > 1" class="min-w-0 truncate font-mono font-semibold text-ink" data-testid="fingerprint-strip-model">{{ strip.model }}</span>
        <span v-if="strip.rates" class="ml-auto" data-testid="fingerprint-strip-rates">{{ strip.rates }}</span>
      </span>
      <span class="relative mt-1 grid gap-[3px]" style="grid-template-columns: repeat(18, minmax(0, 1fr))">
        <span v-for="(run, index) in strip.slots" :key="index" class="h-5 rounded-[4px]" data-testid="fingerprint-slot"
          :class="publicFingerprintSlotClass(run)"
          :aria-label="run ? tooltip(run) : undefined" @mouseenter="hovered = run" @mouseleave="hovered = null" />
      </span>
    </span>
    <span v-if="hovered" role="tooltip" class="pointer-events-none absolute inset-x-0 bottom-full mb-1 break-words rounded-lg bg-gray-900 px-2 py-1.5 text-center text-[11px] text-white shadow-md">
      {{ tooltip(hovered) }}
    </span>
    <span class="mt-1.5 flex flex-wrap justify-between gap-x-1 text-[10.5px] tabular-nums text-ink-2">
      <span>{{ t('iqDetection.fingerprint.legend') }}</span>
      <span v-if="latest">{{ t('iqDetection.fingerprint.latest', { time: timestamp(latest) }) }}</span>
    </span>
  </button>
  <button v-if="iq.length && !fingerprintOnly" type="button" data-testid="verification-iq"
    class="flex min-h-9 w-full flex-wrap items-center gap-x-2 gap-y-1 border-t border-edge px-4 py-2 text-left text-xs hover:bg-surface-2 focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary-500"
    @click.stop="open" @keydown.enter.prevent.stop="open" @keydown.space.prevent.stop="open">
    <span class="h-1.5 w-1.5 rounded-full" :class="iqTone" />
    <strong class="text-ink">{{ t('iqDetection.fingerprint.iq') }}</strong>
    <span class="text-[11px] tabular-nums text-ink-2">{{ iq.map(item => item.label).join(' · ') }}</span>
    <span class="ml-auto font-medium text-primary-700">{{ t('iqDetection.fingerprint.verify') }} ›</span>
  </button>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { formatProbability } from '../verdictMeta'
import {
  fingerprintPassed,
  publicFingerprintRates,
  publicFingerprintSlotClass,
  resolvePublicRunScore,
  runTimestamp
} from './publicMeta'
import type { IQDetectionPublicRun, PublicGroupVerificationData } from './publicTypes'

const SLOT_COUNT = 18

const props = withDefaults(defineProps<{
  verification: PublicGroupVerificationData
  fingerprintOnly?: boolean
  embeddedCard?: boolean
}>(), {
  fingerprintOnly: false,
  embeddedCard: false,
})
const emit = defineEmits<{ 'verify-details': [id: number] }>()
const { t } = useI18n()
const hovered = ref<IQDetectionPublicRun | null>(null)
const group = computed(() => props.verification.group)
const latest = computed<IQDetectionPublicRun | undefined>(() => props.verification.runs[0])
const hasFingerprint = computed(() => latest.value || props.verification.benchmarks.includes('dubias_fingerprint'))

function ratesText(run: IQDetectionPublicRun | undefined): string {
  const rates = publicFingerprintRates(run)
  if (rates.passRate == null && rates.confidence == null) return ''
  return t('iqDetection.fingerprint.rates', {
    passRate: formatProbability(rates.passRate ?? undefined),
    confidence: formatProbability(rates.confidence ?? undefined)
  })
}

/** One 18-slot strip per probe model (oldest left, newest right). */
const strips = computed(() => {
  const models = props.verification.models?.length
    ? props.verification.models
    : [{ model: latest.value?.requested_model || group.value.configured_model || '', runs: props.verification.runs }]
  return models.map((item) => ({
    model: item.model,
    latest: item.runs[0],
    rates: ratesText(item.runs[0]),
    slots: Array.from({ length: SLOT_COUNT }, (_, index) => item.runs[SLOT_COUNT - 1 - index] ?? null)
  }))
})

/** Latest run of every strip; the header reflects the worst of them. */
const latestPerStrip = computed(() => strips.value.map((strip) => strip.latest).filter((run): run is IQDetectionPublicRun => !!run))
const headerVerdict = computed(() => {
  const runs = latestPerStrip.value
  if (runs.length === 0) return null
  if (runs.some((run) => run.verdict === 'degraded')) return 'degraded'
  if (runs.some((run) => run.verdict === 'warning' || (run.verdict === 'normal' && !fingerprintPassed(run)))) return 'warning'
  if (runs.some((run) => run.verdict === 'error')) return 'error'
  return 'normal'
})
const status = computed(() => {
  switch (headerVerdict.value) {
    case null: return t('iqDetection.verdict.untested')
    case 'normal': return t('iqDetection.fingerprint.matched')
    case 'warning': return t('iqDetection.fingerprint.warning')
    case 'degraded': return t('iqDetection.fingerprint.failed')
    default: return t('iqDetection.public.legend.error')
  }
})
const statusTextClass = computed(() => {
  switch (headerVerdict.value) {
    case 'normal': return 'text-ink-2'
    case 'warning': return 'text-amber-600'
    case 'degraded': return 'text-rose-600'
    default: return 'text-ink-3'
  }
})
const statusDotClass = computed(() => {
  switch (headerVerdict.value) {
    case 'normal': return 'bg-emerald-500'
    case 'warning': return 'bg-amber-400'
    case 'degraded': return 'bg-rose-500'
    default: return 'bg-ink-3'
  }
})
const subtitle = computed(() => {
  const model = strips.value.length > 1 ? '' : strips.value[0]?.model || group.value.configured_model
  const mode = t(group.value.fingerprint_mode === 'group_sample' ? 'iqDetection.fingerprint.fromSample' : 'iqDetection.fingerprint.fromPatrol')
  // The public response omits zero-minute intervals.
  const n = group.value.benchmark_intervals?.dubias_fingerprint ?? group.value.interval_minutes
  const cadence = n ? [t('iqDetection.public.about.everyMinutes', { n }), t('iqDetection.fingerprint.slot', { n })]
    : [t('iqDetection.fingerprint.manualSample')]
  return [model, mode, ...cadence].filter(Boolean).join(' · ')
})
const iq = computed(() => props.verification.benchmarks.filter(key => key !== 'dubias_fingerprint').map(key => {
  const run = group.value.latest_runs_by_benchmark[key]
  const score = run && resolvePublicRunScore(run)
  const label = key === 'candy_logic'
    ? t('iqDetection.fingerprint.logic', { score: run?.graded_count ? run.correct_count + '/' + run.graded_count : '—' })
    : t('iqDetection.fingerprint.pelican', { score: score == null ? '—' : Math.round(score) })
  return { run, label }
}))
const iqTone = computed(() => {
  if (iq.value.some(item => item.run && item.run.verdict !== 'normal')) return 'bg-amber-400'
  return iq.value.every(item => item.run) ? 'bg-emerald-500' : 'bg-ink-3'
})

function timestamp(run: IQDetectionPublicRun) {
  const date = new Date(runTimestamp(run))
  if (Number.isNaN(date.getTime())) return '—'
  const pad = (n: number) => String(n).padStart(2, '0')
  return pad(date.getMonth() + 1) + '/' + pad(date.getDate()) + ' ' + pad(date.getHours()) + ':' + pad(date.getMinutes())
}
function tooltip(run: IQDetectionPublicRun) {
  return [timestamp(run), strips.value.length > 1 ? run.requested_model : '', t('iqDetection.public.legend.' + run.verdict),
    run.fingerprint_prediction || run.fingerprint_family, ratesText(run)].filter(Boolean).join(' · ')
}
function open() {
  emit('verify-details', group.value.group_id)
}
</script>
