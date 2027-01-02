import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'

import AccountsView from '../AccountsView.vue'
import AccountGroupsCell from '@/components/account/AccountGroupsCell.vue'
import type { AdminGroup } from '@/types'

const {
  listAccounts,
  listWithEtag,
  getBatchTodayStats,
  getBatchUsage,
  getUpstreamBillingProbeSettings,
  getAllProxies,
  getAllGroups,
  getPoolRefs
} = vi.hoisted(() => ({
  listAccounts: vi.fn(),
  listWithEtag: vi.fn(),
  getBatchTodayStats: vi.fn(),
  getBatchUsage: vi.fn(),
  getUpstreamBillingProbeSettings: vi.fn(),
  getAllProxies: vi.fn(),
  getAllGroups: vi.fn(),
  getPoolRefs: vi.fn()
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    accounts: {
      list: listAccounts,
      listWithEtag,
      getBatchTodayStats,
      getBatchUsage,
      getUpstreamBillingProbeSettings,
      delete: vi.fn(),
      batchClearError: vi.fn(),
      batchRefresh: vi.fn(),
      toggleSchedulable: vi.fn()
    },
    proxies: { getAllWithCount: getAllProxies },
    groups: { getAll: getAllGroups, getPoolRefs }
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError: vi.fn(),
    showWarning: vi.fn(),
    showSuccess: vi.fn(),
    showInfo: vi.fn(),
    cachedPublicSettings: null
  })
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({ token: 'test-token', isSimpleMode: false })
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string, params?: Record<string, unknown>) =>
        params ? `${key}:${JSON.stringify(params)}` : key
    })
  }
})

const DataTableStub = defineComponent({
  props: { data: { type: Array, default: () => [] }, loading: Boolean },
  template: `
    <div>
      <template v-if="!loading && data.length > 0">
        <div v-for="row in data" :key="row.id" :data-row-id="row.id">
          <slot name="cell-groups" :row="row" />
        </div>
      </template>
      <slot v-else-if="!loading" name="empty" />
    </div>
  `
})

const AccountTableFiltersStub = defineComponent({
  props: {
    searchQuery: { type: String, default: '' },
    filters: { type: Object, required: true },
    groups: { type: Array, default: () => [] }
  },
  emits: ['update:filters', 'change', 'update:searchQuery'],
  template: `
    <div>
      <button
        type="button"
        data-testid="filter-select-group-11"
        @click="$emit('update:filters', { ...filters, group: '11' }); $emit('change')"
      >
        Select Group 11
      </button>
      <button
        type="button"
        data-testid="filter-select-group-12"
        @click="$emit('update:filters', { ...filters, group: '12' }); $emit('change')"
      >
        Select Group 12
      </button>
    </div>
  `
})

function makeAdminGroup(overrides: Partial<AdminGroup> & { id: number; name: string }): AdminGroup {
  return {
    id: overrides.id,
    name: overrides.name,
    description: null,
    platform: overrides.platform ?? 'openai',
    kind: overrides.kind ?? 'user',
    rate_multiplier: 1,
    is_exclusive: false,
    status: overrides.status ?? 'active',
    subscription_type: 'standard',
    daily_limit_usd: null,
    weekly_limit_usd: null,
    monthly_limit_usd: null,
    long_context_pricing_enabled: false,
    allow_image_generation: false,
    allow_batch_image_generation: false,
    image_count_billing: false,
    image_rate_independent: false,
    image_rate_multiplier: 1,
    batch_image_discount_multiplier: 1,
    batch_image_hold_multiplier: 1,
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
    claude_code_only: false,
    fallback_group_id: null,
    fallback_group_id_on_invalid_request: null,
    allow_live: false,
    require_oauth_only: false,
    require_privacy_set: false,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    force_openai_fast: false,
    force_openai_ultrafast: false,
    free_openai_fast: false,
    model_pricing: [],
    profit_control_enabled: false,
    profit_min_margin: 0,
    profit_safety_buffer: 0,
    model_routing: null,
    model_routing_enabled: false,
    mcp_xml_inject: false,
    direct_account_count: overrides.direct_account_count ?? 0,
    account_count: overrides.account_count ?? 0,
    available_account_count: overrides.available_account_count ?? 0,
    active_account_count: overrides.active_account_count ?? overrides.available_account_count ?? 0,
    rate_limited_account_count: 0,
    auth_failed_401_count: 0,
    other_unavailable_account_count: 0,
    pool_ref_count: overrides.pool_ref_count ?? 0,
    referenced_pool_ids: overrides.referenced_pool_ids,
    referencing_group_ids: overrides.referencing_group_ids,
    sort_order: 0
  }
}

describe('AccountsView Option A pool references display & AccountGroupsCell reverse attribution', () => {
  const groupsFixture: AdminGroup[] = [
    makeAdminGroup({
      id: 11,
      name: 'VIP 专线',
      kind: 'user',
      direct_account_count: 1,
      account_count: 21,
      available_account_count: 19,
      pool_ref_count: 2,
      referenced_pool_ids: [21, 22]
    }),
    makeAdminGroup({
      id: 12,
      name: '纯号池特惠',
      kind: 'user',
      direct_account_count: 0,
      account_count: 20,
      available_account_count: 18,
      pool_ref_count: 1,
      referenced_pool_ids: [21]
    }),
    makeAdminGroup({
      id: 13,
      name: 'Codex 标准组',
      kind: 'user',
      direct_account_count: 0,
      account_count: 20,
      available_account_count: 18,
      pool_ref_count: 1,
      referenced_pool_ids: [21]
    }),
    makeAdminGroup({
      id: 21,
      name: 'Plus 主力池',
      kind: 'pool',
      direct_account_count: 20,
      account_count: 20,
      available_account_count: 18,
      referencing_group_ids: [11, 12, 13]
    }),
    makeAdminGroup({
      id: 22,
      name: 'Team 备用池',
      kind: 'pool',
      status: 'inactive',
      direct_account_count: 5,
      account_count: 5,
      available_account_count: 0,
      referencing_group_ids: [11]
    })
  ]

  beforeEach(() => {
    vi.clearAllMocks()
    vi.useFakeTimers()
    localStorage.clear()
    getAllProxies.mockResolvedValue([])
    getAllGroups.mockResolvedValue(groupsFixture)
    getUpstreamBillingProbeSettings.mockResolvedValue({ enabled: false })
    getBatchTodayStats.mockResolvedValue({ stats: {} })
    getBatchUsage.mockResolvedValue({ results: {} })
    listAccounts.mockImplementation(async (_page: number, _size: number, filters?: Record<string, string>) => {
      if (filters?.effective_group === '11') {
        return {
          items: [
            { id: 101, name: 'direct-vip', platform: 'openai', type: 'oauth', status: 'active', schedulable: true, group_ids: [11] },
            { id: 201, name: 'pool-plus-1', platform: 'openai', type: 'oauth', status: 'active', schedulable: true, group_ids: [21] }
          ],
          total: 2,
          page: 1,
          page_size: 20,
          pages: 1
        }
      }
      if (filters?.group === '21') {
        return {
          items: [
            { id: 201, name: 'pool-plus-1', platform: 'openai', type: 'oauth', status: 'active', schedulable: true, group_ids: [21] }
          ],
          total: 1,
          page: 1,
          page_size: 20,
          pages: 1
        }
      }
      return { items: [], total: 0, page: 1, page_size: 20, pages: 0 }
    })
  })

  it('renders referenced pools bar, queries effective_group, labels supply sources, and supports pool focus + direct toggle', async () => {
    const wrapper = mount(AccountsView, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          TablePageLayout: { template: '<div><slot name="filters" /><slot name="table" /><slot name="pagination" /></div>' },
          DataTable: DataTableStub,
          AccountTableFilters: AccountTableFiltersStub,
          AccountTableActions: true,
          AccountBulkActionsBar: true,
          AccountActionMenu: true,
          Pagination: true,
          ConfirmDialog: true,
          HelpTooltip: true,
          Icon: true,
          PlatformTypeBadge: true,
          AccountStatusIndicator: true,
          AccountUsageCell: true,
          AccountTodayStatsCell: true,
          AccountCapacityCell: true,
          UpstreamBillingRateCell: true,
          AccountPriorityCell: true,
          CreateAccountModal: true,
          EditAccountModal: true,
          BulkEditAccountModal: true,
          SyncFromCrsModal: true,
          ImportDataModal: true,
          TempUnschedStatusModal: true,
          ReAuthAccountModal: true,
          AccountTestModal: true,
          AccountStatsModal: true,
          ScheduledTestsPanel: true,
          ErrorPassthroughRulesModal: true,
          TLSFingerprintProfilesModal: true,
          TotpStepUpDialog: true
        }
      }
    })
    await flushPromises()

    // Filter by Group 11 (VIP 专线 with 2 referenced pools)
    await wrapper.get('[data-testid="filter-select-group-11"]').trigger('click')
    vi.advanceTimersByTime(350)
    await flushPromises()

    expect(listAccounts).toHaveBeenLastCalledWith(
      1,
      20,
      expect.objectContaining({ effective_group: '11', purpose: 'account_management' }),
      expect.anything()
    )

    const bar = wrapper.get('[data-testid="accounts-referenced-pools-bar"]')
    expect(bar.text()).toContain('Plus 主力池')
    expect(bar.text()).toContain('Team 备用池')
    expect(bar.text()).toContain('admin.accounts.referencedPoolInactive')

    // Row 101 shows direct supply tag, Row 201 shows pool supply tag + reverse referencing groups chip
    const directRow = wrapper.get('[data-row-id="101"]')
    expect(directRow.get('[data-testid="account-supply-source-tag"]').text()).toBe('admin.accounts.supplySourceDirect')

    const poolRow = wrapper.get('[data-row-id="201"]')
    expect(poolRow.get('[data-testid="account-supply-source-tag"]').text()).toContain('Plus 主力池')
    expect(poolRow.get('[data-testid="account-pool-referencing-groups"]').text()).toContain('VIP 专线 · 纯号池特惠')
    expect(poolRow.get('[data-testid="account-pool-referencing-groups"]').text()).toContain('+1')

    // Click pool pill 21 to filter only that pool
    await wrapper.get('[data-pool-id="21"]').trigger('click')
    await flushPromises()
    expect(listAccounts).toHaveBeenLastCalledWith(
      1,
      20,
      expect.objectContaining({ group: '21' }),
      expect.anything()
    )

    // Clear pool focus restores effective_group=11
    await wrapper.get('[data-testid="accounts-clear-pool-focus"]').trigger('click')
    await flushPromises()
    expect(listAccounts).toHaveBeenLastCalledWith(
      1,
      20,
      expect.objectContaining({ effective_group: '11', purpose: 'account_management' }),
      expect.anything()
    )

    // Switch to Group 12 (0 direct accounts) and toggle Direct Only -> shows empty state with quick switch back
    await wrapper.get('[data-testid="filter-select-group-12"]').trigger('click')
    vi.advanceTimersByTime(350)
    await flushPromises()
    await wrapper.get('[data-testid="accounts-scope-direct"]').trigger('click')
    await flushPromises()

    expect(listAccounts).toHaveBeenLastCalledWith(
      1,
      20,
      expect.objectContaining({ group: '12' }),
      expect.anything()
    )
    expect(wrapper.find('[data-testid="accounts-pool-supplied-empty"]').exists()).toBe(true)
    await wrapper.get('[data-testid="accounts-empty-show-effective"]').trigger('click')
    await flushPromises()
    expect(listAccounts).toHaveBeenLastCalledWith(
      1,
      20,
      expect.objectContaining({ effective_group: '12', purpose: 'account_management' }),
      expect.anything()
    )

    vi.useRealTimers()
    wrapper.unmount()
  })

  it('expands full referencing user groups list in AccountGroupsCell popover', async () => {
    const map = new Map<number, AdminGroup[]>([
      [21, [groupsFixture[0], groupsFixture[1], groupsFixture[2]]]
    ])
    const wrapper = mount(AccountGroupsCell, {
      props: {
        groups: [groupsFixture[3]],
        referencingGroupsByPoolId: map
      },
      attachTo: document.body
    })

    const reverseBtn = wrapper.get('[data-testid="account-pool-referencing-groups"]')
    expect(reverseBtn.text()).toContain('VIP 专线 · 纯号池特惠')
    expect(reverseBtn.text()).toContain('+1')

    await reverseBtn.trigger('click')
    await flushPromises()
    expect(document.body.textContent).toContain('Codex 标准组')
    wrapper.unmount()
  })
})
