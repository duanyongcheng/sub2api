<template>
  <div v-if="windows.length" :class="compact ? 'w-full' : 'min-w-[152px]'">
    <div class="flex gap-2.5">
      <div
        v-for="window in windows"
        :key="window.label"
        class="min-w-0 flex-1"
        :title="`${window.label}: $${window.used.toFixed(2)} / $${window.limit.toFixed(2)}${window.reset ? ` (${formatReset(window.reset)})` : ''}`"
      >
        <div class="mb-1 flex items-center justify-between gap-1 text-[10.5px] font-semibold tabular-nums text-ink-3">
          <span>{{ window.label }}</span>
          <span
            :class="
              window.ratio >= 1
                ? 'text-red-700 dark:text-red-300'
                : window.ratio >= 0.8
                  ? 'text-amber-700 dark:text-amber-300'
                  : 'text-ink-2'
            "
          >
            {{ Math.round(window.ratio * 100) }}%
          </span>
        </div>
        <div class="h-1 overflow-hidden rounded-full bg-surface-3">
          <div
            class="h-full rounded-full transition-[width] duration-150 motion-reduce:transition-none"
            :class="window.ratio >= 1 ? 'bg-red-500' : window.ratio >= 0.8 ? 'bg-amber-500' : 'bg-primary-500'"
            :style="{ width: `${Math.min(window.ratio * 100, 100)}%` }"
          />
        </div>
      </div>
    </div>
    <button
      v-if="showReset && windows.some((window) => window.used > 0)"
      type="button"
      class="mt-1.5 inline-flex items-center gap-1 text-[11px] font-medium text-ink-3 transition-colors hover:text-primary-700 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40"
      :title="t('keys.resetRateLimitUsage')"
      @click.stop="$emit('reset')"
    >
      <Icon name="refresh" size="xs" />
      {{ t('keys.resetUsage') }}
    </button>
  </div>
  <span v-else-if="!hideEmpty" class="text-xs text-ink-3">—</span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { ApiKey } from '@/types'

const props = withDefaults(
  defineProps<{
    apiKey: ApiKey
    formatReset: (value: string | null) => string
    compact?: boolean
    showReset?: boolean
    hideEmpty?: boolean
  }>(),
  {
    compact: false,
    showReset: true,
    hideEmpty: false
  }
)

defineEmits<{ reset: [] }>()
const { t } = useI18n()

const windows = computed(() =>
  [
    { label: '5H', used: props.apiKey.usage_5h ?? 0, limit: props.apiKey.rate_limit_5h, reset: props.apiKey.reset_5h_at },
    { label: '1D', used: props.apiKey.usage_1d ?? 0, limit: props.apiKey.rate_limit_1d, reset: props.apiKey.reset_1d_at },
    { label: '7D', used: props.apiKey.usage_7d ?? 0, limit: props.apiKey.rate_limit_7d, reset: props.apiKey.reset_7d_at }
  ]
    .filter((window) => window.limit > 0)
    .map((window) => ({ ...window, ratio: Math.max(0, window.used / window.limit) }))
)
</script>
