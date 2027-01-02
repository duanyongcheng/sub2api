import { computed, inject, ref, type InjectionKey } from 'vue'
import { useI18n } from 'vue-i18n'
import axios from 'axios'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import type { SelectOption } from '@/components/common/Select.vue'
import { platformLabel } from '@/utils/platformColors'
import type { AdminGroup } from '@/types'
import {
  fetchAllIQDetectionGroups,
  getIQDetectionConfig,
  listIQDetectionGroupModels,
  updateIQDetectionConfig
} from '../api'
import { defaultIQDetectionModelForPlatform } from '../platformModels'
import type {
  IQDetectionBenchmarkType,
  IQDetectionConfig,
  IQDetectionConfigUpdate,
  IQDetectionEffort,
  IQGroupBenchmarkSetting
} from '../types'
import { resolveConfigBenchmarkTypes, resolveConfigIntervalMinutes } from '../verdictMeta'
import { setIQDetectionVisibility } from '../user/useIQDetectionVisibility'
import {
  cloneGroupSettings,
  cloneSetting,
  defaultGroupSettings,
  deriveGroupBenchmarkSettings,
  filterModelsForCatalog,
  IQ_DEFAULT_FINGERPRINT_PASS_RATIO,
  isGroupEnrolled,
  legacyFieldsFromSettings,
  normalizeModelList,
  resolveBenchmarkEfforts,
  serializeGroupSettings,
  type FullGroupBenchmarkSettings,
  type GroupBenchmarkSettingsMap
} from './groupBenchmarkSettings'

function fingerprintSettings(cfg: IQDetectionConfig) {
  const selected = new Set(cfg.group_ids)
  function overrides<T>(values?: Record<string, T>) {
    return Object.fromEntries(Object.entries(values ?? {}).filter(([id]) => selected.has(Number(id)))) as Record<string, T>
  }
  return {
    group_intervals: overrides(cfg.group_intervals),
    group_fingerprint_modes: overrides(cfg.group_fingerprint_modes),
    group_user_visible: overrides(cfg.group_user_visible),
    group_quarantine_groups: overrides(cfg.group_quarantine_groups),
    fingerprint_match_mode: cfg.fingerprint_match_mode ?? 'family',
    fingerprint_confidence_threshold: cfg.fingerprint_confidence_threshold ?? 75,
    fingerprint_fail_streak: cfg.fingerprint_fail_streak ?? 1,
    quarantine_keep_schedulable: cfg.quarantine_keep_schedulable === true,
    quarantine_recheck_enabled: cfg.quarantine_recheck_enabled === true,
    quarantine_recheck_interval_minutes: cfg.quarantine_recheck_interval_minutes ?? 15,
    quarantine_recheck_required_passes: cfg.quarantine_recheck_required_passes ?? 2
  }
}

export type SettingsDraft = IQDetectionConfig & ReturnType<typeof fingerprintSettings> & {
  /** Editable per-group × per-benchmark settings; groups without any enabled benchmark are not enrolled. */
  benchmarkSettings: GroupBenchmarkSettingsMap
  benchmark_efforts: Record<IQDetectionBenchmarkType, IQDetectionEffort>
  fingerprint_pass_ratio: number
}

export interface ModelCatalogState {
  loading: boolean
  failed: boolean
  defaultModel: string
  models: string[]
}

const within = (value: unknown, min: number, max: number) =>
  typeof value === 'number' && Number.isInteger(value) && value >= min && value <= max

export function useIQSettingsDraft() {
  const { t } = useI18n()
  const appStore = useAppStore()

  const loading = ref(false)
  const saving = ref(false)
  const conflict = ref(false)
  const loadingGroups = ref(true)
  const groupsFailed = ref(false)
  const groupsReady = computed(() => !loadingGroups.value && !groupsFailed.value)

  const draft = ref<SettingsDraft | null>(null)
  const catalogGroups = ref<AdminGroup[]>([])
  const lastServerConfig = ref<IQDetectionConfig | null>(null)
  const savedGroupSnapshots = ref<Record<string, string>>({})
  const savedGlobalSnapshot = ref('')
  const savedUserVisible = ref(false)
  const modelCatalogs = ref<Record<number, ModelCatalogState>>({})

  let groupsAbortController: AbortController | null = null
  let configAbortController: AbortController | null = null

  function groupSnapshot(cfg: SettingsDraft, key: string): string {
    const settings = cfg.benchmarkSettings[key]
    if (!isGroupEnrolled(settings)) return 'off'
    return JSON.stringify([
      serializeGroupSettings(settings),
      cfg.group_user_visible[key] ?? null,
      cfg.group_quarantine_groups[key] ?? null
    ])
  }

  function globalSnapshot(cfg: SettingsDraft): string {
    return JSON.stringify({
      enabled: cfg.enabled,
      interval_minutes: cfg.interval_minutes,
      model: cfg.model.trim(),
      reasoning_effort: cfg.reasoning_effort,
      tests_per_group: cfg.tests_per_group,
      benchmark_efforts: cfg.benchmark_efforts,
      fingerprint_pass_ratio: cfg.fingerprint_pass_ratio,
      fingerprint_match_mode: cfg.fingerprint_match_mode,
      fingerprint_confidence_threshold: cfg.fingerprint_confidence_threshold,
      fingerprint_fail_streak: cfg.fingerprint_fail_streak,
      quarantine_keep_schedulable: cfg.quarantine_keep_schedulable,
      quarantine_recheck_enabled: cfg.quarantine_recheck_enabled,
      quarantine_recheck_interval_minutes: cfg.quarantine_recheck_interval_minutes,
      quarantine_recheck_required_passes: cfg.quarantine_recheck_required_passes,
      user_visible: cfg.user_visible === true,
      auto_quarantine_enabled: cfg.auto_quarantine_enabled,
      quarantine_group_id: cfg.quarantine_group_id,
      recovery_group_id: cfg.recovery_group_id,
      quarantine_duration_minutes: cfg.quarantine_duration_minutes,
      quarantine_min_available: cfg.quarantine_min_available
    })
  }

  function applyServerConfig(cfg: IQDetectionConfig) {
    const groupIds = Array.isArray(cfg.group_ids) ? [...cfg.group_ids] : []
    const normalized: IQDetectionConfig = { ...cfg, group_ids: groupIds }
    const cloned: SettingsDraft = {
      ...normalized,
      ...fingerprintSettings(normalized),
      interval_minutes: resolveConfigIntervalMinutes(cfg),
      user_visible: cfg.user_visible === true,
      auto_quarantine_enabled: cfg.auto_quarantine_enabled === true,
      quarantine_group_id: cfg.quarantine_group_id ?? null,
      recovery_group_id: cfg.recovery_group_id ?? null,
      quarantine_duration_minutes: cfg.quarantine_duration_minutes ?? 180,
      quarantine_min_available: cfg.quarantine_min_available ?? 10,
      benchmarkSettings: deriveGroupBenchmarkSettings(normalized),
      benchmark_efforts: resolveBenchmarkEfforts(cfg),
      fingerprint_pass_ratio: cfg.fingerprint_pass_ratio ?? IQ_DEFAULT_FINGERPRINT_PASS_RATIO
    }
    conflict.value = false
    lastServerConfig.value = cfg
    draft.value = cloned
    savedUserVisible.value = cloned.user_visible === true
    const snapshots: Record<string, string> = {}
    for (const key of Object.keys(cloned.benchmarkSettings)) snapshots[key] = groupSnapshot(cloned, key)
    savedGroupSnapshots.value = snapshots
    savedGlobalSnapshot.value = globalSnapshot(cloned)
  }

  const dirtyGroupKeys = computed<string[]>(() => {
    const cfg = draft.value
    if (!cfg) return []
    const keys = new Set([...Object.keys(savedGroupSnapshots.value), ...Object.keys(cfg.benchmarkSettings)])
    return [...keys].filter((key) => groupSnapshot(cfg, key) !== (savedGroupSnapshots.value[key] ?? 'off'))
  })
  const dirtyGroupCount = computed(() => dirtyGroupKeys.value.length)
  const globalDirty = computed(() => draft.value !== null && globalSnapshot(draft.value) !== savedGlobalSnapshot.value)
  const dirty = computed(() => dirtyGroupCount.value > 0 || globalDirty.value)

  /* ---------- groups & enrollment ---------- */

  const selectedSet = computed(() => new Set<number>(draft.value?.group_ids ?? []))
  const groupById = computed(() => new Map(catalogGroups.value.map((group) => [group.id, group])))
  const groupPlatformMap = computed(() => new Map(catalogGroups.value.map((group) => [group.id, group.platform])))
  const staleSelectedIds = computed(() => {
    if (!draft.value || loadingGroups.value) return []
    return draft.value.group_ids.filter((id) => !groupById.value.has(id))
  })

  function getGroupSettings(groupId: number): FullGroupBenchmarkSettings {
    const existing = draft.value?.benchmarkSettings[String(groupId)]
    return existing ?? defaultGroupSettings(draft.value?.tests_per_group || 1)
  }

  function isEnrolled(groupId: number): boolean {
    return isGroupEnrolled(draft.value?.benchmarkSettings[String(groupId)])
  }

  function syncGroupIds() {
    const cfg = draft.value
    if (!cfg) return
    const enrolled = Object.keys(cfg.benchmarkSettings)
      .filter((key) => isGroupEnrolled(cfg.benchmarkSettings[key]))
      .map(Number)
    const enrolledSet = new Set(enrolled)
    const kept = cfg.group_ids.filter((id) => enrolledSet.has(id))
    const keptSet = new Set(kept)
    cfg.group_ids = [...kept, ...enrolled.filter((id) => !keptSet.has(id)).sort((a, b) => a - b)]
  }

  function setGroupSettings(groupId: number, settings: FullGroupBenchmarkSettings) {
    if (!draft.value) return
    draft.value.benchmarkSettings[String(groupId)] = cloneGroupSettings(settings)
    syncGroupIds()
  }

  function setGroupVisible(groupId: number, visible: boolean) {
    if (!draft.value) return
    draft.value.group_user_visible[String(groupId)] = visible
  }

  function setGroupTarget(groupId: number, target: number | null) {
    if (!draft.value) return
    const key = String(groupId)
    if (target == null) delete draft.value.group_quarantine_groups[key]
    else draft.value.group_quarantine_groups[key] = target
  }

  function disableGroups(ids: readonly number[]) {
    if (!draft.value) return
    for (const id of ids) {
      const next = cloneGroupSettings(getGroupSettings(id))
      for (const setting of Object.values(next)) setting.enabled = false
      draft.value.benchmarkSettings[String(id)] = next
    }
    syncGroupIds()
  }

  /** Apply one benchmark's setting to many groups; models are kept only where the group catalog has them. */
  function applyBatchSetting(bench: IQDetectionBenchmarkType, setting: IQGroupBenchmarkSetting, ids: readonly number[]) {
    if (!draft.value) return
    for (const id of ids) {
      if (isReservedGroup(id)) continue
      const next = cloneGroupSettings(getGroupSettings(id))
      const applied = cloneSetting(setting)
      applied.models = filterModelsForCatalog(applied.models, catalogModelsFor(id))
      next[bench] = applied
      draft.value.benchmarkSettings[String(id)] = next
    }
    syncGroupIds()
  }

  function defaultModelFor(groupId: number): string {
    const catalog = modelCatalogs.value[groupId]
    if (catalog?.defaultModel) return catalog.defaultModel
    return defaultIQDetectionModelForPlatform(groupPlatformMap.value.get(groupId), draft.value?.model)
  }

  /* ---------- model catalogs ---------- */

  async function ensureModelCatalog(groupId: number) {
    const existing = modelCatalogs.value[groupId]
    if (existing && (existing.loading || !existing.failed)) return
    modelCatalogs.value[groupId] = { loading: true, failed: false, defaultModel: '', models: [] }
    try {
      const data = await listIQDetectionGroupModels(groupId)
      modelCatalogs.value[groupId] = {
        loading: false,
        failed: false,
        defaultModel: data?.default_model?.trim() ?? '',
        models: normalizeModelList(data?.models ?? [])
      }
    } catch {
      modelCatalogs.value[groupId] = { loading: false, failed: true, defaultModel: '', models: [] }
    }
  }

  /** Known catalog for a group (default model first), or null while unknown. */
  function catalogModelsFor(groupId: number): string[] | null {
    const state = modelCatalogs.value[groupId]
    if (!state || state.loading || state.failed) return null
    return normalizeModelList([state.defaultModel, ...state.models])
  }

  /* ---------- quarantine ---------- */

  const quarantineCandidates = computed(() =>
    catalogGroups.value.filter((group) => !selectedSet.value.has(group.id))
  )
  const quarantineGroup = computed(() =>
    quarantineCandidates.value.find((group) => group.id === draft.value?.quarantine_group_id)
  )
  const recoveryCandidates = computed(() => {
    const cfg = draft.value
    const targets = cfg?.group_ids.map((id) => cfg.group_quarantine_groups[id]).filter(Boolean) ?? []
    const target = quarantineGroup.value ?? catalogGroups.value.find((group) => targets.includes(group.id))
    if (!target) return []
    if (!quarantineGroup.value && targets.some((id) => id && groupPlatformMap.value.get(id) !== target.platform)) return []
    return catalogGroups.value.filter((group) =>
      group.status === 'active' && group.platform === target.platform && group.id !== target.id && !targets.includes(group.id)
    )
  })
  const recoveryGroup = computed(() =>
    recoveryCandidates.value.find((group) => group.id === draft.value?.recovery_group_id)
  )

  function groupOption(group: AdminGroup): SelectOption {
    const status = group.status === 'active' ? '' : ' · ' + t('iqDetection.groupStatus.inactive')
    const poolTag = group.kind === 'pool' ? ` [${t('admin.groups.kindBadge.pool')}]` : ''
    return { value: group.id, label: `${platformLabel(group.platform)} · ${group.name}${poolTag} #${group.id}${status}` }
  }

  function groupSelectLabel(label: string, group?: AdminGroup): string {
    return `${label}, ${group ? groupOption(group).label : t('common.none')}`
  }

  const allTargetsSet = computed(() => {
    const cfg = draft.value
    return !!cfg?.group_ids.length && cfg.group_ids.every((id) => cfg.group_quarantine_groups[id] > 0)
  })
  const quarantineOptions = computed(() => [
    ...(allTargetsSet.value ? [{ value: null, label: t('common.none') }] : []),
    ...quarantineCandidates.value.map(groupOption)
  ])
  const recoveryOptions = computed(() => [
    { value: null, label: t('common.none') },
    ...recoveryCandidates.value.map(groupOption)
  ])
  const invalidQuarantineGroup = computed(() => groupsReady.value && !quarantineGroup.value && !allTargetsSet.value)
  const invalidRecoveryGroup = computed(() =>
    groupsReady.value && (!!quarantineGroup.value || allTargetsSet.value) &&
      draft.value?.recovery_group_id != null && !recoveryGroup.value
  )
  const validMinimum = computed(() => within(draft.value?.quarantine_min_available, 0, 1000))
  const validDuration = computed(() => within(draft.value?.quarantine_duration_minutes, 15, 1440))

  /** Groups that receive quarantined accounts are not configurable for detection. */
  const reservedIds = computed(() => {
    const ids = new Set<number>()
    const cfg = draft.value
    if (!cfg) return ids
    if (cfg.auto_quarantine_enabled && quarantineGroup.value) ids.add(quarantineGroup.value.id)
    for (const id of cfg.group_ids) {
      const target = cfg.group_quarantine_groups[id]
      if (target > 0) ids.add(target)
    }
    return ids
  })

  function isReservedGroup(id: number): boolean {
    return reservedIds.value.has(id) && !isEnrolled(id)
  }

  function toggleQuarantine(enabled: boolean) {
    if (!draft.value) return
    draft.value.auto_quarantine_enabled = enabled
    if (!enabled) {
      if (!validMinimum.value) draft.value.quarantine_min_available = 10
      if (!validDuration.value) draft.value.quarantine_duration_minutes = 180
    }
  }

  function setQuarantineGroup(value: SelectOption['value']) {
    if (!draft.value) return
    draft.value.quarantine_group_id = typeof value === 'number' ? value : null
    if (!recoveryGroup.value) draft.value.recovery_group_id = null
  }

  function targetOptions(source: Pick<AdminGroup, 'id' | 'platform'>) {
    return catalogGroups.value.filter((group) => group.platform === source.platform && group.id !== source.id &&
      group.id !== draft.value?.recovery_group_id)
  }

  const validGlobals = computed(() => {
    const cfg = draft.value
    if (!cfg) return false
    return within(cfg.fingerprint_confidence_threshold, 0, 100) && within(cfg.fingerprint_fail_streak, 1, 10) &&
      within(cfg.fingerprint_pass_ratio, 0, 100) &&
      within(cfg.quarantine_recheck_interval_minutes, 5, 1440) && within(cfg.quarantine_recheck_required_passes, 1, 10)
  })

  const saveBlocked = computed(() => {
    if (saving.value || loading.value || conflict.value || !groupsReady.value) return true
    if (!draft.value || !validMinimum.value || !validDuration.value || !validGlobals.value) return true
    return draft.value.auto_quarantine_enabled === true &&
      (invalidQuarantineGroup.value || invalidRecoveryGroup.value)
  })

  /* ---------- server I/O ---------- */

  async function loadConfig(discardChanges = false) {
    configAbortController?.abort()
    const controller = new AbortController()
    configAbortController = controller
    loading.value = true
    try {
      const cfg = await getIQDetectionConfig(controller.signal)
      if (controller.signal.aborted || cfg.version < (draft.value?.version ?? 0)) return
      if (discardChanges || !dirty.value) applyServerConfig(cfg)
    } catch (err) {
      if (!controller.signal.aborted) appStore.showError(extractApiErrorMessage(err))
    } finally {
      if (configAbortController === controller) loading.value = false
    }
  }

  async function loadGroups() {
    groupsAbortController?.abort()
    const controller = new AbortController()
    groupsAbortController = controller
    loadingGroups.value = true
    groupsFailed.value = false
    try {
      const groups = await fetchAllIQDetectionGroups(controller.signal)
      if (!controller.signal.aborted) catalogGroups.value = groups
    } catch (err) {
      if (!controller.signal.aborted && !axios.isCancel(err)) groupsFailed.value = true
    } finally {
      if (groupsAbortController === controller) loadingGroups.value = false
    }
  }

  function discardChanges() {
    if (lastServerConfig.value) applyServerConfig(lastServerConfig.value)
  }

  function buildPayload(cfg: SettingsDraft): IQDetectionConfigUpdate {
    const { benchmarkSettings, ...rest } = cfg
    const enrolled: GroupBenchmarkSettingsMap = {}
    for (const id of cfg.group_ids) {
      const settings = benchmarkSettings[String(id)]
      if (isGroupEnrolled(settings)) enrolled[String(id)] = cloneGroupSettings(settings)
    }
    const groupIds = cfg.group_ids.filter((id) => enrolled[String(id)])
    const legacy = legacyFieldsFromSettings(enrolled, defaultModelFor)
    const base: IQDetectionConfig = { ...rest, group_ids: groupIds }
    const fp = fingerprintSettings(base)
    for (const id of groupIds) {
      if (groupById.value.get(id)?.kind === 'pool') {
        fp.group_user_visible[String(id)] = false
      }
    }
    const benchmarkTypes = legacy.benchmark_types.length ? legacy.benchmark_types : resolveConfigBenchmarkTypes(cfg)
    return {
      ...base,
      ...fp,
      group_benchmark_settings: enrolled,
      group_benchmarks: legacy.group_benchmarks,
      group_models: legacy.group_models,
      group_intervals: legacy.group_intervals,
      group_fingerprint_modes: legacy.group_fingerprint_modes,
      benchmark_types: benchmarkTypes,
      benchmark_type: benchmarkTypes[0],
      benchmark_efforts: { ...cfg.benchmark_efforts },
      fingerprint_pass_ratio: cfg.fingerprint_pass_ratio,
      // Disabled settings can still point to deleted groups or a newly selected probe target.
      quarantine_group_id: quarantineGroup.value?.id ?? null,
      recovery_group_id: recoveryGroup.value?.id ?? null
    }
  }

  async function persistDraft(): Promise<IQDetectionConfig | null> {
    if (!draft.value || saveBlocked.value) return null
    if (!dirty.value) return lastServerConfig.value ?? draft.value
    saving.value = true
    try {
      const updated = await updateIQDetectionConfig(buildPayload(draft.value))
      applyServerConfig(updated)
      setIQDetectionVisibility(updated.user_visible === true)
      appStore.showSuccess(t('iqDetection.settings.savedSuccess'))
      return updated
    } catch (err) {
      if (
        (axios.isAxiosError(err) && err.response?.status === 409) ||
        (err && typeof err === 'object' && 'status' in err && err.status === 409)
      ) {
        conflict.value = true
      } else {
        appStore.showError(extractApiErrorMessage(err))
      }
      return null
    } finally {
      saving.value = false
    }
  }

  function dispose() {
    configAbortController?.abort()
    groupsAbortController?.abort()
  }

  return {
    // state
    loading, saving, conflict, loadingGroups, groupsFailed, groupsReady,
    draft, catalogGroups, savedUserVisible, modelCatalogs,
    dirty, dirtyGroupCount, dirtyGroupKeys, globalDirty,
    // groups
    selectedSet, groupById, groupPlatformMap, staleSelectedIds,
    getGroupSettings, isEnrolled, setGroupSettings, setGroupVisible, setGroupTarget,
    disableGroups, applyBatchSetting, defaultModelFor, ensureModelCatalog, catalogModelsFor,
    // quarantine
    quarantineGroup, recoveryGroup, groupOption, groupSelectLabel, allTargetsSet,
    quarantineOptions, recoveryOptions, invalidQuarantineGroup, invalidRecoveryGroup,
    validMinimum, validDuration, isReservedGroup, toggleQuarantine, setQuarantineGroup, targetOptions,
    saveBlocked,
    // io
    applyServerConfig, loadConfig, loadGroups, discardChanges, persistDraft, dispose
  }
}

export type IQSettingsContext = ReturnType<typeof useIQSettingsDraft>
export const IQ_SETTINGS_CONTEXT: InjectionKey<IQSettingsContext> = Symbol('iq-settings-context')

export function useIQSettingsContext(): IQSettingsContext {
  const ctx = inject(IQ_SETTINGS_CONTEXT)
  if (!ctx) throw new Error('IQ settings context is not provided')
  return ctx
}
