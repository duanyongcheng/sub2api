import { defineComponent, h, nextTick } from 'vue'
import { mount, flushPromises } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const mocks = vi.hoisted(() => ({
  applyOAuthCredentials: vi.fn(),
  showError: vi.fn(),
  openaiOAuthState: {
    authUrl: { value: '' },
    sessionId: { value: 'session-id' },
    oauthState: { value: 'state' },
    loading: { value: false },
    error: { value: '' },
    resetState: vi.fn(),
    generateAuthUrl: vi.fn(),
    exchangeAuthCode: vi.fn().mockResolvedValue({
      access_token: 'access-token',
      refresh_token: 'refresh-token',
      auth_mode: 'siwc',
      client_id: 'issued-client',
      scope: 'openid chatgpt.tokens.use.direct',
      device_id: 'device-id'
    }),
    buildCredentials: vi.fn((token: Record<string, unknown>) => token),
    buildExtraInfo: vi.fn(() => ({})),
    validateRefreshToken: vi.fn()
  }
}))

vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError: mocks.showError, showSuccess: vi.fn() }) }))
vi.mock('@/api/admin', () => ({ adminAPI: { accounts: { applyOAuthCredentials: mocks.applyOAuthCredentials, clearError: vi.fn() } } }))
vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})
vi.mock('@/composables/useOpenAIOAuth', () => ({ useOpenAIOAuth: () => mocks.openaiOAuthState }))

import ReAuthAccountModal from '../ReAuthAccountModal.vue'
import OAuthAuthorizationFlow from '@/components/account/OAuthAuthorizationFlow.vue'

const openAIAccount = (authMode?: string) => ({
  id: 7,
  name: 'OpenAI account',
  platform: 'openai',
  type: 'oauth',
  proxy_id: null,
  credentials: authMode ? { auth_mode: authMode } : {},
  extra: {}
}) as any

const mountModal = (account: any, hasSparkShadow = false) => mount(ReAuthAccountModal, {
  props: { show: true, account, hasSparkShadow },
  global: {
    stubs: {
      BaseDialog: defineComponent({
        setup(_, { slots }) {
          return () => h('div', [slots.default?.(), slots.footer?.()])
        }
      }),
      Icon: true
    }
  }
})

describe('admin ReAuthAccountModal SIWC', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mocks.openaiOAuthState.sessionId.value = 'session-id'
    mocks.openaiOAuthState.oauthState.value = 'state'
    mocks.openaiOAuthState.loading.value = false
    mocks.openaiOAuthState.error.value = ''
  })

  it('selects SIWC for SIWC accounts and manual for Codex OAuth accounts', () => {
    expect(mountModal(openAIAccount('siwc')).findComponent(OAuthAuthorizationFlow).props('initialInputMethod')).toBe('siwc')
    expect(mountModal(openAIAccount()).findComponent(OAuthAuthorizationFlow).props('initialInputMethod')).toBe('manual')
  })

  it('gates the SIWC option when Spark shadows exist', () => {
    expect(mountModal(openAIAccount(), false).findComponent(OAuthAuthorizationFlow).props('showSiwcOption')).toBe(true)
    expect(mountModal(openAIAccount(), true).findComponent(OAuthAuthorizationFlow).props('showSiwcOption')).toBe(false)
    expect(mountModal(openAIAccount('siwc'), true).findComponent(OAuthAuthorizationFlow).props('initialInputMethod')).toBe('manual')
  })

  it('submits SIWC credentials through applyOAuthCredentials', async () => {
    mocks.applyOAuthCredentials.mockResolvedValueOnce({ ...openAIAccount('siwc'), id: 7 })
    const wrapper = mountModal(openAIAccount('siwc'))
    const flow = wrapper.findComponent(OAuthAuthorizationFlow)
    await flow.find('textarea').setValue('http://127.0.0.1:1455/auth/callback?code=code&state=state&client_id=issued-client')
    await nextTick()
    const submit = wrapper.findAll('button.btn-primary').at(-1)!
    expect((submit.element as HTMLButtonElement).disabled).toBe(false)
    await submit.trigger('click')
    await nextTick()
    expect(mocks.applyOAuthCredentials).toHaveBeenCalledWith(7, expect.objectContaining({
      type: 'oauth',
      credentials: expect.objectContaining({ auth_mode: 'siwc' })
    }))
  })

  it('shows the structured Spark shadow conflict error', async () => {
    mocks.openaiOAuthState.error.value = 'OPENAI_SIWC_SPARK_SHADOW_CONFLICT'
    const wrapper = mountModal(openAIAccount())
    await nextTick()
    expect(wrapper.findComponent(OAuthAuthorizationFlow).props('error')).toBe('OPENAI_SIWC_SPARK_SHADOW_CONFLICT')
  })

  it('resets OpenAI OAuth state when the flow requests a reset', async () => {
    const wrapper = mountModal(openAIAccount())
    wrapper.findComponent(OAuthAuthorizationFlow).vm.$emit('reset-authorization')
    expect(mocks.openaiOAuthState.resetState).toHaveBeenCalled()
  })

  it('requests the SIWC flow after manually switching a Codex account to the SIWC radio', async () => {
    const wrapper = mountModal(openAIAccount())
    const flow = wrapper.findComponent(OAuthAuthorizationFlow)

    flow.vm.$emit('generate-url')
    await nextTick()
    expect(mocks.openaiOAuthState.generateAuthUrl).toHaveBeenLastCalledWith(null, undefined, 'codex')

    await flow.find('input[value="siwc"]').setValue()
    expect(mocks.openaiOAuthState.resetState).toHaveBeenCalledTimes(1)
    flow.vm.$emit('generate-url')
    await nextTick()
    expect(mocks.openaiOAuthState.generateAuthUrl).toHaveBeenLastCalledWith(null, undefined, 'siwc')
  })

  it('requests the Codex flow after manually switching a SIWC account back to manual', async () => {
    const wrapper = mountModal(openAIAccount('siwc'))
    const flow = wrapper.findComponent(OAuthAuthorizationFlow)

    flow.vm.$emit('generate-url')
    await nextTick()
    expect(mocks.openaiOAuthState.generateAuthUrl).toHaveBeenLastCalledWith(null, undefined, 'siwc')

    await flow.find('input[value="manual"]').setValue()
    expect(mocks.openaiOAuthState.resetState).toHaveBeenCalledTimes(1)
    flow.vm.$emit('generate-url')
    await nextTick()
    expect(mocks.openaiOAuthState.generateAuthUrl).toHaveBeenLastCalledWith(null, undefined, 'codex')
  })

  it('switches a SIWC account back to Codex via the refresh-token radio', async () => {
    const codexToken = { access_token: 'codex-at', refresh_token: 'codex-rt', client_id: 'app_codex' }
    mocks.openaiOAuthState.validateRefreshToken.mockResolvedValueOnce(codexToken)
    mocks.applyOAuthCredentials.mockResolvedValueOnce({ ...openAIAccount(), id: 7 })
    const wrapper = mountModal(openAIAccount('siwc'))
    const flow = wrapper.findComponent(OAuthAuthorizationFlow)

    await flow.find('input[value="refresh_token"]').setValue()
    expect(mocks.openaiOAuthState.resetState).toHaveBeenCalledTimes(1)
    flow.vm.$emit('validate-refresh-token', 'codex-rt')
    await flushPromises()

    expect(mocks.openaiOAuthState.validateRefreshToken).toHaveBeenCalledWith('codex-rt', null)
    expect(mocks.applyOAuthCredentials).toHaveBeenCalledWith(7, expect.objectContaining({
      type: 'oauth',
      credentials: codexToken
    }))
    expect(mocks.applyOAuthCredentials.mock.calls[0]?.[1]?.credentials).not.toHaveProperty('auth_mode')
  })

  it('falls back to the raw API message for RT re-auth failures without a mapped code', async () => {
    mocks.openaiOAuthState.validateRefreshToken.mockResolvedValueOnce({ access_token: 'at', refresh_token: 'rt' })
    mocks.applyOAuthCredentials.mockRejectedValueOnce({ status: 400, reason: 'UNKNOWN_REASON', message: 'backend says no' })
    const wrapper = mountModal(openAIAccount('siwc'))
    const flow = wrapper.findComponent(OAuthAuthorizationFlow)

    await flow.find('input[value="refresh_token"]').setValue()
    flow.vm.$emit('validate-refresh-token', 'rt')
    await flushPromises()

    expect(mocks.showError).toHaveBeenCalledWith('backend says no')
  })
})
