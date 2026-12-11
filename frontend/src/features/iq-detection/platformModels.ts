import { isKnownPlatform } from '@/constants/platformCatalog'
import type { IQDetectionConfig } from './types'

const EXCLUDED_PLATFORMS = new Set<string>(['composite', 'typesafe'])

/**
 * Curated probe model presets per concrete generative LLM platform.
 * First item in each list aligns with backend DefaultIQDetectionModelForPlatform.
 */
export const IQ_DETECTION_PLATFORM_MODEL_PRESETS: Record<string, readonly string[]> = {
  openai: ['gpt-5.4', 'gpt-5.5', 'gpt-5.6-sol', 'gpt-6', 'gpt-6.1-sol'],
  anthropic: ['claude-sonnet-4-6', 'claude-opus-4-6', 'claude-sonnet-5-5', 'claude-opus-5-5'],
  gemini: ['gemini-3.5-flash', 'gemini-3.1-pro-preview', 'gemini-2.5-pro', 'gemini-4-argon'],
  antigravity: [
    'claude-sonnet-4-6',
    'claude-opus-4-6-thinking',
    'gemini-3.1-pro-preview',
    'gemini-3.5-flash'
  ],
  grok: ['grok-4.5', 'grok-4', 'grok-4.6', 'grok-4.7'],
  kimi: ['kimi-k2.5', 'kimi-k2-thinking', 'kimi-k2-turbo-preview'],
  zhipu: ['glm-5', 'glm-4.7', 'glm-4.5'],
  deepseek: ['deepseek-v4-pro', 'deepseek-flash', 'deepseek-v4-flash'],
  minimax: ['MiniMax-M2.5', 'MiniMax-M2.1'],
  opencode_go: ['glm-5.3', 'deepseek-v4-flash', 'kimi-k2.5'],
  command_code: ['deepseek/deepseek-v4-flash', 'anthropic/claude-sonnet-4-6', 'openai/gpt-5.4'],
  cline: ['deepseek/deepseek-v4-flash', 'anthropic/claude-sonnet-4-6', 'openai/gpt-5.4'],
  ollama_cloud: ['gpt-oss:120b', 'glm-5.3', 'deepseek-v4-pro:0813', 'qwen3.5:397b']
}

export function isIQDetectionSupportedPlatform(platform: string | null | undefined): boolean {
  const normalized = (platform ?? '').trim().toLowerCase()
  if (!normalized || EXCLUDED_PLATFORMS.has(normalized)) {
    return false
  }
  return isKnownPlatform(normalized)
}

export function getIQDetectionPlatformModelPresets(
  platform: string | null | undefined
): readonly string[] {
  const normalized = (platform ?? '').trim().toLowerCase()
  return IQ_DETECTION_PLATFORM_MODEL_PRESETS[normalized] ?? IQ_DETECTION_PLATFORM_MODEL_PRESETS.openai
}

export function defaultIQDetectionModelForPlatform(
  platform: string | null | undefined,
  legacyOpenAIModel?: string
): string {
  const normalized = (platform ?? '').trim().toLowerCase()
  if (normalized === 'openai' && legacyOpenAIModel?.trim()) {
    return legacyOpenAIModel.trim()
  }
  const presets = getIQDetectionPlatformModelPresets(normalized)
  return presets[0] ?? 'gpt-5.4'
}

export function resolveIQGroupModel(
  cfg: IQDetectionConfig | null | undefined,
  groupId: number,
  platform: string | null | undefined
): string {
  const configured = cfg?.group_models?.[String(groupId)]?.trim()
  if (configured) {
    return configured
  }
  return defaultIQDetectionModelForPlatform(platform, cfg?.model)
}
