<template>
  <button v-if="hasFingerprint" type="button" data-testid="verification-fingerprint"
    class="relative block w-full border-t border-edge text-left text-xs focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary-500"
    :class="embeddedCard ? 'mt-3.5 px-0 pb-0 pt-3 hover:opacity-95' : 'px-4 py-3 hover:bg-surface-2'"
    @click.stop="open" @keydown.enter.prevent.stop="open" @keydown.space.prevent.stop="open" @mouseleave="hovered = null">
    <span class="flex items-center justify-between gap-2">
      <strong class="text-[13px] text-ink">{{ t('iqDetection.benchmark.dubias_fingerprint') }}</strong>
      <span class="inline-flex items-center gap-1.5 font-semibold" :class="statusTextClass">
        <span class="h-1.5 w-1.5 rounded-full" :class="statusDotClass" />{{ status }}
      </span>
    </span>
    <span class="mt-1 block break-words text-[11px] text-ink-2">{{ subtitle }}</span>
    <span class="relative mt-2 grid gap-[3px]" style="grid-template-columns: repeat(18, minmax(0, 1fr))">
      <span v-for="(run, index) in slots" :key="index" class="h-5 rounded-[4px]" data-testid="fingerprint-slot"
        :class="!run ? 'bg-surface-3' : fingerprintPassed(run) ? 'bg-emerald-500' : 'bg-amber-400'"
        :aria-label="run ? tooltip(run) : undefined" @mouseenter="hovered = run" @mouseleave="hovered = null" />
      <span v-if="hovered" role="tooltip" class="pointer-events-none absolute inset-x-0 bottom-full mb-1 break-words rounded-lg bg-gray-900 px-2 py-1.5 text-center text-[11px] text-white shadow-md">
        {{ tooltip(hovered) }}
      </span>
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
import { fingerprintPassed, resolvePublicRunScore, runTimestamp } from './publicMeta'
import type { IQDetectionPublicRun, PublicGroupVerificationData } from './publicTypes'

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
const latest = computed(() => props.verification.runs[0])
const hasFingerprint = computed(() => latest.value || props.verification.benchmarks.includes('dubias_fingerprint'))
const passed = computed(() => latest.value && fingerprintPassed(latest.value))
const status = computed(() => {
  if (!latest.value) return t('iqDetection.verdict.untested')
  if (passed.value) return t('iqDetection.fingerprint.matched')
  return t(latest.value.verdict === 'warning' ? 'iqDetection.fingerprint.warning' : 'iqDetection.fingerprint.failed')
})
const statusTextClass = computed(() => !latest.value ? 'text-ink-3' : passed.value ? 'text-ink-2' : 'text-amber-600')
const statusDotClass = computed(() => !latest.value ? 'bg-ink-3' : passed.value ? 'bg-emerald-500' : 'bg-amber-400')
const subtitle = computed(() => {
  const model = latest.value?.requested_model || group.value.configured_model
  const mode = t(group.value.fingerprint_mode === 'group_sample' ? 'iqDetection.fingerprint.fromSample' : 'iqDetection.fingerprint.fromPatrol')
  // The public response omits zero-minute intervals.
  const n = group.value.interval_minutes
  const cadence = n ? [t('iqDetection.public.about.everyMinutes', { n }), t('iqDetection.fingerprint.slot', { n })]
    : [t('iqDetection.fingerprint.manualSample')]
  return [model, mode, ...cadence].filter(Boolean).join(' · ')
})
const slots = computed(() => Array.from({ length: 18 }, (_, index) => props.verification.runs[17 - index] ?? null))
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
  return [timestamp(run), t('iqDetection.public.legend.' + run.verdict), run.fingerprint_prediction || run.fingerprint_family,
    formatProbability(run.fingerprint_probability)].filter(Boolean).join(' · ')
}
function open() {
  emit('verify-details', group.value.group_id)
}
</script>
