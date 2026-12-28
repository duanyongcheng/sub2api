import type {
  IQDetectionBenchmarkType,
  IQDetectionConfig,
  IQDetectionEffort,
  IQDetectionRunMode,
  IQDetectionScheduleMinutes,
  IQGroupBenchmarkSetting
} from '../types'
import {
  IQ_DETECTION_BENCHMARK_OPTIONS,
  IQ_DETECTION_INTERVAL_OPTIONS,
  isValidIntervalMinutes,
  resolveConfigIntervalMinutes,
  resolveGroupConfigBenchmarks
} from '../verdictMeta'

export const IQ_MAX_SETTING_MODELS = 20
export const IQ_MAX_MODEL_LENGTH = 128
export const IQ_DEFAULT_FINGERPRINT_PASS_RATIO = 80
export const IQ_EFFORT_OPTIONS: readonly IQDetectionEffort[] = ['low', 'medium', 'high', 'xhigh', 'max']
export const IQ_CANDY_ROUND_OPTIONS = [1, 2, 3, 4, 5] as const
export const IQ_SCHEDULE_OPTIONS: readonly IQDetectionScheduleMinutes[] = [0, ...IQ_DETECTION_INTERVAL_OPTIONS]

/** All three benchmarks are always present in the editable view. */
export type FullGroupBenchmarkSettings = Record<IQDetectionBenchmarkType, IQGroupBenchmarkSetting>
export type GroupBenchmarkSettingsMap = Record<string, FullGroupBenchmarkSettings>

export type IQDrawerTab = IQDetectionBenchmarkType | 'group'
export type IQDrawerRequest =
  | { mode: 'cell'; groupId: number; tab: IQDrawerTab }
  | { mode: 'batch'; benchmark: IQDetectionBenchmarkType; groupIds: number[] }

type LegacyConfig = Pick<
  IQDetectionConfig,
  | 'group_ids'
  | 'interval_minutes'
  | 'tests_per_group'
  | 'benchmark_type'
  | 'benchmark_types'
  | 'group_benchmarks'
  | 'group_models'
  | 'group_intervals'
  | 'group_fingerprint_modes'
  | 'group_benchmark_settings'
>

export function normalizeScheduleMinutes(value: unknown, fallback: IQDetectionScheduleMinutes = 0): IQDetectionScheduleMinutes {
  if (value === 0) return 0
  return isValidIntervalMinutes(value) ? value : fallback
}

function clampRounds(value: unknown, fallback: number): number {
  const n = typeof value === 'number' && Number.isInteger(value) ? value : fallback
  return Math.min(5, Math.max(1, Number.isInteger(n) ? n : 1))
}

function normalizeRunMode(value: unknown): IQDetectionRunMode {
  return value === 'group_sample' ? 'group_sample' : 'account_patrol'
}

/** Trim, drop empty/over-long entries, de-duplicate and cap at 20 models. */
export function normalizeModelList(raw: readonly unknown[] | null | undefined): string[] {
  const out: string[] = []
  for (const item of raw ?? []) {
    if (typeof item !== 'string') continue
    const model = item.trim()
    if (!model || model.length > IQ_MAX_MODEL_LENGTH || out.includes(model)) continue
    out.push(model)
    if (out.length >= IQ_MAX_SETTING_MODELS) break
  }
  return out
}

/** Canonical setting: only benchmark-relevant optional fields are kept. */
export function normalizeSetting(
  bench: IQDetectionBenchmarkType,
  raw: Partial<IQGroupBenchmarkSetting> | null | undefined,
  defaults: { testsPerGroup: number; interval: IQDetectionScheduleMinutes }
): IQGroupBenchmarkSetting {
  const setting: IQGroupBenchmarkSetting = {
    enabled: raw?.enabled === true,
    models: normalizeModelList(raw?.models),
    interval_minutes: normalizeScheduleMinutes(raw?.interval_minutes, raw ? 0 : defaults.interval)
  }
  if (bench === 'candy_logic') setting.tests_per_group = clampRounds(raw?.tests_per_group, defaults.testsPerGroup)
  if (bench === 'dubias_fingerprint') setting.run_mode = normalizeRunMode(raw?.run_mode)
  return setting
}

export function defaultBenchmarkSetting(bench: IQDetectionBenchmarkType, testsPerGroup = 1): IQGroupBenchmarkSetting {
  return normalizeSetting(bench, { enabled: false, models: [], interval_minutes: 0 }, { testsPerGroup, interval: 0 })
}

export function defaultGroupSettings(testsPerGroup = 1): FullGroupBenchmarkSettings {
  return {
    candy_logic: defaultBenchmarkSetting('candy_logic', testsPerGroup),
    pelican_svg: defaultBenchmarkSetting('pelican_svg', testsPerGroup),
    dubias_fingerprint: defaultBenchmarkSetting('dubias_fingerprint', testsPerGroup)
  }
}

/** Legacy (pre-C1) view of one group, following the same rules as the server. */
export function deriveLegacyGroupSettings(cfg: LegacyConfig, groupId: number): FullGroupBenchmarkSettings {
  const key = String(groupId)
  const enabled = new Set(resolveGroupConfigBenchmarks(cfg, groupId))
  const model = cfg.group_models?.[key]?.trim()
  const perGroupInterval = cfg.group_intervals?.[key]
  const interval: IQDetectionScheduleMinutes = perGroupInterval === 0
    ? 0
    : isValidIntervalMinutes(perGroupInterval)
      ? perGroupInterval
      : resolveConfigIntervalMinutes(cfg)
  const testsPerGroup = cfg.tests_per_group || 1
  const out = {} as FullGroupBenchmarkSettings
  for (const bench of IQ_DETECTION_BENCHMARK_OPTIONS) {
    out[bench] = normalizeSetting(bench, {
      enabled: enabled.has(bench),
      models: model ? [model] : [],
      interval_minutes: interval,
      tests_per_group: testsPerGroup,
      run_mode: cfg.group_fingerprint_modes?.[key]
    }, { testsPerGroup, interval })
  }
  return out
}

/**
 * Full editable view for every configured group. Uses `group_benchmark_settings`
 * when the server provides it, otherwise derives it from legacy fields (C1 rules).
 */
export function deriveGroupBenchmarkSettings(cfg: LegacyConfig): GroupBenchmarkSettingsMap {
  const out: GroupBenchmarkSettingsMap = {}
  const stored = cfg.group_benchmark_settings ?? {}
  const testsPerGroup = cfg.tests_per_group || 1
  for (const gid of cfg.group_ids ?? []) {
    const key = String(gid)
    const legacy = deriveLegacyGroupSettings(cfg, gid)
    const raw = stored[key]
    if (!raw) {
      out[key] = legacy
      continue
    }
    const merged = {} as FullGroupBenchmarkSettings
    for (const bench of IQ_DETECTION_BENCHMARK_OPTIONS) {
      merged[bench] = raw[bench]
        ? normalizeSetting(bench, raw[bench], { testsPerGroup, interval: 0 })
        : legacy[bench]
    }
    out[key] = merged
  }
  return out
}

export function cloneGroupSettings(settings: FullGroupBenchmarkSettings): FullGroupBenchmarkSettings {
  const out = {} as FullGroupBenchmarkSettings
  for (const bench of IQ_DETECTION_BENCHMARK_OPTIONS) {
    out[bench] = cloneSetting(settings[bench])
  }
  return out
}

export function cloneSetting(setting: IQGroupBenchmarkSetting): IQGroupBenchmarkSetting {
  return { ...setting, models: [...setting.models] }
}

export function enabledBenchmarksOf(settings: FullGroupBenchmarkSettings | undefined): IQDetectionBenchmarkType[] {
  if (!settings) return []
  return IQ_DETECTION_BENCHMARK_OPTIONS.filter((bench) => settings[bench]?.enabled)
}

export function isGroupEnrolled(settings: FullGroupBenchmarkSettings | undefined): boolean {
  return enabledBenchmarksOf(settings).length > 0
}

export function serializeGroupSettings(settings: FullGroupBenchmarkSettings): string {
  return JSON.stringify(IQ_DETECTION_BENCHMARK_OPTIONS.map((bench) => {
    const s = settings[bench]
    return [s.enabled, s.models, s.interval_minutes, s.tests_per_group ?? null, s.run_mode ?? null]
  }))
}

export interface LegacyGroupFields {
  group_benchmarks: Record<string, IQDetectionBenchmarkType[]>
  group_models: Record<string, string>
  group_intervals: Record<string, IQDetectionScheduleMinutes>
  group_fingerprint_modes: Record<string, IQDetectionRunMode>
  benchmark_types: IQDetectionBenchmarkType[]
}

/** Legacy fields derived from per-benchmark settings (C1 "sync back" rules). */
export function legacyFieldsFromSettings(
  settings: GroupBenchmarkSettingsMap,
  defaultModelFor: (groupId: number) => string
): LegacyGroupFields {
  const out: LegacyGroupFields = {
    group_benchmarks: {},
    group_models: {},
    group_intervals: {},
    group_fingerprint_modes: {},
    benchmark_types: []
  }
  const union = new Set<IQDetectionBenchmarkType>()
  for (const [key, group] of Object.entries(settings)) {
    const enabled = enabledBenchmarksOf(group)
    if (enabled.length === 0) continue
    enabled.forEach((bench) => union.add(bench))
    out.group_benchmarks[key] = enabled
    const firstModel = enabled.map((bench) => group[bench].models[0]).find(Boolean)
    out.group_models[key] = firstModel || defaultModelFor(Number(key))
    const positive = enabled.map((bench) => group[bench].interval_minutes).filter((m) => m > 0)
    out.group_intervals[key] = positive.length ? (Math.min(...positive) as IQDetectionScheduleMinutes) : 0
    out.group_fingerprint_modes[key] = group.dubias_fingerprint.run_mode ?? 'account_patrol'
  }
  out.benchmark_types = IQ_DETECTION_BENCHMARK_OPTIONS.filter((bench) => union.has(bench))
  return out
}

/** Per-benchmark efforts with every entry filled (fallback: global `reasoning_effort`). */
export function resolveBenchmarkEfforts(
  cfg: Pick<IQDetectionConfig, 'benchmark_efforts' | 'reasoning_effort'>
): Record<IQDetectionBenchmarkType, IQDetectionEffort> {
  const fallback = IQ_EFFORT_OPTIONS.includes(cfg.reasoning_effort) ? cfg.reasoning_effort : 'medium'
  const out = {} as Record<IQDetectionBenchmarkType, IQDetectionEffort>
  for (const bench of IQ_DETECTION_BENCHMARK_OPTIONS) {
    const value = cfg.benchmark_efforts?.[bench]
    out[bench] = value && IQ_EFFORT_OPTIONS.includes(value) ? value : fallback
  }
  return out
}

/** Keep only catalog models (used by batch apply). `null` catalog = unknown, keep all. */
export function filterModelsForCatalog(models: readonly string[], catalog: readonly string[] | null): string[] {
  if (!catalog || catalog.length === 0) return [...models]
  const allowed = new Set(catalog)
  return models.filter((model) => allowed.has(model))
}
