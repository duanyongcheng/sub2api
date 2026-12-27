import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { PublicGroupVerificationData } from '@/features/iq-detection/user/publicTypes'
import { availabilityTone, monitorRowKey, type AvailabilityEntry } from '../monitorAvailability'
import { coverage, health, metrics, row } from './availabilityFixtures'
import ServiceChannelCard from '../ServiceChannelCard.vue'
import ServiceChannelDetailDrawer from '../ServiceChannelDetailDrawer.vue'

const getErrors = vi.hoisted(() => vi.fn())
vi.mock('@/api/channelMonitorV2', async (importOriginal) => ({
  ...await importOriginal<typeof import('@/api/channelMonitorV2')>(),
  getErrors,
}))

vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({
    t: (key: string, params?: Record<string, unknown>) =>
      `${key}${params ? ` ${Object.values(params).join(' ')}` : ''}`,
    locale: { value: 'en' },
  }),
}))

describe('ServiceChannelCard', () => {
  const verification: PublicGroupVerificationData = {
    group: {
      group_id: 7,
      group_name: 'Public group',
      platform: 'openai',
      health: null,
      latest_runs_by_benchmark: {},
    },
    benchmarks: ['dubias_fingerprint'],
    runs: [],
  }

  function buildEntry(overrides: Partial<AvailabilityEntry> = {}): AvailabilityEntry {
    const baseRow = row({
      metrics: { ...metrics(), output_tps: 32.9, cache_rate: 0.42 },
      health: health(),
      group_name: 'Public group',
    })
    return {
      row: baseRow,
      key: monitorRowKey(baseRow),
      children: [],
      dataBuckets: 1,
      ...overrides,
    }
  }

  function mountCard(overrides: Record<string, unknown> = {}) {
    return mount(ServiceChannelCard, {
      props: {
        entry: buildEntry(),
        coverage,
        rangeLabel: '90m',
        rateMultiplier: 0.05,
        ...overrides,
      },
      global: {
        stubs: {
          ProviderIcon: { template: '<span />' },
          Icon: { template: '<span />' },
          AvailabilityTimeline: { template: '<button type="button" data-testid="timeline" />' },
          GroupVerificationLayers: {
            props: ['fingerprintOnly', 'embeddedCard'],
            emits: ['verify-details'],
            template:
              '<button type="button" data-testid="fingerprint" @click="$emit(\'verify-details\', 7)">{{ fingerprintOnly }}</button>',
          },
        },
      },
    })
  }

  beforeEach(() => {
    vi.clearAllMocks()
    getErrors.mockResolvedValue({ coverage, items: [] })
  })

  it('renders the user multiplier, emerald healthy headline, and output TPS without TPM fallback', () => {
    const wrapper = mountCard()
    expect(wrapper.text()).toContain('0.05')
    expect(wrapper.text()).toContain('32.9 tok/s')

    const headline = wrapper.get('[data-testid="service-channel-availability"]')
    expect(headline.classes()).toContain('text-emerald-600')
    expect(headline.classes()).toContain('dark:text-emerald-400')
    expect(headline.get('span').classes()).toContain('text-ink-3')

    const noOutputSpeed = mountCard({
      entry: buildEntry({
        row: row({
          metrics: { ...metrics(), output_tps: null, tpm: 6000, cache_rate: 0.5 },
          health: health('warning'),
          group_name: 'Public group',
        }),
      }),
    })
    expect(noOutputSpeed.get('[data-testid="service-channel-availability"]').classes()).toContain('text-amber-600')
    expect(noOutputSpeed.get('[data-testid="service-channel-speed"]').text()).toBe('—')
    expect(noOutputSpeed.get('[data-testid="service-channel-speed"]').classes()).toContain('text-ink-3')
    expect(noOutputSpeed.get('[data-testid="service-channel-speed"]').classes()).toContain('font-semibold')
    expect(noOutputSpeed.get('[data-testid="service-channel-ttft"]').classes()).toContain('text-ink')
    expect(noOutputSpeed.get('[data-testid="service-channel-cache"]').classes()).toContain('text-ink')
  })

  it('uses semantic surface/ink tokens for unknown availabilityTone to avoid bright-white dark-mode bars', () => {
    expect(availabilityTone.unknown).toEqual({
      dot: 'bg-ink-3',
      bar: 'bg-surface-3 ring-1 ring-inset ring-edge',
      value: 'text-ink-3',
      pill: 'bg-surface-3 text-ink-2',
      ring: '',
    })
  })

  it('exposes a keyboard-accessible title button with zero nested interactive controls', async () => {
    const wrapper = mountCard({ verification })
    const article = wrapper.get('article')
    expect(article.attributes('role')).toBeUndefined()
    expect(article.attributes('tabindex')).toBeUndefined()
    expect(article.classes()).toContain('focus-within:ring-2')
    expect(wrapper.findAll('button button')).toHaveLength(0)

    const openButton = wrapper.get('button[data-testid="service-channel-open"]')
    expect(openButton.attributes('aria-label')).toContain('channelMonitorV2.availability.openGroup Public group')
    await openButton.trigger('click')
    expect(wrapper.emitted('details')).toEqual([[]])
  })

  it('renders unknown availability as dashes and keeps fingerprint interaction isolated', async () => {
    const unknownRow = row({ health: health('unknown'), metrics: metrics() })
    const wrapper = mountCard({
      entry: { row: unknownRow, key: monitorRowKey(unknownRow), children: [], dataBuckets: 0 },
      verification,
    })
    expect(wrapper.get('[data-testid="service-channel-availability"]').text()).toBe('—')
    expect(wrapper.get('[data-testid="service-channel-ttft"]').classes()).toContain('text-ink-3')
    expect(wrapper.get('[data-testid="service-channel-speed"]').classes()).toContain('text-ink-3')
    expect(wrapper.get('[data-testid="service-channel-cache"]').classes()).toContain('text-ink-3')
    expect(wrapper.find('[data-testid="fingerprint"]').exists()).toBe(true)
    await wrapper.get('[data-testid="fingerprint"]').trigger('click')
    expect(wrapper.emitted('verify-details')).toEqual([[7]])
  })

  it('keeps timeline interaction inside the card and opens details on card body click', async () => {
    const wrapper = mountCard()
    await wrapper.get('[data-testid="timeline"]').trigger('click')
    expect(wrapper.emitted('details')).toBeUndefined()
    await wrapper.get('article').trigger('click')
    expect(wrapper.emitted('details')).toEqual([[]])
  })

  it('renders a single drawer title, localizes __other__, blanks unknown child metrics, forwards admin, and reloads on updates', async () => {
    const parent = row({ group_id: 7, group_name: 'DeepSeek VIP' })
    const children = [
      row({ group_id: 7, model: '__other__', health: health('healthy'), metrics: { ...metrics(), output_tps: 18.4, cache_rate: 0.2 } }),
      row({ group_id: 7, model: 'deepseek-reasoner', health: health('healthy'), metrics: { ...metrics(), output_tps: 24.0, cache_rate: 0.35 } }),
      row({ group_id: 7, model: 'deepseek-chat', health: health('critical'), metrics: { ...metrics(0.4), output_tps: 40.2, cache_rate: 0.5 } }),
      row({ group_id: 7, model: 'deepseek-r1-zero', health: health('unknown'), metrics: { ...metrics(0), output_tps: 15.0, cache_rate: 0 } }),
    ]
    const entry: AvailabilityEntry = {
      row: parent,
      key: monitorRowKey(parent),
      children,
      dataBuckets: 1,
    }
    const wrapper = mount(ServiceChannelDetailDrawer, {
      props: {
        show: true,
        entry,
        coverage,
        rangeLabel: '90m',
        appliedRange: '90m',
        isAdmin: true,
        rateMultiplier: 0.05,
        verification,
      },
      global: {
        stubs: {
          BaseDialog: {
            props: ['show', 'title'],
            template:
              '<div v-if="show" role="dialog"><div class="modal-header"><h3>{{ title }}</h3></div><div class="modal-body"><slot /></div></div>',
          },
          ProviderIcon: { template: '<span />' },
          Icon: { template: '<span />' },
          MonitorTrendChart: { template: '<div />' },
          ServiceErrorDistribution: {
            name: 'ServiceErrorDistribution',
            props: ['rows', 'admin', 'loading', 'error', 'rangeLabel'],
            template: '<div data-testid="drawer-errors" :data-admin="String(Boolean(admin))" />',
          },
          GroupVerificationLayers: {
            emits: ['verify-details'],
            template: '<button data-testid="drawer-verify" @click="$emit(\'verify-details\', 7)" />',
          },
        },
      },
    })
    await flushPromises()

    expect(wrapper.get('.modal-header h3').text()).toBe('DeepSeek VIP')
    expect(wrapper.find('.modal-body h2').exists()).toBe(false)
    expect(wrapper.get('[data-testid="service-detail-meta"]').text()).not.toContain('DeepSeek VIP')
    expect(wrapper.get('[data-testid="service-detail-meta"]').text()).toContain('DeepSeek')
    expect(wrapper.get('[data-testid="drawer-errors"]').attributes('data-admin')).toBe('true')

    const rows = wrapper.findAll('[data-testid="service-detail-models"] tbody tr')
    expect(rows.map(tr => tr.findAll('td')[0].text())).toEqual([
      'deepseek-chat',
      'deepseek-reasoner',
      'channelMonitorV2.otherModels',
      'deepseek-r1-zero',
    ])
    expect(wrapper.text()).not.toContain('__other__')
    expect(rows[3].findAll('td').map(td => td.text())).toEqual([
      'deepseek-r1-zero',
      '—',
      '—',
      '—',
      '—',
    ])

    expect(getErrors).toHaveBeenCalledTimes(1)
    expect(getErrors).toHaveBeenLastCalledWith(
      { range: '90m', platforms: ['deepseek'], groupIds: [7], models: [] },
      true,
      expect.any(AbortSignal),
    )

    await wrapper.setProps({
      coverage: { ...coverage, data_through: '2026-10-01T00:15:00Z' },
      appliedRange: '24h',
    })
    await flushPromises()
    expect(getErrors).toHaveBeenCalledTimes(2)
    expect(getErrors).toHaveBeenLastCalledWith(
      { range: '24h', platforms: ['deepseek'], groupIds: [7], models: [] },
      true,
      expect.any(AbortSignal),
    )

    const zeroGroupRow = row({ group_id: 0, group_name: 'Ungrouped' })
    await wrapper.setProps({
      entry: { row: zeroGroupRow, key: monitorRowKey(zeroGroupRow), children: [], dataBuckets: 0 },
    })
    await flushPromises()
    expect(getErrors).toHaveBeenCalledTimes(2)

    await wrapper.get('[data-testid="drawer-verify"]').trigger('click')
    expect(wrapper.emitted('verify-details')).toEqual([[7]])
    expect(wrapper.emitted('close')).toEqual([[]])
  })
})
