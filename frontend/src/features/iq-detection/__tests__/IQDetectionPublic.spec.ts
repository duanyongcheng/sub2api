import { readdirSync, readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { defineComponent, h, reactive } from 'vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import en from '@/i18n/locales/en'
import zh from '@/i18n/locales/zh'
import { routes } from '@/router'
import type { IQDetectionConfig } from '../types'
import type {
  IQDetectionPublicOverview,
  IQDetectionPublicRun
} from '../user/publicTypes'
import IQDetectionPublicView from '../user/IQDetectionPublicView.vue'
import IQDetectionPublicGroupSheet from '../user/IQDetectionPublicGroupSheet.vue'
import IQDetectionPublicTrend from '../user/IQDetectionPublicTrend.vue'
import IQDetectionSettingsPanel from '../IQDetectionSettingsPanel.vue'
import { formatProbability } from '../verdictMeta'
import {
  __resetIQDetectionVisibilityForTests,
  refreshIQDetectionVisibility,
  setIQDetectionVisibility,
  useIQDetectionVisibility
} from '../user/useIQDetectionVisibility'
import { isIQDetectionNotPublicError } from '../user/publicApi'
import GroupVerificationLayers from '../user/GroupVerificationLayers.vue'
import GroupVerificationPublicDrawer from '../user/GroupVerificationPublicDrawer.vue'
import { useGroupVerifications } from '../user/useGroupVerifications'
import {
  describePublicRunResult,
  fingerprintDotClasses,
  fingerprintPassed,
  fingerprintTextClasses,
  fingerprintTierClasses,
  formatFingerprintRate,
  publicFingerprintRates,
  publicFingerprintSlotClass,
  publicFingerprintTier,
  resolvePublicBenchmarks,
  resolvePublicFingerprintModels,
  resolvePublicGroupHealth,
  resolvePublicRunScore,
  toPublicRunDisplayVerdict
} from '../user/publicMeta'

const here = dirname(fileURLToPath(import.meta.url))
const read = (path: string) => readFileSync(resolve(here, path), 'utf8')

const publicApiMocks = vi.hoisted(() => ({
  getIQDetectionVisibility: vi.fn(),
  getIQDetectionPublicOverview: vi.fn(),
  listIQDetectionPublicRuns: vi.fn()
}))

const adminApiMocks = vi.hoisted(() => ({
  getIQDetectionConfig: vi.fn(),
  updateIQDetectionConfig: vi.fn(),
  getIQDetectionOverview: vi.fn(),
  listIQDetectionQuarantineLogs: vi.fn(),
  listIQDetectionRuns: vi.fn(),
  runIQDetectionNow: vi.fn(),
  fetchAllIQDetectionGroups: vi.fn(),
  fetchAllOpenAIGroups: vi.fn()
}))

const authState = vi.hoisted(() => ({
  value: null as null | { isAuthenticated: boolean; user: { id: number } | null }
}))

const storeMocks = vi.hoisted(() => ({
  showSuccess: vi.fn(),
  showError: vi.fn(),
  showWarning: vi.fn(),
  showInfo: vi.fn()
}))

vi.mock('../user/publicApi', async () => {
  const actual = await vi.importActual<typeof import('../user/publicApi')>('../user/publicApi')
  return { ...actual, ...publicApiMocks }
})

vi.mock('../api', () => adminApiMocks)

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => {
    if (!authState.value) throw new Error('no active pinia')
    return authState.value
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => storeMocks
}))

vi.mock('@/utils/format', () => ({
  formatRelativeTime: (d: string | null | undefined) => (d ? `rel(${d})` : 'never')
}))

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

const AppLayoutStub = { template: '<div data-testid="app-layout"><slot /></div>' }

const candyRun = (overrides: Partial<IQDetectionPublicRun> = {}): IQDetectionPublicRun => ({
  id: 501,
  group_id: 10,
  group_name: 'Codex Pro Pool',
  benchmark_type: 'candy_logic',
  requested_model: 'gpt-5.4',
  reasoning_effort: 'medium',
  tests_count: 3,
  graded_count: 3,
  correct_count: 2,
  avg_score: null,
  verdict: 'warning',
  avg_latency_ms: 4200,
  avg_tps: 120,
  started_at: '2026-11-20T08:00:00Z',
  completed_at: '2026-11-20T08:00:05Z',
  artifacts: [],
  ...overrides
})

const pelicanRun = (overrides: Partial<IQDetectionPublicRun> = {}): IQDetectionPublicRun => ({
  ...candyRun(),
  id: 777,
  benchmark_type: 'pelican_svg',
  tests_count: 1,
  graded_count: 1,
  correct_count: 1,
  avg_score: 88,
  verdict: 'normal',
  artifacts: [
    {
      html: '<!doctype html><html><body><svg viewBox="0 0 10 10"><circle r="4"/></svg></body></html>',
      score: 88,
      offline_compliant: true
    }
  ],
  ...overrides
})

const sampleOverview = (): IQDetectionPublicOverview => ({
  benchmark_types: ['candy_logic', 'pelican_svg'],
  interval_minutes: 720,
  model: 'gpt-5.4',
  reasoning_effort: 'medium',
  last_scheduled_at: '2026-11-20T08:00:00Z',
  groups: [
    {
      group_id: 10,
      group_name: 'Codex Pro Pool',
      platform: 'openai',
      health: 'warning',
      latest_runs_by_benchmark: {
        candy_logic: candyRun(),
        pelican_svg: pelicanRun()
      }
    },
    {
      group_id: 20,
      group_name: 'Fresh Pool',
      platform: 'openai',
      health: null,
      latest_runs_by_benchmark: {}
    }
  ]
})

const notPublicError = () => ({
  status: 403,
  code: 403,
  reason: 'IQ_DETECTION_NOT_PUBLIC',
  message: 'IQ detection is not public'
})

function mountView() {
  return mount(IQDetectionPublicView, {
    global: {
      stubs: { AppLayout: AppLayoutStub, RouterLink: RouterLinkStub }
    }
  })
}

function resetAll() {
  Object.values(publicApiMocks).forEach((fn) => fn.mockReset())
  Object.values(adminApiMocks).forEach((fn) => fn.mockReset())
  Object.values(storeMocks).forEach((fn) => fn.mockReset())
  authState.value = reactive({ isAuthenticated: true, user: { id: 7 } })
  __resetIQDetectionVisibilityForTests()
}

describe('User IQ detection route & navigation boundary', () => {
  it('registers /iq-detection as an authenticated, non-admin route', () => {
    const matched = routes.find((r) => r.path === '/iq-detection')
    expect(matched).toBeDefined()
    expect(matched?.name).toBe('UserIQDetection')
    expect(matched?.redirect).toBe('/monitor')
    expect(matched?.meta).toMatchObject({
      requiresAuth: true,
      requiresAdmin: false,
      titleKey: 'iqDetection.public.title'
    })
  })

  it('offers one monitor entry when either monitoring or verification is enabled', () => {
    const sidebar = read('../../../components/layout/AppSidebar.vue')
    const selfStart = sidebar.indexOf('function buildSelfGroups')
    const selfEnd = sidebar.indexOf('function finalizeGroups')
    const adminStart = sidebar.indexOf('const adminNavGroups = computed')
    const selfSection = sidebar.slice(selfStart, selfEnd)

    expect(selfSection).not.toContain("path: '/iq-detection'")
    expect(selfSection.match(/path: '\/monitor'/g)).toHaveLength(1)
    expect(selfSection).toContain('featureFlag: () => flagChannelMonitor() || flagIQDetectionPublic()')
    expect(sidebar.slice(adminStart)).not.toContain("path: '/iq-detection'")
    // Unknown must not count as visible (featureFlag treats undefined as shown).
    expect(sidebar).toContain('const flagIQDetectionPublic = () => iqDetectionPublic.value === true')
    expect(sidebar).toMatch(/onMounted\(\(\) => \{[\s\S]{0,200}?refreshIQDetectionVisibility\(\)/)
  })

  it('keeps the user page free of admin-only data and controls in source', () => {
    const files = readdirSync(resolve(here, '../user')).filter(name => /\.(vue|ts)$/.test(name))
      .map(name => read('../user/' + name))
    for (const src of files) {
      expect(src).not.toMatch(/runIQDetectionNow|updateIQDetectionConfig|\/admin\/iq-detection/)
      expect(src).not.toMatch(/quarantine|recovery_group_id|trigger_reason|reason_detail|restored_group_ids/i)
      expect(src).not.toMatch(/error_message|response_model|answer_preview|account_name|reasoning_tokens|output_tokens/)
      expect(src).not.toContain('allow-same-origin')
      expect(src).not.toContain('srcdoc')
    }
  })
})

describe('IQDetectionPublicView', () => {
  beforeEach(() => {
    resetAll()
    publicApiMocks.listIQDetectionPublicRuns.mockImplementation(
      async (params: { group_id: number; benchmark_type: string }) => ({
        items:
          params.benchmark_type === 'pelican_svg'
            ? [pelicanRun(), pelicanRun({ id: 776, avg_score: 40, verdict: 'degraded' })]
            : [candyRun(), candyRun({ id: 500, verdict: 'normal', correct_count: 3 }), candyRun({ id: 499, verdict: 'error', graded_count: 0, correct_count: 0 })],
        total: 3,
        page: 1,
        page_size: 24,
        pages: 1
      })
    )
  })

  it('never requests or renders quarantine data on the read-only route', async () => {
    publicApiMocks.getIQDetectionPublicOverview.mockResolvedValue({
      ...sampleOverview(),
      summary: { quarantined_count: 34 },
      config: { auto_quarantine_enabled: true, quarantine_group_id: 15 },
      quarantine_logs: [{ account_name: 'private-account', reason_detail: 'private-log' }]
    })
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.text()).toContain('Codex Pro Pool')
    expect(wrapper.html()).not.toMatch(/private-account|private-log|iq-quarantine|降智隔离/)
    for (const method of Object.values(adminApiMocks)) expect(method).not.toHaveBeenCalled()
  })

  it('renders methodology, per-group results, trends and sandboxed artwork without any action controls', async () => {
    publicApiMocks.getIQDetectionPublicOverview.mockResolvedValue(sampleOverview())
    const wrapper = mountView()
    await flushPromises()

    const about = wrapper.get('[data-testid="iq-public-about"]')
    expect(about.text()).toContain('gpt-5.4')
    expect(about.text()).toContain('medium')
    expect(about.text()).toContain('每 12 小时')
    expect(about.text()).toContain('逻辑推理题')
    expect(about.text()).toContain('鹈鹕 SVG 动画')

    expect(wrapper.get('[data-testid="iq-public-health-10"]').text()).toContain('部分波动')
    expect(wrapper.get('[data-testid="iq-public-result-10-candy_logic"]').text()).toBe('答对 2/3')
    expect(wrapper.get('[data-testid="iq-public-result-10-pelican_svg"]').text()).toBe('88 分')

    // Untested group: neutral health, a single "awaiting first check" line, no history fetch.
    expect(wrapper.get('[data-testid="iq-public-health-20"]').text()).toContain('尚未检测')
    expect(wrapper.get('[data-testid="iq-public-unchecked-20"]').text()).toContain('还没有检测记录')
    expect(wrapper.find('[data-testid="iq-public-row-20-candy_logic"]').exists()).toBe(false)
    const fetchedGroups = publicApiMocks.listIQDetectionPublicRuns.mock.calls.map((c) => c[0].group_id)
    expect(fetchedGroups).not.toContain(20)
    expect(publicApiMocks.listIQDetectionPublicRuns).toHaveBeenCalledWith(
      expect.objectContaining({ group_id: 10, benchmark_type: 'candy_logic', page_size: 24 }),
      expect.anything()
    )

    // Trend: oldest → newest, error runs drawn full height.
    const candyBars = wrapper
      .get('[data-testid="iq-public-trend-10-candy_logic"]')
      .findAll('[data-testid="iq-public-trend-bar"]')
    expect(candyBars).toHaveLength(3)
    expect(candyBars[0].attributes('style')).toContain('height: 100%')
    expect(candyBars[2].classes()).toContain('bg-amber-500')

    // Artwork: sandboxed iframe, scripts only, never same-origin.
    const iframes = wrapper.get('[data-testid="iq-public-gallery"]').findAll('iframe')
    expect(iframes).toHaveLength(1)
    expect(iframes[0].attributes('sandbox')).toBe('allow-scripts')
    expect(iframes[0].attributes('sandbox')).not.toContain('allow-same-origin')
    expect(iframes[0].attributes('srcdoc')).toBeUndefined()

    // Only view controls exist: refresh and local animation replay.
    const allowed = new Set(['iq-public-refresh', 'iq-public-art-replay'])
    for (const btn of wrapper.findAll('button')) {
      expect(allowed.has(btn.attributes('data-testid') ?? '')).toBe(true)
    }
    expect(wrapper.find('input').exists()).toBe(false)
    expect(wrapper.find('select').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('抽检全部')
    expect(wrapper.text()).not.toContain('检测配置')

    expect(useIQDetectionVisibility().iqDetectionPublic.value).toBe(true)
  })

  it('shows a calm not-public state on 403 IQ_DETECTION_NOT_PUBLIC and hides the sidebar entry', async () => {
    setIQDetectionVisibility(true)
    publicApiMocks.getIQDetectionPublicOverview.mockRejectedValue(notPublicError())
    const wrapper = mountView()
    await flushPromises()

    const disabled = wrapper.get('[data-testid="iq-public-disabled"]')
    expect(disabled.text()).toContain('检测结果暂未公开')
    expect(wrapper.find('[data-testid="iq-public-error"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid^="iq-public-group-"]').exists()).toBe(false)
    expect(wrapper.findAll('button')).toHaveLength(0)
    expect(wrapper.findComponent(RouterLinkStub).props('to')).toBe('/dashboard')
    expect(publicApiMocks.listIQDetectionPublicRuns).not.toHaveBeenCalled()
    expect(useIQDetectionVisibility().iqDetectionPublic.value).toBe(false)
  })

  it('switches to the not-public state when a history request is rejected mid-load', async () => {
    publicApiMocks.getIQDetectionPublicOverview.mockResolvedValue(sampleOverview())
    publicApiMocks.listIQDetectionPublicRuns.mockReset()
    publicApiMocks.listIQDetectionPublicRuns.mockRejectedValue(notPublicError())
    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.find('[data-testid="iq-public-disabled"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="iq-public-gallery"]').exists()).toBe(false)
  })

  it('shows a distinct error state with retry, then recovers', async () => {
    publicApiMocks.getIQDetectionPublicOverview
      .mockRejectedValueOnce({ status: 500, message: 'upstream exploded' })
      .mockResolvedValueOnce(sampleOverview())
    const wrapper = mountView()
    await flushPromises()

    const error = wrapper.get('[data-testid="iq-public-error"]')
    expect(error.attributes('role')).toBe('alert')
    expect(error.text()).toContain('检测结果加载失败')
    expect(wrapper.find('[data-testid="iq-public-disabled"]').exists()).toBe(false)

    await wrapper.get('[data-testid="iq-public-retry"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="iq-public-error"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="iq-public-group-10"]').exists()).toBe(true)
  })

  it('shows a loading state before data arrives', async () => {
    publicApiMocks.getIQDetectionPublicOverview.mockReturnValue(new Promise(() => {}))
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.get('[data-testid="iq-public-loading"]').attributes('role')).toBe('status')
  })

  it('shows the empty state when no visible group is monitored', async () => {
    publicApiMocks.getIQDetectionPublicOverview.mockResolvedValue({ ...sampleOverview(), groups: [] })
    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.get('[data-testid="iq-public-empty"]').text()).toContain('暂无可显示的分组')
    expect(wrapper.find('[data-testid="iq-public-gallery"]').exists()).toBe(false)
    expect(publicApiMocks.listIQDetectionPublicRuns).not.toHaveBeenCalled()
  })

  it('marks a benchmark that never ran for a tested group without drawing a trend', async () => {
    const data = sampleOverview()
    data.groups[0].latest_runs_by_benchmark = { candy_logic: candyRun() }
    publicApiMocks.getIQDetectionPublicOverview.mockResolvedValue(data)
    const wrapper = mountView()
    await flushPromises()

    const row = wrapper.get('[data-testid="iq-public-row-10-pelican_svg"]')
    expect(row.text()).toContain('尚未检测')
    expect(wrapper.find('[data-testid="iq-public-trend-10-pelican_svg"]').exists()).toBe(false)
    expect(publicApiMocks.listIQDetectionPublicRuns).toHaveBeenCalledTimes(1)
    // Pelican is enabled, so the gallery explains that no artwork exists yet.
    expect(wrapper.get('[data-testid="iq-public-gallery-empty"]').exists()).toBe(true)
  })

  it('displays per-group configured models and multi-model summary when groups span platforms', async () => {
    const multi = sampleOverview()
    multi.groups = [
      {
        ...multi.groups[0],
        platform: 'openai',
        configured_model: 'gpt-5.4'
      },
      {
        ...multi.groups[1],
        platform: 'anthropic',
        configured_model: 'claude-opus-4-6'
      }
    ]
    publicApiMocks.getIQDetectionPublicOverview.mockResolvedValue(multi)
    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.get('[data-testid="iq-public-about"]').text()).toContain('按分组独立配置（2 个模型）')
    expect(wrapper.get('[data-testid="iq-public-model-10"]').text()).toBe('gpt-5.4')
    expect(wrapper.get('[data-testid="iq-public-model-20"]').text()).toBe('claude-opus-4-6')
    expect(wrapper.get('[data-testid="iq-public-group-20"]').text()).toContain('Anthropic')
  })

  it('renders per-group configured benchmarks, fetches only enabled trends, and scopes Pelican gallery accordingly', async () => {
    const mixed: IQDetectionPublicOverview = {
      ...sampleOverview(),
      benchmark_types: ['candy_logic', 'pelican_svg'],
      groups: [
        {
          group_id: 10,
          group_name: 'Candy Only Group',
          platform: 'openai',
          configured_model: 'gpt-5.4',
          benchmark_types: ['candy_logic'],
          health: 'normal',
          latest_runs_by_benchmark: {
            candy_logic: candyRun({ group_id: 10, verdict: 'normal', correct_count: 3 }),
            // Even if an older pelican run exists historically, disabled benchmark is not shown for Group 10.
            pelican_svg: pelicanRun({ group_id: 10, group_name: 'Candy Only Group' })
          }
        },
        {
          group_id: 20,
          group_name: 'Pelican Only Group',
          platform: 'anthropic',
          configured_model: 'claude-opus-4-6',
          benchmark_types: ['pelican_svg'],
          health: 'normal',
          latest_runs_by_benchmark: {
            pelican_svg: pelicanRun({ id: 778, group_id: 20, group_name: 'Pelican Only Group', avg_score: 91 })
          }
        }
      ]
    }
    publicApiMocks.getIQDetectionPublicOverview.mockResolvedValue(mixed)

    const wrapper = mountView()
    await flushPromises()

    // Group 10 renders only candy_logic; Group 20 renders only pelican_svg
    expect(wrapper.find('[data-testid="iq-public-row-10-candy_logic"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="iq-public-row-10-pelican_svg"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="iq-public-row-20-candy_logic"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="iq-public-row-20-pelican_svg"]').exists()).toBe(true)

    // Trends fetched strictly for each group's configured benchmarks
    const trendPairs = publicApiMocks.listIQDetectionPublicRuns.mock.calls.map(
      (c) => `${c[0].group_id}:${c[0].benchmark_type}`
    )
    expect(trendPairs).toEqual(['10:candy_logic', '20:pelican_svg'])

    // Pelican gallery renders only Group 20's artwork (1 iframe)
    const gallery = wrapper.get('[data-testid="iq-public-gallery"]')
    expect(gallery.findAll('iframe')).toHaveLength(1)
    expect(gallery.text()).toContain('Pelican Only Group')
    expect(gallery.text()).not.toContain('Candy Only Group')
  })

  it('keeps the page usable when one history request fails', async () => {
    publicApiMocks.getIQDetectionPublicOverview.mockResolvedValue(sampleOverview())
    publicApiMocks.listIQDetectionPublicRuns.mockReset()
    publicApiMocks.listIQDetectionPublicRuns.mockImplementation(async (params: { benchmark_type: string }) => {
      if (params.benchmark_type === 'pelican_svg') throw { status: 500, message: 'boom' }
      return { items: [candyRun()], total: 1, page: 1, page_size: 24, pages: 1 }
    })
    const wrapper = mountView()
    await flushPromises()

    expect(wrapper.find('[data-testid="iq-public-trend-error-10-pelican_svg"]').exists()).toBe(true)
    expect(
      wrapper.get('[data-testid="iq-public-trend-10-candy_logic"]').findAll('[data-testid="iq-public-trend-bar"]')
    ).toHaveLength(1)
  })
})

describe('IQ detection visibility cache', () => {
  beforeEach(resetAll)

  it('stays hidden until the server confirms, then caches per user', async () => {
    const { iqDetectionPublic } = useIQDetectionVisibility()
    expect(iqDetectionPublic.value).toBe(false)

    publicApiMocks.getIQDetectionVisibility.mockResolvedValue({ enabled: true })
    await refreshIQDetectionVisibility()
    expect(iqDetectionPublic.value).toBe(true)
    await refreshIQDetectionVisibility()
    expect(publicApiMocks.getIQDetectionVisibility).toHaveBeenCalledTimes(1)

    publicApiMocks.getIQDetectionVisibility.mockResolvedValue({ enabled: false })
    await refreshIQDetectionVisibility(true)
    expect(iqDetectionPublic.value).toBe(false)
  })

  it('refetches for a different signed-in user and clears when signed out', async () => {
    const { iqDetectionPublic } = useIQDetectionVisibility()
    publicApiMocks.getIQDetectionVisibility.mockResolvedValue({ enabled: true })
    await refreshIQDetectionVisibility()
    expect(publicApiMocks.getIQDetectionVisibility).toHaveBeenCalledTimes(1)

    authState.value = reactive({ isAuthenticated: true, user: { id: 8 } })
    await refreshIQDetectionVisibility()
    expect(publicApiMocks.getIQDetectionVisibility).toHaveBeenCalledTimes(2)

    authState.value = reactive({ isAuthenticated: false, user: null })
    await refreshIQDetectionVisibility()
    expect(iqDetectionPublic.value).toBe(false)
    expect(publicApiMocks.getIQDetectionVisibility).toHaveBeenCalledTimes(2)
  })

  it('treats a failed lookup as hidden and retries next time', async () => {
    const { iqDetectionPublic } = useIQDetectionVisibility()
    publicApiMocks.getIQDetectionVisibility.mockRejectedValueOnce({ status: 0 })
    await refreshIQDetectionVisibility()
    expect(iqDetectionPublic.value).toBe(false)

    publicApiMocks.getIQDetectionVisibility.mockResolvedValueOnce({ enabled: true })
    await refreshIQDetectionVisibility()
    expect(iqDetectionPublic.value).toBe(true)
  })

  it('recognises the not-public rejection shape', () => {
    expect(isIQDetectionNotPublicError(notPublicError())).toBe(true)
    expect(isIQDetectionNotPublicError({ status: 403, reason: 'IQ_DETECTION_GROUP_NOT_VISIBLE' })).toBe(false)
    expect(isIQDetectionNotPublicError({ status: 500 })).toBe(false)
  })
})

describe('public fingerprint tiers', () => {
  const fingerprint = (
    passRate?: number,
    confidence?: number,
    verdict: IQDetectionPublicRun['verdict'] = 'normal',
    extra: Partial<IQDetectionPublicRun> = {}
  ) =>
    candyRun({
      benchmark_type: 'dubias_fingerprint',
      verdict,
      avg_score: 60,
      graded_count: 10,
      correct_count: 10,
      fingerprint_matched: verdict === 'normal',
      fingerprint_pass_rate: passRate,
      fingerprint_probability: confidence,
      ...extra
    })
  const legacyFingerprint = (
    confidence?: number,
    verdict: IQDetectionPublicRun['verdict'] = 'normal',
    extra: Partial<IQDetectionPublicRun> = {}
  ) =>
    fingerprint(undefined, confidence, verdict, {
      graded_count: 0,
      correct_count: 0,
      ...extra
    })
  const slotClasses = fingerprintTierClasses
  const dotClasses = fingerprintDotClasses
  const textClasses = fingerprintTextClasses

  it.each<[IQDetectionPublicRun | null | undefined, keyof typeof slotClasses]>([
    [null, 'empty'],
    [undefined, 'empty'],
    [fingerprint(0, 0.95, 'error'), 'error'],
    [fingerprint(0, 0.95, 'degraded'), 'failed'],
    [fingerprint(0, 0.95, 'warning'), 'failed'],
    [fingerprint(1, 1, 'degraded'), 'failed'],
    [fingerprint(1e-9, 1), 'failed'],
    [fingerprint(2e-9, 1), 'warning'],
    [fingerprint(0.9, 0.9), 'strong'],
    [fingerprint(1, 0.995), 'strong'],
    [fingerprint(0.8999999999999999, 0.8999999999999999), 'strong'],
    [fingerprint(1, 0.8996), 'mild'],
    [fingerprint(1, 0.899), 'mild'],
    [fingerprint(1, 0.75), 'mild'],
    [fingerprint(0.899, 0.95), 'mild'],
    [fingerprint(0.75, 0.95), 'mild'],
    [fingerprint(0.75, 0.75), 'mild'],
    [fingerprint(0.75, 0.75, 'warning'), 'mild'],
    [fingerprint(0.7499999999999999, 0.7499999999999999), 'mild'],
    [fingerprint(1, 0.7496), 'warning'],
    [fingerprint(1, 0.517), 'warning'],
    [fingerprint(1, 0.749), 'warning'],
    [fingerprint(0.749, 0.95), 'warning'],
    [fingerprint(0.5, 0.5), 'warning'],
    [fingerprint(1, 0), 'warning'],
    [fingerprint(0.0004, 0.95), 'warning'],
    // Uncalibrated Dubias "partial" runs (confidence omitted) must never be green.
    [fingerprint(1, undefined, 'normal', { fingerprint_decision: 'partial' }), 'warning'],
    [fingerprint(0.9, undefined, 'normal', { fingerprint_decision: 'partial' }), 'warning'],
    [fingerprint(0.75, undefined, 'warning', { fingerprint_decision: 'partial' }), 'warning'],
    [fingerprint(0.749, undefined), 'warning'],
    [fingerprint(0, undefined), 'failed'],
    // Fallback to correct_count / graded_count when fingerprint_pass_rate is omitted.
    [fingerprint(undefined, 0.95, 'normal', { graded_count: 4, correct_count: 3 }), 'mild'],
    [fingerprint(undefined, 0.95, 'normal', { graded_count: 4, correct_count: 4 }), 'strong'],
    [fingerprint(undefined, 0.95, 'warning', { graded_count: 4, correct_count: 0 }), 'failed'],
    // Legacy probability-only payloads (no passRate / graded_count === 0).
    [legacyFingerprint(0.95, 'normal', { fingerprint_matched: true }), 'strong'],
    [legacyFingerprint(0.9, 'normal', { fingerprint_matched: true }), 'strong'],
    [legacyFingerprint(0.75, 'normal', { fingerprint_matched: true }), 'mild'],
    [legacyFingerprint(0.95, 'normal', { fingerprint_matched: false }), 'warning'],
    [legacyFingerprint(0.95, 'warning'), 'warning'],
    [legacyFingerprint(0, 'normal'), 'warning'],
    // Legacy verdict-only payloads (neither metric present).
    [legacyFingerprint(undefined, 'normal'), 'strong'],
    [legacyFingerprint(undefined, 'normal', { fingerprint_matched: false }), 'warning'],
    [legacyFingerprint(undefined, 'warning'), 'warning'],
    [legacyFingerprint(undefined, 'degraded'), 'failed'],
    [legacyFingerprint(undefined, 'error', { fingerprint_matched: undefined }), 'error'],
    [legacyFingerprint(undefined, 'unknown' as IQDetectionPublicRun['verdict'], { fingerprint_matched: undefined }), 'error']
  ])('classifies fingerprint case %# from the weakest available metric', (run, tier) => {
    expect(publicFingerprintTier(run)).toBe(tier)
    expect(publicFingerprintSlotClass(run)).toBe(slotClasses[tier])
    if (run) expect(fingerprintPassed(run)).toBe(tier === 'strong' || tier === 'mild')
  })

  it('aligns formatFingerprintRate with tier boundaries and guards non-finite inputs', () => {
    expect(formatFingerprintRate(0.8996)).toBe('89.9%')
    expect(publicFingerprintTier(fingerprint(1, 0.8996))).toBe('mild')
    expect(formatFingerprintRate(0.8999999999999999)).toBe('90%')
    expect(publicFingerprintTier(fingerprint(1, 0.8999999999999999))).toBe('strong')

    expect(formatFingerprintRate(0.7496)).toBe('74.9%')
    expect(publicFingerprintTier(fingerprint(1, 0.7496))).toBe('warning')
    expect(formatFingerprintRate(0.7499999999999999)).toBe('75%')
    expect(publicFingerprintTier(fingerprint(1, 0.7499999999999999))).toBe('mild')

    expect(formatFingerprintRate(0.0004)).toBe('<0.1%')
    expect(publicFingerprintTier(fingerprint(0.0004, 0.95))).toBe('warning')
    expect(formatFingerprintRate(2e-9)).toBe('<0.1%')
    expect(formatFingerprintRate(1e-9)).toBe('0%')
    expect(formatFingerprintRate(0)).toBe('0%')
    expect(publicFingerprintTier(fingerprint(0, 0.95))).toBe('failed')

    expect(formatFingerprintRate(undefined)).toBe('—')
    expect(formatFingerprintRate(null)).toBe('—')
    expect(formatFingerprintRate(Number.NaN)).toBe('—')
    expect(formatFingerprintRate(Number.POSITIVE_INFINITY)).toBe('—')
    expect(formatProbability(Number.NaN)).toBe('—')
    expect(formatProbability(Number.POSITIVE_INFINITY)).toBe('—')
    expect(formatProbability(0.875)).toBe('87.5%')

    const nanRun = fingerprint(Number.NaN, Number.POSITIVE_INFINITY, 'normal', {
      avg_score: Number.NaN,
      graded_count: Number.POSITIVE_INFINITY,
      correct_count: Number.NaN
    })
    expect(publicFingerprintRates(nanRun)).toEqual({ passRate: null, confidence: null })
    expect(resolvePublicRunScore(nanRun)).toBeNull()
    expect(resolvePublicRunScore(candyRun({ graded_count: Number.POSITIVE_INFINITY, correct_count: 1 }))).toBeNull()
    expect(resolvePublicRunScore(candyRun({ graded_count: 3, correct_count: Number.NaN }))).toBeNull()
    expect(resolvePublicRunScore(pelicanRun({ avg_score: Number.NaN, artifacts: [{ html: '<svg/>', score: Number.NaN, offline_compliant: true }] }))).toBeNull()
  })

  const strong = fingerprint(1, 0.995)
  const mild = fingerprint(0.75, 0.95, 'warning')
  const warning = fingerprint(1, 0.517)
  const failed = fingerprint(0, 0.95, 'warning')
  const error = fingerprint(1, 1, 'error')
  const tierSummary = zh.iqDetection.fingerprint.tierSummary

  it.each([
    { tier: 'strong', run: strong, status: '匹配', text: 'text-ink-2', summary: tierSummary.strong },
    { tier: 'mild', run: mild, status: '基本匹配', text: 'text-ink-2', summary: tierSummary.mild },
    { tier: 'warning', run: warning, status: '波动', text: 'text-amber-700 dark:text-amber-400', summary: tierSummary.warning },
    { tier: 'failed', run: failed, status: '未通过', text: 'text-rose-600 dark:text-rose-400', summary: tierSummary.failed },
    { tier: 'error', run: error, status: '请求异常', text: 'text-ink-3', summary: tierSummary.error }
  ] as const)('aligns the $tier strip, header and tooltip', async ({ tier, run, status, text, summary }) => {
    const wrapper = mount(GroupVerificationLayers, {
      props: { verification: { group: sampleOverview().groups[0], benchmarks: ['dubias_fingerprint'], runs: [run] } }
    })
    const header = wrapper.get('[data-testid="fingerprint-status"]')
    expect(header.text()).toBe(status)
    expect(header.classes()).toEqual(expect.arrayContaining(text.split(' ')))
    expect(header.get('span').classes()).toEqual(expect.arrayContaining(dotClasses[tier].split(' ')))
    expect(wrapper.text()).toContain('深绿 双项≥90% · 浅绿 ≥75% · 黄 <75% · 红 0% · 灰 异常')
    const slot = wrapper.get('[data-testid="fingerprint-slot"][aria-label]')
    expect(slot.attributes('role')).toBe('img')
    expect(slot.classes()).toEqual(expect.arrayContaining(slotClasses[tier].split(' ')))
    const emptySlot = wrapper.findAll('[data-testid="fingerprint-slot"]')[0]
    expect(emptySlot.attributes('role')).toBeUndefined()
    await slot.trigger('mouseenter')
    const tip = wrapper.get('[role="tooltip"]')
    expect(tip.classes()).toContain('z-20')
    expect(tip.text().split(' · ')[1]).toBe(summary)
  })

  it.each([
    { runs: [], status: '尚未检测', dot: 'bg-ink-3' },
    { runs: [strong, mild], status: '基本匹配', dot: 'bg-emerald-400' },
    { runs: [mild, error, strong], status: '请求异常', dot: 'bg-ink-3' },
    { runs: [error, warning, mild], status: '波动', dot: 'bg-amber-400' },
    { runs: [warning, failed, error], status: '未通过', dot: 'bg-rose-500' }
  ])('uses the worst latest tier across strips for $status ($dot)', ({ runs, status, dot }) => {
    const models = runs.map((run, index) => ({ model: String(index), runs: [run, { ...failed, id: 500 }] }))
    const wrapper = mount(GroupVerificationLayers, {
      props: { verification: { group: sampleOverview().groups[0], benchmarks: ['dubias_fingerprint'], runs, models } }
    })
    const header = wrapper.get('[data-testid="fingerprint-status"]')
    expect(header.text()).toBe(status)
    expect(header.get('span').classes()).toContain(dot)
    if (!runs.length) expect(header.classes()).toContain('text-ink-3')
  })

  it.each([
    { verdict: 'degraded' as const, tone: 'bg-rose-500' },
    { verdict: 'warning' as const, tone: 'bg-amber-400' },
    { verdict: 'error' as const, tone: 'bg-ink-3' },
    { verdict: 'normal' as const, tone: 'bg-emerald-500' }
  ])('maps GroupVerificationLayers iqTone for $verdict to $tone', ({ verdict, tone }) => {
    const group = {
      ...sampleOverview().groups[0],
      latest_runs_by_benchmark: {
        candy_logic: candyRun({ verdict })
      }
    }
    const wrapper = mount(GroupVerificationLayers, {
      props: { verification: { group, benchmarks: ['dubias_fingerprint', 'candy_logic'], runs: [strong] } }
    })
    expect(wrapper.get('[data-testid="verification-iq"] > span:first-child').classes()).toContain(tone)
  })

  it.each([
    { tier: 'strong', run: strong, result: '匹配', color: textClasses.strong },
    { tier: 'mild', run: mild, result: '基本匹配', color: textClasses.mild },
    { tier: 'warning', run: warning, result: '波动', color: textClasses.warning },
    { tier: 'failed', run: failed, result: '未通过', color: textClasses.failed },
    { tier: 'error', run: error, result: '请求异常', color: textClasses.error }
  ] as const)('shows $result in non-inverted AA classes ($color) in the drawer', ({ run, result, color }) => {
    const drawer = mount(GroupVerificationPublicDrawer, {
      props: { verification: { group: sampleOverview().groups[0], benchmarks: ['dubias_fingerprint'], runs: [run] } },
      global: { stubs: { BaseDialog: { template: '<div><slot /></div>' } } }
    })
    const label = drawer.get('li .text-right > div:first-child')
    expect(label.text()).toBe(result)
    expect(label.classes()).toContain('font-semibold')
    expect(label.classes()).toEqual(expect.arrayContaining(color.split(' ')))
  })

  it('shows non-fingerprint verdict tone and safely handles unknown verdicts in the drawer', () => {
    const unknownFp = legacyFingerprint(undefined, 'bogus_verdict' as IQDetectionPublicRun['verdict'], {
      fingerprint_matched: undefined
    })
    const unknownCandy = candyRun({ verdict: 'bogus_verdict' as IQDetectionPublicRun['verdict'], graded_count: 0, correct_count: 0 })
    const group = {
      ...sampleOverview().groups[0],
      latest_runs_by_benchmark: {
        candy_logic: unknownCandy,
        pelican_svg: pelicanRun({ verdict: 'degraded', avg_score: 20 })
      }
    }
    const drawer = mount(GroupVerificationPublicDrawer, {
      props: {
        verification: {
          group,
          benchmarks: ['dubias_fingerprint', 'candy_logic', 'pelican_svg'],
          runs: [unknownFp]
        }
      },
      global: { stubs: { BaseDialog: { template: '<div><slot /></div>' } } }
    })

    // Fingerprint unknown verdict falls back to errorLabel without leaking i18n keys.
    const fpLabel = drawer.get('li .text-right > div:first-child')
    expect(fpLabel.text()).toBe('请求异常')
    expect(drawer.text()).not.toContain('bogus_verdict')

    // Non-fingerprint cards display verdict dot + label alongside score/result.
    const pelicanVerdict = drawer.get('[data-testid="verification-iq-verdict-pelican_svg"]')
    expect(pelicanVerdict.text()).toContain('疑似降智')
    expect(pelicanVerdict.classes()).toEqual(expect.arrayContaining(['text-rose-600', 'dark:text-rose-400']))
    expect(pelicanVerdict.get('span').classes()).toContain('bg-rose-500')
    expect(drawer.get('[data-testid="verification-iq-card-pelican_svg"]').text()).toContain('20 分')

    const candyVerdict = drawer.get('[data-testid="verification-iq-verdict-candy_logic"]')
    expect(candyVerdict.text()).toContain('尚未检测')
    expect(drawer.get('[data-testid="verification-iq-card-candy_logic"]').text()).toContain(zh.iqDetection.public.legend.error)
  })

  it('aligns IQDetectionPublicTrend classes, heights, titles, and aria-label for all 5 fingerprint tiers', () => {
    const fpRuns = [strong, mild, warning, failed, error].map((run, id) => ({ ...run, id }))
    const trend = mount(IQDetectionPublicTrend, {
      props: { runs: fpRuns, benchmarkLabel: '模型指纹', testKey: 'fp-tiers' }
    })
    const bars = trend.findAll('[data-testid="iq-public-trend-bar"]').reverse()
    expect(bars).toHaveLength(5)

    const expected = [
      { cls: slotClasses.strong, height: '99.5%', summary: tierSummary.strong, result: '匹配' },
      { cls: slotClasses.mild, height: '75%', summary: tierSummary.mild, result: '基本匹配' },
      { cls: slotClasses.warning, height: '51.7%', summary: tierSummary.warning, result: '波动' },
      { cls: slotClasses.failed, height: '14%', summary: tierSummary.failed, result: '未通过' },
      { cls: slotClasses.error, height: '100%', summary: tierSummary.error, result: '—' }
    ]
    expected.forEach((item, index) => {
      expect(bars[index].classes()).toEqual(expect.arrayContaining(item.cls.split(' ')))
      expect(bars[index].attributes('style')).toContain(`height: ${item.height}`)
      expect(bars[index].attributes('title')).toContain(`· ${item.summary} · ${item.result}`)
      expect(bars[index].attributes('title')).not.toContain('智商正常')
    })

    const aria = trend.get('[role="img"]').attributes('aria-label') ?? ''
    expect(aria).toContain('匹配 1')
    expect(aria).toContain('基本匹配 1')
    expect(aria).toContain('波动 1')
    expect(aria).toContain('未通过 1')
    expect(aria).toContain('请求异常 1')
    expect(aria).not.toContain('智商正常')
  })

  it('preserves candy_logic and pelican_svg trend styling while using unified display verdicts', () => {
    const runs = [strong, mild, warning, failed, error, candyRun(), pelicanRun()].map((run, id) => ({ ...run, id }))
    const trend = mount(IQDetectionPublicTrend, { props: { runs, benchmarkLabel: 'Test', testKey: 'tiers' } })
    const bars = trend.findAll('[data-testid="iq-public-trend-bar"]').reverse()
    const colors = [slotClasses.strong, slotClasses.mild, slotClasses.warning, slotClasses.failed,
      slotClasses.error, 'bg-amber-500', 'bg-emerald-500']
    expect(bars).toHaveLength(colors.length)
    colors.forEach((color, index) => expect(bars[index].classes()).toEqual(expect.arrayContaining(color.split(' '))))

    // Candy & pelican titles stay on standard IQ verdicts.
    expect(bars[5].attributes('title')).toContain('部分波动 · 答对 2/3')
    expect(bars[6].attributes('title')).toContain('智商正常 · 88 分')

    // Mixed-benchmark aria-label counts by display verdict (strong+mild+pelican=3 normal, warning+candy=2 warning, failed=1 degraded, error=1 error).
    const aria = trend.get('[role="img"]').attributes('aria-label') ?? ''
    expect(aria).toContain('智商正常 3')
    expect(aria).toContain('部分波动 2')
    expect(aria).toContain('疑似降智 1')
    expect(aria).toContain('请求异常 1')
  })

  it('aligns IQDetectionPublicGroupSheet health, row status, rates, and trend for dubias_fingerprint', () => {
    // Backend says health='normal' / verdict='normal', but 5-tier classifies confidence=0.517 as 'warning'.
    const group = {
      group_id: 42,
      group_name: 'Fingerprint Pool',
      platform: 'openai',
      configured_model: 'gpt-5.4',
      benchmark_types: ['dubias_fingerprint', 'candy_logic'],
      health: 'normal' as const,
      latest_runs_by_benchmark: {
        dubias_fingerprint: warning,
        candy_logic: candyRun({ verdict: 'normal', correct_count: 3, graded_count: 3 })
      }
    }
    expect(toPublicRunDisplayVerdict(warning)).toBe('warning')
    expect(toPublicRunDisplayVerdict(mild)).toBe('normal')
    expect(toPublicRunDisplayVerdict(failed)).toBe('degraded')
    expect(resolvePublicGroupHealth(group, ['dubias_fingerprint', 'candy_logic'])).toBe('warning')

    const sheet = mount(IQDetectionPublicGroupSheet, {
      props: {
        group,
        benchmarks: ['dubias_fingerprint', 'candy_logic'],
        trends: {
          dubias_fingerprint: { runs: [warning, mild, strong], state: 'ready' },
          candy_logic: { runs: [candyRun({ verdict: 'normal', correct_count: 3 })], state: 'ready' }
        }
      }
    })

    // Header health derives from worst public display verdict (warning from fingerprint).
    expect(sheet.get('[data-testid="iq-public-health-42"]').text()).toContain('部分波动')

    // Fingerprint row uses tier dot, tier text class, tier label, and formatted rates (never duplicated "波动 波动").
    const fpStatus = sheet.get('[data-testid="iq-public-status-42-dubias_fingerprint"]')
    expect(fpStatus.text()).toBe('波动')
    expect(fpStatus.classes()).toEqual(expect.arrayContaining(textClasses.warning.split(' ')))
    expect(fpStatus.get('span').classes()).toEqual(expect.arrayContaining(dotClasses.warning.split(' ')))
    expect(sheet.get('[data-testid="iq-public-result-42-dubias_fingerprint"]').text()).toBe('通过率 100% · 平均置信度 51.7%')

    // Trend bars align with 5-tier colors (oldest → newest: strong, mild, warning).
    const trendBars = sheet
      .get('[data-testid="iq-public-trend-42-dubias_fingerprint"]')
      .findAll('[data-testid="iq-public-trend-bar"]')
    expect(trendBars).toHaveLength(3)
    expect(trendBars[0].classes()).toEqual(expect.arrayContaining(slotClasses.strong.split(' ')))
    expect(trendBars[1].classes()).toEqual(expect.arrayContaining(slotClasses.mild.split(' ')))
    expect(trendBars[2].classes()).toEqual(expect.arrayContaining(slotClasses.warning.split(' ')))

    // Mild tier with backend verdict='warning' upgrades header health to 'normal' and shows '基本匹配'.
    const mildGroup = {
      ...group,
      health: 'warning' as const,
      latest_runs_by_benchmark: { dubias_fingerprint: mild }
    }
    expect(resolvePublicGroupHealth(mildGroup, ['dubias_fingerprint'])).toBe('normal')
    const mildSheet = mount(IQDetectionPublicGroupSheet, {
      props: {
        group: mildGroup,
        benchmarks: ['dubias_fingerprint'],
        trends: { dubias_fingerprint: { runs: [mild], state: 'ready' } }
      }
    })
    expect(mildSheet.get('[data-testid="iq-public-health-42"]').text()).toContain('智商正常')
    const mildStatus = mildSheet.get('[data-testid="iq-public-status-42-dubias_fingerprint"]')
    expect(mildStatus.text()).toBe('基本匹配')
    expect(mildStatus.classes()).toEqual(expect.arrayContaining(textClasses.mild.split(' ')))
    expect(mildStatus.get('span').classes()).toEqual(expect.arrayContaining(dotClasses.mild.split(' ')))
    expect(mildSheet.get('[data-testid="iq-public-result-42-dubias_fingerprint"]').text()).toBe('通过率 75% · 平均置信度 95%')
  })

  it('shows the fingerprint legend in standalone IQDetectionPublicView when dubias_fingerprint is enabled', async () => {
    resetAll()
    publicApiMocks.getIQDetectionPublicOverview.mockResolvedValue({
      ...sampleOverview(),
      benchmark_types: ['dubias_fingerprint', 'candy_logic'],
      groups: [
        {
          group_id: 10,
          group_name: 'FP Pool',
          platform: 'openai',
          health: 'normal',
          benchmark_types: ['dubias_fingerprint'],
          latest_runs_by_benchmark: { dubias_fingerprint: strong }
        }
      ]
    })
    publicApiMocks.listIQDetectionPublicRuns.mockResolvedValue({
      items: [strong],
      total: 1,
      page: 1,
      page_size: 24,
      pages: 1
    })
    const wrapper = mountView()
    await flushPromises()

    const fpLegend = wrapper.get('[data-testid="iq-public-fingerprint-legend"]')
    expect(fpLegend.text()).toContain('模型指纹')
    expect(fpLegend.text()).toContain('深绿 双项≥90% · 浅绿 ≥75% · 黄 <75% · 红 0% · 灰 异常')
  })
})

describe('public view helpers', () => {
  it('renders only public fingerprint evidence, with older runs left and the latest on the right', async () => {
    const run = candyRun({
      benchmark_type: 'dubias_fingerprint', fingerprint_prediction: '<img src=x>', fingerprint_family: 'openai',
      correct_count: 3, fingerprint_probability: 0.925, fingerprint_matched: true, fingerprint_decision: 'scored', verdict: 'normal'
    })
    const group = { ...sampleOverview().groups[0], interval_minutes: 5, fingerprint_mode: 'account_patrol' as const,
      benchmark_types: ['dubias_fingerprint'], latest_runs_by_benchmark: { dubias_fingerprint: run } }
    const benchmarks = resolvePublicBenchmarks({ groups: [group], benchmark_types: [] })
    expect(benchmarks).toEqual(['dubias_fingerprint'])
    expect(resolvePublicRunScore(run)).toBe(92.5)
    expect(describePublicRunResult(run).key).toBe('matched')
    const failed = { ...run, id: 500, fingerprint_matched: false, verdict: 'degraded' as const }
    expect(describePublicRunResult(failed).key).toBe('unmatched')
    const wrapper = mount(GroupVerificationLayers, { props: { verification: { group, benchmarks, runs: [run, failed] } } })
    const slots = wrapper.findAll('[data-testid="fingerprint-slot"]')
    expect(slots).toHaveLength(18)
    expect(slots.slice(0, 16).every(slot => slot.classes().includes('bg-surface-3'))).toBe(true)
    expect(slots[16].classes()).toContain('bg-rose-500')
    expect(slots[17].classes()).toContain('bg-emerald-700')
    expect(wrapper.text()).toContain('每格 5 分钟')
    expect(wrapper.find('[data-testid="verification-iq"]').exists()).toBe(false)
    await slots[17].trigger('mouseenter')
    expect(wrapper.get('[role="tooltip"]').text()).toContain('92.5%')
    expect(wrapper.find('img').exists()).toBe(false)
    await wrapper.setProps({ verification: { group: { ...group, interval_minutes: undefined }, benchmarks, runs: [] } })
    expect(wrapper.text()).toContain('手动抽检')
  })

  it('derives scores per benchmark and orders benchmarks canonically', () => {
    const fpRun = candyRun({ benchmark_type: 'dubias_fingerprint', verdict: 'normal', fingerprint_pass_rate: 0.95, fingerprint_probability: 0.875 })
    expect(resolvePublicRunScore(fpRun)).toBe(87.5)
    expect(publicFingerprintRates(fpRun)).toEqual({ passRate: 0.95, confidence: 0.875 })
    expect(publicFingerprintRates({ ...fpRun, fingerprint_pass_rate: undefined })).toEqual({ passRate: 2 / 3, confidence: 0.875 })
    expect(publicFingerprintRates({ ...fpRun, verdict: 'error' })).toEqual({ passRate: null, confidence: null })
    expect(describePublicRunResult(fpRun)).toEqual({ key: 'mildMatched', params: { passRate: 95, confidence: 87.5 } })
    expect(resolvePublicFingerprintModels({
      benchmark_models: { dubias_fingerprint: ['b', ' a '] },
      latest_runs_by_benchmark_model: { dubias_fingerprint: { c: fpRun, b: fpRun } }
    })).toEqual(['b', 'a', 'c'])
    expect(resolvePublicRunScore(candyRun({ graded_count: 4, correct_count: 3 }))).toBe(75)
    expect(resolvePublicRunScore(candyRun({ graded_count: 0 }))).toBeNull()
    expect(resolvePublicRunScore(pelicanRun({ avg_score: null }))).toBe(88)
    expect(
      resolvePublicBenchmarks({
        benchmark_types: ['pelican_svg', 'unknown'],
        groups: [{ ...sampleOverview().groups[0] }]
      })
    ).toEqual(['candy_logic', 'pelican_svg'])
  })

  it('fetches fingerprint history per probe model and renders one strip per model with rates', async () => {
    resetAll()
    setIQDetectionVisibility(true)
    const fp = (id: number, model: string, verdict: IQDetectionPublicRun['verdict'], completedAt: string, extra: Partial<IQDetectionPublicRun> = {}) =>
      candyRun({
        id, benchmark_type: 'dubias_fingerprint', requested_model: model, verdict, completed_at: completedAt,
        fingerprint_probability: 0.9, fingerprint_pass_rate: 0.95, fingerprint_matched: verdict === 'normal', ...extra
      })
    publicApiMocks.getIQDetectionPublicOverview.mockResolvedValue({
      ...sampleOverview(),
      groups: [{
        group_id: 10, group_name: 'Pool', platform: 'openai', health: 'normal', benchmark_types: ['dubias_fingerprint'],
        benchmark_models: { dubias_fingerprint: ['gpt-5.4', 'gpt-5.5'] }, benchmark_intervals: { dubias_fingerprint: 15 },
        latest_runs_by_benchmark: {}, latest_runs_by_benchmark_model: {}
      }]
    })
    publicApiMocks.listIQDetectionPublicRuns.mockImplementation(async (params: { model?: string }) => ({
      items: params.model === 'gpt-5.4'
        ? [fp(2, 'gpt-5.4', 'degraded', '2026-11-20T07:00:05Z'), fp(1, 'gpt-5.4', 'normal', '2026-11-20T08:00:05Z')]
        : [fp(3, 'gpt-5.5', 'error', '2026-11-20T08:30:05Z', { fingerprint_probability: undefined, fingerprint_pass_rate: undefined })],
      total: 2, page: 1, page_size: 18, pages: 1
    }))
    let state!: ReturnType<typeof useGroupVerifications>
    mount(defineComponent({ setup() { state = useGroupVerifications(); return () => h('div') } }))
    await flushPromises()
    await flushPromises()

    for (const model of ['gpt-5.4', 'gpt-5.5']) {
      expect(publicApiMocks.listIQDetectionPublicRuns).toHaveBeenCalledWith(
        { group_id: 10, benchmark_type: 'dubias_fingerprint', page_size: 18, model }, expect.anything()
      )
    }
    const verification = state.verifications.value[10]
    expect(verification.models?.map((item) => [item.model, item.runs.map((run) => run.id)])).toEqual([
      ['gpt-5.4', [1, 2]], ['gpt-5.5', [3]]
    ])
    expect(verification.runs.map((run) => run.id)).toEqual([3, 1, 2])

    const wrapper = mount(GroupVerificationLayers, { props: { verification } })
    const strips = wrapper.findAll('[data-testid="fingerprint-strip"]')
    expect(strips).toHaveLength(2)
    expect(wrapper.findAll('[data-testid="fingerprint-slot"]')).toHaveLength(36)
    expect(strips[0].get('[data-testid="fingerprint-strip-model"]').text()).toBe('gpt-5.4')
    expect(strips[0].get('[data-testid="fingerprint-strip-rates"]').text()).toBe('通过率 95% · 平均置信度 90%')
    const slotsA = strips[0].findAll('[data-testid="fingerprint-slot"]')
    expect(slotsA[17].classes()).toContain('bg-emerald-700')
    expect(slotsA[16].classes()).toContain('bg-rose-500')
    expect(strips[1].findAll('[data-testid="fingerprint-slot"]')[17].classes()).toContain('border-dashed')
    expect(wrapper.text()).toContain('每格 15 分钟')
    await slotsA[17].trigger('mouseenter')
    expect(wrapper.get('[role="tooltip"]').text()).toContain('gpt-5.4')
    expect(wrapper.get('[role="tooltip"]').text()).toContain('通过率 95%')

    const drawer = mount(GroupVerificationPublicDrawer, {
      props: { verification },
      global: { stubs: { BaseDialog: { props: ['show', 'title'], template: '<div><slot /></div>' } } }
    })
    expect(drawer.findAll('[data-testid="verification-model-section"]')).toHaveLength(2)
    expect(drawer.findAll('[data-testid="verification-run-rates"]')[0].text()).toBe('通过率 95% · 平均置信度 90%')
    expect(drawer.text()).toContain('gpt-5.5')
  })

  it('supports fingerprint-only presentation for an embedded public monitor card', () => {
    const group = sampleOverview().groups[0]
    const wrapper = mount(GroupVerificationLayers, {
      props: {
        fingerprintOnly: true,
        embeddedCard: true,
        verification: {
          group,
          benchmarks: ['dubias_fingerprint', 'candy_logic'],
          runs: [candyRun({ benchmark_type: 'dubias_fingerprint', correct_count: 3, fingerprint_matched: true, verdict: 'normal' })],
        },
      },
    })
    expect(wrapper.find('[data-testid="verification-fingerprint"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="verification-iq"]').exists()).toBe(false)
    expect(wrapper.findAll('[data-testid="fingerprint-slot"]')).toHaveLength(18)
    expect(wrapper.get('[data-testid="verification-fingerprint"]').classes()).toContain('px-0')
    expect(wrapper.get('[data-testid="verification-fingerprint"]').classes()).toContain('mt-3.5')
  })
})

describe('Admin "visible to users" switch', () => {
  beforeEach(() => {
    resetAll()
    authState.value = null
    adminApiMocks.fetchAllIQDetectionGroups.mockResolvedValue([])
    adminApiMocks.updateIQDetectionConfig.mockImplementation(async (cfg: IQDetectionConfig) => ({
      ...cfg,
      version: cfg.version + 1
    }))
  })

  const baseConfig = (): IQDetectionConfig => ({
    version: 3,
    enabled: false,
    auto_quarantine_enabled: false,
    quarantine_group_id: null,
    recovery_group_id: null,
    quarantine_duration_minutes: 180,
    quarantine_min_available: 10,
    interval_minutes: 720,
    group_ids: [10],
    model: 'gpt-5.4',
    reasoning_effort: 'medium',
    tests_per_group: 1,
    last_scheduled_at: null,
    updated_at: '2026-11-15T08:00:00Z',
    updated_by: 1,
    builtin_prompt: 'prompt'
  })

  it('defaults off when the field is missing and shows the /monitor link only after saving user_visible=true', async () => {
    const wrapper = mount(IQDetectionSettingsPanel, {
      props: { initialConfig: baseConfig() },
      global: { stubs: { RouterLink: RouterLinkStub } }
    })
    await flushPromises()

    const toggle = wrapper.get('[data-testid="iq-user-visible-toggle"]')
    expect(toggle.attributes('aria-checked')).toBe('false')
    expect(wrapper.get('[data-testid="iq-user-visible-section"]').text()).toContain('对用户公开')
    expect(wrapper.find('[data-testid="iq-user-visible-link"]').exists()).toBe(false)

    // Toggling without saving must not show the link yet.
    await toggle.trigger('click')
    expect(toggle.attributes('aria-checked')).toBe('true')
    expect(wrapper.find('[data-testid="iq-user-visible-link"]').exists()).toBe(false)

    await wrapper.get('[data-testid="iq-save-config-btn"]').trigger('click')
    await flushPromises()

    expect(adminApiMocks.updateIQDetectionConfig).toHaveBeenCalledTimes(1)
    expect((adminApiMocks.updateIQDetectionConfig.mock.calls[0][0] as IQDetectionConfig).user_visible).toBe(true)

    const link = wrapper.get('[data-testid="iq-user-visible-link"]')
    expect(wrapper.findComponent(RouterLinkStub).props('to')).toBe('/monitor')
    expect(link.text()).toContain('打开用户页面')
    expect(wrapper.get('[data-testid="iq-user-visible-section"]').text()).toContain('/monitor')
  })

  it('reflects a saved user_visible=true from the server with the user-page link and hides it after saving off', async () => {
    const wrapper = mount(IQDetectionSettingsPanel, {
      props: { initialConfig: { ...baseConfig(), user_visible: true } },
      global: { stubs: { RouterLink: RouterLinkStub } }
    })
    await flushPromises()
    expect(wrapper.get('[data-testid="iq-user-visible-toggle"]').attributes('aria-checked')).toBe('true')
    expect(wrapper.find('[data-testid="iq-user-visible-link"]').exists()).toBe(true)
    expect(wrapper.findComponent(RouterLinkStub).props('to')).toBe('/monitor')

    await wrapper.get('[data-testid="iq-user-visible-toggle"]').trigger('click')
    await wrapper.get('[data-testid="iq-save-config-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="iq-user-visible-link"]').exists()).toBe(false)
  })
})

describe('public i18n parity', () => {
  const flatten = (obj: Record<string, unknown>, prefix = ''): string[] =>
    Object.entries(obj).flatMap(([k, v]) =>
      v && typeof v === 'object' ? flatten(v as Record<string, unknown>, `${prefix}${k}.`) : [`${prefix}${k}`]
    )

  it('has identical zh/en keys for iqDetection.public and the admin switch', () => {
    const zhPublic = flatten((zh as any).iqDetection.public).sort()
    const enPublic = flatten((en as any).iqDetection.public).sort()
    expect(zhPublic.length).toBeGreaterThan(30)
    expect(enPublic).toEqual(zhPublic)
    expect(flatten(en.iqDetection.fingerprint).sort()).toEqual(flatten(zh.iqDetection.fingerprint).sort())
    expect(en.iqDetection.fingerprint.legend).toBe('Dark green both ≥90% · Light green ≥75% · Yellow <75% · Red 0% · Gray error')
    expect(en.iqDetection.fingerprint.mildMatched).toBe('Mostly matched')
    expect(en.iqDetection.fingerprint.errorLabel).toBe('Check error')
    expect(en.iqDetection.fingerprint.tierSummary.mild).toBe('Mild match (≥75%)')
    expect(en.iqDetection.public.result.mildMatched).toBe('Mostly matched')
    expect('mildSummary' in en.iqDetection.fingerprint).toBe(false)
    expect('mildSummary' in zh.iqDetection.fingerprint).toBe(false)
    for (const key of [
      'userVisibleSectionTitle',
      'userVisibleSectionHint',
      'userVisibleLabel',
      'userVisibleOpenLink'
    ]) {
      expect((zh as any).iqDetection.settings[key]).toBeTruthy()
      expect((en as any).iqDetection.settings[key]).toBeTruthy()
    }
  })
})
