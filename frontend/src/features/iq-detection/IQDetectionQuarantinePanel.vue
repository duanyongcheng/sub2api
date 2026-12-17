<template>
  <section class="min-w-0 overflow-hidden rounded-card border border-edge bg-surface shadow-xs">
    <template v-if="active">
      <div class="flex flex-wrap items-center justify-between gap-3 border-b border-edge bg-surface-2 px-4 py-3 sm:px-5">
        <div class="grid w-full gap-2 sm:flex sm:w-auto sm:flex-wrap sm:items-center">
          <Select
            id="iq-quarantine-status"
            v-model="status"
            data-testid="iq-quarantine-status-filter"
            :options="statusOptions"
            :aria-label="statusLabel"
            :searchable="false"
            size="sm"
            class="sm:w-48"
          />
          <Select
            id="iq-quarantine-reason"
            v-model="reason"
            data-testid="iq-quarantine-reason-filter"
            :options="reasonOptions"
            :aria-label="reasonLabel"
            :searchable="false"
            size="sm"
            class="sm:w-52"
          />
          <button
            v-if="status || reason"
            type="button"
            class="btn btn-ghost btn-sm"
            data-testid="iq-quarantine-reset"
            @click="resetFilters"
          >
            <Icon name="x" size="xs" aria-hidden="true" />
            {{ t('iqDetection.history.resetFilters') }}
          </button>
        </div>
        <button
          type="button"
          class="btn btn-secondary btn-sm"
          data-testid="iq-quarantine-refresh"
          :disabled="loading"
          @click="manualRefresh"
        >
          <Icon name="refresh" size="sm" aria-hidden="true" :class="{ 'motion-safe:animate-spin': loading }" />
          {{ t('iqDetection.actions.refresh') }}
        </button>
      </div>

      <p v-if="failed" class="px-4 py-3 text-sm text-red-700 dark:text-red-300" role="alert">
        {{ t(logs.length ? 'iqDetection.quarantine.stale' : 'iqDetection.quarantine.failed') }}
      </p>
      <div v-if="!logs.length && !failed" class="px-4 py-12 text-center text-sm text-ink-2" role="status">
        {{ t(loading ? 'common.loading' : 'iqDetection.quarantine.empty') }}
      </div>
      <ul v-if="logs.length" class="divide-y divide-edge" :aria-busy="loading">
        <li
          v-for="log in logs"
          :key="log.id"
          :data-testid="`iq-quarantine-log-${log.id}`"
          class="grid gap-3 px-4 py-4 text-xs leading-relaxed text-ink [overflow-wrap:anywhere] sm:grid-cols-2 sm:gap-5 sm:px-5 lg:grid-cols-[1fr_1.3fr_1.5fr_1.2fr]"
        >
          <div class="min-w-0">
            <div class="flex flex-wrap items-center gap-x-2">
              <span v-if="log.account_name" class="text-[13px] font-semibold">{{ log.account_name }}</span>
              <span class="font-mono text-ink-2">#{{ log.account_id }}</span>
            </div>
            <div class="mt-1.5 flex flex-wrap items-center gap-1.5">
              <span
                v-if="log.platform"
                class="rounded border px-1.5 font-medium"
                :class="platformBadgeClass(log.platform)"
              >{{ platformLabel(log.platform) }}</span>
              <span class="rounded-full px-2 font-semibold" :class="statusClasses[log.status]">
                {{ t(`iqDetection.quarantine.statuses.${log.status}`) }}
              </span>
            </div>
          </div>
          <div class="min-w-0">
            <div class="font-semibold">{{ t(`iqDetection.quarantine.reasons.${log.trigger_reason}`) }}</div>
            <details v-if="log.reason_detail?.length > 120" class="mt-1 text-ink-2">
              <summary class="cursor-pointer font-medium text-primary-700 dark:text-primary-300">
                {{ t('common.details') }}
              </summary>
              <p class="mt-1 whitespace-pre-wrap">{{ log.reason_detail }}</p>
            </details>
            <p v-else-if="log.reason_detail" class="mt-1 whitespace-pre-wrap text-ink-2">{{ log.reason_detail }}</p>
          </div>
          <dl class="grid min-w-0 grid-cols-[auto_minmax(0,1fr)] content-start gap-x-3 gap-y-1">
            <dt class="text-ink-2">{{ t('iqDetection.quarantine.original') }}</dt>
            <dd>{{ groupNames(log.original_group_ids, log.original_group_names) }}</dd>
            <dt class="text-ink-2">
              {{ t(log.status === 'skipped_low_capacity' ? 'iqDetection.quarantine.target' : 'iqDetection.quarantine.isolation') }}
            </dt>
            <dd>{{ log.quarantine_group_name || `#${log.quarantine_group_id}` }}</dd>
            <template v-if="log.status === 'recovered'">
              <dt class="text-ink-2">{{ t('iqDetection.quarantine.restored') }}</dt>
              <dd>{{ groupNames(log.restored_group_ids, log.restored_group_names) }}</dd>
            </template>
          </dl>
          <dl class="grid min-w-0 grid-cols-[auto_minmax(0,1fr)] content-start gap-x-3 gap-y-1">
            <template v-if="log.status === 'skipped_low_capacity'">
              <dt class="text-ink-2">{{ t('iqDetection.quarantine.skippedAt') }}</dt>
              <dd class="tabular-nums">{{ formatDateTime(log.created_at ?? log.quarantined_at) }}</dd>
            </template>
            <template v-else>
              <dt class="text-ink-2">{{ t('iqDetection.quarantine.startedAt') }}</dt>
              <dd class="tabular-nums">{{ formatDateTime(log.quarantined_at) }}</dd>
              <dt class="text-ink-2">
                {{ t(log.status === 'cancelled' ? 'iqDetection.quarantine.plannedAt' : 'iqDetection.quarantine.expectedAt') }}
              </dt>
              <dd class="tabular-nums">{{ formatDateTime(log.recover_after) }}</dd>
              <template v-if="log.status === 'recovered'">
                <dt class="text-ink-2">{{ t('iqDetection.quarantine.recoveredAt') }}</dt>
                <dd class="tabular-nums">{{ formatDateTime(log.recovered_at) }}</dd>
              </template>
            </template>
          </dl>
        </li>
      </ul>
      <div v-if="total > 0" class="iq-pagination">
        <Pagination
          :page="page"
          :page-size="pageSize"
          :total="total"
          @update:page="loadLogs"
          @update:page-size="loadLogs(1, $event)"
        />
      </div>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Pagination from '@/components/common/Pagination.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import { platformBadgeClass, platformLabel } from '@/utils/platformColors'
import { listIQDetectionQuarantineLogs } from './api'
import type {
  IQDetectionQuarantineLog,
  IQDetectionQuarantineReason,
  IQDetectionQuarantineStatus
} from './types'
import { formatDateTime } from './verdictMeta'

const props = defineProps<{ active: boolean }>()
const emit = defineEmits<{ refresh: [] }>()
const { t } = useI18n()
const statusClasses: Record<IQDetectionQuarantineStatus, string> = {
  quarantined: 'bg-amber-500/10 text-amber-800 dark:text-amber-200',
  recovered: 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-300',
  skipped_low_capacity: 'bg-primary-50 text-primary-700 dark:bg-primary-950/40 dark:text-primary-300',
  cancelled: 'bg-surface-3 text-ink-2'
}
const reasons: IQDetectionQuarantineReason[] = ['candy_failed', 'overload_503', 'manual_quarantine']
const statusOptions = computed(() => [
  { value: '', label: t('iqDetection.quarantine.allStatuses') },
  ...Object.keys(statusClasses).map((value) => ({
    value, label: t(`iqDetection.quarantine.statuses.${value}`)
  }))
])
const reasonOptions = computed(() => [
  { value: '', label: t('iqDetection.quarantine.allReasons') },
  ...reasons.map((value) => ({ value, label: t(`iqDetection.quarantine.reasons.${value}`) }))
])

const status = ref<IQDetectionQuarantineStatus | ''>('')
const reason = ref<IQDetectionQuarantineReason | ''>('')
const statusLabel = computed(() =>
  status.value
    ? `${t('common.status')}, ${t(`iqDetection.quarantine.statuses.${status.value}`)}`
    : t('iqDetection.quarantine.allStatuses')
)
const reasonLabel = computed(() =>
  reason.value
    ? `${t('iqDetection.quarantine.reason')}, ${t(`iqDetection.quarantine.reasons.${reason.value}`)}`
    : t('iqDetection.quarantine.allReasons')
)
const logs = ref<IQDetectionQuarantineLog[]>([])
const page = ref(1)
const pageSize = ref(getPersistedPageSize(20))
const total = ref(0)
const loading = ref(false)
const failed = ref(false)
let request: AbortController | null = null

function groupNames(ids: number[], names: string[]): string {
  const labels = ids?.length ? ids.map((id, i) => names?.[i] || `#${id}`) : names
  return labels?.join(', ') || '—'
}

async function loadLogs(nextPage = page.value, nextPageSize = pageSize.value) {
  request?.abort()
  const controller = new AbortController()
  request = controller
  loading.value = true
  failed.value = false
  try {
    const result = await listIQDetectionQuarantineLogs(
      {
        page: nextPage,
        page_size: nextPageSize,
        status: status.value || undefined,
        trigger_reason: reason.value || undefined
      },
      controller.signal
    )
    if (controller.signal.aborted) return
    // A recovery can empty the last page while filtering on active quarantines.
    if (result.total > 0 && result.pages > 0 && nextPage > result.pages) {
      await loadLogs(result.pages, result.page_size)
      return
    }
    logs.value = result.items ?? []
    total.value = result.total
    page.value = result.total ? result.page : 1
    pageSize.value = result.page_size
  } catch {
    if (!controller.signal.aborted) failed.value = true
  } finally {
    if (request === controller) loading.value = false
  }
}

function resetFilters() {
  status.value = ''
  reason.value = ''
}

function refresh() {
  if (props.active && !loading.value) return loadLogs()
}

function manualRefresh() {
  emit('refresh')
  void refresh()
}

watch([status, reason], () => {
  page.value = 1
  logs.value = []
  total.value = 0
  if (props.active) void loadLogs()
})
watch(
  () => props.active,
  (active) => {
    if (active) void loadLogs()
    else request?.abort()
  },
  { immediate: true }
)
onUnmounted(() => request?.abort())
defineExpose({ refresh })
</script>

<style scoped>
.iq-pagination :deep(> div) {
  @apply border-edge bg-surface px-4 py-2.5 sm:px-5;
}

.iq-pagination :deep(> div > .hidden) {
  @apply flex-wrap gap-3;
}

.iq-pagination :deep(nav button) {
  @apply px-2.5 py-1 text-xs;
}

.iq-pagination :deep(nav button:not([aria-current])) {
  @apply border-edge-strong bg-surface text-ink-2 hover:bg-surface-2;
}
</style>
