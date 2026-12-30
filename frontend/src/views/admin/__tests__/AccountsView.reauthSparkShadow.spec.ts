import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

import AccountsView from '../AccountsView.vue'
import AccountActionMenu from '@/components/admin/account/AccountActionMenu.vue'
import ReAuthAccountModal from '@/components/admin/account/ReAuthAccountModal.vue'

// hasReAuthSparkShadow 决定重授权弹窗是否隐藏 SIWC 选项：
// 仅当当前列表中存在 parent_account_id === 重授权账号 ID 的 Spark 影子时为 true。
const { listAccounts, listWithEtag, getBatchTodayStats, getAllProxies, getAllGroups } = vi.hoisted(() => ({
  listAccounts: vi.fn(),
  listWithEtag: vi.fn(),
  getBatchTodayStats: vi.fn(),
  getAllProxies: vi.fn(),
  getAllGroups: vi.fn()
}))

vi.mock('@/api/admin', () => ({
  adminAPI: {
    accounts: {
      list: listAccounts,
      listWithEtag,
      getBatchTodayStats,
      getUpstreamBillingProbeSettings: vi.fn().mockResolvedValue({ enabled: true, interval_minutes: 30 }),
      delete: vi.fn(),
      batchClearError: vi.fn(),
      batchRefresh: vi.fn(),
      toggleSchedulable: vi.fn()
    },
    proxies: { getAllWithCount: getAllProxies },
    groups: { getAll: getAllGroups }
  }
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({ showError: vi.fn(), showSuccess: vi.fn(), showInfo: vi.fn() })
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({ token: 'test-token' })
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key })
  }
})

const parent = { id: 42, name: 'parent', platform: 'openai', type: 'oauth', credentials: {}, extra: {} }
const shadow = { id: 43, name: 'parent (Spark)', platform: 'openai', type: 'oauth', parent_account_id: 42, credentials: {}, extra: {} }
const loner = { id: 50, name: 'loner', platform: 'openai', type: 'oauth', credentials: {}, extra: {} }

const mountView = () =>
  mount(AccountsView, {
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        TablePageLayout: {
          template: '<div><slot name="filters" /><slot name="table" /><slot name="pagination" /></div>'
        },
        DataTable: true,
        Pagination: true,
        ConfirmDialog: true,
        AccountTableActions: { template: '<div><slot name="beforeCreate" /><slot name="after" /></div>' },
        AccountTableFilters: { template: '<div></div>' },
        AccountBulkActionsBar: true,
        AccountActionMenu: true,
        ImportDataModal: true,
        ReAuthAccountModal: true,
        AccountTestModal: true,
        AccountStatsModal: true,
        ScheduledTestsPanel: true,
        SyncFromCrsModal: true,
        TempUnschedStatusModal: true,
        ErrorPassthroughRulesModal: true,
        TLSFingerprintProfilesModal: true,
        CreateAccountModal: true,
        EditAccountModal: true,
        BulkEditAccountModal: true,
        PlatformTypeBadge: true,
        AccountCapacityCell: true,
        AccountStatusIndicator: true,
        AccountTodayStatsCell: true,
        AccountGroupsCell: true,
        AccountUsageCell: true,
        Icon: true
      }
    }
  })

describe('admin AccountsView hasReAuthSparkShadow', () => {
  beforeEach(() => {
    localStorage.clear()
    for (const fn of [listAccounts, listWithEtag, getBatchTodayStats, getAllProxies, getAllGroups]) fn.mockReset()
    const items = [parent, shadow, loner]
    listAccounts.mockResolvedValue({ items, total: items.length, page: 1, page_size: 20, pages: 1 })
    listWithEtag.mockResolvedValue({ notModified: true, etag: null, data: null })
    getBatchTodayStats.mockResolvedValue({ stats: {} })
    getAllProxies.mockResolvedValue([])
    getAllGroups.mockResolvedValue([])
  })

  it('is false before any account is selected for re-auth', async () => {
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.findComponent(ReAuthAccountModal).props('hasSparkShadow')).toBe(false)
    wrapper.unmount()
  })

  it('is true when re-authorizing an account whose Spark shadow is listed', async () => {
    const wrapper = mountView()
    await flushPromises()
    wrapper.findComponent(AccountActionMenu).vm.$emit('reauth', parent)
    await flushPromises()
    const modal = wrapper.findComponent(ReAuthAccountModal)
    expect(modal.props('show')).toBe(true)
    expect(modal.props('hasSparkShadow')).toBe(true)
    wrapper.unmount()
  })

  it('is false for accounts without a Spark shadow, including the shadow itself', async () => {
    const wrapper = mountView()
    await flushPromises()
    const menu = wrapper.findComponent(AccountActionMenu)

    menu.vm.$emit('reauth', loner)
    await flushPromises()
    expect(wrapper.findComponent(ReAuthAccountModal).props('hasSparkShadow')).toBe(false)

    menu.vm.$emit('reauth', shadow)
    await flushPromises()
    expect(wrapper.findComponent(ReAuthAccountModal).props('hasSparkShadow')).toBe(false)
    wrapper.unmount()
  })
})
