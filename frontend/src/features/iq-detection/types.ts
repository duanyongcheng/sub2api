export type IQDetectionVerdict = 'normal' | 'warning' | 'degraded' | 'error'
export type IQDetectionEffort = 'low' | 'medium' | 'high' | 'xhigh' | 'max'
export type IQDetectionIntervalMinutes = 5 | 15 | 30 | 60 | 360 | 720 | 1440
export type IQDetectionTriggerType = 'manual' | 'scheduled' | 'quarantine_recheck'
export type IQDetectionBenchmarkType = 'candy_logic' | 'pelican_svg' | 'dubias_fingerprint'
export type IQDetectionRunMode = 'group_sample' | 'account_patrol'
/** `0` means manual only (never scheduled). */
export type IQDetectionScheduleMinutes = IQDetectionIntervalMinutes | 0

/** Per-group, per-benchmark probe settings (C1 `group_benchmark_settings`). */
export interface IQGroupBenchmarkSetting {
  enabled: boolean
  /** 0..20 models; empty = platform / group default model. */
  models: string[]
  interval_minutes: IQDetectionScheduleMinutes
  /** candy_logic only, 1..5. */
  tests_per_group?: number
  /** dubias_fingerprint only. */
  run_mode?: IQDetectionRunMode
}

export type IQGroupBenchmarkSettings = Partial<Record<IQDetectionBenchmarkType, IQGroupBenchmarkSetting>>

export interface IQDetectionGroupAccount {
  id: number
  name: string
  type: string
  priority: number
}

export interface IQDetectionGroupModelsResponse {
  default_model: string
  models: string[]
}

export interface IQFingerprintSequence {
  autocorrelation: number
  small_step_share: number
  model_like: boolean
}

export interface IQFingerprintCandidate {
  model: string
  display_name: string
  family: string
  family_name: string
  score: number
  probability?: number
}

export interface IQFingerprintChallengeStat {
  index: number
  challenge_id: string
  expected_count: number
  parsed_numbers: number
  accepted: boolean
  min_number_anomaly: boolean
  latency_ms: number
  tps: number
  error_message?: string
}

export interface IQDetectionFingerprintEval {
  quarantined?: boolean
  decision: 'scored' | 'partial' | 'not_model' | 'unscorable'
  prediction?: string
  prediction_name?: string
  family_prediction?: string
  family_prediction_name?: string
  probability?: number
  /** family mode: summed probability of same-family candidates; exact mode: Top-1 probability. */
  match_probability?: number
  ranking_score?: number
  expected_model?: string
  match_mode: 'exact' | 'family'
  confidence_threshold: number
  matched: boolean
  used_outputs: number
  detector_built_at?: string
  detector_sha256?: string
  sequence?: IQFingerprintSequence
  candidates?: IQFingerprintCandidate[]
  challenges?: IQFingerprintChallengeStat[]
}

export interface IQDetectionPelicanEval {
  score: number
  has_complete_html: boolean
  has_svg: boolean
  has_view_box: boolean
  offline_compliant: boolean
  primitive_count: number
  path_count: number
  curve_command_count: number
  group_count: number
  unique_color_count: number
  has_animation: boolean
  animation_driver_count: number
  wheel_pair_detected: boolean
  semantic_parts_detected: string[]
  issues?: string[]
}

export interface IQDetectionQuarantineConfig {
  auto_quarantine_enabled: boolean
  quarantine_group_id: number | null
  recovery_group_id: number | null
  quarantine_duration_minutes: number
  quarantine_min_available: number
}

export interface IQDetectionConfig extends IQDetectionQuarantineConfig {
  version: number
  enabled: boolean
  interval_minutes: IQDetectionIntervalMinutes
  benchmark_type?: IQDetectionBenchmarkType
  benchmark_types?: IQDetectionBenchmarkType[]
  group_ids: number[]
  group_intervals?: Record<string, IQDetectionIntervalMinutes | 0>
  group_last_scheduled_at?: Record<string, string>
  group_fingerprint_modes?: Record<string, IQDetectionRunMode>
  group_user_visible?: Record<string, boolean>
  group_quarantine_groups?: Record<string, number>
  fingerprint_match_mode?: 'exact' | 'family'
  fingerprint_confidence_threshold?: number
  fingerprint_fail_streak?: number
  quarantine_keep_schedulable?: boolean
  quarantine_recheck_enabled?: boolean
  quarantine_recheck_interval_minutes?: number
  quarantine_recheck_required_passes?: number
  /** Per-group probe model overrides keyed by stringified group ID. */
  group_models?: Record<string, string>
  /** Per-group enabled benchmarks keyed by stringified group ID. */
  group_benchmarks?: Record<string, IQDetectionBenchmarkType[]>
  /** Per-group × per-benchmark settings keyed by stringified group ID (authoritative when present). */
  group_benchmark_settings?: Record<string, IQGroupBenchmarkSettings>
  /** Per-benchmark reasoning effort; missing entries fall back to `reasoning_effort`. */
  benchmark_efforts?: Partial<Record<IQDetectionBenchmarkType, IQDetectionEffort>>
  /** Minimum share (0..100) of matching accounts for a fingerprint run to be normal. Defaults to 80. */
  fingerprint_pass_ratio?: number
  model: string
  reasoning_effort: IQDetectionEffort
  tests_per_group: number
  /** When true, signed-in users can open the read-only results on /monitor. Defaults to false. */
  user_visible?: boolean
  last_scheduled_at: string | null
  updated_at: string
  updated_by: number | null
  builtin_prompt: string
  builtin_prompts?: Record<string, string>
}

/** On PUT, omitting a setting preserves it. An explicit null clears a group ID. */
export type IQDetectionConfigUpdate = Omit<IQDetectionConfig, keyof IQDetectionQuarantineConfig> &
  Partial<IQDetectionQuarantineConfig>

export type IQDetectionQuarantineStatus =
  | 'quarantined'
  | 'recovered'
  | 'skipped_low_capacity'
  | 'cancelled'

export type IQDetectionQuarantineReason = 'candy_failed' | 'overload_503' | 'manual_quarantine' | 'fingerprint_mismatch'

export interface IQDetectionQuarantineLog {
  id: number
  account_id: number
  account_name: string
  platform: string
  run_id: number | null
  benchmark_type: IQDetectionBenchmarkType | ''
  trigger_reason: IQDetectionQuarantineReason
  reason_detail: string
  keep_schedulable?: boolean
  requested_model?: string
  recheck_pass_count?: number
  recheck_required_passes?: number
  last_rechecked_at?: string | null
  original_group_ids: number[]
  original_group_names: string[]
  quarantine_group_id: number
  quarantine_group_name: string
  restored_group_ids: number[]
  restored_group_names: string[]
  status: IQDetectionQuarantineStatus
  quarantined_at: string | null
  recover_after: string | null
  recovered_at: string | null
  created_at: string | null
}

export interface IQDetectionQuarantineLogListParams {
  page?: number
  page_size?: number
  status?: IQDetectionQuarantineStatus | ''
  trigger_reason?: IQDetectionQuarantineReason | ''
}

export interface IQDetectionSample {
  run_index: number
  account_id?: number
  account_name?: string
  account_type?: string
  protocol?: string
  ok: boolean
  graded: boolean
  score?: number
  input_tokens: number
  output_tokens: number
  reasoning_tokens: number
  latency_ms: number
  tps: number
  response_model: string
  answer_text: string
  artifact_html?: string
  verdict?: IQDetectionVerdict
  fingerprint_eval?: IQDetectionFingerprintEval
  pelican_eval?: IQDetectionPelicanEval
  error_message?: string
}

export interface IQDetectionRun {
  id: number
  group_id: number
  group_name: string
  platform: string
  run_mode?: IQDetectionRunMode
  trigger_type: IQDetectionTriggerType
  benchmark_type?: IQDetectionBenchmarkType
  requested_model: string
  reasoning_effort: string
  tests_count: number
  graded_count: number
  correct_count: number
  avg_score?: number
  verdict: IQDetectionVerdict
  avg_input_tokens: number
  avg_output_tokens: number
  avg_reasoning_tokens: number
  avg_latency_ms: number
  avg_tps: number
  response_model: string
  answer_preview: string
  error_message: string
  samples: IQDetectionSample[]
  started_at: string
  completed_at: string
  created_at: string
}

export interface IQDetectionGroupStatus {
  group_id: number
  group_name: string
  group_kind?: 'user' | 'pool'
  platform: string
  configured_model?: string
  configured_benchmarks?: IQDetectionBenchmarkType[]
  group_status: 'active' | 'inactive' | 'missing' | string
  schedulable_account_count: number
  in_flight: boolean
  in_flight_benchmarks?: IQDetectionBenchmarkType[]
  latest_run: IQDetectionRun | null
  latest_runs_by_benchmark?: Partial<Record<IQDetectionBenchmarkType, IQDetectionRun>>
  /** Latest run per benchmark and requested model. */
  latest_runs_by_benchmark_model?: Partial<Record<IQDetectionBenchmarkType, Record<string, IQDetectionRun>>>
}

export interface IQDetectionOverviewSummary {
  configured_count: number
  tested_count: number
  normal_count: number
  warning_count: number
  degraded_count: number
  error_count: number
  untested_count: number
  quarantined_count: number
}

export interface IQDetectionOverview {
  config: IQDetectionConfig
  summary: IQDetectionOverviewSummary
  groups: IQDetectionGroupStatus[]
}

export interface IQDetectionRunListParams {
  page?: number
  page_size?: number
  group_id?: number
  verdict?: IQDetectionVerdict | ''
  benchmark_type?: IQDetectionBenchmarkType | ''
  /** Exact match on `requested_model`. */
  model?: string
}

export interface IQDetectionRunNowInput {
  group_ids?: number[]
  run_mode?: IQDetectionRunMode
  account_ids?: number[]
  benchmark_type?: IQDetectionBenchmarkType
  benchmark_types?: IQDetectionBenchmarkType[]
  model?: string
  models?: string[]
  reasoning_effort?: IQDetectionEffort
  tests_per_group?: number
}

export interface IQDetectionRunBatchResult {
  requested_groups: number
  executed_groups: number
  async?: boolean
  skipped_in_flight_groups: number[]
  runs: IQDetectionRun[]
}
