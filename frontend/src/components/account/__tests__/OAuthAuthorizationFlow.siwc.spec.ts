import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { describe, expect, it, vi } from 'vitest'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({ t: (key: string) => key })
  }
})

import OAuthAuthorizationFlow from '../OAuthAuthorizationFlow.vue'

describe('OAuthAuthorizationFlow SIWC', () => {
  const mountFlow = () => mount(OAuthAuthorizationFlow, {
    props: {
      addMethod: 'oauth',
      platform: 'openai',
      showManualOption: true,
      showSiwcOption: true,
      showCookieOption: false
    },
    global: {
      plugins: [createPinia()],
      stubs: {
        Icon: true
      }
    }
  })

  it('shows the SIWC radio and preserves a full callback URL', async () => {
    const wrapper = mountFlow()
    const siwcRadio = wrapper.find('input[value="siwc"]')
    expect(siwcRadio.exists()).toBe(true)

    await siwcRadio.setValue()
    const callback = 'http://127.0.0.1:1455/auth/callback?code=code&state=state&client_id=issued-client'
    const textarea = wrapper.find('textarea')
    await textarea.setValue(callback)
    await flushPromises()

    expect((textarea.element as HTMLTextAreaElement).value).toBe(callback)
  })

  it('emits reset-authorization when switching to and from SIWC', async () => {
    const wrapper = mountFlow()
    const manual = wrapper.find('input[value="manual"]')
    const siwc = wrapper.find('input[value="siwc"]')

    await siwc.setValue()
    await manual.setValue()

    expect(wrapper.emitted('reset-authorization')).toHaveLength(2)
  })
})
