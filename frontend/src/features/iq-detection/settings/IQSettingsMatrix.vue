<template>
  <div class="overflow-hidden rounded-card border border-edge bg-surface shadow-xs" data-testid="iq-settings-matrix">
    <!-- Toolbar -->
    <div class="flex flex-wrap items-center gap-2.5 border-b border-edge px-4 py-3">
      <div class="relative w-full sm:w-60">
        <Icon name="search" size="xs" class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-ink-3" />
        <input
          v-model="search"
          type="search"
          data-testid="iq-matrix-search"
          class="h-8 w-full rounded-field border border-edge-strong bg-surface pl-8 pr-3 text-xs text-ink placeholder:text-ink-3 focus:border-primary-500 focus:outline-none focus:ring-[3px] focus:ring-primary-500/15"
          :placeholder="t('iqDetection.settings.matrix.searchPlaceholder')"
          :aria-label="t('iqDetection.settings.matrix.searchPlaceholder')"
        />
      </div>
      <div v-if="platforms.length > 1" class="flex flex-wrap gap-1.5" role="group" aria-label="Platform filter">
        <button
          type="button"
          data-testid="iq-platform-filter-all"
          :aria-pressed="platformFilter === ''"
          class="h-[26px] rounded-md border px-2.5 text-[11.5px] font-semibold transition-colors"
          :class="platformFilter === '' ? 'border-primary-500/40 bg-primary-50 text-primary-700 dark:bg-primary-950/40 dark:text-primary-300' : 'border-edge bg-surface text-ink-2 hover:text-ink'"
          @click="platformFilter = ''"
        >
          {{ t('iqDetection.settings.platformFilterAll') }}
        </button>
        <button
          v-for="platform in platforms"
          :key="platform"
          type="button"
          :data-testid="`iq-platform-filter-${platform}`"
          :aria-pressed="platformFilter === platform"
          class="h-[26px] rounded-md border px-2.5 text-[11.5px] font-semibold transition-colors"
          :class="platformFilter === platform ? 'border-primary-500/40 bg-primary-50 text-primary-700 dark:bg-primary-950/40 dark:text-primary-300' : 'border-edge bg-surface text-ink-2 hover:text-ink'"
          @click="platformFilter = platform"
        >
          {{ platformLabel(platform) }}
        </button>
      </div>
      <span class="hidden flex-1 sm:block" />
      <label class="inline-flex cursor-pointer items-center gap-1.5 text-xs font-semibold text-ink-2">
        <input v-model="onlyEnrolled" type="checkbox" class="h-3.5 w-3.5 rounded border-edge-strong accent-primary-600" data-testid="iq-matrix-only-enrolled" />
        {{ t('iqDetection.settings.matrix.onlyEnrolled') }}
      </label>
      <span class="text-[11.5px] tabular-nums text-ink-3" data-testid="iq-matrix-count">
        {{ t('iqDetection.settings.matrix.enrolledCount', { enrolled: enrolledCount, total: rows.length }) }}
      </span>
    </div>

    <!-- Batch bar -->
    <div
      v-if="checkedIds.length > 0"
      class="flex flex-wrap items-center gap-2 border-b border-primary-500/35 bg-primary-50 px-4 py-2.5 text-xs font-semibold text-primary-700 dark:bg-primary-950/30 dark:text-primary-300"
      data-testid="iq-batch-bar"
    >
      <span>{{ t('iqDetection.settings.matrix.batchSelected', { count: checkedIds.length }) }}</span>
      <button
        v-for="bench in IQ_DETECTION_BENCHMARK_OPTIONS"
        :key="bench"
        type="button"
        class="btn btn-secondary btn-sm"
        :data-testid="`iq-batch-${bench}`"
        @click="emit('open-batch', bench, [...checkedIds])"
      >
        {{ t(`iqDetection.benchmark.${bench}`) }}
      </button>
      <button type="button" class="btn btn-secondary btn-sm" data-testid="iq-batch-disable" @click="disableChecked">
        {{ t('iqDetection.settings.matrix.batchDisable') }}
      </button>
      <span class="flex-1" />
      <button type="button" class="btn btn-ghost btn-sm" data-testid="iq-batch-clear" @click="clearChecked">
        {{ t('iqDetection.settings.matrix.batchClear') }}
      </button>
    </div>

    <div v-if="ctx.groupsFailed.value" class="space-y-2 py-8 text-center text-xs text-ink-2" role="alert">
      <p>{{ t('admin.groups.failedToLoad') }}</p>
      <button type="button" class="btn btn-secondary btn-sm" @click="ctx.loadGroups()">{{ t('common.tryAgain') }}</button>
    </div>
    <div v-else-if="ctx.loadingGroups.value" class="py-10 text-center text-xs text-ink-3">
      {{ t('iqDetection.settings.loadingGroups') }}
    </div>
    <div v-else-if="visibleRows.length === 0" class="py-10 text-center text-xs text-ink-3">
      {{ t('iqDetection.settings.noMatchingGroups') }}
    </div>
    <div v-else class="overflow-x-auto">
      <table class="w-full border-separate border-spacing-0 text-xs">
        <thead>
          <tr class="text-left text-[11.5px] font-semibold text-ink-3">
            <th class="sticky top-0 w-9 border-b border-edge bg-surface-2 px-3 py-2.5">
              <input
                type="checkbox"
                class="h-3.5 w-3.5 rounded border-edge-strong accent-primary-600"
                data-testid="iq-matrix-check-all"
                :aria-label="t('iqDetection.settings.matrix.selectAll')"
                :checked="allChecked"
                @change="toggleAll(($event.target as HTMLInputElement).checked)"
              />
            </th>
            <th class="sticky top-0 border-b border-edge bg-surface-2 px-3 py-2.5">{{ t('iqDetection.settings.matrix.colGroup') }}</th>
            <th
              v-for="bench in IQ_DETECTION_BENCHMARK_OPTIONS"
              :key="bench"
              class="sticky top-0 whitespace-nowrap border-b border-edge bg-surface-2 px-3 py-2.5"
            >
              <span class="inline-flex items-center gap-1.5 text-ink-2">
                <Icon :name="benchIcon(bench)" size="xs" />{{ t(`iqDetection.benchmark.${bench}`) }}
              </span>
            </th>
            <th class="sticky top-0 whitespace-nowrap border-b border-edge bg-surface-2 px-3 py-2.5">{{ t('iqDetection.settings.matrix.colVisible') }}</th>
            <th class="sticky top-0 whitespace-nowrap border-b border-edge bg-surface-2 px-3 py-2.5">{{ t('iqDetection.settings.matrix.colTarget') }}</th>
            <th class="sticky top-0 border-b border-edge bg-surface-2 px-3 py-2.5"><span class="sr-only">{{ t('iqDetection.settings.matrix.groupSettings') }}</span></th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="row in visibleRows"
            :key="row.id"
            :data-group-id="row.id"
            :data-testid="`iq-matrix-row-${row.id}`"
            class="group/row hover:bg-surface-2"
          >
            <td class="border-b border-edge px-3 py-2 align-middle">
              <input
                type="checkbox"
                class="h-3.5 w-3.5 rounded border-edge-strong accent-primary-600 disabled:opacity-40"
                :data-testid="`iq-group-checkbox-${row.id}`"
                :aria-label="t('iqDetection.settings.matrix.selectGroup', { name: row.name })"
                :checked="checked.has(row.id)"
                :disabled="row.reserved"
                @change="toggleChecked(row.id)"
              />
            </td>
            <td class="border-b border-edge px-3 py-2 align-middle">
              <div class="flex items-center gap-1.5 text-[12.5px] font-semibold" :class="row.enrolled ? 'text-ink' : 'text-ink-2'">
                <span class="truncate" :class="{ 'text-amber-700 dark:text-amber-300': row.stale }">{{ row.name }}</span>
                <span
                  v-if="row.isPool"
                  data-testid="iq-matrix-pool-badge"
                  class="shrink-0 rounded bg-indigo-100 px-1.5 py-px text-[10px] font-semibold text-indigo-700 dark:bg-indigo-900/40 dark:text-indigo-300"
                >
                  {{ t('admin.groups.kindBadge.pool') }}
                </span>
                <span
                  v-if="row.reserved"
                  class="shrink-0 rounded px-1.5 py-px text-[10px] font-bold text-amber-700 ring-1 ring-inset ring-amber-600/25 dark:text-amber-300"
                >
                  {{ t('iqDetection.settings.matrix.reserved') }}
                </span>
              </div>
              <div class="mt-0.5 whitespace-nowrap text-[11px] text-ink-3">{{ row.meta }}</div>
            </td>
            <td v-for="bench in IQ_DETECTION_BENCHMARK_OPTIONS" :key="bench" class="border-b border-edge px-3 py-2 align-middle">
              <span v-if="row.reserved" class="block min-w-[170px] px-2.5 py-2 text-ink-3">
                {{ t('iqDetection.settings.matrix.reservedCell') }}
              </span>
              <button
                v-else
                type="button"
                :data-testid="`iq-cell-${row.id}-${bench}`"
                :data-enabled="row.settings[bench].enabled"
                :aria-label="t('iqDetection.settings.matrix.editCell', { group: row.name, benchmark: t(`iqDetection.benchmark.${bench}`) })"
                class="block w-full min-w-[170px] rounded-[9px] border px-2.5 py-2 text-left transition-[border-color,box-shadow] hover:border-primary-500 hover:shadow-[0_0_0_3px_rgba(20,184,166,0.12)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40"
                :class="row.settings[bench].enabled ? 'border-edge bg-surface' : 'border-dashed border-edge bg-transparent text-ink-3'"
                @click="emit('open-cell', row.id, bench)"
              >
                <template v-if="row.settings[bench].enabled">
                  <span class="flex items-center gap-1.5 font-semibold tabular-nums text-ink">
                    <span
                      class="h-[7px] w-[7px] shrink-0 rounded-full"
                      :class="row.settings[bench].interval_minutes === 0 ? 'bg-sky-500' : 'bg-primary-500'"
                      aria-hidden="true"
                    />
                    {{ cellLine1(bench, row.settings[bench]) }}
                  </span>
                  <span class="mt-0.5 block max-w-[200px] truncate font-mono text-[11px] text-ink-2" :title="row.settings[bench].models.join(', ')">
                    {{ cellLine2(row.settings[bench]) }}
                  </span>
                </template>
                <template v-else>
                  <span class="block font-semibold">{{ t('iqDetection.settings.matrix.off') }}</span>
                  <span class="mt-0.5 block text-[11px]">{{ t('iqDetection.settings.matrix.clickToEnable') }}</span>
                </template>
              </button>
            </td>
            <td class="whitespace-nowrap border-b border-edge px-3 py-2 align-middle text-[11.5px]">
              <template v-if="row.isPool && !row.reserved">
                <span class="text-ink-3" data-testid="iq-matrix-pool-locked-visible">{{ t('iqDetection.settings.matrix.visiblePoolLocked') }}</span>
              </template>
              <template v-else-if="!row.reserved && row.enrolled">
                <span v-if="row.visible" class="font-semibold text-emerald-700 dark:text-emerald-300">{{ t('iqDetection.settings.matrix.visibleOn') }}</span>
                <span v-else class="text-ink-3">{{ t('iqDetection.settings.matrix.visibleOff') }}</span>
              </template>
              <span v-else class="text-ink-3">—</span>
            </td>
            <td class="whitespace-nowrap border-b border-edge px-3 py-2 align-middle text-[11.5px] text-ink-2">
              {{ row.targetLabel }}
            </td>
            <td class="whitespace-nowrap border-b border-edge px-3 py-2 align-middle">
              <button
                v-if="!row.reserved"
                type="button"
                class="btn btn-ghost btn-sm"
                :data-testid="`iq-group-settings-${row.id}`"
                @click="emit('open-cell', row.id, 'group')"
              >
                {{ t('iqDetection.settings.matrix.groupSettings') }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div class="border-t border-edge px-4 py-2.5 text-[11.5px] text-ink-3">{{ t('iqDetection.settings.matrix.footer') }}</div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { listPlatformIds } from '@/constants/platformCatalog'
import { platformLabel } from '@/utils/platformColors'
import type { IQDetectionBenchmarkType, IQGroupBenchmarkSetting } from '../types'
import { IQ_DETECTION_BENCHMARK_OPTIONS } from '../verdictMeta'
import { isGroupEnrolled, type FullGroupBenchmarkSettings, type IQDrawerTab } from './groupBenchmarkSettings'
import { useIQSettingsContext } from './useIQSettingsDraft'

interface MatrixRow {
  id: number
  name: string
  platform: string
  isPool: boolean
  meta: string
  stale: boolean
  reserved: boolean
  enrolled: boolean
  visible: boolean
  targetLabel: string
  settings: FullGroupBenchmarkSettings
  searchText: string
}

const emit = defineEmits<{
  (e: 'open-cell', groupId: number, tab: IQDrawerTab): void
  (e: 'open-batch', benchmark: IQDetectionBenchmarkType, groupIds: number[]): void
  (e: 'disabled', count: number): void
}>()

const { t } = useI18n()
const ctx = useIQSettingsContext()
const search = ref('')
const platformFilter = ref('')
const onlyEnrolled = ref(false)
const checked = ref(new Set<number>())

function benchIcon(bench: IQDetectionBenchmarkType) {
  return bench === 'pelican_svg' ? 'sparkles' : bench === 'dubias_fingerprint' ? 'cpu' : 'brain'
}

function formatSchedule(minutes: number): string {
  if (minutes === 0) return t('iqDetection.fingerprint.manualOnly')
  return minutes < 60
    ? t('iqDetection.settings.intervalMinutesOption', { minutes })
    : t('iqDetection.settings.intervalHoursOption', { hours: minutes / 60 })
}

function cellLine1(bench: IQDetectionBenchmarkType, setting: IQGroupBenchmarkSetting): string {
  let extra = ''
  if (bench === 'dubias_fingerprint') {
    extra = ' · ' + t(setting.run_mode === 'group_sample' ? 'iqDetection.settings.matrix.sampleShort' : 'iqDetection.settings.matrix.patrolShort')
  } else if (bench === 'candy_logic' && (setting.tests_per_group ?? 1) > 1) {
    extra = ' · ' + t('iqDetection.settings.matrix.roundsShort', { n: setting.tests_per_group ?? 1 })
  }
  return formatSchedule(setting.interval_minutes) + extra
}

function cellLine2(setting: IQGroupBenchmarkSetting): string {
  if (setting.models.length === 0) return t('iqDetection.settings.matrix.platformDefault')
  return setting.models[0] + (setting.models.length > 1 ? ` +${setting.models.length - 1}` : '')
}

const rows = computed<MatrixRow[]>(() => {
  const cfg = ctx.draft.value
  if (!cfg) return []
  const globalTarget = cfg.auto_quarantine_enabled ? ctx.quarantineGroup.value : undefined
  const build = (id: number, name: string, platform: string, isPool: boolean, meta: string, stale: boolean): MatrixRow => {
    const settings = ctx.getGroupSettings(id)
    const enrolled = isGroupEnrolled(settings)
    const reserved = ctx.isReservedGroup(id)
    const target = cfg.group_quarantine_groups[id]
    const targetGroup = target ? ctx.groupById.value.get(target) : undefined
    let targetLabel = '—'
    if (enrolled && !reserved) {
      targetLabel = target
        ? `${targetGroup?.name ?? '#' + target}`
        : globalTarget ? t('iqDetection.settings.matrix.inheritTarget') : '—'
    }
    return {
      id, name, platform, isPool, meta, stale, reserved, enrolled, settings, targetLabel,
      visible: !isPool && cfg.user_visible === true && cfg.group_user_visible[id] !== false,
      searchText: `${name} ${id} ${platform} ${platformLabel(platform)} ${isPool ? 'pool 号池' : ''}`.toLowerCase()
    }
  }
  const out = ctx.catalogGroups.value.map((group) => {
    const isPool = group.kind === 'pool'
    const accounts = group.active_account_count ?? group.account_count ?? 0
    const parts = [`#${group.id}`, platformLabel(group.platform)]
    if (!isPool && typeof group.rate_multiplier === 'number') parts.push(`${group.rate_multiplier}x`)
    parts.push(t('iqDetection.settings.matrix.accounts', { count: accounts }))
    if (group.status !== 'active') parts.push(t('iqDetection.groupStatus.inactive'))
    return build(group.id, group.name, group.platform, isPool, parts.join(' · '), false)
  })
  for (const id of ctx.staleSelectedIds.value) {
    out.unshift(build(id, t('iqDetection.settings.matrix.staleName', { id }), '', false, `#${id}`, true))
  }
  return out
})

const platforms = computed(() => {
  const order = listPlatformIds()
  const present = [...new Set(ctx.catalogGroups.value.map((group) => group.platform))]
  return present.sort((a, b) => {
    const ia = order.indexOf(a)
    const ib = order.indexOf(b)
    if (ia === -1 && ib === -1) return a.localeCompare(b)
    if (ia === -1) return 1
    if (ib === -1) return -1
    return ia - ib
  })
})

const enrolledCount = computed(() => rows.value.filter((row) => row.enrolled).length)

const visibleRows = computed(() => {
  const q = search.value.trim().toLowerCase()
  return rows.value.filter((row) => {
    if (platformFilter.value && !row.stale && row.platform !== platformFilter.value) return false
    if (onlyEnrolled.value && !row.enrolled) return false
    return !q || row.searchText.includes(q)
  })
})

const checkableVisibleIds = computed(() => visibleRows.value.filter((row) => !row.reserved).map((row) => row.id))
const checkedIds = computed(() => [...checked.value])
const allChecked = computed(() =>
  checkableVisibleIds.value.length > 0 && checkableVisibleIds.value.every((id) => checked.value.has(id))
)

// Drop selections that became reserved or disappeared from the catalogue.
watch(rows, (next) => {
  const allowed = new Set(next.filter((row) => !row.reserved).map((row) => row.id))
  const filtered = [...checked.value].filter((id) => allowed.has(id))
  if (filtered.length !== checked.value.size) checked.value = new Set(filtered)
})

function toggleChecked(id: number) {
  const next = new Set(checked.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  checked.value = next
}

function toggleAll(value: boolean) {
  const next = new Set(checked.value)
  for (const id of checkableVisibleIds.value) {
    if (value) next.add(id)
    else next.delete(id)
  }
  checked.value = next
}

function disableChecked() {
  const ids = [...checked.value]
  ctx.disableGroups(ids)
  checked.value = new Set()
  emit('disabled', ids.length)
}

function clearChecked() {
  checked.value = new Set()
}

defineExpose({ clearChecked })
</script>
