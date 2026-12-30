import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return { ...actual, useI18n: () => ({ t: (key: string) => key }) }
})

import PlatformTypeBadge from '../PlatformTypeBadge.vue'

const mountBadge = (props: Record<string, unknown>) => mount(PlatformTypeBadge, {
  props: { platform: 'openai', type: 'oauth', ...props },
  global: { stubs: { Icon: true, PlatformIcon: true, GrokFreeIcon: true } }
})

describe('PlatformTypeBadge SIWC', () => {
  it('renders SIWC as the OpenAI OAuth mode label', () => {
    expect(mountBadge({ authMode: 'siwc' }).text()).toContain('SIWC')
  })

  it('hides the privacy badge for SIWC accounts even with a stale privacy_mode', () => {
    const siwc = mountBadge({ authMode: 'siwc', privacyMode: 'training_off' })
    expect(siwc.text()).not.toContain('Private')
    expect(siwc.html()).not.toContain('admin.accounts.privacyTrainingOff')

    const codex = mountBadge({ privacyMode: 'training_off' })
    expect(codex.text()).toContain('Private')
  })
})
