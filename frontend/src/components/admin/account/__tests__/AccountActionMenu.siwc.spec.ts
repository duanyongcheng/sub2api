import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})
vi.mock('@vueuse/core', async () => {
  const { ref } = await import('vue')
  return {
  useWindowSize: () => ({ width: ref(1280), height: ref(800) }),
  useResizeObserver: () => ({ stop: vi.fn() })
  }
})

import AccountActionMenu from '../AccountActionMenu.vue'

const account = {
  id: 1,
  platform: 'openai',
  type: 'oauth',
  credentials: { auth_mode: 'siwc' },
  extra: {},
  parent_account_id: null,
  status: 'active'
} as any

describe('AccountActionMenu SIWC', () => {
  it('hides privacy and Spark shadow actions', () => {
    const wrapper = mount(AccountActionMenu, {
      props: { show: true, account, anchorRect: new DOMRect(0, 0, 20, 20) },
      global: { stubs: { Icon: true } }
    })
    expect(wrapper.text()).not.toContain('admin.accounts.setPrivacy')
    expect(wrapper.text()).not.toContain('admin.accounts.createSparkShadow')
  })
})
