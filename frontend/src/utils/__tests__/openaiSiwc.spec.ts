import { describe, expect, it } from 'vitest'

import {
  OPENAI_SIWC_STRIPPED_CODEX_EXTRA_KEYS,
  codexImportContainsSiwc,
  isOpenAISiwcCredentials,
  isSiwcImportEntry,
  stripSiwcCodexExtra
} from '../openaiSiwc'

const codexExtra = (): Record<string, unknown> => ({
  openai_responses_flatten_namespaces: true,
  codex_image_generation_bridge: true,
  codex_image_generation_bridge_enabled: true,
  codex_image_generation_explicit_tool_policy: 'allow',
  codex_video_read_bridge: true,
  codex_video_read_bridge_enabled: true,
  codex_cli_only: true,
  codex_cli_only_allow_app_server: true,
  codex_request_compression: true,
  codex_fingerprint_mode: 'full',
  privacy_mode: 'training_off',
  openai_passthrough: true,
  openai_oauth_responses_websockets_v2_mode: 'ctx_pool',
  openai_long_context_billing_enabled: true
})

describe('openaiSiwc utils', () => {
  it('strips exactly the 10 Codex-only extra keys and keeps shared settings', () => {
    expect(OPENAI_SIWC_STRIPPED_CODEX_EXTRA_KEYS).toHaveLength(10)
    const extra = stripSiwcCodexExtra(codexExtra())
    for (const key of OPENAI_SIWC_STRIPPED_CODEX_EXTRA_KEYS) expect(extra).not.toHaveProperty(key)
    expect(extra).toEqual({
      privacy_mode: 'training_off',
      openai_passthrough: true,
      openai_oauth_responses_websockets_v2_mode: 'ctx_pool',
      openai_long_context_billing_enabled: true
    })
  })

  it('optionally strips privacy_mode and passes undefined through', () => {
    expect(stripSiwcCodexExtra(codexExtra(), { includePrivacyMode: true })).not.toHaveProperty('privacy_mode')
    expect(stripSiwcCodexExtra(undefined)).toBeUndefined()
  })

  it('detects SIWC credentials by auth_mode only', () => {
    expect(isOpenAISiwcCredentials({ auth_mode: 'siwc' })).toBe(true)
    expect(isOpenAISiwcCredentials({ auth_mode: 'agent_identity' })).toBe(false)
    expect(isOpenAISiwcCredentials({})).toBe(false)
    expect(isOpenAISiwcCredentials(undefined)).toBe(false)
  })

  it('detects SIWC import entries by auth_mode or direct-token scope at any supported path', () => {
    expect(isSiwcImportEntry({ auth_mode: 'SIWC' })).toBe(true)
    expect(isSiwcImportEntry({ credentials: { authMode: 'siwc' } })).toBe(true)
    expect(isSiwcImportEntry({ tokens: { scope: 'openid chatgpt.tokens.use.direct' } })).toBe(true)
    expect(isSiwcImportEntry({ scope: 'openid profile offline_access' })).toBe(false)
    expect(isSiwcImportEntry({ tokens: { access_token: 'at', refresh_token: 'rt' } })).toBe(false)
    expect(isSiwcImportEntry('siwc')).toBe(false)
  })

  it('detects SIWC in single-object, array and line-delimited import payloads', () => {
    const siwc = { auth_mode: 'siwc', client_id: 'issued', scope: 'chatgpt.tokens.use.direct', access_token: 'at' }
    const codex = { tokens: { access_token: 'at', refresh_token: 'rt' } }
    expect(codexImportContainsSiwc(JSON.stringify(siwc, null, 2))).toBe(true)
    expect(codexImportContainsSiwc(JSON.stringify([codex, siwc]))).toBe(true)
    expect(codexImportContainsSiwc(`eyJhbGciOi.token\n${JSON.stringify(siwc)}`)).toBe(true)
    expect(codexImportContainsSiwc(JSON.stringify(codex))).toBe(false)
    expect(codexImportContainsSiwc('eyJhbGciOi.plain.access.token')).toBe(false)
    expect(codexImportContainsSiwc('   ')).toBe(false)
  })
})
