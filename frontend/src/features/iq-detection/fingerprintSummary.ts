import type { IQDetectionGroupStatus, IQDetectionRun } from './types'
import { normalizeBenchmarkType } from './verdictMeta'

export interface FingerprintRunSummary {
  model: string
  /** Graded samples counted in the pass rate. */
  graded: number
  /** Graded samples whose fingerprint matched the requested model. */
  correct: number
  /** 0..1, null when nothing was graded. */
  passRate: number | null
  /** Average match confidence (0..1) over graded samples, null when unknown. */
  avgConfidence: number | null
  /** Most frequent prediction among graded samples. */
  prediction: string
}

/**
 * Summarise a fingerprint run over ALL graded samples (not only the first one):
 * pass rate = matched / graded, confidence = mean of `match_probability ?? probability`.
 * Falls back to the run-level counters when sample details are unavailable.
 */
export function summarizeFingerprintRun(run: IQDetectionRun): FingerprintRunSummary {
  const samples = (run.samples ?? []).filter((sample) => sample.graded && sample.fingerprint_eval)
  let graded = samples.length
  let correct = samples.filter((sample) => sample.fingerprint_eval?.matched === true).length
  if (graded === 0 && run.graded_count > 0) {
    graded = run.graded_count
    correct = run.correct_count
  }
  const confidences: number[] = []
  const predictions = new Map<string, number>()
  for (const sample of samples) {
    const evalResult = sample.fingerprint_eval
    if (!evalResult) continue
    const value = evalResult.match_probability ?? evalResult.probability
    if (typeof value === 'number' && Number.isFinite(value)) confidences.push(value)
    const label = evalResult.prediction_name || evalResult.prediction
    if (label) predictions.set(label, (predictions.get(label) ?? 0) + 1)
  }
  let prediction = ''
  let best = 0
  for (const [label, count] of predictions) {
    if (count > best) {
      best = count
      prediction = label
    }
  }
  return {
    model: run.requested_model,
    graded,
    correct,
    passRate: graded > 0 ? correct / graded : null,
    avgConfidence: confidences.length
      ? confidences.reduce((sum, value) => sum + value, 0) / confidences.length
      : null,
    prediction
  }
}

/**
 * Latest fingerprint run per requested model for an overview group, sorted by model.
 * Falls back to the single latest fingerprint run on older servers.
 */
export function latestFingerprintRunsByModel(group: IQDetectionGroupStatus): IQDetectionRun[] {
  const perModel = group.latest_runs_by_benchmark_model?.dubias_fingerprint
  if (perModel) {
    const runs = Object.entries(perModel)
      .filter(([, run]) => !!run)
      .sort(([a], [b]) => a.localeCompare(b))
      .map(([, run]) => run)
    if (runs.length > 0) return runs
  }
  const mapped = group.latest_runs_by_benchmark?.dubias_fingerprint
  if (mapped) return [mapped]
  if (group.latest_run && normalizeBenchmarkType(group.latest_run.benchmark_type) === 'dubias_fingerprint') {
    return [group.latest_run]
  }
  return []
}
