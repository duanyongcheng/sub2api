import type { IQDetectionBenchmarkType, IQDetectionVerdict } from '../types'
import { IQ_DETECTION_BENCHMARK_OPTIONS } from '../verdictMeta'
import type { DisplayVerdict } from '../verdictMeta'
import type { IQDetectionPublicGroup, IQDetectionPublicOverview, IQDetectionPublicRun } from './publicTypes'

const KNOWN_VERDICTS: readonly IQDetectionVerdict[] = ['normal', 'warning', 'degraded', 'error']

export function isKnownBenchmark(raw: unknown): raw is IQDetectionBenchmarkType {
  return typeof raw === 'string' && (IQ_DETECTION_BENCHMARK_OPTIONS as readonly string[]).includes(raw)
}

export function toDisplayVerdict(raw: unknown): DisplayVerdict {
  return typeof raw === 'string' && (KNOWN_VERDICTS as readonly string[]).includes(raw)
    ? (raw as IQDetectionVerdict)
    : 'untested'
}

/**
 * Benchmarks to present in the top methodology card, in canonical order:
 * union of overview-level enabled benchmarks, per-group enabled benchmarks,
 * plus any benchmark that still has a latest run on a visible group.
 */
export function resolvePublicBenchmarks(
  overview: Pick<IQDetectionPublicOverview, 'benchmark_types' | 'groups'> | null
): IQDetectionBenchmarkType[] {
  if (!overview) return []
  const selected = new Set<IQDetectionBenchmarkType>()
  for (const raw of overview.benchmark_types ?? []) {
    if (isKnownBenchmark(raw)) selected.add(raw)
  }
  for (const group of overview.groups ?? []) {
    for (const raw of group.benchmark_types ?? []) {
      if (isKnownBenchmark(raw)) selected.add(raw)
    }
    for (const key of Object.keys(group.latest_runs_by_benchmark ?? {})) {
      if (isKnownBenchmark(key)) selected.add(key)
    }
  }
  return IQ_DETECTION_BENCHMARK_OPTIONS.filter((b) => selected.has(b))
}

/**
 * Benchmarks to display for an individual visible group. Uses the group's own
 * configured `benchmark_types` when present, falling back to the overview union
 * for older payloads without per-group benchmarks.
 */
export function resolvePublicGroupBenchmarks(
  group: Pick<IQDetectionPublicGroup, 'benchmark_types'>,
  fallbackBenchmarks: readonly IQDetectionBenchmarkType[]
): IQDetectionBenchmarkType[] {
  const explicit = new Set<IQDetectionBenchmarkType>()
  for (const raw of group.benchmark_types ?? []) {
    if (isKnownBenchmark(raw)) explicit.add(raw)
  }
  if (explicit.size > 0) {
    return IQ_DETECTION_BENCHMARK_OPTIONS.filter((b) => explicit.has(b))
  }
  return [...fallbackBenchmarks]
}

/** 0..100 score for a run, or null when the run produced nothing gradable. */
export function resolvePublicRunScore(run: IQDetectionPublicRun): number | null {
  if (run.benchmark_type === 'dubias_fingerprint') {
    const tier = publicFingerprintTier(run)
    if (tier === 'error' || tier === 'empty') return null
    if (tier === 'failed') return 0
    const { passRate, confidence } = publicFingerprintRates(run)
    if (passRate != null && confidence != null) {
      return clampScore(Math.round(Math.min(passRate, confidence) * 1000) / 10)
    }
    if (typeof run.avg_score === 'number' && Number.isFinite(run.avg_score)) {
      return clampScore(run.avg_score)
    }
    if (passRate != null) return clampScore(passRate * 100)
    if (confidence != null) {
      return clampScore((run.fingerprint_matched === false ? 1 - confidence : confidence) * 100)
    }
    return null
  }
  if (run.benchmark_type === 'pelican_svg') {
    if (typeof run.avg_score === 'number' && Number.isFinite(run.avg_score)) {
      return clampScore(run.avg_score)
    }
    const artifact = run.artifacts?.[0]
    if (artifact && typeof artifact.score === 'number' && Number.isFinite(artifact.score)) {
      return clampScore(artifact.score)
    }
    return null
  }
  const graded =
    typeof run.graded_count === 'number' && Number.isFinite(run.graded_count) && run.graded_count > 0
      ? run.graded_count
      : 0
  if (graded <= 0 || typeof run.correct_count !== 'number' || !Number.isFinite(run.correct_count)) {
    return null
  }
  return clampScore((run.correct_count / graded) * 100)
}

function clampScore(n: number): number {
  return Math.max(0, Math.min(100, n))
}

export type ResultTextKey =
  | 'correct'
  | 'score'
  | 'none'
  | 'matched'
  | 'mildMatched'
  | 'unmatched'
  | 'uncertain'

export interface PublicRunResult {
  key: ResultTextKey
  params: Record<string, number>
}

export function describePublicRunResult(run: IQDetectionPublicRun): PublicRunResult {
  if (run.benchmark_type === 'dubias_fingerprint') {
    const tier = publicFingerprintTier(run)
    if (tier === 'error' || tier === 'empty') return { key: 'none', params: {} }
    const rates = publicFingerprintRates(run)
    const params: Record<string, number> = {}
    if (rates.passRate != null) params.passRate = Math.round(rates.passRate * 1000) / 10
    if (rates.confidence != null) params.confidence = Math.round(rates.confidence * 1000) / 10
    if (tier === 'strong') return { key: 'matched', params }
    if (tier === 'mild') return { key: 'mildMatched', params }
    if (tier === 'warning') return { key: 'uncertain', params }
    return { key: 'unmatched', params }
  }
  if (run.benchmark_type === 'pelican_svg') {
    const score = resolvePublicRunScore(run)
    return score == null
      ? { key: 'none', params: {} }
      : { key: 'score', params: { score: Math.round(score) } }
  }
  const total = run.graded_count || run.tests_count
  if (
    !total ||
    typeof run.graded_count !== 'number' ||
    !Number.isFinite(run.graded_count) ||
    run.graded_count <= 0 ||
    typeof run.correct_count !== 'number' ||
    !Number.isFinite(run.correct_count)
  ) {
    return { key: 'none', params: {} }
  }
  return { key: 'correct', params: { correct: run.correct_count, total } }
}

export function pickPublicArtifactHtml(run: IQDetectionPublicRun | null | undefined): string {
  if (!run || !Array.isArray(run.artifacts)) return ''
  const withHtml = run.artifacts.find((a) => typeof a?.html === 'string' && a.html.trim() !== '')
  return withHtml?.html.trim() ?? ''
}

export type PublicFingerprintTier = 'empty' | 'strong' | 'mild' | 'warning' | 'failed' | 'error'

const EPS = 1e-9

export function formatFingerprintRate(value: number | null | undefined): string {
  if (value == null || !Number.isFinite(value)) return '—'
  const v = Math.max(0, Math.min(1, value))
  if (v > EPS && v < 0.0005) return '<0.1%'
  if (v >= 0.7495 && v < 0.75 - EPS) return '74.9%'
  if (v >= 0.8995 && v < 0.9 - EPS) return '89.9%'
  return Math.round(v * 1000) / 10 + '%'
}

export function publicFingerprintTier(run: IQDetectionPublicRun | null | undefined): PublicFingerprintTier {
  if (!run) return 'empty'
  if (run.verdict === 'error') return 'error'

  const { passRate, confidence } = publicFingerprintRates(run)
  if ((passRate != null && passRate <= EPS) || run.verdict === 'degraded') return 'failed'

  if (passRate != null && confidence != null) {
    const weakest = Math.min(passRate, confidence)
    if (weakest >= 0.9 - EPS) return 'strong'
    if (weakest >= 0.75 - EPS) return 'mild'
    return 'warning'
  }
  if (passRate != null) {
    return 'warning'
  }
  if (confidence != null) {
    if (run.verdict === 'normal' && run.fingerprint_matched !== false) {
      if (confidence >= 0.9 - EPS) return 'strong'
      if (confidence >= 0.75 - EPS) return 'mild'
    }
    return 'warning'
  }

  if (run.verdict === 'normal' && run.fingerprint_matched !== false) return 'strong'
  if (run.verdict === 'warning' || run.fingerprint_matched === false) return 'warning'
  return 'error'
}

/** Display-tier pass check (`strong` or `mild`). */
export function fingerprintPassed(run: IQDetectionPublicRun): boolean {
  const tier = publicFingerprintTier(run)
  return tier === 'strong' || tier === 'mild'
}

export function toPublicRunDisplayVerdict(
  run: IQDetectionPublicRun | null | undefined
): DisplayVerdict {
  if (!run) return 'untested'
  if (run.benchmark_type === 'dubias_fingerprint') {
    switch (publicFingerprintTier(run)) {
      case 'strong':
      case 'mild':
        return 'normal'
      case 'warning':
        return 'warning'
      case 'failed':
        return 'degraded'
      case 'error':
        return 'error'
      default:
        return 'untested'
    }
  }
  return toDisplayVerdict(run.verdict)
}

const DISPLAY_VERDICT_RANK: Record<DisplayVerdict, number> = {
  error: 4,
  degraded: 3,
  warning: 2,
  normal: 1,
  inFlight: 0,
  untested: 0
}

export function resolvePublicGroupHealth(
  group: IQDetectionPublicGroup,
  benchmarks: readonly IQDetectionBenchmarkType[]
): DisplayVerdict {
  let worst: DisplayVerdict | null = null
  let worstRank = -1
  for (const benchmark of benchmarks) {
    const run = group.latest_runs_by_benchmark?.[benchmark]
    if (!run) continue
    const verdict = toPublicRunDisplayVerdict(run)
    const rank = DISPLAY_VERDICT_RANK[verdict]
    if (rank > worstRank) {
      worst = verdict
      worstRank = rank
    }
  }
  return worst ?? toDisplayVerdict(group.health)
}

export interface PublicFingerprintRates {
  /** Share (0..1) of graded checks that matched; null when unknown. */
  passRate: number | null
  /** Average match confidence (0..1); null when unknown. */
  confidence: number | null
}

export function publicFingerprintRates(run: IQDetectionPublicRun | null | undefined): PublicFingerprintRates {
  if (!run || run.verdict === 'error') return { passRate: null, confidence: null }
  let passRate: number | null = null
  if (typeof run.fingerprint_pass_rate === 'number' && Number.isFinite(run.fingerprint_pass_rate)) {
    passRate = Math.max(0, Math.min(1, run.fingerprint_pass_rate))
  } else if (
    typeof run.graded_count === 'number' &&
    Number.isFinite(run.graded_count) &&
    run.graded_count > 0 &&
    typeof run.correct_count === 'number' &&
    Number.isFinite(run.correct_count)
  ) {
    passRate = Math.max(0, Math.min(1, run.correct_count / run.graded_count))
  }
  const confidence = typeof run.fingerprint_probability === 'number' && Number.isFinite(run.fingerprint_probability)
    ? Math.max(0, Math.min(1, run.fingerprint_probability))
    : null
  return { passRate, confidence }
}

/** Probe models whose fingerprint history should be shown for a group, in display order. */
export function resolvePublicFingerprintModels(
  group: Pick<IQDetectionPublicGroup, 'benchmark_models' | 'latest_runs_by_benchmark_model'>
): string[] {
  const configured = (group.benchmark_models?.dubias_fingerprint ?? [])
    .map((model) => (typeof model === 'string' ? model.trim() : ''))
    .filter(Boolean)
  const seen = new Set<string>()
  const out: string[] = []
  for (const model of [...configured, ...Object.keys(group.latest_runs_by_benchmark_model?.dubias_fingerprint ?? {})]) {
    if (!model || seen.has(model)) continue
    seen.add(model)
    out.push(model)
  }
  return out
}

export const fingerprintTierClasses: Record<PublicFingerprintTier, string> = {
  empty: 'bg-surface-3',
  strong: 'bg-emerald-700 dark:bg-emerald-600',
  mild: 'bg-emerald-400 ring-1 ring-inset ring-emerald-600/20 dark:bg-emerald-400/75 dark:ring-emerald-300/30',
  warning: 'bg-amber-400',
  failed: 'bg-rose-500',
  error: 'border border-dashed border-ink-3 bg-transparent'
}

export const fingerprintDotClasses: Record<PublicFingerprintTier, string> = {
  empty: 'bg-ink-3',
  strong: 'bg-emerald-700 dark:bg-emerald-600',
  mild: 'bg-emerald-400 ring-1 ring-inset ring-emerald-600/30 dark:bg-emerald-400/80 dark:ring-emerald-300/40',
  warning: 'bg-amber-400',
  failed: 'bg-rose-500',
  error: 'bg-ink-3'
}

export const fingerprintTextClasses: Record<PublicFingerprintTier, string> = {
  empty: 'text-ink-3',
  strong: 'text-emerald-800 dark:text-emerald-400',
  mild: 'text-emerald-700 dark:text-emerald-200',
  warning: 'text-amber-700 dark:text-amber-400',
  failed: 'text-rose-600 dark:text-rose-400',
  error: 'text-ink-3'
}

export function publicFingerprintLabelKey(tier: PublicFingerprintTier | null | undefined): string {
  switch (tier) {
    case 'strong':
      return 'iqDetection.fingerprint.matched'
    case 'mild':
      return 'iqDetection.fingerprint.mildMatched'
    case 'warning':
      return 'iqDetection.fingerprint.warning'
    case 'failed':
      return 'iqDetection.fingerprint.failed'
    case 'error':
      return 'iqDetection.fingerprint.errorLabel'
    default:
      return 'iqDetection.verdict.untested'
  }
}

export function publicFingerprintSummaryKey(tier: PublicFingerprintTier | null | undefined): string {
  const key = !tier || tier === 'empty' ? 'error' : tier
  return `iqDetection.fingerprint.tierSummary.${key}`
}

export function publicFingerprintSlotClass(run: IQDetectionPublicRun | null | undefined): string {
  return fingerprintTierClasses[publicFingerprintTier(run)]
}

export function runTimestamp(run: IQDetectionPublicRun): string {
  return run.completed_at || run.started_at
}
