import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import Pagination from '@/components/common/Pagination.vue'
import en from '@/i18n/locales/en'
import zh from '@/i18n/locales/zh'
import { routes } from '@/router'
import type {
  IQDetectionConfig,
  IQDetectionOverview,
  IQDetectionQuarantineLog,
  IQDetectionRun
} from '../types'
import IQDetectionView from '../IQDetectionView.vue'
import IQDetectionSettingsPanel from '../IQDetectionSettingsPanel.vue'
import {
  buildSandboxedPelicanSrcdoc,
  getPelicanSandboxUrl,
  PELICAN_SANDBOX_CSP,
  PELICAN_SANDBOX_READY_EVENT,
  PELICAN_SANDBOX_RENDER_EVENT
} from '../sandboxHtml'

const here = dirname(fileURLToPath(import.meta.url))
const read = (path: string) => readFileSync(resolve(here, path), 'utf8')

const apiMocks = vi.hoisted(() => ({
  getIQDetectionConfig: vi.fn(),
  updateIQDetectionConfig: vi.fn(),
  getIQDetectionOverview: vi.fn(),
  listIQDetectionRuns: vi.fn(),
  listIQDetectionQuarantineLogs: vi.fn(),
  listIQDetectionGroupAccounts: vi.fn(),
  listIQDetectionGroupModels: vi.fn(),
  recheckIQDetectionQuarantineLog: vi.fn(),
  recoverIQDetectionQuarantineLog: vi.fn(),
  runIQDetectionNow: vi.fn(),
  fetchAllIQDetectionGroups: vi.fn(),
  fetchAllOpenAIGroups: vi.fn()
}))

const storeMocks = vi.hoisted(() => ({
  showSuccess: vi.fn(),
  showError: vi.fn(),
  showWarning: vi.fn(),
  showInfo: vi.fn()
}))

const routerMocks = vi.hoisted(() => ({
  query: {} as Record<string, string>,
  replace: vi.fn(() => Promise.resolve())
}))

vi.mock('../api', () => apiMocks)

vi.mock('@/stores/app', () => ({
  useAppStore: () => storeMocks
}))

vi.mock('vue-router', async () => {
  const actual = await vi.importActual<typeof import('vue-router')>('vue-router')
  return {
    ...actual,
    useRoute: () => ({ query: routerMocks.query }),
    useRouter: () => ({ replace: routerMocks.replace })
  }
})

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  const lookup = (obj: Record<string, unknown>, path: string): string => {
    const val = path.split('.').reduce<unknown>((acc, seg) => {
      if (acc && typeof acc === 'object' && seg in (acc as Record<string, unknown>)) {
        return (acc as Record<string, unknown>)[seg]
      }
      return undefined
    }, obj)
    return typeof val === 'string' ? val : path
  }
  return {
    ...actual,
    useI18n: () => ({
      locale: { value: 'zh' },
      t: (key: string, params?: Record<string, unknown>) => {
        const tpl = lookup(zh as unknown as Record<string, unknown>, key)
        return tpl.replace(/\{(\w+)\}/g, (_, token) => String(params?.[token] ?? `{${token}}`))
      }
    })
  }
})

const sampleConfig = (): IQDetectionConfig => ({
  version: 2,
  enabled: false,
  interval_minutes: 720,
  group_ids: [10],
  model: 'gpt-5.4',
  reasoning_effort: 'medium',
  tests_per_group: 1,
  auto_quarantine_enabled: false,
  quarantine_group_id: null,
  recovery_group_id: null,
  quarantine_duration_minutes: 180,
  quarantine_min_available: 10,
  last_scheduled_at: null,
  updated_at: '2026-11-15T08:00:00Z',
  updated_by: 1,
  builtin_prompt: '黑袋摸糖题原文'
})

const sampleRun = (): IQDetectionRun => ({
  id: 901,
  group_id: 10,
  group_name: 'Codex Pro Pool',
  platform: 'openai',
  trigger_type: 'manual',
  requested_model: 'gpt-5.4',
  reasoning_effort: 'medium',
  tests_count: 1,
  graded_count: 1,
  correct_count: 1,
  verdict: 'normal',
  avg_input_tokens: 185,
  avg_output_tokens: 550,
  avg_reasoning_tokens: 516,
  avg_latency_ms: 4200,
  avg_tps: 131.0,
  response_model: 'gpt-5.4-2026',
  answer_preview: '最少需要取出 21 个糖果。',
  error_message: '',
  samples: [
    {
      run_index: 1,
      account_id: 77,
      account_name: 'codex-team-01',
      account_type: 'oauth',
      protocol: 'codex_oauth_responses',
      ok: true,
      graded: true,
      input_tokens: 185,
      output_tokens: 550,
      reasoning_tokens: 516,
      latency_ms: 4200,
      tps: 131.0,
      response_model: 'gpt-5.4-2026',
      answer_text: '最少需要取出 21 个糖果。'
    }
  ],
  started_at: '2026-11-15T08:10:00Z',
  completed_at: '2026-11-15T08:10:04Z',
  created_at: '2026-11-15T08:10:04Z'
})

const sampleOverview = (): IQDetectionOverview => ({
  config: sampleConfig(),
  summary: {
    configured_count: 1,
    tested_count: 1,
    normal_count: 1,
    warning_count: 0,
    degraded_count: 0,
    error_count: 0,
    untested_count: 0,
    quarantined_count: 0
  },
  groups: [
    {
      group_id: 10,
      group_name: 'Codex Pro Pool',
      platform: 'openai',
      group_status: 'active',
      schedulable_account_count: 4,
      in_flight: false,
      latest_run: sampleRun()
    }
  ]
})

const quarantineLog = (overrides: Partial<IQDetectionQuarantineLog> = {}): IQDetectionQuarantineLog => ({
  id: 42,
  account_id: 77,
  account_name: 'codex-team-01',
  platform: 'openai',
  run_id: 901,
  benchmark_type: 'candy_logic',
  trigger_reason: 'candy_failed',
  reason_detail: 'Answer <b>20</b>',
  original_group_ids: [10, 11],
  original_group_names: ['Codex Pro Pool', ''],
  quarantine_group_id: 20,
  quarantine_group_name: 'Review Pool',
  restored_group_ids: [],
  restored_group_names: [],
  status: 'quarantined',
  quarantined_at: '2026-12-16T01:30:00Z',
  recover_after: '2026-12-16T04:30:00Z',
  recovered_at: null,
  created_at: '2026-12-16T01:30:00Z',
  ...overrides
})

const logPage = (items: IQDetectionQuarantineLog[], total = items.length, page = 1) => ({
  items, total, page, page_size: 20, pages: Math.ceil(total / 20)
})

async function openOptions(trigger: HTMLElement) {
  trigger.click()
  await flushPromises()
  const menu = document.activeElement?.closest('[role="listbox"]')
  if (!menu) throw new Error('Expected focus in the active dropdown')
  return Array.from(menu.querySelectorAll<HTMLElement>('[role="option"]'))
}

async function selectOption(trigger: HTMLElement, value: string) {
  const options = await openOptions(trigger)
  const option = options.find((item) => item.dataset.optionValue === value)
  if (!option) throw new Error(`Missing option: ${value}`)
  option.click()
  await flushPromises()
}

const AppLayoutStub = { template: '<div data-testid="app-layout"><slot /></div>' }
const BaseDialogStub = {
  props: ['show', 'title', 'width'],
  emits: ['close'],
  template: '<div v-if="show" data-testid="detail-dialog"><h3>{{ title }}</h3><slot /><slot name="footer" /></div>'
}

enableAutoUnmount(afterEach)

beforeEach(() => {
  document.body.innerHTML = ''
})

describe('IQ Detection admin-only integration surface', () => {
  it('registers /admin/iq-detection with requiresAuth and requiresAdmin', () => {
    const matched = routes.find((r) => r.path === '/admin/iq-detection')
    expect(matched).toBeDefined()
    expect(matched?.meta).toMatchObject({
      requiresAuth: true,
      requiresAdmin: true
    })
  })

  it('mounts /admin/iq-detection only in adminNavGroups and never in userNavGroups', () => {
    const sidebar = read('../../../components/layout/AppSidebar.vue')
    const userStart = sidebar.indexOf('const userNavGroups = computed')
    const adminStart = sidebar.indexOf('const adminNavGroups = computed')
    expect(userStart).toBeGreaterThan(-1)
    expect(adminStart).toBeGreaterThan(userStart)

    const userSection = sidebar.slice(userStart, adminStart)
    const adminSection = sidebar.slice(adminStart)

    expect(userSection).not.toContain('/admin/iq-detection')
    expect(userSection).not.toContain('nav.iqDetection')
    expect(adminSection).toContain("path: '/admin/iq-detection'")
    expect(adminSection).toContain("t('nav.iqDetection')")
  })

  it('maintains symmetric zh/en i18n keys for iqDetection and nav.iqDetection', () => {
    expect(zh.nav.iqDetection).toBe('智商检测')
    expect(en.nav.iqDetection).toBe('IQ Detection')
    expect(Object.keys(zh.iqDetection)).toEqual(Object.keys(en.iqDetection))
  })
})

describe('IQDetectionView', () => {
  beforeEach(() => {
    Object.values(apiMocks).forEach((fn) => fn.mockReset())
    Object.values(storeMocks).forEach((fn) => fn.mockReset())
    routerMocks.query = {}
    routerMocks.replace.mockClear()

    apiMocks.getIQDetectionOverview.mockResolvedValue(sampleOverview())
    apiMocks.listIQDetectionQuarantineLogs.mockResolvedValue(logPage([quarantineLog()]))
    apiMocks.listIQDetectionRuns.mockResolvedValue({
      items: [sampleRun()],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1
    })
    apiMocks.runIQDetectionNow.mockResolvedValue({
      requested_groups: 1,
      executed_groups: 1,
      skipped_in_flight_groups: [],
      runs: [sampleRun()]
    })
    apiMocks.listIQDetectionGroupModels.mockResolvedValue({
      default_model: 'gpt-5.4',
      models: ['gpt-5.4', 'gpt-5.5', 'gpt-5.6-sol']
    })
  })

  function mountView() {
    return mount(IQDetectionView, {
      attachTo: document.body,
      global: {
        stubs: {
          RouterLink: RouterLinkStub,
          AppLayout: AppLayoutStub,
          BaseDialog: BaseDialogStub
        }
      }
    })
  }

  it('opens the group deep link, submits a selected patrol, then a quick sample without account filters', async () => {
    routerMocks.query = { fingerprint_group: '10' }
    apiMocks.fetchAllIQDetectionGroups.mockResolvedValue([{ id: 15, name: 'Other' }, { id: 10, name: 'Pool' }])
    apiMocks.listIQDetectionGroupAccounts.mockResolvedValue([{ id: 7, name: 'Alpha' }, { id: 8, name: 'Beta' }])
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.get<HTMLSelectElement>('[data-testid="iq-manual-group"]').element.value).toBe('10')
    await wrapper.get('[data-testid="iq-mode-account_patrol"]').trigger('click')
    await flushPromises()
    expect(apiMocks.listIQDetectionGroupAccounts).toHaveBeenCalledWith(10, expect.any(AbortSignal))
    await wrapper.get('[data-testid="iq-account-8"]').setValue(false)
    await wrapper.get('[data-testid="iq-manual-submit"]').trigger('click')
    await flushPromises()
    expect(apiMocks.runIQDetectionNow).toHaveBeenCalledWith({ group_ids: [10], benchmark_type: 'dubias_fingerprint', run_mode: 'account_patrol', account_ids: [7] })
    expect(routerMocks.replace).toHaveBeenCalledWith({ query: {} })
    await wrapper.get('[data-testid="iq-manual-open"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="iq-manual-submit"]').trigger('click')
    await flushPromises()
    expect(apiMocks.runIQDetectionNow).toHaveBeenLastCalledWith({ group_ids: [15], benchmark_type: 'dubias_fingerprint', run_mode: 'group_sample' })
  })

  it('polls filtered history every three seconds for a group outside the configured overview', async () => {
    vi.useFakeTimers()
    try {
      routerMocks.query = { fingerprint_group: '15' }
      apiMocks.fetchAllIQDetectionGroups.mockResolvedValue([{ id: 15, name: 'Other' }])
      apiMocks.runIQDetectionNow.mockResolvedValue({ executed_groups: 1, async: true })
      const run = { ...sampleRun(), group_id: 15, benchmark_type: 'dubias_fingerprint' }
      apiMocks.listIQDetectionRuns.mockResolvedValue({ items: [run], total: 1 })
      const wrapper = mountView()
      await flushPromises()
      await wrapper.get('[data-testid="iq-manual-submit"]').trigger('click')
      await flushPromises()
      apiMocks.listIQDetectionRuns.mockResolvedValue({ items: [{ ...run, id: run.id + 1 }], total: 1 })
      await vi.advanceTimersByTimeAsync(3000)
      expect(apiMocks.listIQDetectionRuns).toHaveBeenCalledWith(expect.objectContaining({ group_id: 15, benchmark_type: 'dubias_fingerprint' }), expect.any(AbortSignal))
      expect(storeMocks.showSuccess).toHaveBeenCalledWith(zh.iqDetection.messages.backgroundRunCompleted)
      const calls = apiMocks.listIQDetectionRuns.mock.calls.length
      await vi.advanceTimersByTimeAsync(3000)
      expect(apiMocks.listIQDetectionRuns).toHaveBeenCalledTimes(calls)
    } finally {
      vi.useRealTimers()
    }
  })

  it('waits for every selected model in outside-overview manual history polling', async () => {
    vi.useFakeTimers()
    try {
      routerMocks.query = { fingerprint_group: '15' }
      const baseRun = { ...sampleRun(), group_id: 15, id: 10, benchmark_type: 'dubias_fingerprint' as const }
      const firstNewRun = { ...baseRun, id: 11 }
      const secondNewRun = { ...baseRun, id: 12 }
      let submitted = false
      let scopedHistoryCalls = 0
      apiMocks.fetchAllIQDetectionGroups.mockResolvedValue([{ id: 15, name: 'Other', platform: 'openai' }])
      apiMocks.listIQDetectionRuns.mockImplementation(async (params: { group_id?: number }) => {
        if (!submitted || params.group_id !== 15) return { items: [baseRun], total: 1 }
        scopedHistoryCalls += 1
        return scopedHistoryCalls === 1
          ? { items: [firstNewRun, baseRun], total: 2 }
          : { items: [secondNewRun, firstNewRun, baseRun], total: 3 }
      })
      apiMocks.runIQDetectionNow.mockImplementation(async () => {
        submitted = true
        return { requested_groups: 1, executed_groups: 1, async: true, skipped_in_flight_groups: [], runs: [] }
      })

      const wrapper = mountView()
      await flushPromises()
      await wrapper.find('[data-testid="iq-model-option"][data-model="gpt-5.4"]').setValue(true)
      await wrapper.find('[data-testid="iq-model-option"][data-model="gpt-5.5"]').setValue(true)
      await wrapper.get('[data-testid="iq-manual-submit"]').trigger('click')
      await flushPromises()

      await vi.advanceTimersByTimeAsync(3000)
      await flushPromises()
      expect(storeMocks.showSuccess).not.toHaveBeenCalledWith(zh.iqDetection.messages.backgroundRunCompleted)

      await vi.advanceTimersByTimeAsync(3000)
      await flushPromises()
      expect(apiMocks.listIQDetectionRuns).toHaveBeenCalledWith(
        expect.objectContaining({ group_id: 15, benchmark_type: 'dubias_fingerprint', page_size: 20 }),
        expect.any(AbortSignal)
      )
      const completionCalls = storeMocks.showSuccess.mock.calls.filter(([message]) =>
        message === zh.iqDetection.messages.backgroundRunCompleted
      )
      expect(completionCalls).toHaveLength(1)
    } finally {
      vi.useRealTimers()
    }
  })

  it('loads the group model catalog, supports multi-select and custom models, and resets to inherit on group change', async () => {
    routerMocks.query = { fingerprint_group: '10' }
    apiMocks.fetchAllIQDetectionGroups.mockResolvedValue([
      { id: 10, name: 'Pool', platform: 'openai' },
      { id: 15, name: 'Other', platform: 'deepseek' }
    ])
    apiMocks.listIQDetectionGroupModels
      .mockResolvedValueOnce({ default_model: 'gpt-5.4', models: ['gpt-5.4', 'gpt-5.5'] })
      .mockResolvedValueOnce({ default_model: 'deepseek-v4-pro', models: [] })

    const wrapper = mountView()
    await flushPromises()
    expect(apiMocks.listIQDetectionGroupModels).toHaveBeenCalledWith(10, expect.any(AbortSignal))
    expect(wrapper.get('[data-testid="iq-model-inherit"]').text()).toContain('gpt-5.4')

    await wrapper.find('[data-testid="iq-model-option"][data-model="gpt-5.4"]').setValue(true)
    await wrapper.find('[data-testid="iq-model-option"][data-model="gpt-5.5"]').setValue(true)
    await wrapper.get('[data-testid="iq-model-custom"]').setValue('custom-model')
    await wrapper.get('[data-testid="iq-model-add-custom"]').trigger('click')
    expect(wrapper.get('[data-testid="iq-model-selected-count"]').text()).toContain('3')

    const groupSelect = wrapper.get<HTMLSelectElement>('[data-testid="iq-manual-group"]')
    await groupSelect.setValue('15')
    await flushPromises()
    expect(wrapper.get('[data-testid="iq-model-inherit"]').text()).toContain('deepseek-v4-pro')
    expect(wrapper.find('[data-testid="iq-model-selected-count"]').exists()).toBe(false)

    wrapper.unmount()
  })

  it('sends the selected model list without falling back to the text model field', async () => {
    routerMocks.query = { fingerprint_group: '10' }
    apiMocks.fetchAllIQDetectionGroups.mockResolvedValue([{ id: 10, name: 'Pool', platform: 'openai' }])
    apiMocks.listIQDetectionGroupModels.mockResolvedValue({
      default_model: 'gpt-5.4',
      models: ['gpt-5.4', 'gpt-5.5']
    })

    const wrapper = mountView()
    await flushPromises()
    await wrapper.find('[data-testid="iq-model-option"][data-model="gpt-5.4"]').setValue(true)
    await wrapper.find('[data-testid="iq-model-option"][data-model="gpt-5.5"]').setValue(true)
    await wrapper.get('[data-testid="iq-manual-submit"]').trigger('click')
    await flushPromises()

    expect(apiMocks.runIQDetectionNow).toHaveBeenCalledWith({
      group_ids: [10],
      benchmark_type: 'dubias_fingerprint',
      run_mode: 'group_sample',
      models: ['gpt-5.4', 'gpt-5.5']
    })
  })

  it('shows the latest prediction, calibrated probability, mode and challenge diagnostics', async () => {
    const overview = sampleOverview()
    const run = sampleRun()
    run.benchmark_type = 'dubias_fingerprint'
    run.run_mode = 'account_patrol'
    run.samples[0].fingerprint_eval = {
      decision: 'scored', probability: 0.937, prediction: 'GPT-5', matched: true,
      confidence_threshold: 75, match_mode: 'family', used_outputs: 3,
      sequence: { autocorrelation: 0.11, small_step_share: 0.05, model_like: true },
      candidates: [{ model: 'gpt', display_name: 'GPT', family: 'gpt', family_name: 'GPT', score: 0.9 }],
      challenges: [0, 1, 2].map(index => ({ index, challenge_id: 'test-' + index, expected_count: 300,
        parsed_numbers: 300, latency_ms: 100, tps: 30, accepted: true, min_number_anomaly: index === 1 }))
    }
    overview.groups[0].configured_benchmarks = ['dubias_fingerprint']
    overview.groups[0].latest_run = run
    overview.config.enabled = true
    overview.config.group_intervals = { 10: 5 }
    apiMocks.getIQDetectionOverview.mockResolvedValue(overview)
    apiMocks.listIQDetectionRuns.mockResolvedValue({ items: [run], total: 1 })
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.text()).toContain('每 5 分钟')
    expect(wrapper.text()).toContain('账号排查')
    const detail = wrapper.get('[data-testid="iq-group-fingerprint-detail-10"]')
    expect(detail.text()).toContain('93.7%')
    await detail.trigger('click')
    const body = wrapper.get('[data-testid="iq-fingerprint-detail"]').text()
    expect(body).toContain('lag-1')
    expect(body).toContain('Top 4')
    expect(body).toContain('test-2')
    expect(body).toContain('≥ 200')
  })

  it('lists one fingerprint line per model with pass rate and confidence over all graded samples', async () => {
    const fpRun = (id: number, model: string, matched: boolean[], probs: number[]): IQDetectionRun => ({
      ...sampleRun(),
      id,
      benchmark_type: 'dubias_fingerprint',
      run_mode: 'account_patrol',
      requested_model: model,
      tests_count: matched.length,
      graded_count: matched.length,
      correct_count: matched.filter(Boolean).length,
      verdict: matched.every(Boolean) ? 'normal' : 'warning',
      samples: matched.map((ok, index) => ({
        ...sampleRun().samples[0],
        run_index: index + 1,
        graded: true,
        fingerprint_eval: {
          decision: 'scored', matched: ok, match_probability: probs[index], probability: probs[index] - 0.1,
          prediction: 'GPT-5', confidence_threshold: 75, match_mode: 'family', used_outputs: 3
        }
      }))
    })
    const runA = fpRun(931, 'gpt-5.4', [true, true, false, true], [0.9, 0.8, 0.7, 1.0])
    const runB = fpRun(932, 'gpt-5.5', [true], [0.6])
    const overview = sampleOverview()
    overview.groups[0].configured_benchmarks = ['dubias_fingerprint']
    overview.groups[0].latest_run = runA
    overview.groups[0].latest_runs_by_benchmark = { dubias_fingerprint: runA }
    overview.groups[0].latest_runs_by_benchmark_model = { dubias_fingerprint: { 'gpt-5.5': runB, 'gpt-5.4': runA } }
    apiMocks.getIQDetectionOverview.mockResolvedValue(overview)
    apiMocks.listIQDetectionRuns.mockResolvedValue({ items: [runA], total: 1, page: 1, page_size: 20, pages: 1 })
    const wrapper = mountView()
    await flushPromises()

    const lines = wrapper.findAll('[data-testid="iq-group-fingerprint-detail-10"]')
    expect(lines.length).toBeGreaterThanOrEqual(2)
    expect(lines[0].text()).toBe('gpt-5.4 · 通过率 75% · 平均置信度 85% · 3/4')
    expect(lines[1].text()).toBe('gpt-5.5 · 通过率 100% · 平均置信度 60% · 1/1')
    expect(wrapper.get('[data-testid="iq-history-fingerprint-rates-931"]').text()).toBe('通过率 75% · 平均置信度 85% · 3/4')
    await lines[1].trigger('click')
    expect(wrapper.get('[data-testid="iq-fingerprint-run-summary"]').text()).toContain('通过率 100% · 平均置信度 60%')
  })

  it('rechecks an active degraded account, refreshes progress and restores it', async () => {
    routerMocks.query = { tab: 'quarantine' }
    const log = quarantineLog({ trigger_reason: 'fingerprint_mismatch', keep_schedulable: true, recheck_required_passes: 2 })
    const progress = { ...log, recheck_pass_count: 1 }
    const restored = quarantineLog({ status: 'recovered' })
    apiMocks.listIQDetectionQuarantineLogs.mockResolvedValueOnce(logPage([log]))
      .mockResolvedValueOnce(logPage([progress])).mockResolvedValue(logPage([restored]))
    apiMocks.recheckIQDetectionQuarantineLog.mockResolvedValue({ log: progress, recovered: false })
    apiMocks.recoverIQDetectionQuarantineLog.mockResolvedValue({ log: restored, recovered: true })
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.text()).toContain('指纹不匹配')
    expect(wrapper.text()).toContain('保持可调度')
    await wrapper.get('[data-testid="iq-recheck-42"]').trigger('click')
    await flushPromises()
    expect(apiMocks.recheckIQDetectionQuarantineLog).toHaveBeenCalledWith(42)
    expect(wrapper.text()).toContain('连续达标 1/2')
    await wrapper.get('[data-testid="iq-recover-42"]').trigger('click')
    await flushPromises()
    expect(apiMocks.recoverIQDetectionQuarantineLog).toHaveBeenCalledWith(42)
    expect(wrapper.find('[data-testid="iq-recover-42"]').exists()).toBe(false)
    expect(storeMocks.showSuccess).toHaveBeenCalledTimes(2)
  })

  it('loads overview and runs, displays reasoning telemetry without truncation warning, and triggers single/all group probes', async () => {
    const wrapper = mountView()
    await flushPromises()

    expect(apiMocks.getIQDetectionOverview).toHaveBeenCalledTimes(1)
    expect(apiMocks.listIQDetectionRuns).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('Codex Pro Pool')
    expect(wrapper.text()).toContain('516')
    expect(wrapper.text()).toContain('智商正常')
    expect(wrapper.text()).not.toContain('518n-2')

    // Trigger single group probe (defaults to 'configured' per-group benchmarks without override)
    await wrapper.get('[data-testid="iq-run-group-10"]').trigger('click')
    await flushPromises()
    expect(apiMocks.runIQDetectionNow).toHaveBeenCalledWith({
      group_ids: [10]
    })
    expect(storeMocks.showSuccess).toHaveBeenCalled()

    // Open detail modal and verify reasoning_tokens telemetry is shown without truncation badge
    await wrapper.get('[data-testid="iq-group-detail-10"]').trigger('click')
    await flushPromises()
    const detailText = wrapper.get('[data-testid="detail-dialog"]').text()
    expect(detailText).toContain('185 / 550 / 516')
    expect(detailText).toContain('答对 (21)')
    expect(detailText).not.toContain('518n-2')

    // Trigger run-all (defaults to 'configured' per-group benchmarks without override)
    await wrapper.get('[data-testid="iq-run-all-btn"]').trigger('click')
    await flushPromises()
    expect(apiMocks.runIQDetectionNow).toHaveBeenLastCalledWith({})
  })

  it('surfaces benchmark mismatch bar, shows empty Pelican gallery, and runs pelican_svg explicitly when configured', async () => {
    apiMocks.getIQDetectionOverview.mockResolvedValue({
      ...sampleOverview(),
      config: {
        ...sampleConfig(),
        enabled: true,
        interval_minutes: 30,
        benchmark_type: 'pelican_svg',
        group_benchmarks: { '10': ['pelican_svg'] }
      },
      groups: [
        {
          ...sampleOverview().groups[0],
          configured_benchmarks: ['pelican_svg'],
          latest_run: {
            ...sampleRun(),
            trigger_type: 'scheduled',
            benchmark_type: 'candy_logic'
          }
        }
      ]
    })
    apiMocks.listIQDetectionRuns.mockResolvedValue({
      items: [],
      total: 0,
      page: 1,
      page_size: 20,
      pages: 0
    })

    const wrapper = mountView()
    await flushPromises()

    // Defaults manual selector to per-group configured mode
    const benchSelect = wrapper.get('[data-testid="iq-run-benchmark-select"]')
    expect(benchSelect.attributes('data-value')).toBe('configured')
    expect(benchSelect.text()).toContain('按分组配置')

    // Surfaces mismatch triage bar & empty Pelican gallery stage
    expect(wrapper.find('[data-testid="iq-benchmark-mismatch-bar"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="iq-pelican-empty"]').exists()).toBe(true)

    // Clicking sync CTA targets the affected group with missing pelican_svg explicitly
    await wrapper.get('[data-testid="iq-sync-benchmark-run-btn"]').trigger('click')
    await flushPromises()
    expect(apiMocks.runIQDetectionNow).toHaveBeenCalledWith({
      group_ids: [10],
      benchmark_type: 'pelican_svg'
    })
  })

  it('shows empty state CTA and switches to settings when no groups are configured', async () => {
    apiMocks.getIQDetectionOverview.mockResolvedValue({
      config: { ...sampleConfig(), group_ids: [] },
      summary: {
        configured_count: 0,
        tested_count: 0,
        normal_count: 0,
        warning_count: 0,
        degraded_count: 0,
        error_count: 0,
        untested_count: 0,
        quarantined_count: 0
      },
      groups: []
    })
    apiMocks.listIQDetectionRuns.mockResolvedValue({
      items: [],
      total: 0,
      page: 1,
      page_size: 20,
      pages: 0
    })
    apiMocks.fetchAllIQDetectionGroups.mockResolvedValue([])
    apiMocks.getIQDetectionConfig.mockResolvedValue({ ...sampleConfig(), group_ids: [] })

    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.find('[data-testid="iq-empty-groups"]').exists()).toBe(true)
    await wrapper.get('[data-testid="iq-goto-settings-btn"]').trigger('click')
    await flushPromises()

    expect(routerMocks.replace).toHaveBeenCalledWith({ query: { tab: 'settings' } })
  })

  it('loads the quarantine tab on demand, reads the global badge and renders status-specific history safely', async () => {
    const overview = sampleOverview()
    overview.summary.quarantined_count = 7
    apiMocks.getIQDetectionOverview.mockResolvedValue(overview)
    apiMocks.listIQDetectionQuarantineLogs.mockResolvedValue(logPage([
      quarantineLog(),
      quarantineLog({
        id: 43, status: 'recovered', trigger_reason: 'manual_quarantine',
        original_group_ids: [], original_group_names: [], run_id: null, benchmark_type: '',
        restored_group_ids: [30], restored_group_names: ['Fallback Pool'],
        recover_after: null, recovered_at: '2026-12-16T04:30:12Z'
      }),
      quarantineLog({
        id: 44, status: 'skipped_low_capacity', trigger_reason: 'overload_503',
        reason_detail: '10 available', quarantined_at: null, recover_after: null
      }),
      quarantineLog({ id: 45, status: 'cancelled', reason_detail: 'Manually enabled' })
    ]))
    const wrapper = mountView()
    await flushPromises()
    expect(apiMocks.listIQDetectionQuarantineLogs).not.toHaveBeenCalled()
    expect(wrapper.get('[data-testid="iq-quarantine-count"]').text()).toBe('7')
    await wrapper.get('#iq-tab-overview').trigger('keydown', { key: 'ArrowRight' })
    await flushPromises()
    expect(document.activeElement?.id).toBe('iq-tab-quarantine')
    expect(routerMocks.replace).toHaveBeenCalledWith({ query: { tab: 'quarantine' } })
    expect(wrapper.get('#iq-tab-quarantine').attributes('aria-selected')).toBe('true')
    expect(apiMocks.listIQDetectionQuarantineLogs).toHaveBeenCalledTimes(1)
    const active = wrapper.get('[data-testid="iq-quarantine-log-42"]')
    expect(active.text()).toContain('codex-team-01')
    expect(active.text()).toContain('摸糖检测失败')
    expect(active.text()).toContain('Answer <b>20</b>')
    expect(active.find('b').exists()).toBe(false)
    expect(active.text()).toContain('Codex Pro Pool, #11')
    expect(active.text()).toContain('Review Pool')
    expect(active.text()).toContain('预计恢复')
    const recovered = wrapper.get('[data-testid="iq-quarantine-log-43"]').text()
    expect(recovered).toContain('已自动恢复')
    expect(recovered).toContain('人工移入降智组')
    expect(recovered).toContain('Fallback Pool')
    expect(recovered).toContain('实际恢复')
    const skipped = wrapper.get('[data-testid="iq-quarantine-log-44"]').text()
    expect(skipped).toContain('保底跳过')
    expect(skipped).toContain('上游过载 / 503')
    expect(skipped).toContain('跳过时间')
    expect(skipped).not.toContain('隔离时间')
    expect(wrapper.get('[data-testid="iq-quarantine-log-45"]').text()).toContain('人工介入')
    await wrapper.get('#iq-tab-quarantine').trigger('keydown', { key: 'Home' })
    expect(document.activeElement?.id).toBe('iq-tab-overview')
  })

  it('deep links to the log, filters both dimensions, resets pagination and ignores stale responses', async () => {
    routerMocks.query = { tab: 'quarantine' }
    const list = apiMocks.listIQDetectionQuarantineLogs
    let finishOld!: (data: ReturnType<typeof logPage>) => void
    list.mockResolvedValueOnce(logPage([quarantineLog()], 41))
      .mockImplementationOnce(() => new Promise((resolve) => { finishOld = resolve }))
      .mockResolvedValue(logPage([quarantineLog({ account_name: 'Filtered account' })], 41))
    const wrapper = mountView()
    await flushPromises()
    expect(apiMocks.listIQDetectionRuns).not.toHaveBeenCalled()
    wrapper.getComponent(Pagination).vm.$emit('update:page', 2)
    await flushPromises()
    expect(list.mock.calls[1][0].page).toBe(2)
    await selectOption(wrapper.get<HTMLButtonElement>('#iq-quarantine-status').element, 'quarantined')
    expect(list.mock.calls[1][1].aborted).toBe(true)
    finishOld(logPage([quarantineLog({ account_name: 'Stale account' })], 41, 2))
    await flushPromises()
    expect(wrapper.text()).toContain('Filtered account')
    expect(wrapper.text()).not.toContain('Stale account')
    await selectOption(wrapper.get<HTMLButtonElement>('#iq-quarantine-reason').element, 'candy_failed')
    expect(list).toHaveBeenLastCalledWith({
      page: 1, page_size: 20, status: 'quarantined', trigger_reason: 'candy_failed'
    }, expect.anything())
    wrapper.getComponent(Pagination).vm.$emit('update:pageSize', 50)
    await flushPromises()
    expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ page: 1, page_size: 50 }), expect.anything())
    list.mockResolvedValueOnce(logPage([]))
    await wrapper.get('[data-testid="iq-quarantine-reset"]').trigger('click')
    await flushPromises()
    expect(list).toHaveBeenLastCalledWith(expect.objectContaining({
      page: 1, status: undefined, trigger_reason: undefined
    }), expect.anything())
    expect(wrapper.text()).toContain('暂无匹配的降智隔离记录')
  })

  it('retries an initial log error and retains the current page if the next page fails', async () => {
    routerMocks.query = { tab: 'quarantine' }
    apiMocks.listIQDetectionQuarantineLogs
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce(logPage([quarantineLog()], 21))
      .mockRejectedValueOnce(new Error('offline'))
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('隔离记录加载失败')
    await wrapper.get('[data-testid="iq-quarantine-refresh"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    const next = wrapper.get<HTMLButtonElement>('#iq-panel-quarantine nav button:last-child')
    next.element.focus()
    await next.trigger('click')
    await flushPromises()
    expect(document.activeElement).toBe(next.element)
    expect(wrapper.getComponent(Pagination).props('page')).toBe(1)
    expect(wrapper.get('[role="alert"]').text()).toContain('上次加载')
    expect(wrapper.text()).toContain('codex-team-01')
  })

  it('refreshes the active log and badge on recovery and returns to the remaining page', async () => {
    vi.useFakeTimers()
    try {
      routerMocks.query = { tab: 'quarantine' }
      const initial = sampleOverview()
      initial.summary.quarantined_count = 1
      apiMocks.getIQDetectionOverview.mockResolvedValueOnce(initial)
      const list = apiMocks.listIQDetectionQuarantineLogs
      list.mockResolvedValueOnce(logPage([quarantineLog()], 21))
        .mockResolvedValueOnce(logPage([quarantineLog()], 21, 2))
        .mockResolvedValueOnce(logPage([], 20, 2))
        .mockResolvedValueOnce(logPage([quarantineLog({ status: 'recovered' })], 20))
      const wrapper = mountView()
      await flushPromises()
      wrapper.getComponent(Pagination).vm.$emit('update:page', 2)
      await flushPromises()
      expect(wrapper.get('[data-testid="iq-quarantine-count"]').text()).toBe('1')
      await vi.advanceTimersByTimeAsync(60_000)
      await flushPromises()
      expect(apiMocks.getIQDetectionOverview).toHaveBeenCalledTimes(2)
      expect(list.mock.calls.map(([params]) => params.page)).toEqual([1, 2, 2, 1])
      expect(wrapper.text()).toContain('已自动恢复')
      expect(wrapper.find('[data-testid="iq-quarantine-count"]').exists()).toBe(false)
      await wrapper.get('#iq-tab-overview').trigger('click')
      await vi.advanceTimersByTimeAsync(60_000)
      expect(list).toHaveBeenCalledTimes(4)
    } finally {
      vi.useRealTimers()
    }
  })

  it('preserves an unsaved quarantine draft across tabs, background polling and log refresh errors', async () => {
    vi.useFakeTimers()
    try {
      const overview = sampleOverview()
      overview.groups[0].in_flight = true
      apiMocks.getIQDetectionOverview.mockResolvedValue(overview)
      apiMocks.fetchAllIQDetectionGroups.mockResolvedValue([
        { id: 20, name: 'Review Pool', platform: 'openai', status: 'inactive' }
      ])
      const wrapper = mountView()
      await flushPromises()
      await wrapper.get('#iq-tab-overview').trigger('keydown', { key: 'End' })
      await flushPromises()
      await wrapper.get('#iq-quarantine-toggle').trigger('click')
      await wrapper.get('#iq-quarantine-min-available').setValue('0')
      await vi.advanceTimersByTimeAsync(3000)
      await flushPromises()
      expect(wrapper.get<HTMLInputElement>('#iq-quarantine-min-available').element.value).toBe('0')
      await wrapper.get('#iq-tab-quarantine').trigger('click')
      await flushPromises()
      apiMocks.listIQDetectionQuarantineLogs.mockRejectedValueOnce(new Error('offline'))
      await vi.advanceTimersByTimeAsync(3000)
      await flushPromises()
      expect(wrapper.get('[role="alert"]').text()).toContain('上次加载')
      expect(wrapper.text()).toContain('codex-team-01')
      await wrapper.get('[data-testid="iq-quarantine-refresh"]').trigger('click')
      await flushPromises()
      expect(wrapper.find('[role="alert"]').exists()).toBe(false)
      expect(apiMocks.listIQDetectionQuarantineLogs).toHaveBeenCalledTimes(3)
      await wrapper.get('#iq-tab-settings').trigger('click')
      await flushPromises()
      expect(wrapper.get<HTMLInputElement>('#iq-quarantine-min-available').element.value).toBe('0')
      expect(wrapper.text()).toContain('有未保存更改')
    } finally {
      vi.useRealTimers()
    }
  })

  it('displays scheduled patrol badge for 30-minute and 1-hour intervals', async () => {
    apiMocks.getIQDetectionOverview.mockResolvedValue({
      ...sampleOverview(),
      config: { ...sampleConfig(), enabled: true, interval_minutes: 30 }
    })

    const wrapper30 = mountView()
    await flushPromises()
    expect(wrapper30.text()).toContain('定时巡检已开启（每 30 分钟）')

    apiMocks.getIQDetectionOverview.mockResolvedValue({
      ...sampleOverview(),
      config: { ...sampleConfig(), enabled: true, interval_minutes: 60 }
    })

    const wrapper60 = mountView()
    await flushPromises()
    expect(wrapper60.text()).toContain('定时巡检已开启（每 1 小时）')
  })

  it('handles async manual run response, tracks per-benchmark in-flight state, and polls until completion', async () => {
    vi.useFakeTimers()
    try {
      const initialOverview = sampleOverview()
      const inFlightOverview: IQDetectionOverview = {
        ...initialOverview,
        groups: [
          {
            ...initialOverview.groups[0],
            configured_benchmarks: ['candy_logic'],
            in_flight: true,
            in_flight_benchmarks: ['candy_logic']
          }
        ]
      }
      const completedOverview = sampleOverview()

      apiMocks.getIQDetectionOverview
        .mockResolvedValueOnce(initialOverview)
        .mockResolvedValueOnce(inFlightOverview)
        .mockResolvedValueOnce(completedOverview)

      apiMocks.runIQDetectionNow.mockResolvedValue({
        requested_groups: 1,
        executed_groups: 1,
        async: true,
        skipped_in_flight_groups: [],
        runs: []
      })

      const wrapper = mountView()
      await flushPromises()

      // Kick off async run-all
      await wrapper.get('[data-testid="iq-run-all-btn"]').trigger('click')
      await flushPromises()

      expect(storeMocks.showSuccess).toHaveBeenCalledWith(
        '已启动 1 个分组的后台智商抽检，完成后将自动刷新结果'
      )
      expect(wrapper.text()).toContain('抽检进行中')
      expect((wrapper.get('[data-testid="iq-run-all-btn"]').element as HTMLButtonElement).disabled).toBe(true)
      expect((wrapper.get('[data-testid="iq-run-group-10"]').element as HTMLButtonElement).disabled).toBe(true)

      // Switching manual benchmark override to pelican_svg re-enables trigger buttons while candy_logic is in flight
      const benchSelect = wrapper.get('[data-testid="iq-run-benchmark-select"]')
      await benchSelect.get('.select-trigger').trigger('click')
      await flushPromises()
      const pelicanOpt = document.body.querySelector<HTMLElement>(
        '.select-dropdown-portal [data-option-value="pelican_svg"]'
      )
      expect(pelicanOpt).not.toBeNull()
      pelicanOpt!.click()
      await flushPromises()
      expect((wrapper.get('[data-testid="iq-run-all-btn"]').element as HTMLButtonElement).disabled).toBe(false)
      expect((wrapper.get('[data-testid="iq-run-group-10"]').element as HTMLButtonElement).disabled).toBe(false)

      // Advance 3s poll timer -> observes in_flight=false and announces background completion
      await vi.advanceTimersByTimeAsync(3000)
      await flushPromises()

      expect(storeMocks.showSuccess).toHaveBeenLastCalledWith('后台智商抽检已完成，结果已自动刷新')
      expect((wrapper.get('[data-testid="iq-run-group-10"]').element as HTMLButtonElement).disabled).toBe(false)
      wrapper.unmount()
    } finally {
      vi.useRealTimers()
    }
  })

  it('switches historical detection batches, sibling probe models, and sample status filters inside the detail dialog, and filters history by model', async () => {
    const makeFpSample = (index: number, accountName: string, matched: boolean, prob: number, prediction = 'GPT-6.2') => ({
      ...sampleRun().samples[0],
      run_index: index,
      account_id: 200 + index,
      account_name: accountName,
      ok: matched,
      graded: true,
      verdict: (matched ? 'normal' : 'degraded') as 'normal' | 'degraded',
      fingerprint_eval: {
        decision: 'scored' as const,
        matched,
        match_probability: prob,
        probability: prob,
        prediction,
        expected_model: 'gpt-6.2-sol',
        confidence_threshold: 75,
        match_mode: 'family' as const,
        used_outputs: 3
      }
    })

    const solBatchLatest: IQDetectionRun = {
      ...sampleRun(),
      id: 952,
      benchmark_type: 'dubias_fingerprint',
      run_mode: 'account_patrol',
      trigger_type: 'scheduled',
      requested_model: 'gpt-6.2-sol',
      tests_count: 6,
      graded_count: 6,
      correct_count: 5,
      verdict: 'warning',
      completed_at: '2026-12-30T04:30:07Z',
      created_at: '2026-12-30T04:30:07Z',
      samples: [
        makeFpSample(1, 'sol-acc-1', true, 0.91),
        makeFpSample(2, 'sol-acc-2', true, 0.89),
        makeFpSample(3, 'sol-acc-bad', false, 0.96, 'GPT-5-mini'),
        makeFpSample(4, 'sol-acc-4', true, 0.85),
        makeFpSample(5, 'sol-acc-5', true, 0.88),
        makeFpSample(6, 'sol-acc-6', true, 0.92)
      ]
    }
    const solBatchMid: IQDetectionRun = {
      ...solBatchLatest,
      id: 948,
      correct_count: 6,
      verdict: 'normal',
      completed_at: '2026-12-30T04:25:07Z',
      created_at: '2026-12-30T04:25:07Z',
      samples: [1, 2, 3, 4, 5, 6].map((idx) => makeFpSample(idx, `sol-mid-${idx}`, true, 0.95))
    }
    const solBatchOld: IQDetectionRun = {
      ...solBatchLatest,
      id: 940,
      correct_count: 3,
      verdict: 'warning',
      completed_at: '2026-12-30T04:20:07Z',
      created_at: '2026-12-30T04:20:07Z',
      samples: [1, 2, 3, 4, 5, 6].map((idx) =>
        makeFpSample(idx, `sol-old-${idx}`, idx <= 3, idx <= 3 ? 0.9 : 0.92, idx <= 3 ? 'GPT-6.2' : 'GPT-4o-mini')
      )
    }

    const astraBatchLatest: IQDetectionRun = {
      ...sampleRun(),
      id: 953,
      benchmark_type: 'dubias_fingerprint',
      run_mode: 'account_patrol',
      trigger_type: 'scheduled',
      requested_model: 'gpt-6.3-astra',
      tests_count: 1,
      graded_count: 1,
      correct_count: 0,
      verdict: 'degraded',
      completed_at: '2026-12-30T04:30:09Z',
      created_at: '2026-12-30T04:30:09Z',
      samples: [makeFpSample(1, 'astra-degraded-acc', false, 1.0, 'GPT-5-mini')]
    }
    const astraBatchPrev: IQDetectionRun = {
      ...astraBatchLatest,
      id: 949,
      correct_count: 1,
      verdict: 'normal',
      completed_at: '2026-12-30T04:25:09Z',
      created_at: '2026-12-30T04:25:09Z',
      samples: [makeFpSample(1, 'astra-good-acc', true, 0.99, 'GPT-6.3')]
    }

    const overview = sampleOverview()
    overview.groups[0].configured_benchmarks = ['dubias_fingerprint']
    overview.groups[0].latest_run = astraBatchLatest
    overview.groups[0].latest_runs_by_benchmark = { dubias_fingerprint: astraBatchLatest }
    overview.groups[0].latest_runs_by_benchmark_model = {
      dubias_fingerprint: {
        'gpt-6.2-sol': solBatchLatest,
        'gpt-6.3-astra': astraBatchLatest
      }
    }
    apiMocks.getIQDetectionOverview.mockResolvedValue(overview)
    apiMocks.listIQDetectionRuns.mockImplementation(async (params: { model?: string; group_id?: number } = {}) => {
      if (params.model === 'gpt-6.2-sol') {
        return { items: [solBatchLatest, solBatchMid, solBatchOld], total: 3, page: 1, page_size: 24, pages: 1 }
      }
      if (params.model === 'gpt-6.3-astra') {
        return { items: [astraBatchLatest, astraBatchPrev], total: 2, page: 1, page_size: 24, pages: 1 }
      }
      return {
        items: [astraBatchLatest, solBatchLatest, astraBatchPrev, solBatchMid, solBatchOld],
        total: 5,
        page: 1,
        page_size: 20,
        pages: 1
      }
    })

    const wrapper = mountView()
    await flushPromises()

    // Click gpt-6.2-sol line in overview Model Fingerprint column
    const solEntry = wrapper.get('[data-testid="iq-group-fingerprint-detail-10"][data-model="gpt-6.2-sol"]')
    await solEntry.trigger('click')
    await flushPromises()

    expect(apiMocks.listIQDetectionRuns).toHaveBeenCalledWith(
      expect.objectContaining({
        group_id: 10,
        benchmark_type: 'dubias_fingerprint',
        model: 'gpt-6.2-sol',
        page_size: 24
      }),
      expect.any(AbortSignal)
    )
    expect(wrapper.get('[data-testid="iq-detail-batch-position"]').text()).toBe('第 1 / 3 批')
    expect(wrapper.findAll('[data-testid^="iq-detail-batch-item-"]')).toHaveLength(3)
    expect(wrapper.get('[data-testid="iq-detail-batch-newer"]').attributes('disabled')).toBeDefined()

    // Filter samples to abnormal only -> reveals just #3 sol-acc-bad
    expect(wrapper.findAll('[data-testid^="iq-fingerprint-sample-"]')).toHaveLength(6)
    await wrapper.get('[data-testid="iq-detail-sample-filter-abnormal"]').trigger('click')
    const abnormalCards = wrapper.findAll('[data-testid^="iq-fingerprint-sample-"]')
    expect(abnormalCards).toHaveLength(1)
    expect(abnormalCards[0].text()).toContain('sol-acc-bad')

    // Step to older batch (#948) -> resets sample filter and updates batch metrics
    await wrapper.get('[data-testid="iq-detail-batch-older"]').trigger('click')
    expect(wrapper.get('[data-testid="iq-detail-batch-position"]').text()).toBe('第 2 / 3 批')
    expect(wrapper.get('[data-testid="iq-fingerprint-run-summary"]').text()).toContain('通过率 100%')
    expect(wrapper.get('[data-testid="iq-fingerprint-run-summary"]').text()).toContain('6/6')
    expect(wrapper.findAll('[data-testid^="iq-fingerprint-sample-"]')).toHaveLength(6)

    // Jump directly to oldest batch (#940) via batch card, then step back to newer (#948)
    await wrapper.get('[data-testid="iq-detail-batch-item-940"]').trigger('click')
    expect(wrapper.get('[data-testid="iq-detail-batch-position"]').text()).toBe('第 3 / 3 批')
    expect(wrapper.get('[data-testid="iq-detail-batch-older"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="iq-fingerprint-run-summary"]').text()).toContain('通过率 50%')
    await wrapper.get('[data-testid="iq-detail-batch-newer"]').trigger('click')
    expect(wrapper.get('[data-testid="iq-detail-batch-position"]').text()).toBe('第 2 / 3 批')

    // Switch probe model inside dialog to gpt-6.3-astra
    await wrapper.get('[data-testid="iq-detail-model-tab-gpt-6.3-astra"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="iq-detail-batch-position"]').text()).toBe('第 1 / 2 批')
    expect(wrapper.get('[data-testid="iq-fingerprint-detail"]').text()).toContain('astra-degraded-acc')
    await wrapper.get('[data-testid="iq-detail-batch-older"]').trigger('click')
    expect(wrapper.get('[data-testid="iq-fingerprint-detail"]').text()).toContain('astra-good-acc')

    // Filter Detection History table by model via toolbar Select
    const modelFilter = wrapper.get('[data-testid="iq-history-model-filter"]')
    await selectOption(modelFilter.get('.select-trigger').element as HTMLElement, 'gpt-6.2-sol')
    expect(apiMocks.listIQDetectionRuns).toHaveBeenLastCalledWith(
      expect.objectContaining({ model: 'gpt-6.2-sol', page: 1 }),
      expect.any(AbortSignal)
    )
    expect(wrapper.find('[data-testid="iq-history-reset-filters"]').exists()).toBe(true)

    await wrapper.get('[data-testid="iq-history-reset-filters"]').trigger('click')
    await flushPromises()
    expect(apiMocks.listIQDetectionRuns).toHaveBeenLastCalledWith(
      expect.not.objectContaining({ model: 'gpt-6.2-sol' }),
      expect.any(AbortSignal)
    )
  })

  it('keeps the selected batch readable when batch history loading fails and recovers on retry', async () => {
    const run = sampleRun()
    run.benchmark_type = 'dubias_fingerprint'
    const overview = sampleOverview()
    overview.groups[0].configured_benchmarks = ['dubias_fingerprint']
    overview.groups[0].latest_run = run
    overview.groups[0].latest_runs_by_benchmark_model = { dubias_fingerprint: { 'gpt-5.4': run } }
    apiMocks.getIQDetectionOverview.mockResolvedValue(overview)
    apiMocks.listIQDetectionRuns
      .mockResolvedValueOnce({ items: [run], total: 1, page: 1, page_size: 20, pages: 1 })
      .mockRejectedValueOnce(new Error('network timeout'))
      .mockResolvedValueOnce({
        items: [run, { ...run, id: 899, completed_at: '2026-11-15T08:05:00Z' }],
        total: 2,
        page: 1,
        page_size: 24,
        pages: 1
      })

    const wrapper = mountView()
    await flushPromises()

    await wrapper.get('[data-testid="iq-group-fingerprint-detail-10"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="detail-dialog"]').text()).toContain('codex-team-01')
    expect(wrapper.find('[data-testid="iq-detail-batch-retry"]').exists()).toBe(true)

    await wrapper.get('[data-testid="iq-detail-batch-retry"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="iq-detail-batch-retry"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="iq-detail-batch-position"]').text()).toBe('第 1 / 2 批')
  })
})

describe('IQDetectionSettingsPanel', () => {
  const quarantineGroups = [
    { id: 10, name: 'Codex Pro Pool', platform: 'openai', status: 'active' },
    { id: 15, name: 'Claude Pool', platform: 'anthropic', status: 'active' },
    { id: 20, name: 'Review Pool', platform: 'openai', status: 'inactive' },
    { id: 21, name: 'Offline', platform: 'openai', status: 'inactive' },
    { id: 30, name: 'Backup', platform: 'openai', status: 'active' }
  ]

  function mountSettings(overrides: Partial<IQDetectionConfig> = {}) {
    apiMocks.fetchAllIQDetectionGroups.mockResolvedValue(quarantineGroups)
    return mount(IQDetectionSettingsPanel, {
      props: { initialConfig: { ...sampleConfig(), ...overrides } },
      global: { stubs: { RouterLink: RouterLinkStub, BaseDialog: BaseDialogStub } }
    })
  }

  function mountMatrix(overrides: Partial<IQDetectionConfig> = {}) {
    return mount(IQDetectionSettingsPanel, {
      props: { initialConfig: { ...sampleConfig(), ...overrides } },
      global: { stubs: { RouterLink: RouterLinkStub, BaseDialog: BaseDialogStub } }
    })
  }

  beforeEach(() => {
    Object.values(apiMocks).forEach((fn) => fn.mockReset())
    Object.values(storeMocks).forEach((fn) => fn.mockReset())

    apiMocks.fetchAllIQDetectionGroups.mockResolvedValue([
      {
        id: 10,
        name: 'Codex Pro Pool',
        platform: 'openai',
        status: 'active',
        account_count: 5,
        active_account_count: 4
      },
      {
        id: 15,
        name: 'Claude Opus Pool',
        platform: 'anthropic',
        status: 'active',
        account_count: 3,
        active_account_count: 3
      },
      {
        id: 25,
        name: 'DeepSeek V4 Pool',
        platform: 'deepseek',
        status: 'active',
        account_count: 2,
        active_account_count: 2
      }
    ])
    apiMocks.updateIQDetectionConfig.mockImplementation(async (cfg: IQDetectionConfig) => ({
      ...cfg,
      version: cfg.version + 1
    }))
    apiMocks.listIQDetectionGroupModels.mockImplementation(async (id: number) => {
      if (id === 25) throw new Error('catalog unavailable')
      return id === 15
        ? { default_model: 'claude-sonnet-4-6', models: ['claude-sonnet-4-6', 'claude-opus-4-6'] }
        : { default_model: 'gpt-5.4', models: ['gpt-5.4', 'gpt-5.5'] }
    })
  })

  it('defaults legacy payloads, allows inactive quarantine, and saves zero and explicit null across updates', async () => {
    const wrapper = mountSettings({
      auto_quarantine_enabled: undefined, quarantine_duration_minutes: undefined,
      quarantine_min_available: undefined, quarantine_group_id: undefined, recovery_group_id: undefined
    })
    await flushPromises()
    const toggle = wrapper.get('#iq-quarantine-toggle')
    const save = wrapper.get<HTMLButtonElement>('[data-testid="iq-save-config-btn"]')
    const saveAndRun = wrapper.get<HTMLButtonElement>('[data-testid="iq-save-and-run-btn"]')
    expect(toggle.attributes('aria-checked')).toBe('false')
    await toggle.trigger('click')
    expect(save.element.disabled).toBe(true)
    expect(saveAndRun.element.disabled).toBe(true)
    expect(wrapper.get<HTMLInputElement>('#iq-quarantine-duration').element.value).toBe('180')
    const minimum = wrapper.get<HTMLInputElement>('#iq-quarantine-min-available')
    expect(minimum.element.value).toBe('10')
    const group = wrapper.get<HTMLButtonElement>('#iq-quarantine-group')
    const candidates = await openOptions(group.element)
    expect(candidates.map((item) => item.dataset.optionValue)).toEqual(['15', '20', '21', '30'])
    const inactive = candidates.find((item) => item.dataset.optionValue === '20')
    expect(inactive?.textContent).toContain('已停用')
    inactive?.click()
    await flushPromises()
    const recovery = wrapper.get<HTMLButtonElement>('#iq-recovery-group')
    const options = await openOptions(recovery.element)
    expect(options.map((item) => item.dataset.optionValue)).toEqual(['', '10', '30'])
    options[1].click()
    await minimum.setValue('0')
    await wrapper.get('#iq-quarantine-duration').setValue('15')
    await save.trigger('click')
    await flushPromises()
    expect(apiMocks.updateIQDetectionConfig).toHaveBeenCalledWith(expect.objectContaining({
      auto_quarantine_enabled: true,
      quarantine_group_id: 20,
      recovery_group_id: 10,
      quarantine_duration_minutes: 15,
      quarantine_min_available: 0
    }))
    expect(save.element.disabled).toBe(true)
    expect(minimum.element.value).toBe('0')
    await selectOption(recovery.element, '')
    await saveAndRun.trigger('click')
    await flushPromises()
    expect(apiMocks.updateIQDetectionConfig).toHaveBeenLastCalledWith(expect.objectContaining({
      version: 3, recovery_group_id: null, quarantine_group_id: 20, quarantine_min_available: 0
    }))
    expect(wrapper.emitted('saved-and-run')).toHaveLength(1)
  })

  it('protects edits from a late initial GET and an older overview after the PUT succeeds', async () => {
    let finishGet!: (config: IQDetectionConfig) => void
    apiMocks.getIQDetectionConfig.mockImplementationOnce(() => new Promise((resolve) => { finishGet = resolve }))
    const wrapper = mount(IQDetectionSettingsPanel, { global: { stubs: { RouterLink: RouterLinkStub } } })
    await flushPromises()
    const config = { ...sampleConfig(), auto_quarantine_enabled: true, quarantine_group_id: 15 }
    await wrapper.setProps({ initialConfig: config })
    const minimum = wrapper.get<HTMLInputElement>('#iq-quarantine-min-available')
    await minimum.setValue('0')
    finishGet(config)
    await flushPromises()
    expect(minimum.element.value).toBe('0')
    await wrapper.get('[data-testid="iq-save-config-btn"]').trigger('click')
    await flushPromises()
    expect(apiMocks.updateIQDetectionConfig).toHaveBeenCalledTimes(1)
    await wrapper.setProps({ initialConfig: { ...config } })
    expect(minimum.element.value).toBe('0')
    expect(wrapper.text()).not.toContain('有未保存更改')
  })

  it('validates integer boundaries before either save path and keeps unsaved edits after a conflict', async () => {
    const wrapper = mountSettings({ auto_quarantine_enabled: true, quarantine_group_id: 20 })
    await flushPromises()
    const save = wrapper.get<HTMLButtonElement>('[data-testid="iq-save-config-btn"]')
    const saveAndRun = wrapper.get<HTMLButtonElement>('[data-testid="iq-save-and-run-btn"]')
    const duration = wrapper.get<HTMLInputElement>('#iq-quarantine-duration')
    const minimum = wrapper.get<HTMLInputElement>('#iq-quarantine-min-available')
    for (const value of ['14', '1441', '25.5', '']) {
      await duration.setValue(value)
      expect(duration.attributes('aria-invalid')).toBe('true')
      expect(saveAndRun.element.disabled).toBe(true)
    }
    await duration.setValue('1440')
    for (const value of ['-1', '1001', '10.5', '']) {
      await minimum.setValue(value)
      expect(minimum.attributes('aria-invalid')).toBe('true')
      expect(save.element.disabled).toBe(true)
    }
    await minimum.setValue('1000')
    await wrapper.setProps({ initialConfig: { ...sampleConfig(), version: 3 } })
    expect(save.element.disabled).toBe(false)
    apiMocks.updateIQDetectionConfig.mockRejectedValueOnce({ status: 409 })
    await save.trigger('click')
    await flushPromises()
    expect(apiMocks.updateIQDetectionConfig).toHaveBeenCalledWith(expect.objectContaining({
      version: 2, quarantine_duration_minutes: 1440, quarantine_min_available: 1000
    }))
    expect(wrapper.get('[role="alert"]').text()).toContain('当前草稿已保留')
    expect(duration.element.value).toBe('1440')
    expect(minimum.element.value).toBe('1000')
    apiMocks.getIQDetectionConfig.mockResolvedValue({ ...sampleConfig(), version: 3 })
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(wrapper.get('#iq-quarantine-toggle').attributes('aria-checked')).toBe('false')
    expect(save.element.disabled).toBe(true)
  })

  it.each([
    [999, 10, null, null],
    [10, 30, null, null],
    [20, 20, 20, null],
    [20, 15, 20, null],
    [20, 21, 20, null],
    [20, 10, 20, 10]
  ])('cleans invalid groups when disabling quarantine (%s, %s)', async (group, recovery, savedGroup, savedRecovery) => {
    const wrapper = mountSettings({
      auto_quarantine_enabled: true, quarantine_group_id: group, recovery_group_id: recovery
    })
    await flushPromises()
    expect(wrapper.get<HTMLButtonElement>('[data-testid="iq-save-and-run-btn"]').element.disabled)
      .toBe(recovery !== savedRecovery)
    await wrapper.get('#iq-quarantine-toggle').trigger('click')
    await wrapper.get('[data-testid="iq-save-config-btn"]').trigger('click')
    await flushPromises()
    expect(apiMocks.updateIQDetectionConfig).toHaveBeenCalledWith(expect.objectContaining({
      auto_quarantine_enabled: false, quarantine_group_id: savedGroup, recovery_group_id: savedRecovery
    }))
  })

  const cellOf = (wrapper: ReturnType<typeof mount>, gid: number, bench: string) =>
    wrapper.get(`[data-testid="iq-cell-${gid}-${bench}"]`)
  const lastPayload = () =>
    apiMocks.updateIQDetectionConfig.mock.calls[apiMocks.updateIQDetectionConfig.mock.calls.length - 1][0] as IQDetectionConfig

  it('renders the group × benchmark matrix, edits a cell in the drawer and saves group_benchmark_settings', async () => {
    const wrapper = mountMatrix({ group_models: { '10': 'gpt-5.4' } })
    await flushPromises()

    expect(cellOf(wrapper, 10, 'candy_logic').attributes('data-enabled')).toBe('true')
    expect(cellOf(wrapper, 10, 'candy_logic').text()).toContain('每 12 小时')
    expect(cellOf(wrapper, 10, 'candy_logic').text()).toContain('gpt-5.4')
    expect(cellOf(wrapper, 10, 'pelican_svg').text()).toContain('未启用')
    expect(cellOf(wrapper, 15, 'candy_logic').attributes('data-enabled')).toBe('false')
    expect(wrapper.get('[data-testid="iq-matrix-count"]').text()).toContain('已纳入 1 / 3 组')
    expect(wrapper.find('[data-testid="iq-benchmark-drawer"]').exists()).toBe(false)

    await cellOf(wrapper, 10, 'dubias_fingerprint').trigger('click')
    await flushPromises()
    expect(apiMocks.listIQDetectionGroupModels).toHaveBeenCalledWith(10)
    expect(wrapper.get('[data-testid="iq-drawer-tab-dubias_fingerprint"]').attributes('aria-selected')).toBe('true')
    await wrapper.get('[data-testid="iq-editor-enabled"]').trigger('click')
    // Legacy derivation already filled the group model; swap it for a catalog model plus a custom one.
    await wrapper.get('[data-testid="iq-editor-model"][data-model="gpt-5.4"]').setValue(false)
    await wrapper.get('[data-testid="iq-editor-model"][data-model="gpt-5.5"]').setValue(true)
    await wrapper.get('[data-testid="iq-editor-custom-model"]').setValue('gpt-6-custom')
    await wrapper.get('[data-testid="iq-editor-add-model"]').trigger('click')
    await wrapper.get('[data-testid="iq-editor-interval-30"]').trigger('click')
    await wrapper.get('[data-testid="iq-editor-mode-group_sample"]').trigger('click')
    expect(wrapper.get('[data-testid="iq-editor-cost"]').text()).toContain('2 个模型 × 1 个账号')

    // Each tab edits its own benchmark.
    await wrapper.get('[data-testid="iq-drawer-tab-candy_logic"]').trigger('click')
    await wrapper.get('[data-testid="iq-editor-rounds-3"]').trigger('click')
    expect(wrapper.get('[data-testid="iq-editor-cost"]').text()).toContain('1 个模型 × 3 轮')
    await wrapper.get('[data-testid="iq-drawer-apply"]').trigger('click')

    expect(wrapper.find('[data-testid="iq-benchmark-drawer"]').exists()).toBe(false)
    expect(cellOf(wrapper, 10, 'dubias_fingerprint').text()).toContain('每 30 分钟 · 抽检')
    expect(cellOf(wrapper, 10, 'dubias_fingerprint').text()).toContain('gpt-5.5 +1')
    expect(cellOf(wrapper, 10, 'candy_logic').text()).toContain('3 轮')
    expect(wrapper.get('[data-testid="iq-unsaved-badge"]').text()).toContain('1 个分组有未保存更改')

    await wrapper.get('[data-testid="iq-save-config-btn"]').trigger('click')
    await flushPromises()
    const payload = lastPayload()
    expect(payload.group_ids).toEqual([10])
    expect(payload.group_benchmark_settings).toEqual({
      '10': {
        candy_logic: { enabled: true, models: ['gpt-5.4'], interval_minutes: 720, tests_per_group: 3 },
        pelican_svg: { enabled: false, models: ['gpt-5.4'], interval_minutes: 720 },
        dubias_fingerprint: {
          enabled: true, models: ['gpt-5.5', 'gpt-6-custom'], interval_minutes: 30, run_mode: 'group_sample'
        }
      }
    })
    expect(payload.group_benchmarks).toEqual({ '10': ['candy_logic', 'dubias_fingerprint'] })
    expect(payload.group_models).toEqual({ '10': 'gpt-5.4' })
    expect(payload.group_intervals).toEqual({ '10': 30 })
    expect(payload.group_fingerprint_modes).toEqual({ '10': 'group_sample' })
    expect(payload.benchmark_types).toEqual(['candy_logic', 'dubias_fingerprint'])
    expect(wrapper.emitted('saved')).toHaveLength(1)
    expect(wrapper.find('[data-testid="iq-unsaved-badge"]').exists()).toBe(false)
  })

  it('enrolls a group from an empty cell, filters by platform and disables groups in batch', async () => {
    const wrapper = mountMatrix()
    await flushPromises()

    await wrapper.get('[data-testid="iq-platform-filter-anthropic"]').trigger('click')
    expect(wrapper.find('[data-testid="iq-matrix-row-10"]').exists()).toBe(false)
    await cellOf(wrapper, 15, 'pelican_svg').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="iq-drawer-subtitle"]').text()).toContain('#15')
    await wrapper.get('[data-testid="iq-editor-enabled"]').trigger('click')
    // Pelican keeps manual-only cadence when first enabled.
    expect(wrapper.get('[data-testid="iq-editor-interval-0"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.text()).toContain('未选择时使用默认模型：claude-sonnet-4-6')
    await wrapper.get('[data-testid="iq-drawer-apply"]').trigger('click')

    await wrapper.get('[data-testid="iq-platform-filter-all"]').trigger('click')
    await wrapper.get('[data-testid="iq-group-checkbox-10"]').setValue(true)
    expect(wrapper.get('[data-testid="iq-batch-bar"]').text()).toContain('已勾选 1 个分组')
    await wrapper.get('[data-testid="iq-batch-disable"]').trigger('click')
    expect(wrapper.find('[data-testid="iq-batch-bar"]').exists()).toBe(false)
    expect(storeMocks.showSuccess).toHaveBeenCalledWith('已停用 1 个分组的全部检测')
    expect(wrapper.get('[data-testid="iq-unsaved-badge"]').text()).toContain('2 个分组有未保存更改')

    await wrapper.get('[data-testid="iq-save-config-btn"]').trigger('click')
    await flushPromises()
    const payload = lastPayload()
    expect(payload.group_ids).toEqual([15])
    expect(Object.keys(payload.group_benchmark_settings ?? {})).toEqual(['15'])
    expect(payload.group_benchmark_settings?.['15']?.pelican_svg).toEqual({ enabled: true, models: [], interval_minutes: 0 })
    expect(payload.group_models).toEqual({ '15': 'claude-sonnet-4-6' })
    expect(payload.group_intervals).toEqual({ '15': 0 })
    expect(payload.benchmark_types).toEqual(['pelican_svg'])
  })

  it('batch-applies one benchmark across groups, keeping only models present in each group catalog', async () => {
    const wrapper = mountMatrix({ group_ids: [10, 15], group_benchmarks: { '10': ['candy_logic'], '15': ['pelican_svg'] } })
    await flushPromises()

    await wrapper.get('[data-testid="iq-matrix-check-all"]').setValue(true)
    expect(wrapper.get('[data-testid="iq-batch-bar"]').text()).toContain('已勾选 3 个分组')
    await wrapper.get('[data-testid="iq-batch-candy_logic"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="detail-dialog"] h3').text()).toBe('批量设置 · 黑袋摸糖题')
    expect(wrapper.get('[data-testid="iq-drawer-subtitle"]').text()).toContain('Codex Pro Pool、Claude Opus Pool、DeepSeek V4 Pool')
    expect(wrapper.text()).toContain('批量模式')
    await wrapper.get('[data-testid="iq-editor-model"][data-model="gpt-5.5"]').setValue(true)
    await wrapper.get('[data-testid="iq-editor-model"][data-model="claude-opus-4-6"]').setValue(true)
    await wrapper.get('[data-testid="iq-editor-rounds-2"]').trigger('click')
    await wrapper.get('[data-testid="iq-editor-interval-60"]').trigger('click')
    expect(wrapper.get('[data-testid="iq-drawer-apply"]').text()).toBe('应用到 3 个分组')
    await wrapper.get('[data-testid="iq-drawer-apply"]').trigger('click')
    expect(wrapper.find('[data-testid="iq-batch-bar"]').exists()).toBe(false)

    await wrapper.get('[data-testid="iq-save-config-btn"]').trigger('click')
    await flushPromises()
    const payload = lastPayload()
    expect(payload.group_ids).toEqual([10, 15, 25])
    const candy = (gid: string) => payload.group_benchmark_settings?.[gid]?.candy_logic
    expect(candy('10')).toEqual({ enabled: true, models: ['gpt-5.5'], interval_minutes: 60, tests_per_group: 2 })
    expect(candy('15')).toEqual({ enabled: true, models: ['claude-opus-4-6'], interval_minutes: 60, tests_per_group: 2 })
    // Unknown catalogue (lookup failed): models are kept as chosen.
    expect(candy('25')?.models).toEqual(['gpt-5.5', 'claude-opus-4-6'])
    expect(payload.group_benchmark_settings?.['15']?.pelican_svg?.enabled).toBe(true)
  })

  it('derives the matrix from legacy fields and prefers group_benchmark_settings when present', async () => {
    const wrapper = mountMatrix({
      group_ids: [10, 15],
      interval_minutes: 60,
      tests_per_group: 2,
      group_benchmarks: { '10': ['candy_logic', 'dubias_fingerprint'], '15': ['pelican_svg'] },
      group_models: { '10': 'gpt-5.5' },
      group_intervals: { '10': 0 },
      group_fingerprint_modes: { '10': 'group_sample' },
      group_benchmark_settings: {
        '15': { pelican_svg: { enabled: true, models: ['claude-opus-4-6', 'claude-sonnet-4-6'], interval_minutes: 1440 } }
      }
    })
    await flushPromises()

    expect(cellOf(wrapper, 10, 'candy_logic').text()).toContain('仅手动 · 2 轮')
    expect(cellOf(wrapper, 10, 'candy_logic').text()).toContain('gpt-5.5')
    expect(cellOf(wrapper, 10, 'dubias_fingerprint').text()).toContain('仅手动 · 抽检')
    expect(cellOf(wrapper, 10, 'pelican_svg').attributes('data-enabled')).toBe('false')
    expect(cellOf(wrapper, 15, 'pelican_svg').text()).toContain('每 24 小时')
    expect(cellOf(wrapper, 15, 'pelican_svg').text()).toContain('claude-opus-4-6 +1')
    expect(cellOf(wrapper, 15, 'candy_logic').attributes('data-enabled')).toBe('false')
    expect(wrapper.get<HTMLButtonElement>('[data-testid="iq-save-config-btn"]').element.disabled).toBe(true)
  })

  it('offers manual-only and 5 min – 24 h frequencies, and cancel / discard restore the saved state', async () => {
    const wrapper = mountMatrix()
    await flushPromises()

    await cellOf(wrapper, 10, 'candy_logic').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('[data-testid^="iq-editor-interval-"]').map((b) => b.text())).toEqual([
      '仅手动', '5 分', '15 分', '30 分', '1 小时', '6 小时', '12 小时', '24 小时'
    ])
    await wrapper.get('[data-testid="iq-editor-interval-5"]').trigger('click')
    await wrapper.get('[data-testid="iq-drawer-cancel"]').trigger('click')
    expect(cellOf(wrapper, 10, 'candy_logic').text()).toContain('每 12 小时')
    expect(wrapper.find('[data-testid="iq-unsaved-badge"]').exists()).toBe(false)

    await cellOf(wrapper, 10, 'candy_logic').trigger('click')
    await wrapper.get('[data-testid="iq-editor-interval-60"]').trigger('click')
    await wrapper.get('[data-testid="iq-drawer-apply"]').trigger('click')
    expect(cellOf(wrapper, 10, 'candy_logic').text()).toContain('每 1 小时')
    await wrapper.get('[data-testid="iq-discard-btn"]').trigger('click')
    expect(cellOf(wrapper, 10, 'candy_logic').text()).toContain('每 12 小时')
    expect(wrapper.get<HTMLButtonElement>('[data-testid="iq-save-config-btn"]').element.disabled).toBe(true)
  })

  it('persists global fingerprint params, per-benchmark efforts, quarantine options and per-group visibility and target', async () => {
    const wrapper = mountSettings({ user_visible: true })
    await flushPromises()
    const field = (name: string) => wrapper.get('[data-testid="iq-' + name + '"]')

    await field('group-settings-10').trigger('click')
    await flushPromises()
    expect(field('drawer-target').text()).not.toContain('Claude Pool')
    await field('drawer-target').setValue('20')
    await field('drawer-visible').trigger('click')
    await field('drawer-apply').trigger('click')
    expect(field('matrix-row-10').text()).toContain('Review Pool')
    expect(field('matrix-row-10').text()).toContain('不公开')

    await field('settings-nav-global').trigger('click')
    expect(wrapper.get('#iq-settings-view-groups').attributes('style')).toContain('display: none')
    await field('effort-dubias_fingerprint-high').trigger('click')
    await field('pass-ratio').setValue('90')
    await field('match-mode').setValue('exact')
    await field('settings-nav-quarantine').trigger('click')
    await field('quarantine-toggle').trigger('click')
    await field('keep-schedulable').trigger('click')
    await field('auto-recheck').trigger('click')
    await field('recheck-interval').setValue('30')
    await field('confidence').setValue('101')
    expect(field('save-config-btn').attributes('disabled')).toBeDefined()
    await field('confidence').setValue('0')
    await field('save-config-btn').trigger('click')
    await flushPromises()
    expect(apiMocks.updateIQDetectionConfig).toHaveBeenCalledWith(expect.objectContaining({
      group_user_visible: { 10: false }, group_quarantine_groups: { 10: 20 },
      fingerprint_match_mode: 'exact', fingerprint_confidence_threshold: 0, fingerprint_fail_streak: 1,
      fingerprint_pass_ratio: 90,
      benchmark_efforts: { candy_logic: 'medium', pelican_svg: 'medium', dubias_fingerprint: 'high' },
      quarantine_group_id: null, quarantine_keep_schedulable: true, quarantine_recheck_enabled: true,
      quarantine_recheck_interval_minutes: 30, quarantine_recheck_required_passes: 2
    }))
  })

  it('protects the active isolation group from configuration and clears recovery on platform changes', async () => {
    const wrapper = mountSettings({
      auto_quarantine_enabled: true, quarantine_group_id: 30, recovery_group_id: 10
    })
    await flushPromises()
    expect(wrapper.get<HTMLInputElement>('[data-testid="iq-group-checkbox-30"]').element.disabled).toBe(true)
    expect(wrapper.get('[data-testid="iq-matrix-row-30"]').text()).toContain('降智接收组')
    expect(wrapper.find('[data-testid="iq-cell-30-candy_logic"]').exists()).toBe(false)

    await cellOf(wrapper, 15, 'candy_logic').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="iq-editor-enabled"]').trigger('click')
    await wrapper.get('[data-testid="iq-drawer-apply"]').trigger('click')
    await wrapper.get('[data-testid="iq-save-config-btn"]').trigger('click')
    await flushPromises()
    expect(apiMocks.updateIQDetectionConfig).toHaveBeenCalledWith(expect.objectContaining({
      group_ids: [10, 15], quarantine_group_id: 30, recovery_group_id: 10
    }))

    await wrapper.get('[data-testid="iq-group-checkbox-15"]').setValue(true)
    await wrapper.get('[data-testid="iq-batch-disable"]').trigger('click')
    await selectOption(wrapper.get<HTMLButtonElement>('#iq-quarantine-group').element, '15')
    await wrapper.get('[data-testid="iq-save-config-btn"]').trigger('click')
    await flushPromises()
    expect(apiMocks.updateIQDetectionConfig).toHaveBeenLastCalledWith(expect.objectContaining({
      group_ids: [10], quarantine_group_id: 15, recovery_group_id: null
    }))
  })

  it('keeps valid IDs while a failed catalogue is retried and clears a new conflict even when off', async () => {
    apiMocks.fetchAllIQDetectionGroups.mockRejectedValueOnce(new Error('failed page'))
    const wrapper = mountSettings({ quarantine_group_id: 30, recovery_group_id: 10 })
    await flushPromises()
    await wrapper.get('[data-testid="iq-schedule-toggle"]').trigger('click')
    const save = wrapper.get<HTMLButtonElement>('[data-testid="iq-save-config-btn"]')
    expect(save.element.disabled).toBe(true)
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()
    await save.trigger('click')
    await flushPromises()
    expect(apiMocks.updateIQDetectionConfig).toHaveBeenCalledWith(expect.objectContaining({
      enabled: true, quarantine_group_id: 30, recovery_group_id: 10
    }))
    await cellOf(wrapper, 30, 'candy_logic').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="iq-editor-enabled"]').trigger('click')
    await wrapper.get('[data-testid="iq-drawer-apply"]').trigger('click')
    await save.trigger('click')
    await flushPromises()
    expect(apiMocks.updateIQDetectionConfig).toHaveBeenLastCalledWith(expect.objectContaining({
      group_ids: [10, 30], quarantine_group_id: null, recovery_group_id: null
    }))
  })

  it('supports enrolling account pool groups while locking user visibility to admin-only', async () => {
    apiMocks.fetchAllIQDetectionGroups.mockResolvedValue([
      { id: 10, name: 'VIP User Group', kind: 'user', platform: 'openai', status: 'active', account_count: 5 },
      { id: 21, name: 'Plus Shared Pool', kind: 'pool', platform: 'openai', status: 'active', account_count: 20 },
      { id: 30, name: 'Quarantine Target', kind: 'user', platform: 'openai', status: 'active', account_count: 2 }
    ])
    const wrapper = mountMatrix({
      user_visible: true,
      group_ids: [10],
      quarantine_group_id: 30
    })
    await flushPromises()

    const poolRow = wrapper.get('[data-testid="iq-matrix-row-21"]')
    expect(poolRow.find('[data-testid="iq-matrix-pool-badge"]').exists()).toBe(true)
    expect(poolRow.get('[data-testid="iq-matrix-pool-locked-visible"]').text()).toContain('仅后台')

    // Enable dubias_fingerprint on pool #21 and verify group settings drawer disables user visibility toggle
    await cellOf(wrapper, 21, 'dubias_fingerprint').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="iq-editor-enabled"]').trigger('click')
    await wrapper.get('[data-testid="iq-drawer-tab-group"]').trigger('click')
    const visToggle = wrapper.get('[data-testid="iq-drawer-visible"]')
    expect(visToggle.attributes('disabled') !== undefined || visToggle.attributes('aria-disabled') === 'true' || visToggle.classes().includes('cursor-not-allowed') || (visToggle.element as HTMLButtonElement).disabled).toBe(true)
    expect(wrapper.get('[data-testid="iq-drawer-group-settings"]').text()).toContain('仅管理员后台可见')

    await wrapper.get('[data-testid="iq-drawer-apply"]').trigger('click')
    await wrapper.get('[data-testid="iq-save-config-btn"]').trigger('click')
    await flushPromises()

    expect(apiMocks.updateIQDetectionConfig).toHaveBeenCalledWith(
      expect.objectContaining({
        group_ids: [10, 21],
        group_user_visible: expect.objectContaining({ '21': false })
      })
    )
    wrapper.unmount()
  })
})

describe('Pelican SVG benchmark sandbox, gallery, and manual override', () => {
  const samplePelicanRun = (): IQDetectionRun => ({
    ...sampleRun(),
    id: 950,
    benchmark_type: 'pelican_svg',
    avg_score: 92,
    verdict: 'normal',
    answer_preview: '结构评分 92/100 · 40 图元 · 18 曲线 · 3 组动画 · 双轮已检出',
    samples: [
      {
        run_index: 1,
        account_id: 77,
        account_name: 'codex-team-01',
        account_type: 'oauth',
        protocol: 'codex_oauth_responses',
        ok: true,
        graded: true,
        score: 92,
        input_tokens: 90,
        output_tokens: 2400,
        reasoning_tokens: 1100,
        latency_ms: 18500,
        tps: 129.7,
        response_model: 'gpt-5.4-2026',
        answer_text: '结构评分 92/100 · 40 图元 · 18 曲线 · 3 组动画 · 双轮已检出',
        artifact_html:
          '<!DOCTYPE html><html><head><base href="https://evil.example/"><title>Pelican</title></head><body><svg viewBox="0 0 800 500"><circle cx="240" cy="340" r="60"/><circle cx="520" cy="340" r="60"/></svg></body></html>',
        pelican_eval: {
          score: 92,
          has_complete_html: true,
          has_svg: true,
          has_view_box: true,
          offline_compliant: true,
          primitive_count: 40,
          path_count: 16,
          curve_command_count: 18,
          group_count: 7,
          unique_color_count: 8,
          has_animation: true,
          animation_driver_count: 3,
          wheel_pair_detected: true,
          semantic_parts_detected: ['beak_pouch', 'bike_frame', 'pedal_crank', 'pelican', 'wing_body']
        }
      }
    ]
  })

  beforeEach(() => {
    Object.values(apiMocks).forEach((fn) => fn.mockReset())
    Object.values(storeMocks).forEach((fn) => fn.mockReset())
    routerMocks.query = {}

    const pelicanRun = samplePelicanRun()
    apiMocks.getIQDetectionOverview.mockResolvedValue({
      ...sampleOverview(),
      groups: [
        {
          ...sampleOverview().groups[0],
          latest_run: pelicanRun
        }
      ]
    })
    apiMocks.listIQDetectionRuns.mockResolvedValue({
      items: [pelicanRun],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1
    })
    apiMocks.runIQDetectionNow.mockResolvedValue({
      requested_groups: 1,
      executed_groups: 1,
      skipped_in_flight_groups: [],
      runs: [pelicanRun]
    })
  })

  it('injects strict offline CSP, late-cascade stage styles, viewport fitter, and strips base tags', () => {
    const srcdoc = buildSandboxedPelicanSrcdoc(
      '<!DOCTYPE html><html><head><base href="https://evil.test/"><title>T</title><style>svg{width:100%;height:auto;}</style></head><body><svg viewBox="0 0 100 100"></svg></body></html>'
    )
    expect(srcdoc).toContain(PELICAN_SANDBOX_CSP)
    expect(srcdoc).not.toContain('<base')
    expect(srcdoc).toContain('data-iq-stage')
    expect(srcdoc).toContain('data-iq-stage-fit')
    // Guard stage styles and fit script must be injected AFTER model <style> and before </head>
    const modelStylePos = srcdoc.indexOf('svg{width:100%;height:auto;}')
    const guardStylePos = srcdoc.indexOf('data-iq-stage>')
    const headClosePos = srcdoc.indexOf('</head>')
    expect(modelStylePos).toBeGreaterThan(-1)
    expect(guardStylePos).toBeGreaterThan(modelStylePos)
    expect(guardStylePos).toBeLessThan(headClosePos)
  })

  it('renders isolated sandboxed Pelican gallery via dedicated sandbox URL, delivers HTML over postMessage, opens detail preview/source, and supports quick benchmark override', async () => {
    const wrapper = mount(IQDetectionView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          BaseDialog: BaseDialogStub
        }
      }
    })
    await flushPromises()

    const gallery = wrapper.get('[data-testid="iq-pelican-gallery"]')
    expect(gallery.text()).toContain('92 分')
    expect(gallery.text()).toContain('40 图元')
    expect(gallery.text()).toContain('3 组动画')
    expect(gallery.text()).toContain('双轮 ✓')

    // Strictly verify sandbox has allow-scripts ONLY, NEVER allow-same-origin, and loads dedicated
    // sandbox host URL instead of srcdoc (avoiding parent nonce-CSP inheritance blocking inline scripts)
    const iframe = gallery.get('iframe')
    expect(iframe.attributes('sandbox')).toBe('allow-scripts')
    expect(iframe.attributes('sandbox')).not.toContain('allow-same-origin')
    expect(iframe.attributes('referrerpolicy')).toBe('no-referrer')
    expect(iframe.attributes('src')).toBe(getPelicanSandboxUrl())
    expect(iframe.attributes('srcdoc')).toBeUndefined()

    // Simulate sandbox host ready handshake -> parent posts compiled offline HTML exactly once
    const mockContentWindow = { postMessage: vi.fn() }
    Object.defineProperty(iframe.element, 'contentWindow', {
      configurable: true,
      value: mockContentWindow
    })
    window.dispatchEvent(
      new MessageEvent('message', {
        data: { type: PELICAN_SANDBOX_READY_EVENT },
        source: mockContentWindow as unknown as MessageEventSource
      })
    )
    expect(mockContentWindow.postMessage).toHaveBeenCalledTimes(1)
    const [postedPayload, targetOrigin] = mockContentWindow.postMessage.mock.calls[0]
    expect(targetOrigin).toBe('*')
    expect(postedPayload.type).toBe(PELICAN_SANDBOX_RENDER_EVENT)
    expect(postedPayload.html).toContain(PELICAN_SANDBOX_CSP)
    expect(postedPayload.html).toContain('data-iq-stage-fit')
    expect(postedPayload.html).not.toContain('<base')

    // Subsequent iframe load event does not double-deliver
    await iframe.trigger('load')
    expect(mockContentWindow.postMessage).toHaveBeenCalledTimes(1)

    // Inspect gallery item -> detail stage preview & source toggle
    await wrapper.get('[data-testid="iq-pelican-inspect-10"]').trigger('click')
    await flushPromises()
    const stage = wrapper.get('[data-testid="iq-pelican-detail-stage"]')
    expect(stage.get('iframe').attributes('sandbox')).toBe('allow-scripts')
    expect(stage.get('iframe').attributes('src')).toBe(getPelicanSandboxUrl())
    expect(stage.get('iframe').attributes('srcdoc')).toBeUndefined()
    await wrapper.get('[data-testid="iq-pelican-mode-source"]').trigger('click')
    expect(wrapper.get('[data-testid="iq-pelican-source-code"]').text()).toContain('<svg viewBox="0 0 800 500">')

    // Override manual benchmark selector to pelican_svg via custom Select popover and trigger run-all
    const benchSelect = wrapper.get('[data-testid="iq-run-benchmark-select"]')
    await benchSelect.get('.select-trigger').trigger('click')
    await flushPromises()
    const pelicanOpt = document.body.querySelector<HTMLElement>(
      '.select-dropdown-portal [data-option-value="pelican_svg"]'
    )
    expect(pelicanOpt).not.toBeNull()
    pelicanOpt!.click()
    await flushPromises()
    expect(benchSelect.attributes('data-value')).toBe('pelican_svg')

    await wrapper.get('[data-testid="iq-run-all-btn"]').trigger('click')
    await flushPromises()
    expect(apiMocks.runIQDetectionNow).toHaveBeenCalledWith({ benchmark_type: 'pelican_svg' })
    wrapper.unmount()
  })

  it('renders side-by-side Candy + Pelican cells + gallery and dispatches benchmark_types when both are enabled', async () => {
    const candyRun: IQDetectionRun = {
      ...sampleRun(),
      id: 960,
      benchmark_type: 'candy_logic',
      tests_count: 2,
      graded_count: 2,
      correct_count: 2
    }
    const pelicanRun = samplePelicanRun()

    apiMocks.getIQDetectionOverview.mockResolvedValue({
      ...sampleOverview(),
      config: {
        ...sampleConfig(),
        tests_per_group: 2,
        benchmark_type: 'candy_logic',
        benchmark_types: ['candy_logic', 'pelican_svg']
      },
      groups: [
        {
          ...sampleOverview().groups[0],
          // Even when candy_logic completed after pelican_svg (latest_run = candy_logic),
          // latest_runs_by_benchmark preserves both for side-by-side display & Pelican gallery.
          latest_run: candyRun,
          latest_runs_by_benchmark: {
            candy_logic: candyRun,
            pelican_svg: pelicanRun
          }
        }
      ]
    })

    const wrapper = mount(IQDetectionView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          BaseDialog: BaseDialogStub
        }
      }
    })
    await flushPromises()

    // Top bar pills show Candy (2 轮/组) and Pelican (1 轮/组), and manual select defaults to 'configured'
    expect(wrapper.text()).toContain('2 轮/组')
    expect(wrapper.text()).toContain('1 轮/组')
    const benchSelect = wrapper.get('[data-testid="iq-run-benchmark-select"]')
    expect(benchSelect.attributes('data-value')).toBe('configured')
    expect(benchSelect.text()).toContain('按分组配置')

    // Side-by-side table cells render both Candy accuracy (2/2) and Pelican score (92 分)
    expect(wrapper.get('[data-testid="iq-group-candy-detail-10"]').text()).toContain('2/2')
    expect(wrapper.get('[data-testid="iq-group-pelican-detail-10"]').text()).toContain('92 分')
    // Pelican gallery renders from latest_runs_by_benchmark.pelican_svg even though latest_run is candy_logic
    expect(wrapper.get('[data-testid="iq-pelican-gallery"]').text()).toContain('92 分')

    // Custom history filter Select triggers reload and reveals reset button
    const verdictSelect = wrapper.get('[data-testid="iq-history-verdict-filter"]')
    await verdictSelect.get('.select-trigger').trigger('click')
    await flushPromises()
    const warnOpt = document.body.querySelector<HTMLElement>(
      '.select-dropdown-portal [data-option-value="warning"]'
    )
    expect(warnOpt).not.toBeNull()
    warnOpt!.click()
    await flushPromises()
    expect(apiMocks.listIQDetectionRuns).toHaveBeenLastCalledWith(
      expect.objectContaining({ verdict: 'warning' }),
      expect.anything()
    )
    expect(wrapper.find('[data-testid="iq-history-reset-filters"]').exists()).toBe(true)

    // Clicking Run All in default 'configured' mode omits benchmark override so backend runs each group's benchmarks
    await wrapper.get('[data-testid="iq-run-all-btn"]').trigger('click')
    await flushPromises()
    expect(apiMocks.runIQDetectionNow).toHaveBeenCalledWith({})

    // Temporarily overriding manual select to 'both' sends explicit benchmark_types
    await benchSelect.get('.select-trigger').trigger('click')
    await flushPromises()
    const bothOpt = document.body.querySelector<HTMLElement>(
      '.select-dropdown-portal [data-option-value="both"]'
    )
    expect(bothOpt).not.toBeNull()
    bothOpt!.click()
    await flushPromises()
    await wrapper.get('[data-testid="iq-run-all-btn"]').trigger('click')
    await flushPromises()
    expect(apiMocks.runIQDetectionNow).toHaveBeenLastCalledWith({
      benchmark_types: ['candy_logic', 'pelican_svg']
    })
    wrapper.unmount()
  })

  it('renders mixed per-group benchmarks side by side with clear disabled markers and accurate mismatch detection', async () => {
    const candyRun: IQDetectionRun = {
      ...sampleRun(),
      id: 970,
      group_id: 10,
      group_name: 'Candy Pool',
      benchmark_type: 'candy_logic'
    }
    const pelicanRun: IQDetectionRun = {
      ...samplePelicanRun(),
      id: 971,
      group_id: 20,
      group_name: 'Pelican Pool',
      platform: 'anthropic',
      benchmark_type: 'pelican_svg'
    }

    apiMocks.getIQDetectionOverview.mockResolvedValue({
      config: {
        ...sampleConfig(),
        group_ids: [10, 20],
        group_benchmarks: {
          '10': ['candy_logic'],
          '20': ['pelican_svg']
        },
        benchmark_types: ['candy_logic', 'pelican_svg']
      },
      summary: {
        configured_count: 2,
        tested_count: 2,
        normal_count: 2,
        warning_count: 0,
        degraded_count: 0,
        error_count: 0,
        untested_count: 0,
        quarantined_count: 0
      },
      groups: [
        {
          group_id: 10,
          group_name: 'Candy Pool',
          platform: 'openai',
          configured_model: 'gpt-5.4',
          configured_benchmarks: ['candy_logic'],
          group_status: 'active',
          schedulable_account_count: 3,
          in_flight: false,
          latest_run: candyRun,
          latest_runs_by_benchmark: { candy_logic: candyRun }
        },
        {
          group_id: 20,
          group_name: 'Pelican Pool',
          platform: 'anthropic',
          configured_model: 'claude-opus-4-6',
          configured_benchmarks: ['pelican_svg'],
          group_status: 'active',
          schedulable_account_count: 2,
          in_flight: false,
          latest_run: pelicanRun,
          latest_runs_by_benchmark: { pelican_svg: pelicanRun }
        }
      ]
    })

    const wrapper = mount(IQDetectionView, {
      global: {
        stubs: {
          AppLayout: AppLayoutStub,
          BaseDialog: BaseDialogStub
        }
      }
    })
    await flushPromises()

    // Both groups satisfied their own configured benchmark -> NO false mismatch banner
    expect(wrapper.find('[data-testid="iq-benchmark-mismatch-bar"]').exists()).toBe(false)

    // Group 10 shows Candy run and Pelican "— 未启用"; Group 20 shows Candy "— 未启用" and Pelican score
    expect(wrapper.get('[data-testid="iq-group-candy-detail-10"]').text()).toContain('1/1')
    expect(wrapper.get('[data-testid="iq-group-pelican-disabled-10"]').text()).toContain('未启用')
    expect(wrapper.get('[data-testid="iq-group-candy-disabled-20"]').text()).toContain('未启用')
    expect(wrapper.get('[data-testid="iq-group-pelican-detail-20"]').text()).toContain('92 分')

    // Top bar pills show group counts for mixed benchmark configs
    expect(wrapper.text()).toContain('1 组')
    wrapper.unmount()
  })
})
