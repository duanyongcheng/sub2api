import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import GroupPoolRefsModal from '../GroupPoolRefsModal.vue'
import type { AdminGroup } from '@/types'

const { getPoolRefs, updatePoolRefs, getAllGroups, showSuccess, showError } = vi.hoisted(() => ({
  getPoolRefs: vi.fn(),
  updatePoolRefs: vi.fn(),
  getAllGroups: vi.fn(),
  showSuccess: vi.fn(),
  showError: vi.fn()
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    groups: {
      getPoolRefs,
      updatePoolRefs,
      getAll: getAllGroups
    }
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showSuccess,
    showError
  })
}))

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string, params?: Record<string, unknown>) =>
      params ? `${key}:${JSON.stringify(params)}` : key
  })
}))

const userGroup: AdminGroup = {
  id: 11,
  name: 'ChatGPT Monthly',
  kind: 'user',
  platform: 'openai',
  status: 'active',
  rate_multiplier: 1,
  is_exclusive: false,
  subscription_type: 'standard',
  daily_limit_usd: null,
  weekly_limit_usd: null,
  monthly_limit_usd: null,
  long_context_pricing_enabled: true,
  allow_image_generation: true,
  allow_batch_image_generation: false,
  image_count_billing: false,
  image_rate_independent: false,
  image_rate_multiplier: 1,
  batch_image_discount_multiplier: 0.5,
  batch_image_hold_multiplier: 0.6,
  image_price_1k: null,
  image_price_2k: null,
  image_price_4k: null,
  video_rate_independent: false,
  video_rate_multiplier: 1,
  video_price_480p: null,
  video_price_720p: null,
  video_price_1080p: null,
  web_search_price_per_call: null,
  search_price_per_1k: null,
  audio_realtime_price_per_min: null,
  audio_tts_price_per_million_chars: null,
  audio_stt_price_per_hour: null,
  peak_rate_enabled: false,
  peak_start: '',
  peak_end: '',
  peak_rate_multiplier: 1,
  profit_control_enabled: false,
  profit_min_margin: 0,
  profit_safety_buffer: 0,
  model_pricing: [],
  force_openai_fast: false,
  force_openai_ultrafast: false,
  free_openai_fast: false,
  claude_code_only: false,
  fallback_group_id: null,
  fallback_group_id_on_invalid_request: null,
  allow_live: false,
  require_oauth_only: false,
  require_privacy_set: false,
  model_routing: null,
  model_routing_enabled: false,
  mcp_xml_inject: false,
  sort_order: 10,
  description: null,
  created_at: '2026-12-18T00:00:00Z',
  updated_at: '2026-12-18T00:00:00Z'
}

describe('GroupPoolRefsModal', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    getPoolRefs.mockResolvedValue({
      group_id: 11,
      refs: [
        {
          pool_group_id: 21,
          name: 'Plus Pool',
          platform: 'openai',
          status: 'active',
          sort_order: 0,
          created_at: '2026-12-18T00:00:00Z',
          summary: {
            direct_account_count: 50,
            account_count: 50,
            available_account_count: 42,
            active_account_count: 42,
            rate_limited_account_count: 5,
            auth_failed_401_count: 2,
            other_unavailable_account_count: 1,
            pool_ref_count: 0
          }
        },
        {
          pool_group_id: 22,
          name: 'Backup Pool',
          platform: 'openai',
          status: 'inactive',
          sort_order: 10,
          created_at: '2026-12-18T00:00:00Z',
          summary: {
            direct_account_count: 10,
            account_count: 10,
            available_account_count: 8,
            active_account_count: 8,
            rate_limited_account_count: 1,
            auth_failed_401_count: 1,
            other_unavailable_account_count: 0,
            pool_ref_count: 0
          }
        }
      ],
      effective_summary: {
        direct_account_count: 2,
        account_count: 51,
        available_account_count: 43,
        active_account_count: 43,
        rate_limited_account_count: 5,
        auth_failed_401_count: 2,
        other_unavailable_account_count: 1,
        pool_ref_count: 2
      }
    })
    getAllGroups.mockResolvedValue([
      { ...userGroup, id: 21, name: 'Plus Pool', kind: 'pool', status: 'active', account_count: 50, available_account_count: 42 },
      { ...userGroup, id: 22, name: 'Backup Pool', kind: 'pool', status: 'inactive', account_count: 10, available_account_count: 8 },
      { ...userGroup, id: 23, name: 'Pro Pool', kind: 'pool', status: 'active', account_count: 30, available_account_count: 29 }
    ])
    updatePoolRefs.mockImplementation(async (_id: number, refs: Array<{ pool_group_id: number; sort_order: number }>) => ({
      group_id: 11,
      refs: refs.map((r) => ({
        pool_group_id: r.pool_group_id,
        name: `Pool ${r.pool_group_id}`,
        platform: 'openai',
        status: 'active',
        sort_order: r.sort_order,
        created_at: '2026-12-18T00:00:00Z',
        summary: {
          direct_account_count: 30,
          account_count: 30,
          available_account_count: 29,
          active_account_count: 29,
          rate_limited_account_count: 0,
          auth_failed_401_count: 1,
          other_unavailable_account_count: 0,
          pool_ref_count: 0
        }
      })),
      effective_summary: {
        direct_account_count: 2,
        account_count: 70,
        available_account_count: 65,
        active_account_count: 65,
        rate_limited_account_count: 3,
        auth_failed_401_count: 2,
        other_unavailable_account_count: 0,
        pool_ref_count: refs.length
      }
    }))
  })

  const mountModal = () =>
    mount(GroupPoolRefsModal, {
      props: { show: true, group: userGroup },
      global: {
        stubs: {
          BaseDialog: {
            props: ['show', 'title'],
            template: '<div v-if="show"><slot /><slot name="footer" /></div>'
          },
          PlatformIcon: true,
          Icon: true
        }
      }
    })

  it('displays deduplicated effective summary, inactive pool badge, and emits view-pool-accounts', async () => {
    const wrapper = mountModal()
    await flushPromises()

    expect(getPoolRefs).toHaveBeenCalledWith(11)
    expect(getAllGroups).toHaveBeenCalledWith('openai', { kind: 'pool', include_inactive: true })

    const summary = wrapper.get('[data-testid="pool-refs-effective-summary"]')
    expect(summary.text()).toContain('43')
    expect(summary.text()).toContain('51')
    expect(wrapper.findAll('[data-testid="pool-ref-card"]')).toHaveLength(2)
    expect(wrapper.find('[data-testid="pool-ref-inactive-badge"]').exists()).toBe(true)

    await wrapper.findAll('[data-testid="pool-ref-view-accounts"]')[0].trigger('click')
    expect(wrapper.emitted('view-pool-accounts')).toEqual([[21]])
  })

  it('adds an unreferenced OpenAI pool, removes an existing pool, and saves updated references', async () => {
    const wrapper = mountModal()
    await flushPromises()

    expect(wrapper.find('[data-testid="pool-refs-summary-dirty-hint"]').exists()).toBe(false)

    // Add pool 23 (Pro Pool)
    await wrapper.get('[data-testid="pool-ref-add-select"]').setValue('23')
    await wrapper.get('[data-testid="pool-ref-add-btn"]').trigger('click')
    expect(wrapper.findAll('[data-testid="pool-ref-card"]')).toHaveLength(3)
    expect(wrapper.find('[data-testid="pool-refs-summary-dirty-hint"]').exists()).toBe(true)

    // Remove pool 22 (second card)
    await wrapper.findAll('[data-testid="pool-ref-remove"]')[1].trigger('click')
    expect(wrapper.findAll('[data-testid="pool-ref-card"]')).toHaveLength(2)

    // Save
    await wrapper.get('[data-testid="pool-refs-save-btn"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="pool-refs-summary-dirty-hint"]').exists()).toBe(false)

    expect(updatePoolRefs).toHaveBeenCalledWith(11, [
      { pool_group_id: 21, sort_order: 0 },
      { pool_group_id: 23, sort_order: 10 }
    ])
    expect(showSuccess).toHaveBeenCalledWith('admin.groups.poolRefs.saved')
    expect(wrapper.emitted('saved')).toHaveLength(1)
  })
})
