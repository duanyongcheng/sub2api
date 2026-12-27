<template>
  <BaseDialog
    :show="show && entry != null"
    variant="drawer"
    drawer-width="520px"
    :title="entry ? title : ''"
    @close="emit('close')"
  >
    <template v-if="entry">
      <div class="space-y-5">
        <header class="flex items-center gap-2.5" data-testid="service-detail-meta">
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
          <p class="min-w-0 flex-1 truncate text-xs font-medium text-ink-2">
            {{ provider }}<span v-if="hasRate" class="text-ink-3"> · {{ t('channelMonitorV2.service.userRate', { rate: rateMultiplier!.toFixed(2) }) }}</span>
          </p>
          <span
            class="inline-flex shrink-0 items-center gap-1.5 rounded-full px-2.5 py-1 text-[11px] font-bold"
            :class="availabilityTone[state].pill"
          >
            <span class="h-1.5 w-1.5 rounded-full bg-current" />{{ stateLabel }}
          </span>
        </header>

        <section class="grid grid-cols-2 gap-2 sm:grid-cols-4" data-testid="service-detail-kpis">
          <div v-for="kpi in summary" :key="kpi.label" class="rounded-xl border border-edge bg-surface-2 p-3">
            <p class="text-[11px] text-ink-3">{{ kpi.label }}</p>
            <strong class="mt-1 block text-base font-bold tabular-nums text-ink">{{ kpi.value }}</strong>
            <span v-if="kpi.subtext" class="mt-0.5 block text-[10px] text-ink-3">{{ kpi.subtext }}</span>
          </div>
        </section>

        <section class="space-y-2">
          <h3 class="text-sm font-semibold text-ink">{{ t('channelMonitorV2.service.trend') }}</h3>
          <MonitorTrendChart :trend="entry.row.buckets" :coverage="coverage" compact operations />
        </section>

        <section v-if="sortedChildren.length" class="space-y-2">
          <h3 class="text-sm font-semibold text-ink">{{ t('channelMonitorV2.service.modelBreakdown') }}</h3>
          <div class="overflow-x-auto rounded-xl border border-edge">
            <table class="min-w-full text-xs" data-testid="service-detail-models">
              <thead class="bg-surface-2 text-left text-[10px] text-ink-3">
                <tr>
                  <th scope="col" class="px-3 py-2">{{ t('channelMonitorV2.service.model') }}</th>
                  <th scope="col" class="px-3 py-2">{{ t('channelMonitorV2.availability.columns.availability') }}</th>
                  <th scope="col" class="px-3 py-2">{{ t('channelMonitorV2.service.firstToken') }}</th>
                  <th scope="col" class="px-3 py-2">{{ t('channelMonitorV2.service.speed') }}</th>
                  <th scope="col" class="px-3 py-2">{{ t('channelMonitorV2.metrics.cacheRate') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-edge">
                <tr v-for="child in sortedChildren" :key="monitorRowKey(child)">
                  <td
                    class="max-w-36 truncate px-3 py-2 font-medium text-ink"
                    :title="childLabel(child)"
                  >{{ childLabel(child) }}</td>
                  <td
                    class="px-3 py-2 tabular-nums"
                    :class="availabilityTone[availabilityState(child.health)].value"
                  >{{ formatAvailability(child.metrics, child.health) }}</td>
                  <td class="px-3 py-2 tabular-nums text-ink-2">{{ childTtft(child) }}</td>
                  <td class="px-3 py-2 tabular-nums text-ink-2">{{ childSpeed(child) }}</td>
                  <td class="px-3 py-2 tabular-nums text-ink-2">{{ childCache(child) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <ServiceErrorDistribution
          :rows="errorRows"
          :admin="isAdmin"
          :loading="errorsLoading"
          :error="errorsError"
          :range-label="rangeLabel"
          @retry="loadErrors"
        />

        <section v-if="verification" class="space-y-2">
          <div class="flex items-center justify-between gap-2">
            <h3 class="text-sm font-semibold text-ink">{{ t('channelMonitorV2.service.verification') }}</h3>
            <button
              type="button"
              class="text-xs font-semibold text-primary-700"
              @click="openVerification(verification.group.group_id)"
            >{{ t('iqDetection.fingerprint.verify') }} ›</button>
          </div>
          <GroupVerificationLayers :verification="verification" @verify-details="openVerification" />
        </section>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MonitorCoverage, MonitorErrorRow, MonitorFilter, MonitorMatrixRow } from '@/api/channelMonitorV2'
import * as api from '@/api/channelMonitorV2'
import type { PublicGroupVerificationData } from '@/features/iq-detection/user/publicTypes'
import BaseDialog from '@/components/common/BaseDialog.vue'
import GroupVerificationLayers from '@/features/iq-detection/user/GroupVerificationLayers.vue'
import MonitorTrendChart from './MonitorTrendChart.vue'
import ServiceErrorDistribution from './ServiceErrorDistribution.vue'
import ProviderIcon from '@/components/user/monitor/ProviderIcon.vue'
import {
  type AvailabilityEntry,
  availabilitySeverity,
  availabilityState,
  availabilityTone,
  formatAvailability,
  monitorChildLabel,
  monitorRowKey,
  monitorRowLabel,
} from './monitorAvailability'
import { formatMonitorMs, formatMonitorPercent, formatMonitorSeconds, formatMonitorStreamingTps } from './monitorFormat'
import { platformAccentColor, platformBadgeLightClass, platformLabel } from '@/utils/platformColors'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{
  show: boolean
  entry: AvailabilityEntry | null
  coverage: MonitorCoverage
  rangeLabel: string
  appliedRange: MonitorFilter['range']
  isAdmin: boolean
  rateMultiplier?: number
  verification?: PublicGroupVerificationData
}>()
const emit = defineEmits<{ close: []; 'verify-details': [id: number] }>()
const { t, locale } = useI18n()

const errorRows = ref<MonitorErrorRow[]>([])
const errorsLoading = ref(false)
const errorsError = ref('')
let controller: AbortController | null = null
let sequence = 0

const state = computed(() => (props.entry ? availabilityState(props.entry.row.health) : 'unknown'))
const provider = computed(() => (props.entry ? platformLabel(props.entry.row.platform) : ''))
const title = computed(() =>
  props.entry ? monitorRowLabel(props.entry.row, t('channelMonitorV2.otherModels')) : '',
)
const stateLabel = computed(() => t(`channelMonitorV2.availability.states.${state.value}`))
const hasRate = computed(() => props.rateMultiplier != null && Number.isFinite(props.rateMultiplier))

function childLabel(child: MonitorMatrixRow): string {
  return props.entry
    ? monitorChildLabel(child, props.entry.row, t('channelMonitorV2.otherModels'))
    : child.model || child.group_name || '—'
}

const sortedChildren = computed<MonitorMatrixRow[]>(() => {
  if (!props.entry) return []
  return [...props.entry.children].sort(
    (a, b) =>
      availabilitySeverity[availabilityState(a.health)] -
        availabilitySeverity[availabilityState(b.health)] ||
      Number(a.model === '__other__') - Number(b.model === '__other__') ||
      childLabel(a).localeCompare(childLabel(b), locale.value),
  )
})

function isChildUnknown(child: MonitorMatrixRow): boolean {
  return availabilityState(child.health) === 'unknown'
}

function childTtft(child: MonitorMatrixRow): string {
  return isChildUnknown(child) ? '—' : formatMonitorSeconds(child.metrics.ttft.avg_ms)
}

function childSpeed(child: MonitorMatrixRow): string {
  return isChildUnknown(child) ? '—' : formatMonitorStreamingTps(child.metrics)
}

function childCache(child: MonitorMatrixRow): string {
  return isChildUnknown(child) ? '—' : formatMonitorPercent(child.metrics.cache_rate)
}

const summary = computed(() => {
  if (!props.entry) return []
  const metrics = props.entry.row.metrics
  const unavailable = state.value === 'unknown'
  return [
    {
      label: t('channelMonitorV2.availability.columns.availability'),
      value: unavailable ? '—' : formatAvailability(metrics, props.entry.row.health),
    },
    {
      label: t('channelMonitorV2.metrics.cacheRate'),
      value: unavailable ? '—' : formatMonitorPercent(metrics.cache_rate),
    },
    {
      label: t('channelMonitorV2.service.firstToken'),
      value: unavailable ? '—' : formatMonitorSeconds(metrics.ttft.p50_ms),
      subtext: unavailable
        ? ''
        : `AVG ${formatMonitorMs(metrics.ttft.avg_ms)} · P95 ${formatMonitorMs(metrics.ttft.p95_ms)}`,
    },
    {
      label: t('channelMonitorV2.service.speed'),
      value: unavailable ? '—' : formatMonitorStreamingTps(metrics),
    },
  ]
})

function requestFilter(): MonitorFilter {
  return {
    range: props.appliedRange,
    platforms: props.entry ? [props.entry.row.platform] : [],
    groupIds: props.entry?.row.group_id ? [props.entry.row.group_id] : [],
    models: [],
  }
}

async function loadErrors() {
  controller?.abort()
  controller = null
  const id = ++sequence
  errorsError.value = ''
  if (!props.entry?.row.group_id || Number(props.entry.row.group_id) <= 0) {
    errorRows.value = []
    errorsLoading.value = false
    return
  }
  const request = new AbortController()
  controller = request
  errorsLoading.value = true
  errorRows.value = []
  try {
    const result = await api.getErrors(requestFilter(), props.isAdmin, request.signal)
    if (id === sequence && !request.signal.aborted) {
      errorRows.value = result.items || []
    }
  } catch (cause) {
    if (id === sequence && !request.signal.aborted && !canceled(cause)) {
      errorsError.value = extractApiErrorMessage(cause, t('channelMonitorV2.detailLoadFailed'))
    }
  } finally {
    if (id === sequence) errorsLoading.value = false
  }
}

function canceled(cause: unknown) {
  const value = cause as { name?: string; code?: string }
  return value?.name === 'AbortError' || value?.name === 'CanceledError' || value?.code === 'ERR_CANCELED'
}

function openVerification(id: number) {
  emit('verify-details', id)
  emit('close')
}

watch(
  [
    () => props.show,
    () => props.entry?.key ?? null,
    () => props.appliedRange,
    () => props.isAdmin,
    () => props.coverage.data_through,
  ],
  ([show]) => {
    if (show && props.entry) {
      void loadErrors()
    } else {
      sequence++
      controller?.abort()
      controller = null
      errorsLoading.value = false
    }
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  sequence++
  controller?.abort()
})
</script>
