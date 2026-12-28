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
    if (run.verdict === 'error') return null
    if (run.avg_score != null) return clampScore(run.avg_score)
    if (typeof run.fingerprint_pass_rate === 'number' && Number.isFinite(run.fingerprint_pass_rate)) {
      return clampScore(run.fingerprint_pass_rate * 100)
    }
    const probability = run.fingerprint_probability
    if (probability == null) return null
    return clampScore((run.fingerprint_matched === false ? 1 - probability : probability) * 100)
  }
  if (run.benchmark_type === 'pelican_svg') {
    if (typeof run.avg_score === 'number' && Number.isFinite(run.avg_score)) {
      return clampScore(run.avg_score)
    }
    const artifact = run.artifacts?.[0]
    if (artifact && Number.isFinite(artifact.score)) return clampScore(artifact.score)
    return null
  }
  const graded = run.graded_count > 0 ? run.graded_count : 0
  if (graded <= 0) return null
  return clampScore((run.correct_count / graded) * 100)
}

function clampScore(n: number): number {
  return Math.max(0, Math.min(100, n))
}

export type ResultTextKey = 'correct' | 'score' | 'none' | 'matched' | 'unmatched' | 'uncertain'

export interface PublicRunResult {
  key: ResultTextKey
  params: Record<string, number>
}

export function describePublicRunResult(run: IQDetectionPublicRun): PublicRunResult {
  if (run.benchmark_type === 'dubias_fingerprint') {
    if (run.verdict === 'error') return { key: 'none', params: {} }
    const rates = publicFingerprintRates(run)
    const params: Record<string, number> = {}
    if (rates.passRate != null) params.passRate = Math.round(rates.passRate * 1000) / 10
    if (rates.confidence != null) params.confidence = Math.round(rates.confidence * 1000) / 10
    if (run.verdict === 'warning') return { key: 'uncertain', params }
    return { key: fingerprintPassed(run) ? 'matched' : 'unmatched', params }
  }
  if (run.benchmark_type === 'pelican_svg') {
    const score = resolvePublicRunScore(run)
    return score == null
      ? { key: 'none', params: {} }
      : { key: 'score', params: { score: Math.round(score) } }
  }
  const total = run.graded_count || run.tests_count
  if (!total || run.graded_count <= 0) return { key: 'none', params: {} }
  return { key: 'correct', params: { correct: run.correct_count, total } }
}

export function pickPublicArtifactHtml(run: IQDetectionPublicRun | null | undefined): string {
  if (!run || !Array.isArray(run.artifacts)) return ''
  const withHtml = run.artifacts.find((a) => typeof a?.html === 'string' && a.html.trim() !== '')
  return withHtml?.html.trim() ?? ''
}

/** A fingerprint run passes when the whole group was judged normal. */
export function fingerprintPassed(run: IQDetectionPublicRun): boolean {
  return run.verdict === 'normal' && run.fingerprint_matched !== false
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
  } else if (run.graded_count > 0) {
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

/** Strip slot colours: normal green, warning amber, degraded red, error grey dashed. */
export function publicFingerprintSlotClass(run: IQDetectionPublicRun | null | undefined): string {
  if (!run) return 'bg-surface-3'
  switch (run.verdict) {
    case 'normal':
      return run.fingerprint_matched === false ? 'bg-amber-400' : 'bg-emerald-500'
    case 'warning':
      return 'bg-amber-400'
    case 'degraded':
      return 'bg-rose-500'
    default:
      return 'border border-dashed border-ink-3/60 bg-transparent'
  }
}

export function runTimestamp(run: IQDetectionPublicRun): string {
  return run.completed_at || run.started_at
}
