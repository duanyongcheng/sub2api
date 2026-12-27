import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { reactive } from 'vue'
import type { MonitorFilter, MonitorMatrixGroupBy, MonitorSnapshot } from '@/api/channelMonitorV2'
import { coverage, health, metrics, row } from '@/features/channel-monitor-v2/__tests__/availabilityFixtures'
import ServiceStatusView from '../ServiceStatusView.vue'

const mocks = vi.hoisted(() => ({
  getSnapshot: vi.fn(),
  getMatrix: vi.fn(),
  getDimensions: vi.fn(),
  getErrors: vi.fn(),
  getAvailable: vi.fn(),
  getUserGroupRates: vi.fn(),
  replace: vi.fn(),
  auth: { isAdmin: false },
  hidden: false,
  query: {} as Record<string, string | string[] | undefined>,
}))
vi.mock('@/api/channelMonitorV2', () => ({
  getSnapshot: mocks.getSnapshot,
  getMatrix: mocks.getMatrix,
  getDimensions: mocks.getDimensions,
  getErrors: mocks.getErrors,
}))
vi.mock('@/api/groups', () => ({
  userGroupsAPI: {
    getAvailable: mocks.getAvailable,
    getUserGroupRates: mocks.getUserGroupRates,
  },
}))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => mocks.auth }))
vi.mock('vue-router', () => ({
  useRoute: () => ({ query: mocks.query }),
  useRouter: () => ({ replace: mocks.replace }),
}))
vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({
    t: (key: string, params?: Record<string, unknown>) =>
      params ? `${key} ${Object.values(params).join(' ')}` : key,
    locale: { value: 'en' },
  }),
}))

let wrapper: VueWrapper
function payload(overrides: Partial<MonitorSnapshot> = {}): MonitorSnapshot {
  return {
    config: { refresh_interval_seconds: 300 } as MonitorSnapshot['config'],
    coverage,
    metrics: metrics(),
    health: health(),
    trend: [],
    ...overrides,
  }
}

function mountView() {
  wrapper = mount(ServiceStatusView, {
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        ServiceChannelCard: {
          props: ['entry', 'rateMultiplier'],
          emits: ['details', 'verify-details'],
          template:
            '<article :data-state="entry.row.health.error_rate"><button data-testid="open-card" @click="$emit(\'details\')">{{ entry.row.group_name }} {{ rateMultiplier == null ? "" : rateMultiplier.toFixed(2) + "x" }}</button></article>',
        },
        MonitorTrendChart: { template: '<div data-testid="detail-trend" />' },
        ProviderIcon: { template: '<span />' },
        GroupVerificationLayers: { template: '<div data-testid="verification-layer" />' },
        BaseDialog: {
          props: ['show', 'title'],
          template: '<div v-if="show" role="dialog"><h3>{{ title }}</h3><slot /></div>',
        },
        ServiceErrorDistribution: {
          props: ['rows', 'admin', 'loading', 'error'],
          template: '<div data-testid="detail-errors" :data-admin="String(Boolean(admin))">{{ rows.length }} {{ error }}</div>',
        },
        LoadingSpinner: { template: '<span />' },
      },
    },
  })
  return flushPromises()
}

beforeEach(() => {
  vi.useFakeTimers()
  vi.resetAllMocks()
  mocks.auth = reactive({ isAdmin: false })
  mocks.hidden = false
  Object.defineProperty(document, 'hidden', { configurable: true, get: () => mocks.hidden })
  mocks.query = reactive({})
  mocks.replace.mockImplementation(async ({ query }) => {
    for (const key of Object.keys(mocks.query)) delete mocks.query[key]
    for (const [key, value] of Object.entries(query)) {
      if (value !== undefined) mocks.query[key] = value as string | string[]
    }
  })
  mocks.getSnapshot.mockResolvedValue(payload())
  mocks.getMatrix.mockImplementation(async (_filter: MonitorFilter, groupBy: MonitorMatrixGroupBy) => ({
    coverage,
    group_by: groupBy,
    items: [
      row({
        metrics: { ...metrics(), output_tps: 32.9 },
        health: health(),
        group_name: 'DeepSeek group',
      }),
    ],
  }))
  mocks.getDimensions.mockResolvedValue({
    platforms: [
      { value: 'deepseek', label: 'DeepSeek', request_count: 1 },
      { value: 'kimi', label: 'Kimi', request_count: 0 },
    ],
    groups: [],
    models: [],
  })
  mocks.getErrors.mockResolvedValue({ coverage, items: [] })
  mocks.getAvailable.mockResolvedValue([{ id: 7, rate_multiplier: 1.2 }])
  mocks.getUserGroupRates.mockResolvedValue({ 7: 0.05 })
})

afterEach(() => {
  wrapper?.unmount()
  vi.useRealTimers()
})

describe('simplified service monitor', () => {
  it('defaults to 90m, emits shell refresh on mount, and uses one polling interval', async () => {
    await mountView()
    expect(mocks.getSnapshot).toHaveBeenCalledWith(
      expect.objectContaining({ range: '90m', platforms: [] }),
      false,
      expect.any(AbortSignal),
    )
    expect(wrapper.find('[data-service-range="90m"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.emitted('refresh')).toHaveLength(1)
    expect(vi.getTimerCount()).toBe(1)
    await wrapper.get('[data-testid="service-refresh"]').trigger('click')
    await flushPromises()
    expect(wrapper.emitted('refresh')).toHaveLength(2)
  })

  it('always queries range-wide snapshot with platforms: [] even on deep-link ?platform=... and 5m auto-refresh', async () => {
    mocks.query = reactive({ platform: 'deepseek', range: '24h' })
    await mountView()
    expect(mocks.getSnapshot).toHaveBeenCalledTimes(1)
    expect(mocks.getSnapshot).toHaveBeenLastCalledWith(
      { range: '24h', platforms: [], groupIds: [], models: [] },
      false,
      expect.any(AbortSignal),
    )

    await vi.advanceTimersByTimeAsync(300_000)
    await flushPromises()
    expect(mocks.getSnapshot).toHaveBeenCalledTimes(2)
    expect(mocks.getSnapshot).toHaveBeenLastCalledWith(
      { range: '24h', platforms: [], groupIds: [], models: [] },
      false,
      expect.any(AbortSignal),
    )
  })

  it('switches ranges and provider chips through the route query', async () => {
    await mountView()
    await wrapper.get('[data-service-platform="deepseek"]').trigger('click')
    await wrapper.get('[data-service-range="7d"]').trigger('click')
    await flushPromises()
    expect(mocks.replace).toHaveBeenLastCalledWith(
      expect.objectContaining({
        query: expect.objectContaining({ range: '7d', platform: 'deepseek' }),
      }),
    )
    expect(mocks.getSnapshot).toHaveBeenLastCalledWith(
      { range: '7d', platforms: [], groupIds: [], models: [] },
      false,
      expect.any(AbortSignal),
    )
    expect(mocks.getMatrix).toHaveBeenLastCalledWith(
      { range: '7d', platforms: [], groupIds: [], models: [] },
      'platform_group_model',
      false,
      expect.any(AbortSignal),
    )
  })

  it('excludes ungrouped and zero-ID rows so they never leak platform-wide errors or models', async () => {
    mocks.getMatrix.mockImplementation(async (_filter: MonitorFilter, groupBy: MonitorMatrixGroupBy) => ({
      coverage,
      group_by: groupBy,
      items: [
        row({ platform: 'deepseek', group_id: 7, group_name: 'Valid group' }),
        row({ platform: 'deepseek', group_id: 0, group_name: 'Zero group' }),
        row({ platform: 'deepseek', group_id: undefined, group_name: 'Missing group' }),
      ],
    }))
    await mountView()
    expect(wrapper.findAll('article')).toHaveLength(1)
    expect(wrapper.text()).toContain('Valid group')
    expect(wrapper.text()).not.toContain('Zero group')
    expect(wrapper.text()).not.toContain('Missing group')
    expect(wrapper.get('[data-service-platform="all"]').text()).toContain('1')
  })

  it('updates an open drawer live when matrix refreshes and closes it if the channel vanishes', async () => {
    let currentCoverage = { ...coverage }
    let currentItems = [
      row({
        group_id: 7,
        group_name: 'DeepSeek group',
        metrics: metrics(0.01),
        health: health('healthy'),
      }),
    ]
    mocks.getMatrix.mockImplementation(async (_filter: MonitorFilter, groupBy: MonitorMatrixGroupBy) => ({
      coverage: currentCoverage,
      group_by: groupBy,
      items: groupBy === 'platform_group' ? currentItems : [],
    }))

    await mountView()
    await wrapper.get('[data-testid="open-card"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="dialog"]').text()).toContain('99.00%')
    expect(mocks.getErrors).toHaveBeenCalledTimes(1)

    currentCoverage = { ...coverage, data_through: '2026-10-01T00:15:00Z' }
    currentItems = [
      row({
        group_id: 7,
        group_name: 'DeepSeek group',
        metrics: metrics(0.25),
        health: health('critical'),
      }),
    ]
    await wrapper.get('[data-testid="service-refresh"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="dialog"]').text()).toContain('75.00%')
    expect(mocks.getErrors).toHaveBeenCalledTimes(2)

    currentCoverage = { ...coverage, data_through: '2026-10-01T00:20:00Z' }
    currentItems = [
      row({
        group_id: 99,
        group_name: 'Replacement group',
        metrics: metrics(0.01),
        health: health('healthy'),
      }),
    ]
    await wrapper.get('[data-testid="service-refresh"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
  })

  it('keeps all provider chip counts when a provider is selected', async () => {
    mocks.getMatrix.mockImplementation(async (_filter: MonitorFilter, groupBy: MonitorMatrixGroupBy) => ({
      coverage,
      group_by: groupBy,
      items: [
        row({ platform: 'openai', group_id: 1, group_name: 'OpenAI' }),
        row({ platform: 'openai', group_id: 2, group_name: 'OpenAI 2' }),
        row({ platform: 'anthropic', group_id: 3, group_name: 'Anthropic' }),
      ],
    }))
    await mountView()
    expect(wrapper.get('[data-service-platform="all"]').text()).toContain('3')
    expect(wrapper.get('[data-service-platform="openai"]').text()).toContain('2')
    expect(wrapper.get('[data-service-platform="anthropic"]').text()).toContain('1')

    const matrixCalls = mocks.getMatrix.mock.calls.length
    await wrapper.get('[data-service-platform="openai"]').trigger('click')
    await flushPromises()
    expect(mocks.getMatrix).toHaveBeenCalledTimes(matrixCalls)
    expect(wrapper.get('[data-service-platform="all"]').text()).toContain('3')
    expect(wrapper.get('[data-service-platform="anthropic"]').text()).toContain('1')
    expect(wrapper.findAll('[data-testid="provider-section"]')).toHaveLength(1)
  })

  it('filters warning and critical cards with the issues toggle', async () => {
    mocks.getMatrix.mockImplementation(async (_filter: MonitorFilter, groupBy: MonitorMatrixGroupBy) => ({
      coverage,
      group_by: groupBy,
      items: [
        row({ group_name: 'Healthy' }),
        row({ group_id: 8, group_name: 'Warning', health: health('warning') }),
      ],
    }))
    await mountView()
    expect(wrapper.findAll('article')).toHaveLength(2)
    await wrapper.get('[data-testid="service-issues-only"]').trigger('click')
    expect(wrapper.findAll('article')).toHaveLength(1)
    expect(wrapper.get('[data-testid="service-issues-only"]').attributes('aria-pressed')).toBe('true')
  })

  it('keeps unknown availability and cache neutral and displays output TPS', async () => {
    mocks.getSnapshot.mockResolvedValue(payload({ health: health('unknown') }))
    mocks.getMatrix.mockImplementation(async (_filter: MonitorFilter, groupBy: MonitorMatrixGroupBy) => ({
      coverage,
      group_by: groupBy,
      items: [row({ health: health('unknown'), metrics: { ...metrics(), output_tps: 32.9 } })],
    }))
    await mountView()
    expect(wrapper.get('[data-testid="service-availability"]').text()).toContain('—')
    expect(wrapper.get('[data-testid="service-cache-rate"]').text()).toContain('—')
    expect(wrapper.get('[data-state="unknown"]').exists()).toBe(true)
  })

  it('passes the effective user group rate, forwards admin flag, and loads scoped errors only when a card opens', async () => {
    mocks.auth.isAdmin = true
    await mountView()
    expect(wrapper.get('[data-testid="open-card"]').text()).toContain('0.05x')
    expect(mocks.getErrors).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="open-card"]').trigger('click')
    await flushPromises()
    expect(mocks.getErrors).toHaveBeenCalledWith(
      { range: '90m', platforms: ['deepseek'], groupIds: [7], models: [] },
      true,
      expect.any(AbortSignal),
    )
    expect(wrapper.find('[role="dialog"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="detail-errors"]').attributes('data-admin')).toBe('true')
  })

  it('continues rendering when both optional group rate requests fail', async () => {
    mocks.getAvailable.mockRejectedValue(new Error('unavailable'))
    mocks.getUserGroupRates.mockRejectedValue(new Error('unavailable'))
    await mountView()
    expect(wrapper.get('[data-testid="open-card"]').text()).not.toContain('0.05x')
    expect(wrapper.find('article').exists()).toBe(true)
  })

  it('keeps cards visible when the optional model matrix fails', async () => {
    mocks.getMatrix.mockImplementation(async (_filter: MonitorFilter, groupBy: MonitorMatrixGroupBy) => {
      if (groupBy === 'platform_group_model') throw new Error('model matrix unavailable')
      return { coverage, group_by: groupBy, items: [row()] }
    })
    await mountView()
    expect(wrapper.find('article').exists()).toBe(true)
    expect(wrapper.find('[data-testid="service-primary-error"]').exists()).toBe(false)
  })
})
