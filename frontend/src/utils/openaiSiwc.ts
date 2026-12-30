/**
 * Shared helpers for OpenAI "Sign in with ChatGPT" (SIWC) accounts.
 *
 * SIWC accounts are identified by `credentials.auth_mode === 'siwc'`. They do not
 * go through the Codex upstream, so Codex-only `extra` switches must never be
 * persisted on them, and they do not support the OpenAI privacy setting.
 */

export const OPENAI_SIWC_AUTH_MODE = 'siwc'
export const OPENAI_SIWC_DIRECT_TOKEN_SCOPE = 'chatgpt.tokens.use.direct'

/** Codex-only `extra` keys that are meaningless (or harmful) on SIWC accounts. */
export const OPENAI_SIWC_STRIPPED_CODEX_EXTRA_KEYS = [
  'openai_responses_flatten_namespaces',
  'codex_image_generation_bridge',
  'codex_image_generation_bridge_enabled',
  'codex_image_generation_explicit_tool_policy',
  'codex_video_read_bridge',
  'codex_video_read_bridge_enabled',
  'codex_cli_only',
  'codex_cli_only_allow_app_server',
  'codex_request_compression',
  'codex_fingerprint_mode'
] as const

export interface StripSiwcExtraOptions {
  /** Also remove `privacy_mode` (SIWC does not support privacy settings). */
  includePrivacyMode?: boolean
}

/**
 * Remove Codex-only keys (and optionally `privacy_mode`) from `extra` in place.
 * Returns the same object for convenience; `undefined` is passed through.
 */
export function stripSiwcCodexExtra<T extends Record<string, unknown> | undefined>(
  extra: T,
  options: StripSiwcExtraOptions = {}
): T {
  if (!extra) return extra
  for (const key of OPENAI_SIWC_STRIPPED_CODEX_EXTRA_KEYS) delete extra[key]
  if (options.includePrivacyMode) delete extra.privacy_mode
  return extra
}

/** Whether an account's credentials mark it as a SIWC account. */
export function isOpenAISiwcCredentials(credentials: unknown): boolean {
  if (!credentials || typeof credentials !== 'object') return false
  return (credentials as Record<string, unknown>).auth_mode === OPENAI_SIWC_AUTH_MODE
}

const readString = (obj: unknown, path: string[]): string => {
  let cur: unknown = obj
  for (const key of path) {
    if (!cur || typeof cur !== 'object' || Array.isArray(cur)) return ''
    cur = (cur as Record<string, unknown>)[key]
  }
  return typeof cur === 'string' ? cur.trim() : ''
}

const firstString = (obj: unknown, paths: string[][]): string => {
  for (const path of paths) {
    const value = readString(obj, path)
    if (value) return value
  }
  return ''
}

/**
 * Mirrors the backend codex-session import detection: an entry is SIWC when its
 * `auth_mode` is `siwc`, or its `scope` contains `chatgpt.tokens.use.direct`
 * (looked up at the top level, under `credentials`, or under `tokens`).
 */
export function isSiwcImportEntry(entry: unknown): boolean {
  if (!entry || typeof entry !== 'object' || Array.isArray(entry)) return false
  const authMode = firstString(entry, [
    ['auth_mode'],
    ['authMode'],
    ['credentials', 'auth_mode'],
    ['credentials', 'authMode'],
    ['tokens', 'auth_mode'],
    ['tokens', 'authMode']
  ]).toLowerCase()
  if (authMode === OPENAI_SIWC_AUTH_MODE) return true
  const scope = firstString(entry, [['scope'], ['credentials', 'scope'], ['tokens', 'scope']])
  return scope
    .toLowerCase()
    .split(/\s+/)
    .includes(OPENAI_SIWC_DIRECT_TOKEN_SCOPE)
}

const tryParseJSON = (text: string): unknown => {
  try {
    return JSON.parse(text)
  } catch {
    return undefined
  }
}

/**
 * Whether a Codex-session import payload (single JSON object, JSON array, or one
 * token / JSON object per line) contains at least one SIWC entry.
 */
export function codexImportContainsSiwc(content: string): boolean {
  const trimmed = content.trim()
  if (!trimmed) return false
  const whole = tryParseJSON(trimmed)
  if (whole !== undefined) {
    return Array.isArray(whole) ? whole.some(isSiwcImportEntry) : isSiwcImportEntry(whole)
  }
  return trimmed
    .split(/\r?\n/)
    .map(line => line.trim())
    .filter(line => line.startsWith('{'))
    .some(line => isSiwcImportEntry(tryParseJSON(line)))
}
