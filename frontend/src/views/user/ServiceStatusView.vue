<template>
  <component :is="embedded ? 'div' : AppLayout">
    <div class="min-w-0 space-y-4 pb-8">
      <section
        class="rounded-2xl border border-edge bg-surface px-4 py-4 shadow-sm sm:px-5"
        data-testid="service-banner"
      >
        <div class="flex flex-wrap items-start gap-3">
          <div class="flex min-w-0 flex-1 items-start gap-3">
            <span
              class="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-primary-50 text-primary-600 dark:bg-primary-500/10 dark:text-primary-300"
            >
              <Icon name="chart" size="sm" />
            </span>
            <div class="min-w-0">
              <h1 class="text-xl font-bold tracking-tight text-ink">{{ t('nav.channelStatus') }}</h1>
              <div class="mt-1 flex items-center gap-2 text-xs text-ink-3">
                <span
                  class="h-2 w-2 shrink-0 rounded-full"
                  :class="updating ? 'bg-gray-400' : bannerTone.dot"
                />
                <span
                  v-if="updating"
                  class="inline-flex items-center gap-1 text-primary-600"
                  data-testid="service-refreshing"
                >
                  <LoadingSpinner size="sm" />{{ t('channelMonitorV2.updating') }}
                </span>
                <span v-else>{{ subtitle }}</span>
              </div>
            </div>
          </div>

          <div class="flex items-center gap-5 sm:gap-7">
            <div>
              <p class="text-[11px] font-semibold text-ink-3">
                {{ t('channelMonitorV2.service.overallAvailability') }}
              </p>
              <p
                class="mt-0.5 text-xl font-bold tabular-nums"
                :class="bannerTone.text"
                data-testid="service-availability"
              >
                {{ overallAvailability }}
              </p>
            </div>
            <div>
              <p class="text-[11px] font-semibold text-ink-3">
                {{ t('channelMonitorV2.service.overallCacheRate') }}
              </p>
              <p
                class="mt-0.5 text-xl font-bold tabular-nums text-ink"
                data-testid="service-cache-rate"
              >
                {{ overallCacheRate }}
              </p>
            </div>
            <button
              type="button"
              class="btn btn-secondary btn-sm h-8 shrink-0 !px-2.5"
              :disabled="updating"
              :aria-label="t('common.refresh')"
              data-testid="service-refresh"
              @click="reload(true, true)"
            >
              <Icon name="refresh" size="sm" :class="updating ? 'animate-spin' : ''" />
              <span class="hidden sm:inline">{{ t('common.refresh') }}</span>
            </button>
          </div>
        </div>

        <div
          class="mt-3.5 flex flex-wrap items-center gap-2 border-t border-dashed border-edge pt-3"
          data-testid="service-toolbar"
        >
          <div class="tabs inline-flex max-w-full" role="group" :aria-label="t('channelMonitorV2.timeRange')">
            <button
              v-for="option in ranges"
              :key="option.value"
              type="button"
              class="tab !px-2 !py-1 text-xs sm:!px-2.5"
              :class="filter.range === option.value ? 'tab-active' : ''"
              :aria-pressed="filter.range === option.value"
              :data-service-range="option.value"
              @click="setRange(option.value)"
            >
              {{ option.label }}
            </button>
          </div>

          <span class="hidden h-5 w-px bg-edge sm:block" />

          <div class="flex flex-wrap items-center gap-1.5">
            <button
              type="button"
              class="chip-button"
              :class="!filter.platforms.length ? 'chip-button-active' : ''"
              :aria-pressed="!filter.platforms.length"
              data-testid="service-platform-filter"
              data-service-platform="all"
              @click="clearPlatforms"
            >
              {{ t('channelMonitorV2.filters.allPlatforms') }}
              <span class="opacity-70">{{ entries.length }}</span>
            </button>
            <button
              v-for="option in platformOptions"
              :key="option.value"
              type="button"
              class="chip-button"
              :class="filter.platforms.includes(option.value) ? 'chip-button-active' : ''"
              :aria-pressed="filter.platforms.includes(option.value)"
              :data-service-platform="option.value"
              @click="togglePlatform(option.value)"
            >
              <span
                class="h-1.5 w-1.5 rounded-full"
                :style="{ backgroundColor: platformAccentColor(option.value) }"
              />
              {{ option.label }}
              <span class="opacity-70">{{ option.count }}</span>
            </button>
          </div>

          <button
            type="button"
            class="ml-auto inline-flex items-center gap-2 text-xs font-semibold text-ink-2"
            :aria-pressed="issuesOnly"
            data-testid="service-issues-only"
            @click="setIssuesOnly(!issuesOnly)"
          >
            <span
              class="relative h-[18px] w-[30px] rounded-full"
              :class="issuesOnly ? 'bg-primary-500' : 'bg-edge-strong'"
            >
              <span
                class="absolute top-0.5 h-3.5 w-3.5 rounded-full bg-white shadow-sm"
                :class="issuesOnly ? 'left-3.5' : 'left-0.5'"
              />
            </span>
            {{ t('channelMonitorV2.availability.issuesOnly') }}
          </button>
        </div>
      </section>

      <div v-if="bootstrapActive" class="strip strip-info flex-wrap" role="status">
        <span class="font-semibold">{{ t('channelMonitorV2.bootstrap.title') }}</span>
        <span>{{ t('channelMonitorV2.bootstrap.progress', { percent: bootstrapPercent }) }}</span>
        <progress class="h-1.5 w-full accent-primary-500" :value="bootstrapPercent" max="100" />
      </div>

      <div v-if="error" class="strip strip-bad flex-wrap" role="alert" data-testid="service-primary-error">
        <span>{{ error }}</span>
        <button
          type="button"
          class="btn btn-secondary btn-sm ml-auto"
          :disabled="updating"
          @click="reload(false, true)"
        >
          {{ t('common.tryAgain') }}
        </button>
      </div>

      <div v-if="loading && !entries.length" class="grid gap-4 md:grid-cols-2 xl:grid-cols-3" aria-busy="true">
        <div v-for="index in 6" :key="index" class="h-64 animate-pulse rounded-2xl bg-surface-3" />
      </div>

      <div
        v-else-if="!visibleEntries.length && !error"
        class="rounded-2xl border border-dashed border-edge-strong px-6 py-14 text-center"
        data-testid="service-empty"
      >
        <Icon name="chart" size="lg" class="text-ink-3" />
        <p class="mt-3 text-sm font-semibold text-ink">
          {{ entries.length ? t('channelMonitorV2.availability.noMatch') : t('channelMonitorV2.empty.title') }}
        </p>
        <p class="mt-1 text-xs text-ink-3">
          {{ entries.length ? t('channelMonitorV2.service.filteredEmpty') : t('channelMonitorV2.empty.description') }}
        </p>
      </div>

      <div
        v-else
        class="space-y-6"
        :class="updating ? 'opacity-70 transition-opacity' : ''"
        :aria-busy="updating"
      >
        <section
          v-for="section in providerSections"
          :key="section.platform"
          class="space-y-2.5"
          data-testid="provider-section"
          :data-provider="section.platform"
        >
          <header class="flex items-center gap-2.5 px-1">
            <span
              class="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border border-edge bg-surface-2"
              :style="{ color: platformAccentColor(section.platform) }"
            >
              <ProviderIcon :provider="section.platform" :size="20" />
            </span>
            <h2 class="text-base font-semibold text-ink">{{ platformLabel(section.platform) }}</h2>
            <span
              class="inline-flex min-w-6 items-center justify-center rounded-full bg-surface-3 px-2 py-1 text-xs font-semibold tabular-nums text-ink-2"
            >
              {{ section.entries.length }}
            </span>
            <span v-if="section.criticalCount" class="text-xs font-semibold text-rose-600">
              {{ t('channelMonitorV2.service.failedCount', { count: section.criticalCount }) }}
            </span>
          </header>

          <div class="grid grid-cols-1 items-start gap-3.5 md:grid-cols-2 xl:grid-cols-3">
            <ServiceChannelCard
              v-for="entry in section.entries"
              :key="entry.key"
              :entry="entry"
              :coverage="matrix!.coverage"
              :range-label="displayRangeLabel"
              :rate-multiplier="entry.row.group_id ? rateMap[entry.row.group_id] : undefined"
              :verification="entry.row.group_id ? verifications?.[entry.row.group_id] : undefined"
              @details="selectedKey = entry.key"
              @verify-details="emit('verify-details', $event)"
            />
          </div>
        </section>
      </div>

      <ServiceChannelDetailDrawer
        :show="selectedEntry != null"
        :entry="selectedEntry"
        :coverage="matrix?.coverage || emptyCoverage"
        :range-label="displayRangeLabel"
        :applied-range="appliedRange"
        :is-admin="isAdmin"
        :rate-multiplier="selectedEntry?.row.group_id ? rateMap[selectedEntry.row.group_id] : undefined"
        :verification="selectedEntry?.row.group_id ? verifications?.[selectedEntry.row.group_id] : undefined"
        @close="selectedKey = null"
        @verify-details="emit('verify-details', $event)"
      />
    </div>
  </component>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import type {
  MonitorCoverage,
  MonitorDimensions,
  MonitorFilter,
  MonitorMatrixBucket,
  MonitorMatrixResponse,
  MonitorMatrixRow,
  MonitorRange,
  MonitorSnapshot,
} from '@/api/channelMonitorV2'
import * as api from '@/api/channelMonitorV2'
import { userGroupsAPI } from '@/api/groups'
import type { VerificationMap } from '@/features/iq-detection/user/publicTypes'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import ProviderIcon from '@/components/user/monitor/ProviderIcon.vue'
import ServiceChannelCard from '@/features/channel-monitor-v2/ServiceChannelCard.vue'
import ServiceChannelDetailDrawer from '@/features/channel-monitor-v2/ServiceChannelDetailDrawer.vue'
import {
  availabilitySeverity,
  availabilityState,
  formatAvailability,
  isAvailabilityIssue,
  monitorBucketStarts,
  monitorChildren,
  monitorRowKey,
  monitorRowLabel,
  type AvailabilityEntry,
} from '@/features/channel-monitor-v2/monitorAvailability'
import { formatMonitorPercent } from '@/features/channel-monitor-v2/monitorFormat'
import { useAuthStore } from '@/stores/auth'
import { platformAccentColor, platformLabel } from '@/utils/platformColors'
import { extractApiErrorMessage } from '@/utils/apiError'

withDefaults(
  defineProps<{
    embedded?: boolean
    verifications?: VerificationMap
  }>(),
  { embedded: false },
)
const emit = defineEmits<{
  'verify-details': [id: number]
  refresh: []
}>()

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const { t, locale } = useI18n()

const isAdmin = computed(() => authStore.isAdmin)
const ranges = computed(() =>
  (['90m', '24h', '7d', '30d'] as MonitorRange[]).map(value => ({
    value,
    label: t(`channelMonitorV2.service.range${value}`),
  })),
)

function parseRange(value: unknown): MonitorRange {
  return typeof value === 'string' && ['90m', '24h', '7d', '30d'].includes(value)
    ? (value as MonitorRange)
    : '90m'
}

function csv(value: unknown): string[] {
  return [
    ...new Set(
      (Array.isArray(value) ? value : [value]).flatMap(item =>
        typeof item === 'string'
          ? item
              .split(',')
              .map(part => part.trim())
              .filter(Boolean)
          : [],
      ),
    ),
  ]
}

function routeFilter(): MonitorFilter {
  return {
    range: parseRange(route.query.range),
    platforms: csv(route.query.platform),
    groupIds: [],
    models: [],
  }
}

const filter = ref<MonitorFilter>(routeFilter())
const snapshot = ref<MonitorSnapshot | null>(null)
const matrix = ref<MonitorMatrixResponse | null>(null)
const children = ref<MonitorMatrixResponse | null>(null)
const dimensions = ref<MonitorDimensions>({
  platforms: [],
  groups: [],
  models: [],
})
const customRates = ref<Record<number, number>>({})
const groups = ref<Array<{ id: number; rate_multiplier: number }>>([])
const selectedKey = ref<string | null>(null)
const issuesOnly = ref(route.query.issues === 'true' || route.query.issues === '1')
const loading = ref(false)
const refreshing = ref(false)
const error = ref('')
const appliedRange = ref<MonitorRange>(filter.value.range)

let controller: AbortController | null = null
let catalogController: AbortController | null = null
let timer: number | null = null
let sequence = 0
let disposed = false

const emptyCoverage: MonitorCoverage = {
  requested_start: '',
  requested_end: '',
  coverage_start: '',
  data_through: '',
  computed_at: '',
  aggregation_lag_seconds: 0,
  coverage_complete: false,
  bucket_seconds: 300,
}

const entries = computed<AvailabilityEntry[]>(() => {
  if (!matrix.value) return []
  const bucketTimes = new Set(monitorBucketStarts(matrix.value.coverage).map(Date.parse))
  const childItems = children.value?.items || []
  const otherLabel = t('channelMonitorV2.otherModels')

  return (matrix.value.items || [])
    .filter((row: MonitorMatrixRow) => row.group_id != null && Number(row.group_id) > 0)
    .map((row: MonitorMatrixRow) => ({
      row,
      key: monitorRowKey(row),
      children: monitorChildren(row, childItems),
      dataBuckets: new Set(
        (row.buckets || [])
          .filter(
            (bucket: MonitorMatrixBucket) =>
              availabilityState(bucket.health) !== 'unknown' &&
              bucketTimes.has(Date.parse(bucket.bucket_start)),
          )
          .map((bucket: MonitorMatrixBucket) => Date.parse(bucket.bucket_start)),
      ).size,
    }))
    .sort(
      (a: AvailabilityEntry, b: AvailabilityEntry) =>
        availabilitySeverity[availabilityState(a.row.health)] -
          availabilitySeverity[availabilityState(b.row.health)] ||
        monitorRowLabel(a.row, otherLabel).localeCompare(
          monitorRowLabel(b.row, otherLabel),
          locale.value,
        ),
    )
})

const selectedEntry = computed<AvailabilityEntry | null>(() =>
  selectedKey.value
    ? entries.value.find(entry => entry.key === selectedKey.value) ?? null
    : null,
)

watch(entries, list => {
  if (selectedKey.value && !list.some(entry => entry.key === selectedKey.value)) {
    selectedKey.value = null
  }
})

const visibleEntries = computed(() =>
  entries.value.filter(
    entry =>
      (!filter.value.platforms.length || filter.value.platforms.includes(entry.row.platform)) &&
      (!issuesOnly.value || isAvailabilityIssue(entry.row.health)),
  ),
)

const providerValues = computed(() => {
  const values = new Set<string>(dimensions.value.platforms.map(item => item.value))
  entries.value.forEach(entry => values.add(entry.row.platform))
  filter.value.platforms.forEach(value => values.add(value))
  return [...values]
})

const platformOptions = computed(() =>
  providerValues.value.map(value => ({
    value,
    label: platformLabel(value),
    count: entries.value.filter(entry => entry.row.platform === value).length,
  })),
)

const providerSections = computed(() =>
  providerValues.value
    .map(platform => ({
      platform,
      entries: visibleEntries.value.filter(entry => entry.row.platform === platform),
      criticalCount: visibleEntries.value.filter(
        entry =>
          entry.row.platform === platform &&
          availabilityState(entry.row.health) === 'critical',
      ).length,
    }))
    .filter(section => section.entries.length),
)

const rateMap = computed<Record<number, number>>(() => {
  const result: Record<number, number> = {}
  for (const group of groups.value) {
    result[group.id] =
      typeof customRates.value[group.id] === 'number'
        ? customRates.value[group.id]
        : group.rate_multiplier
  }
  return result
})

const updating = computed(() => refreshing.value)
const displayRangeLabel = computed(
  () => ranges.value.find(item => item.value === appliedRange.value)?.label || appliedRange.value,
)
const bootstrapActive = computed(() => Boolean(snapshot.value?.coverage.bootstrap?.active))
const bootstrapPercent = computed(() => snapshot.value?.coverage.bootstrap?.progress_percent || 0)
const bannerState = computed(() => availabilityState(snapshot.value?.health))
const bannerTone = computed(
  () =>
    ({
      healthy: { text: 'text-emerald-600 dark:text-emerald-400', dot: 'bg-emerald-500' },
      warning: { text: 'text-amber-600 dark:text-amber-400', dot: 'bg-amber-400' },
      critical: { text: 'text-rose-600 dark:text-rose-400', dot: 'bg-rose-500' },
      unknown: { text: 'text-ink-3', dot: 'bg-ink-3' },
    })[bannerState.value],
)
const overallAvailability = computed(() =>
  snapshot.value ? formatAvailability(snapshot.value.metrics, snapshot.value.health) : '—',
)
const overallCacheRate = computed(() =>
  snapshot.value && bannerState.value !== 'unknown'
    ? formatMonitorPercent(snapshot.value.metrics.cache_rate)
    : '—',
)
const subtitle = computed(() =>
  snapshot.value?.coverage.data_through
    ? t('channelMonitorV2.service.updatedSummary', {
        time: formatTime(snapshot.value.coverage.data_through),
        minutes: Math.max(
          1,
          Math.round((snapshot.value.config.refresh_interval_seconds || 300) / 60),
        ),
      })
    : t('channelMonitorV2.service.noCoverage'),
)

function copyFilter(): MonitorFilter {
  return {
    ...filter.value,
    platforms: [...filter.value.platforms],
    groupIds: [],
    models: [],
  }
}

function syncQuery() {
  void router.replace({
    query: {
      ...route.query,
      range: filter.value.range,
      platform: filter.value.platforms.join(',') || undefined,
      issues: issuesOnly.value ? 'true' : undefined,
    },
  })
}

function setRange(range: MonitorRange) {
  if (filter.value.range !== range) {
    filter.value = { ...filter.value, range }
    syncQuery()
  }
}

function clearPlatforms() {
  if (filter.value.platforms.length) {
    filter.value = { ...filter.value, platforms: [] }
    syncQuery()
  }
}

function togglePlatform(platform: string) {
  filter.value = {
    ...filter.value,
    platforms: filter.value.platforms.includes(platform)
      ? filter.value.platforms.filter(value => value !== platform)
      : [...filter.value.platforms, platform],
  }
  syncQuery()
}

function setIssuesOnly(value: boolean) {
  issuesOnly.value = value
  syncQuery()
}

function canceled(cause: unknown) {
  const value = cause as { name?: string; code?: string }
  return value?.name === 'AbortError' || value?.name === 'CanceledError' || value?.code === 'ERR_CANCELED'
}

async function loadCatalog() {
  catalogController?.abort()
  const request = new AbortController()
  catalogController = request
  try {
    const nextDimensions = await api.getDimensions(
      { range: filter.value.range, platforms: [], groupIds: [], models: [] },
      isAdmin.value,
      request.signal,
    )
    if (!disposed && catalogController === request && !request.signal.aborted) {
      dimensions.value = nextDimensions
    }
  } catch (cause) {
    if (!canceled(cause) && !request.signal.aborted) {
      /* Matrix provider rows remain available. */
    }
  }
}

async function loadRates() {
  const [available, rates] = await Promise.all([
    userGroupsAPI.getAvailable().catch(() => []),
    userGroupsAPI.getUserGroupRates().catch(() => ({})),
  ])
  if (!disposed) {
    groups.value = available
    customRates.value = rates
  }
}

async function reload(silent = false, notifyShell = false) {
  if (notifyShell) emit('refresh')
  controller?.abort()
  const request = new AbortController()
  controller = request
  const id = ++sequence
  const currentFilter = copyFilter()
  const matrixFilter: MonitorFilter = {
    range: currentFilter.range,
    platforms: [],
    groupIds: [],
    models: [],
  }
  loading.value = !silent && !snapshot.value
  refreshing.value = true
  error.value = ''

  try {
    const [nextSnapshot, nextMatrix, nextChildren] = await Promise.all([
      api.getSnapshot(matrixFilter, isAdmin.value, request.signal),
      api.getMatrix(matrixFilter, 'platform_group', isAdmin.value, request.signal),
      api.getMatrix(matrixFilter, 'platform_group_model', isAdmin.value, request.signal).catch(() => null),
    ])
    if (disposed || id !== sequence || request.signal.aborted) return
    snapshot.value = nextSnapshot
    matrix.value = nextMatrix
    children.value = nextChildren
    appliedRange.value = currentFilter.range
    schedule()
  } catch (cause) {
    if (!disposed && id === sequence && !request.signal.aborted && !canceled(cause)) {
      error.value = extractApiErrorMessage(cause, t('channelMonitorV2.loadFailed'))
    }
  } finally {
    if (!disposed && id === sequence) {
      loading.value = false
      refreshing.value = false
    }
  }
}

function schedule() {
  if (timer !== null) window.clearInterval(timer)
  timer = null
  if (disposed || document.hidden) return
  const seconds = Math.max(10, snapshot.value?.config.refresh_interval_seconds || 300)
  timer = window.setInterval(() => {
    if (!document.hidden && !updating.value) void reload(true, true)
  }, seconds * 1000)
}

function visibilityChanged() {
  schedule()
  if (!document.hidden && !updating.value) void reload(true, true)
}

function formatTime(value: string) {
  const date = new Date(value)
  return Number.isNaN(date.getTime())
    ? '—'
    : date.toLocaleString(locale.value, {
        month: '2-digit',
        day: '2-digit',
        hour: '2-digit',
        minute: '2-digit',
      })
}

watch(
  () => JSON.stringify([route.query.range, route.query.platform, route.query.issues]),
  () => {
    const next = routeFilter()
    if (JSON.stringify(next) !== JSON.stringify(filter.value)) filter.value = next
    const nextIssues = route.query.issues === 'true' || route.query.issues === '1'
    if (nextIssues !== issuesOnly.value) issuesOnly.value = nextIssues
  },
)

watch(
  () => JSON.stringify([filter.value.platforms, issuesOnly.value]),
  () => {
    syncQuery()
  },
)

watch(
  () => JSON.stringify([filter.value.range, isAdmin.value]),
  () => {
    syncQuery()
    void reload(false)
  },
)

watch(
  () => JSON.stringify([filter.value.range, isAdmin.value]),
  () => {
    void loadCatalog()
  },
)

onMounted(() => {
  document.addEventListener('visibilitychange', visibilityChanged)
  void loadCatalog()
  void loadRates()
  void reload(false, true)
})

onBeforeUnmount(() => {
  disposed = true
  sequence++
  controller?.abort()
  catalogController?.abort()
  if (timer !== null) window.clearInterval(timer)
  document.removeEventListener('visibilitychange', visibilityChanged)
})
</script>

<style scoped>
.chip-button {
  @apply inline-flex h-7 items-center gap-1.5 rounded-full bg-surface-3 px-2.5 text-xs font-semibold text-ink-2 transition hover:text-ink;
}
.chip-button-active {
  @apply bg-primary-600 text-white hover:text-white;
}
</style>
