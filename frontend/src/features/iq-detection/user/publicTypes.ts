import type { IQDetectionBenchmarkType, IQDetectionVerdict } from '../types'

/**
 * Read-only, end-user facing IQ detection contract (`/api/v1/iq-detection/*`).
 * The backend builds these from an explicit allow-list: no account identity,
 * error text, token counts, raw answers or response model ever reach users.
 */

export interface IQDetectionVisibility {
  enabled: boolean
}

export interface IQDetectionPublicArtifact {
  html: string
  score: number
  offline_compliant: boolean
}

export interface IQDetectionPublicRun {
  id: number
  group_id: number
  group_name: string
  benchmark_type: IQDetectionBenchmarkType | string
  fingerprint_decision?: string
  fingerprint_matched?: boolean
  fingerprint_prediction?: string
  fingerprint_family?: string
  /** Average match confidence (0..1) over graded samples. */
  fingerprint_probability?: number
  /** Share (0..1) of graded samples whose fingerprint matched. */
  fingerprint_pass_rate?: number
  requested_model: string
  reasoning_effort: string
  tests_count: number
  graded_count: number
  correct_count: number
  avg_score?: number | null
  verdict: IQDetectionVerdict
  avg_latency_ms: number
  avg_tps: number
  started_at: string
  completed_at: string
  /** Only populated for `pelican_svg`; always an array. */
  artifacts: IQDetectionPublicArtifact[]
}

export interface IQDetectionPublicGroup {
  group_id: number
  group_name: string
  platform: string
  interval_minutes?: number
  fingerprint_mode?: 'group_sample' | 'account_patrol'
  /** Public probe model configured for this group. */
  configured_model?: string
  /** Benchmarks enabled for this group. */
  benchmark_types?: string[]
  /** Worst verdict across enabled benchmarks; null until the group has a run. */
  health: IQDetectionVerdict | null
  latest_runs_by_benchmark: Partial<Record<string, IQDetectionPublicRun>>
  /** Latest run per benchmark and requested model. */
  latest_runs_by_benchmark_model?: Partial<Record<string, Record<string, IQDetectionPublicRun>>>
  /** Resolved probe models for each enabled benchmark. */
  benchmark_models?: Partial<Record<string, string[]>>
  /** Schedule cadence (minutes) for each enabled benchmark. */
  benchmark_intervals?: Partial<Record<string, number>>
}

export interface PublicFingerprintModelRuns {
  model: string
  /** Newest first, at most 18. */
  runs: IQDetectionPublicRun[]
  historyFailed?: boolean
}

export interface PublicGroupVerificationData {
  group: IQDetectionPublicGroup
  benchmarks: IQDetectionBenchmarkType[]
  /** Fingerprint runs across all models, newest first. */
  runs: IQDetectionPublicRun[]
  /** Fingerprint runs per probe model; absent on legacy payloads. */
  models?: PublicFingerprintModelRuns[]
  historyFailed?: boolean
}

export type VerificationMap = Record<number, PublicGroupVerificationData>

export interface IQDetectionPublicOverview {
  benchmark_types: string[]
  interval_minutes: number
  model: string
  reasoning_effort: string
  last_scheduled_at: string | null
  groups: IQDetectionPublicGroup[]
}

export interface IQDetectionPublicRunListParams {
  group_id?: number
  benchmark_type?: IQDetectionBenchmarkType
  /** Exact match on `requested_model`. */
  model?: string
  page?: number
  page_size?: number
}
