import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { AdminGroup } from '@/types'
import GroupsView from '../GroupsView.vue'

const {
  listGroups,
  getAllGroups,
  createGroupApi,
  updateGroupApi,
  deleteGroupApi,
  getPoolRefs,
  updatePoolRefs,
  getModelAllowlistCandidates,
  getUsageSummary,
  getCapacitySummary,
  getLiveCapability,
  listAccounts,
  showError,
  showSuccess,
  routerPush,
  authState
} = vi.hoisted(() => ({
  listGroups: vi.fn(),
  getAllGroups: vi.fn(),
  createGroupApi: vi.fn(),
  updateGroupApi: vi.fn(),
  deleteGroupApi: vi.fn(),
  getPoolRefs: vi.fn(),
  updatePoolRefs: vi.fn(),
  getModelAllowlistCandidates: vi.fn(),
  getUsageSummary: vi.fn(),
  getCapacitySummary: vi.fn(),
  getLiveCapability: vi.fn(),
  listAccounts: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
  routerPush: vi.fn(),
  authState: { isSimpleMode: false }
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    groups: {
      list: listGroups,
      getAll: getAllGroups,
      create: createGroupApi,
      update: updateGroupApi,
      delete: deleteGroupApi,
      getPoolRefs,
      updatePoolRefs,
      getModelAllowlistCandidates,
      getUsageSummary,
      getCapacitySummary,
      getLiveCapability,
      updateSortOrder: vi.fn()
    },
    accounts: {
      list: listAccounts,
      getById: vi.fn()
    }
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showError, showSuccess })
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => authState
}))

vi.mock('@/stores/onboarding', () => ({
  useOnboardingStore: () => ({ isCurrentStep: () => false, nextStep: vi.fn() })
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key
    })
  }
})

const makeGroup = (overrides: Partial<AdminGroup> = {}): AdminGroup => ({
  id: 1,
  name: 'ChatGPT Monthly',
  kind: 'user',
  description: null,
  platform: 'openai',
  rate_multiplier: 1.2,
  rpm_limit: 0,
  is_exclusive: false,
  status: 'active',
  subscription_type: 'standard',
  daily_limit_usd: null,
  weekly_limit_usd: null,
  monthly_limit_usd: null,
  long_context_pricing_enabled: true,
  force_openai_fast: false,
  force_openai_ultrafast: false,
  free_openai_fast: false,
  model_pricing: [],
  profit_control_enabled: false,
  profit_min_margin: 0,
  profit_safety_buffer: 0,
  allow_image_generation: false,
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
  claude_code_only: false,
  fallback_group_id: null,
  fallback_group_id_on_invalid_request: null,
  allow_messages_dispatch: false,
  allow_live: false,
  default_mapped_model: '',
  messages_dispatch_model_config: undefined,
  require_oauth_only: false,
  require_privacy_set: false,
  created_at: '2026-12-18T00:00:00Z',
  updated_at: '2026-12-18T00:00:00Z',
  model_routing: null,
  model_routing_enabled: false,
  mcp_xml_inject: true,
  supported_model_scopes: [],
  direct_account_count: 0,
  account_count: 50,
  available_account_count: 45,
  active_account_count: 45,
  rate_limited_account_count: 3,
  auth_failed_401_count: 2,
  other_unavailable_account_count: 0,
  pool_ref_count: 1,
  sort_order: 10,
  ...overrides
})

const DataTableStub = {
  props: ['columns', 'data'],
  template: `
    <div>
      <div v-for="row in data" :key="row.id" :data-row-id="row.id">
        <div class="cell-name"><slot name="cell-name" :row="row" :value="row.name" /></div>
        <div class="cell-billing"><slot name="cell-billing_type" :row="row" /></div>
        <div class="cell-rate"><slot name="cell-rate_multiplier" :row="row" :value="row.rate_multiplier" /></div>
        <div class="cell-exclusive"><slot name="cell-is_exclusive" :row="row" :value="row.is_exclusive" /></div>
        <div class="cell-accounts"><slot name="cell-account_count" :row="row" /></div>
        <div class="cell-usage"><slot name="cell-usage" :row="row" /></div>
        <div class="cell-actions"><slot name="cell-actions" :row="row" /></div>
      </div>
    </div>
  `
}

const SelectStub = {
  props: ['modelValue', 'options'],
  emits: ['update:modelValue', 'change'],
  template: `
    <select
      v-bind="$attrs"
      :value="modelValue"
      @change="$emit('update:modelValue', $event.target.value); $emit('change')"
    >
      <option v-for="opt in options" :key="String(opt.value)" :value="opt.value">{{ opt.label }}</option>
    </select>
  `
}

const GroupI18nFieldStub = {
  props: ['modelValue'],
  emits: ['update:modelValue', 'update:i18n'],
  template: `<input v-bind="$attrs" :value="modelValue" @input="$emit('update:modelValue', $event.target.value)" />`
}

describe('GroupsView account pools integration', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
    authState.isSimpleMode = false
    getModelAllowlistCandidates.mockResolvedValue([])
    getUsageSummary.mockResolvedValue([{ group_id: 21, today_cost: 99, yesterday_cost: 50, total_cost: 500 }])
    getCapacitySummary.mockResolvedValue([])
    getLiveCapability.mockResolvedValue({ supported: false })
    listAccounts.mockResolvedValue({ items: [], total: 0, page: 1, page_size: 20, pages: 0 })
    getAllGroups.mockResolvedValue([])
    getPoolRefs.mockResolvedValue({
      group_id: 1,
      refs: [],
      effective_summary: {
        direct_account_count: 0,
        account_count: 50,
        available_account_count: 45,
        active_account_count: 45,
        rate_limited_account_count: 3,
        auth_failed_401_count: 2,
        other_unavailable_account_count: 0,
        pool_ref_count: 1
      }
    })
  })

  const mountGroupsView = () =>
    mount(GroupsView, {
      global: {
        mocks: {
          $router: { push: routerPush }
        },
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          TablePageLayout: { template: '<div><slot name="filters" /><slot name="table" /></div>' },
          DataTable: DataTableStub,
          Select: SelectStub,
          BaseDialog: { props: ['show'], template: '<div v-if="show"><slot /><slot name="footer" /></div>' },
          ConfirmDialog: {
            props: ['show', 'message'],
            emits: ['confirm', 'cancel'],
            template: '<div v-if="show" data-testid="confirm-dialog"><span>{{ message }}</span><button data-testid="confirm-btn" @click="$emit(\'confirm\')">confirm</button></div>'
          },
          GroupI18nField: GroupI18nFieldStub,
          HelpTooltip: { template: '<span><slot name="trigger" /></span>' },
          PlatformIcon: true,
          Icon: true,
          Toggle: true,
          Pagination: true,
          EmptyState: true,
          GroupRateMultipliersModal: true,
          GroupRPMOverridesModal: true,
          ReasoningEffortPolicyFields: true,
          CodexManifestAccountsField: true,
          PricingEntryCard: true,
          VueDraggable: { template: '<div><slot /></div>' }
        }
      }
    })

  it('renders user group vs pool rows, hides selling columns/actions on pools, and navigates to pool accounts', async () => {
    const purePoolBackedUserGroup = makeGroup({
      id: 1,
      name: 'ChatGPT Monthly',
      kind: 'user',
      direct_account_count: 0,
      account_count: 50,
      available_account_count: 45,
      auth_failed_401_count: 2,
      rate_limited_account_count: 3,
      pool_ref_count: 1
    })
    const poolGroup = makeGroup({
      id: 21,
      name: 'Plus Pool',
      kind: 'pool',
      rate_multiplier: 1,
      direct_account_count: 50,
      account_count: 50,
      available_account_count: 45,
      auth_failed_401_count: 2,
      rate_limited_account_count: 3,
      pool_ref_count: 0
    })
    listGroups.mockResolvedValue({
      items: [purePoolBackedUserGroup, poolGroup],
      total: 2,
      page: 1,
      page_size: 20,
      pages: 1
    })

    const wrapper = mountGroupsView()
    await flushPromises()

    const userRow = wrapper.get('[data-row-id="1"]')
    const poolRow = wrapper.get('[data-row-id="21"]')

    // User group shows Manage Pools action, user badge, direct/pools/401 counts
    expect(userRow.find('[data-testid="group-row-user-badge"]').exists()).toBe(true)
    expect(userRow.find('[data-testid="group-manage-pools"]').exists()).toBe(true)
    expect(userRow.find('.cell-accounts').text()).toContain('admin.groups.accounts401')
    expect(userRow.find('.cell-accounts').text()).toContain('admin.groups.poolRefsCount')

    // Pool row hides selling fields (billing_type, rate_multiplier, exclusive, usage) and user-only actions
    expect(poolRow.find('[data-testid="group-row-pool-badge"]').exists()).toBe(true)
    expect(poolRow.find('.cell-billing').text()).toBe('—')
    expect(poolRow.find('.cell-rate').text()).toBe('—')
    expect(poolRow.find('.cell-exclusive').text()).toBe('—')
    expect(poolRow.find('.cell-usage').text()).toBe('—')
    expect(poolRow.find('[data-testid="group-rate-multipliers"]').exists()).toBe(false)
    expect(poolRow.find('[data-testid="group-rpm-overrides"]').exists()).toBe(false)
    expect(poolRow.find('[data-testid="group-fingerprint"]').exists()).toBe(true)
    expect(poolRow.find('[data-testid="group-manage-pools"]').exists()).toBe(false)

    await poolRow.get('[data-testid="group-fingerprint"]').trigger('click')
    expect(routerPush).toHaveBeenCalledWith('/admin/iq-detection?fingerprint_group=21')

    // View pool accounts navigates with source=account-pool
    await poolRow.get('[data-testid="group-view-pool-accounts"]').trigger('click')
    expect(routerPush).toHaveBeenCalledWith({
      path: '/admin/accounts',
      query: { source: 'account-pool', platform: 'openai', group: '21' }
    })

    // Kind filter passes kind='pool' to adminAPI.groups.list
    await wrapper.get('[data-testid="groups-kind-filter"]').setValue('pool')
    await flushPromises()
    expect(listGroups).toHaveBeenLastCalledWith(
      1,
      expect.any(Number),
      expect.objectContaining({ kind: 'pool' }),
      expect.anything()
    )
  })

  it('creates an OpenAI pool without strategy fields, excludes 0-direct-account groups from copy sources, and handles 409 POOL_GROUP_IN_USE', async () => {
    const purePoolBackedUserGroup = makeGroup({
      id: 1,
      name: 'Pure Pool User Group',
      kind: 'user',
      platform: 'openai',
      direct_account_count: 0,
      account_count: 50
    })
    const directOpenAIGroup = makeGroup({
      id: 2,
      name: 'Legacy Direct OpenAI',
      kind: 'user',
      platform: 'openai',
      direct_account_count: 12,
      account_count: 12
    })
    const existingPool = makeGroup({
      id: 21,
      name: 'Plus Pool',
      kind: 'pool',
      platform: 'openai',
      direct_account_count: 50,
      account_count: 50
    })
    listGroups.mockResolvedValue({
      items: [purePoolBackedUserGroup, directOpenAIGroup, existingPool],
      total: 3,
      page: 1,
      page_size: 20,
      pages: 1
    })
    createGroupApi.mockResolvedValue({ ...existingPool, id: 25, name: 'Pro Pool' })

    const wrapper = mountGroupsView()
    await flushPromises()

    await wrapper.get('[data-testid="groups-create-pool-btn"]').trigger('click')
    await flushPromises()

    // Pure pool-backed user group (direct_account_count=0, account_count=50) must NOT appear in copy options!
    const copySelectText = wrapper.get('[data-testid="pool-form-copy-accounts"]').text()
    expect(copySelectText).not.toContain('Pure Pool User Group')
    expect(copySelectText).toContain('Legacy Direct OpenAI')

    await wrapper.get('[data-testid="pool-form-name"]').setValue('Pro Pool')
    await wrapper.get('[data-testid="account-pool-form"]').trigger('submit.prevent')
    await flushPromises()

    expect(createGroupApi).toHaveBeenCalledWith({
      name: 'Pro Pool',
      description: '',
      i18n: {},
      kind: 'pool',
      platform: 'openai'
    })

    // Deleting an in-use pool surfaces dedicated POOL_GROUP_IN_USE message
    deleteGroupApi.mockRejectedValueOnce({ reason: 'POOL_GROUP_IN_USE' })
    const poolDeleteBtn = wrapper
      .get('[data-row-id="21"] .cell-actions')
      .findAll('button')
      .find((b) => b.text().includes('common.delete'))!
    await poolDeleteBtn.trigger('click')
    await wrapper.get('[data-testid="confirm-btn"]').trigger('click')
    await flushPromises()

    expect(showError).toHaveBeenCalledWith('admin.groups.poolInUseDeleteError')
  })

  it('loads full OpenAI copy source candidates via getAll even when current table page only lists pools', async () => {
    const existingPool = makeGroup({
      id: 21,
      name: 'Plus Pool',
      kind: 'pool',
      platform: 'openai',
      direct_account_count: 50,
      account_count: 50
    })
    const offPageDirectUserGroup = makeGroup({
      id: 99,
      name: 'Page 2 Direct OpenAI Group',
      kind: 'user',
      platform: 'openai',
      direct_account_count: 18,
      account_count: 18
    })
    listGroups.mockResolvedValue({
      items: [existingPool],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1
    })
    getAllGroups.mockResolvedValue([existingPool, offPageDirectUserGroup])

    const wrapper = mountGroupsView()
    await flushPromises()

    await wrapper.get('[data-testid="groups-create-pool-btn"]').trigger('click')
    await flushPromises()

    expect(getAllGroups).toHaveBeenCalledWith('openai', {
      kind: 'all',
      include_inactive: true
    })
    const copySelectText = wrapper.get('[data-testid="pool-form-copy-accounts"]').text()
    expect(copySelectText).toContain('Page 2 Direct OpenAI Group')
  })
})
