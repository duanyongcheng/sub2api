import type { LocationQuery } from 'vue-router'
import { CONCRETE_PLATFORM_OPTIONS } from '@/constants/platforms'

/** An explicit monitor or account-pool link overrides remembered filters without inventing an account ID. */
export function accountMonitorContext(query?: LocationQuery) {
  const source = query?.source
  if (source !== 'channel-monitor' && source !== 'account-pool') return null
  const validPlatform =
    typeof query?.platform === 'string' &&
    CONCRETE_PLATFORM_OPTIONS.some((option) => option.value === query.platform)
      ? query.platform
      : ''
  const platform = validPlatform || (source === 'account-pool' ? 'openai' : '')
  const group =
    typeof query?.group === 'string' &&
    /^\d+$/.test(query.group) &&
    Number.isSafeInteger(Number(query.group)) &&
    Number(query.group) > 0
      ? query.group
      : ''
  return { platform, group, status: '' }
}
