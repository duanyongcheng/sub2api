import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

import PlatformTypeBadge from '../PlatformTypeBadge.vue'

describe('PlatformTypeBadge SIWC', () => {
  it('renders SIWC as the OpenAI OAuth mode label', () => {
    const wrapper = mount(PlatformTypeBadge, {
      props: { platform: 'openai', type: 'oauth', authMode: 'siwc' },
      global: { stubs: { Icon: true, PlatformIcon: true, GrokFreeIcon: true } }
    })
    expect(wrapper.text()).toContain('SIWC')
  })
})
