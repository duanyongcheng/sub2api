import { describe, expect, it } from 'vitest'
import type { IQDetectionConfig, IQDetectionGroupStatus, IQDetectionRun, IQDetectionSample } from '../types'
import { latestFingerprintRunsByModel, summarizeFingerprintRun } from '../fingerprintSummary'
import {
  defaultGroupSettings,
  deriveGroupBenchmarkSettings,
  filterModelsForCatalog,
  legacyFieldsFromSettings,
  normalizeModelList,
  resolveBenchmarkEfforts
} from '../settings/groupBenchmarkSettings'

const baseConfig = (overrides: Partial<IQDetectionConfig> = {}): IQDetectionConfig => ({
  version: 1,
  enabled: true,
  interval_minutes: 720,
  group_ids: [],
  model: 'gpt-5.4',
  reasoning_effort: 'medium',
  tests_per_group: 1,
  auto_quarantine_enabled: false,
  quarantine_group_id: null,
  recovery_group_id: null,
  quarantine_duration_minutes: 180,
  quarantine_min_available: 10,
  last_scheduled_at: null,
  updated_at: '',
  updated_by: null,
  builtin_prompt: '',
  ...overrides
})

const sample = (overrides: Partial<IQDetectionSample> = {}): IQDetectionSample => ({
  run_index: 1,
  ok: true,
  graded: true,
  input_tokens: 0,
  output_tokens: 0,
  reasoning_tokens: 0,
  latency_ms: 0,
  tps: 0,
  response_model: '',
  answer_text: '',
  ...overrides
})

const run = (overrides: Partial<IQDetectionRun> = {}): IQDetectionRun => ({
  id: 1,
  group_id: 10,
  group_name: 'Pool',
  platform: 'openai',
  trigger_type: 'scheduled',
  benchmark_type: 'dubias_fingerprint',
  requested_model: 'gpt-5.4',
  reasoning_effort: 'low',
  tests_count: 0,
  graded_count: 0,
  correct_count: 0,
  verdict: 'normal',
  avg_input_tokens: 0,
  avg_output_tokens: 0,
  avg_reasoning_tokens: 0,
  avg_latency_ms: 0,
  avg_tps: 0,
  response_model: '',
  answer_preview: '',
  error_message: '',
  samples: [],
  started_at: '',
  completed_at: '',
  created_at: '',
  ...overrides
})

const evalOf = (matched: boolean, probability: number, matchProbability?: number, prediction = 'GPT-5') => ({
  decision: 'scored' as const,
  matched,
  probability,
  match_probability: matchProbability,
  prediction,
  match_mode: 'family' as const,
  confidence_threshold: 75,
  used_outputs: 3
})

describe('group benchmark settings helpers', () => {
  it('derives every benchmark from legacy per-group fields (C1 rules)', () => {
    const cfg = baseConfig({
      group_ids: [10, 20],
      interval_minutes: 60,
      tests_per_group: 3,
      group_benchmarks: { '10': ['candy_logic', 'dubias_fingerprint'] },
      benchmark_types: ['pelican_svg'],
      group_models: { '10': ' gpt-5.5 ' },
      group_intervals: { '10': 0 },
      group_fingerprint_modes: { '10': 'group_sample' }
    })
    const view = deriveGroupBenchmarkSettings(cfg)
    expect(view['10']).toEqual({
      candy_logic: { enabled: true, models: ['gpt-5.5'], interval_minutes: 0, tests_per_group: 3 },
      pelican_svg: { enabled: false, models: ['gpt-5.5'], interval_minutes: 0 },
      dubias_fingerprint: { enabled: true, models: ['gpt-5.5'], interval_minutes: 0, run_mode: 'group_sample' }
    })
    // Group 20 has no overrides: global benchmark types, global interval, default models.
    expect(view['20'].pelican_svg).toEqual({ enabled: true, models: [], interval_minutes: 60 })
    expect(view['20'].candy_logic.enabled).toBe(false)
    expect(view['20'].dubias_fingerprint.run_mode).toBe('account_patrol')
  })

  it('prefers stored settings, normalises them and fills missing benchmarks from legacy fields', () => {
    const cfg = baseConfig({
      group_ids: [10],
      group_benchmarks: { '10': ['candy_logic'] },
      group_benchmark_settings: {
        '10': {
          dubias_fingerprint: {
            enabled: true, models: [' a ', 'a', '', 'b'], interval_minutes: 15, run_mode: 'group_sample', tests_per_group: 4
          }
        },
        '99': { candy_logic: { enabled: true, models: [], interval_minutes: 5 } }
      }
    })
    const view = deriveGroupBenchmarkSettings(cfg)
    expect(Object.keys(view)).toEqual(['10'])
    expect(view['10'].dubias_fingerprint).toEqual({ enabled: true, models: ['a', 'b'], interval_minutes: 15, run_mode: 'group_sample' })
    expect(view['10'].candy_logic).toEqual({ enabled: true, models: [], interval_minutes: 720, tests_per_group: 1 })
  })

  it('syncs legacy fields back from settings and skips groups without enabled benchmarks', () => {
    const enrolled = defaultGroupSettings(2)
    enrolled.pelican_svg = { enabled: true, models: [], interval_minutes: 1440 }
    enrolled.dubias_fingerprint = { enabled: true, models: ['fp-a', 'fp-b'], interval_minutes: 30, run_mode: 'group_sample' }
    const manual = defaultGroupSettings()
    manual.candy_logic = { enabled: true, models: [], interval_minutes: 0, tests_per_group: 1 }
    const legacy = legacyFieldsFromSettings(
      { '10': enrolled, '11': manual, '12': defaultGroupSettings() },
      (id) => `default-${id}`
    )
    expect(legacy.group_benchmarks).toEqual({ '10': ['pelican_svg', 'dubias_fingerprint'], '11': ['candy_logic'] })
    expect(legacy.group_models).toEqual({ '10': 'fp-a', '11': 'default-11' })
    expect(legacy.group_intervals).toEqual({ '10': 30, '11': 0 })
    expect(legacy.group_fingerprint_modes).toEqual({ '10': 'group_sample', '11': 'account_patrol' })
    expect(legacy.benchmark_types).toEqual(['candy_logic', 'pelican_svg', 'dubias_fingerprint'])
  })

  it('filters batch models by catalogue, caps model lists and fills efforts', () => {
    expect(filterModelsForCatalog(['a', 'b'], ['b', 'c'])).toEqual(['b'])
    expect(filterModelsForCatalog(['a', 'b'], null)).toEqual(['a', 'b'])
    expect(normalizeModelList(Array.from({ length: 25 }, (_, i) => `m${i}`).concat('x'.repeat(129)))).toHaveLength(20)
    expect(resolveBenchmarkEfforts({ reasoning_effort: 'high', benchmark_efforts: { dubias_fingerprint: 'low' } })).toEqual({
      candy_logic: 'high', pelican_svg: 'high', dubias_fingerprint: 'low'
    })
  })
})

describe('fingerprint run summary', () => {
  it('uses every graded sample and match_probability for pass rate and confidence', () => {
    const summary = summarizeFingerprintRun(run({
      graded_count: 3,
      correct_count: 1,
      samples: [
        sample({ fingerprint_eval: evalOf(true, 0.6, 0.95, 'GPT-5') }),
        sample({ fingerprint_eval: evalOf(true, 0.8, undefined, 'GPT-5') }),
        sample({ fingerprint_eval: evalOf(false, 0.5, 0.2, 'Claude') }),
        sample({ graded: false, fingerprint_eval: evalOf(true, 1, 1) })
      ]
    }))
    expect(summary.graded).toBe(3)
    expect(summary.correct).toBe(2)
    expect(summary.passRate).toBeCloseTo(2 / 3)
    expect(summary.avgConfidence).toBeCloseTo((0.95 + 0.8 + 0.2) / 3)
    expect(summary.prediction).toBe('GPT-5')
  })

  it('falls back to run counters and lists latest runs per model', () => {
    expect(summarizeFingerprintRun(run({ graded_count: 4, correct_count: 3 }))).toMatchObject({
      graded: 4, correct: 3, passRate: 0.75, avgConfidence: null
    })
    expect(summarizeFingerprintRun(run()).passRate).toBeNull()

    const a = run({ id: 1, requested_model: 'b-model' })
    const b = run({ id: 2, requested_model: 'a-model' })
    const group: IQDetectionGroupStatus = {
      group_id: 10, group_name: 'Pool', platform: 'openai', group_status: 'active',
      schedulable_account_count: 1, in_flight: false, latest_run: a,
      latest_runs_by_benchmark: { dubias_fingerprint: a },
      latest_runs_by_benchmark_model: { dubias_fingerprint: { 'b-model': a, 'a-model': b } }
    }
    expect(latestFingerprintRunsByModel(group).map((item) => item.id)).toEqual([2, 1])
    expect(latestFingerprintRunsByModel({ ...group, latest_runs_by_benchmark_model: undefined }).map((item) => item.id)).toEqual([1])
    expect(latestFingerprintRunsByModel({
      ...group, latest_runs_by_benchmark_model: undefined, latest_runs_by_benchmark: undefined,
      latest_run: run({ benchmark_type: 'candy_logic' })
    })).toEqual([])
  })
})
