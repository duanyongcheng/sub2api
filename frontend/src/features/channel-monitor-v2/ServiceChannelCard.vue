<template>
  <article
    class="group min-w-0 cursor-pointer rounded-2xl border border-edge bg-surface px-4 py-4 text-left shadow-sm transition hover:-translate-y-0.5 hover:shadow-md focus-within:ring-2 focus-within:ring-primary-500"
    :class="state === 'critical' ? 'border-rose-200 bg-gradient-to-b from-rose-50/70 to-surface dark:border-rose-500/30 dark:from-rose-500/10' : ''"
    :data-platform="entry.row.platform"
    :data-state="state"
    :data-group-id="entry.row.group_id ?? undefined"
    @click="emit('details')"
  >
    <header class="flex min-w-0 items-center gap-2.5">
      <span
        class="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-lg"
        :class="platformBadgeLightClass(entry.row.platform)"
      >
        <ProviderIcon
          :provider="entry.row.platform"
          :size="18"
          :style="{ color: platformAccentColor(entry.row.platform) }"
        />
      </span>
      <div class="min-w-0 flex-1">
        <button
          type="button"
          data-testid="service-channel-open"
          class="block max-w-full truncate text-left text-sm font-semibold text-ink focus-visible:outline-none"
          :title="title"
          :aria-label="t('channelMonitorV2.availability.openGroup', { name: title })"
          @click.stop="emit('details')"
        >{{ title }}</button>
        <p class="truncate text-[11px] text-ink-3">
          <template v-if="hasRate">{{ t('channelMonitorV2.service.userRate', { rate: rateMultiplier!.toFixed(2) }) }}</template>
          <template v-else>{{ provider }}</template>
        </p>
      </div>
      <span
        class="inline-flex shrink-0 items-center gap-1.5 rounded-full px-2.5 py-1 text-[11px] font-bold"
        :class="availabilityTone[state].pill"
      >
        <span class="h-1.5 w-1.5 rounded-full bg-current" />{{ stateLabel }}
      </span>
    </header>

    <div class="mt-4 flex items-end justify-between gap-3">
      <div>
        <p class="text-[11px] font-semibold text-ink-3">
          {{ t('channelMonitorV2.service.recentAvailability', { range: rangeLabel }) }}
        </p>
        <p
          data-testid="service-channel-availability"
          class="mt-1 text-[34px] font-bold leading-none tracking-tight tabular-nums"
          :class="headlineValueClass"
        >
          {{ availabilityDisplay }}<span v-if="availabilityDisplay !== '—'" class="ml-0.5 text-base text-ink-3">%</span>
        </p>
      </div>
      <Icon
        name="arrowRight"
        size="sm"
        class="mb-1 text-ink-3 opacity-0 transition group-hover:translate-x-0.5 group-hover:opacity-100"
        aria-hidden="true"
      />
    </div>

    <div class="mt-4 grid grid-cols-3 border-t border-edge pt-3">
      <div>
        <p class="text-[11px] font-semibold text-ink-3">{{ t('channelMonitorV2.service.firstToken') }}</p>
        <p
          data-testid="service-channel-ttft"
          class="mt-1 text-sm tabular-nums"
          :class="ttftDisplay === '—' ? 'font-semibold text-ink-3' : 'font-bold text-ink'"
        >{{ ttftDisplay }}</p>
      </div>
      <div class="border-l border-edge pl-3">
        <p class="text-[11px] font-semibold text-ink-3">{{ t('channelMonitorV2.service.speed') }}</p>
        <p
          data-testid="service-channel-speed"
          class="mt-1 text-sm tabular-nums"
          :class="speedDisplay === '—' ? 'font-semibold text-ink-3' : 'font-bold text-ink'"
        >{{ speedDisplay }}</p>
      </div>
      <div class="border-l border-edge pl-3">
        <p class="text-[11px] font-semibold text-ink-3">{{ t('channelMonitorV2.metrics.cacheRate') }}</p>
        <p
          data-testid="service-channel-cache"
          class="mt-1 text-sm tabular-nums"
          :class="cacheDisplay === '—' ? 'font-semibold text-ink-3' : 'font-bold text-ink'"
        >{{ cacheDisplay }}</p>
      </div>
    </div>

    <div class="mt-3.5">
      <div @click.stop>
        <AvailabilityTimeline :buckets="entry.row.buckets" :coverage="coverage" dense />
      </div>
      <div class="mt-1.5 flex justify-between gap-2 text-[10.5px] tabular-nums text-ink-3">
        <span>{{ t('channelMonitorV2.service.timelinePast') }}</span>
        <span>{{ t('channelMonitorV2.service.latestPoint', { time: latestTime }) }}</span>
      </div>
    </div>

    <GroupVerificationLayers
      v-if="verification"
      :verification="verification"
      fingerprint-only
      embedded-card
      @verify-details="emit('verify-details', $event)"
    />
  </article>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MonitorCoverage } from '@/api/channelMonitorV2'
import type { PublicGroupVerificationData } from '@/features/iq-detection/user/publicTypes'
import Icon from '@/components/icons/Icon.vue'
import GroupVerificationLayers from '@/features/iq-detection/user/GroupVerificationLayers.vue'
import ProviderIcon from '@/components/user/monitor/ProviderIcon.vue'
import AvailabilityTimeline from './AvailabilityTimeline.vue'
import {
  type AvailabilityEntry,
  availabilityState,
  availabilityTone,
  availabilityValue,
  monitorRowLabel,
} from './monitorAvailability'
import { formatMonitorPercent, formatMonitorSeconds, formatMonitorStreamingTps } from './monitorFormat'
import { platformAccentColor, platformBadgeLightClass, platformLabel } from '@/utils/platformColors'

const props = defineProps<{
  entry: AvailabilityEntry
  coverage: MonitorCoverage
  rangeLabel: string
  rateMultiplier?: number
  verification?: PublicGroupVerificationData
}>()
const emit = defineEmits<{ details: []; 'verify-details': [id: number] }>()
const { t, locale } = useI18n()

const state = computed(() => availabilityState(props.entry.row.health))
const provider = computed(() => platformLabel(props.entry.row.platform))
const title = computed(() => monitorRowLabel(props.entry.row, t('channelMonitorV2.otherModels')))
const hasRate = computed(() => props.rateMultiplier != null && Number.isFinite(props.rateMultiplier))
const stateLabel = computed(() => t(`channelMonitorV2.availability.states.${state.value}`))
const headlineValueClass = computed(() =>
  state.value === 'healthy'
    ? 'text-emerald-600 dark:text-emerald-400'
    : availabilityTone[state.value].value,
)
const availabilityDisplay = computed(() => {
  const value = availabilityValue(props.entry.row.metrics, props.entry.row.health)
  return value == null ? '—' : (value * 100).toFixed(1)
})
const ttftDisplay = computed(() =>
  state.value === 'unknown' ? '—' : formatMonitorSeconds(props.entry.row.metrics.ttft.avg_ms),
)
const speedDisplay = computed(() =>
  state.value === 'unknown' ? '—' : formatMonitorStreamingTps(props.entry.row.metrics),
)
const cacheDisplay = computed(() => {
  const metrics = props.entry.row.metrics
  const unavailable =
    state.value === 'unknown' ||
    (availabilityValue(metrics, props.entry.row.health) === 0 &&
      metrics.success_requests === 0 &&
      metrics.cache_rate === 0)
  return unavailable ? '—' : formatMonitorPercent(metrics.cache_rate)
})
const latestTime = computed(() => {
  const points = [...props.entry.row.buckets].sort(
    (a, b) => Date.parse(a.bucket_start) - Date.parse(b.bucket_start),
  )
  return formatTime(points.at(-1)?.bucket_start || props.coverage.data_through)
})

function formatTime(value: string) {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '—'
  return date.toLocaleString(locale.value, {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}
</script>
