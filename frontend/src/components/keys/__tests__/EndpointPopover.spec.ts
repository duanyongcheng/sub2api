import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const copyToClipboard = vi.fn().mockResolvedValue(true)

const messages: Record<string, string> = {
  'keys.endpoints.title': 'API 端点',
  'keys.endpoints.defaultRoute': '默认线路',
  'keys.endpoints.default': '默认',
  'keys.endpoints.copied': '已复制',
  'keys.endpoints.copiedHint': '已复制到剪贴板',
  'keys.endpoints.clickToCopy': '点击可复制此端点',
  'keys.endpoints.speedTest': '测速',
  'keys.useKeyModal.copy': '复制',
}

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string) => messages[key] ?? key,
  }),
}))

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({
    copyToClipboard,
  }),
}))

import EndpointPopover from '../EndpointPopover.vue'

describe('EndpointPopover', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('默认收起为紧凑按钮，展开后展示全部线路与说明', async () => {
    const wrapper = mount(EndpointPopover, {
      props: {
        apiBaseUrl: 'https://default.example.com/v1',
        customEndpoints: [
          {
            name: '备用线路',
            endpoint: 'https://backup.example.com/v1',
            description: '自定义说明',
          },
        ],
      },
      global: {
        stubs: {
          Teleport: true,
          Icon: { template: '<span />' },
        },
      },
    })

    const trigger = wrapper.get('[data-test="endpoint-popover-trigger"]')
    expect(trigger.text()).toContain('API 端点')
    expect(trigger.text()).toContain('2')
    expect(wrapper.find('[data-test="endpoint-popover-panel"]').exists()).toBe(false)

    await trigger.trigger('click')

    const panel = wrapper.get('[data-test="endpoint-popover-panel"]')
    expect(panel.text()).toContain('默认线路')
    expect(panel.text()).toContain('https://default.example.com/v1')
    expect(panel.text()).toContain('备用线路')
    expect(panel.text()).toContain('自定义说明')
    expect(panel.text()).toContain('点击可复制此端点')
    expect(panel.find('[role="button"]').attributes('title')).toBeUndefined()
  })

  it('点击 URL 后会复制并切换为已复制提示', async () => {
    const wrapper = mount(EndpointPopover, {
      props: {
        apiBaseUrl: 'https://default.example.com/v1',
        customEndpoints: [],
      },
      global: {
        stubs: {
          Teleport: true,
          Icon: { template: '<span />' },
        },
      },
    })

    await wrapper.get('[data-test="endpoint-popover-trigger"]').trigger('click')
    await wrapper.get('[role="button"]').trigger('click')
    await flushPromises()

    expect(copyToClipboard).toHaveBeenCalledWith('https://default.example.com/v1', '已复制')
    expect(wrapper.text()).toContain('已复制到剪贴板')
    expect(wrapper.find('button[aria-label="已复制到剪贴板"]').exists()).toBe(true)
  })
})
