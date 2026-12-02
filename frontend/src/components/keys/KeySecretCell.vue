<template>
  <div
    v-if="variant === 'box'"
    class="flex min-w-0 items-center justify-between gap-2 rounded-lg border border-edge bg-surface-2 px-2.5 py-1.5"
  >
    <code class="min-w-0 flex-1 truncate font-mono text-[11.5px] text-ink-2">
      {{ revealed ? value : maskApiKey(value) }}
    </code>
    <div class="flex shrink-0 items-center gap-1">
      <button
        type="button"
        class="inline-flex h-6 w-6 items-center justify-center rounded-md text-ink-3 transition-colors duration-150 hover:bg-surface-3 hover:text-ink focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 motion-reduce:transition-none"
        :title="t(revealed ? 'keys.hideKey' : 'keys.showKey')"
        :aria-label="t(revealed ? 'keys.hideKey' : 'keys.showKey')"
        @click.stop="toggleReveal"
      >
        <Icon :name="revealed ? 'eyeOff' : 'eye'" size="xs" :stroke-width="1.75" />
      </button>
      <button
        type="button"
        class="inline-flex h-6 items-center gap-1 rounded-md px-1.5 text-[11px] font-semibold transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 motion-reduce:transition-none"
        :class="
          copied
            ? 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300'
            : 'text-primary-700 hover:bg-primary-50'
        "
        :title="copied ? t('keys.copied') : t('keys.copyToClipboard')"
        :aria-label="t('keys.copyToClipboard')"
        @click.stop="$emit('copy')"
      >
        <Icon :name="copied ? 'check' : 'copy'" size="xs" :stroke-width="1.8" />
        <span>{{ copied ? t('keys.endpoints.copied') : t('keys.useKeyModal.copy') }}</span>
      </button>
    </div>
  </div>

  <div v-else class="mt-0.5 flex min-w-0 items-center gap-1 text-ink-3">
    <code class="truncate font-mono text-[11px] text-ink-2">{{ revealed ? value : maskApiKey(value) }}</code>
    <button
      type="button"
      class="inline-flex h-5 w-5 shrink-0 items-center justify-center rounded text-ink-3 transition-colors duration-150 hover:bg-surface-3 hover:text-ink focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 motion-reduce:transition-none"
      :title="t(revealed ? 'keys.hideKey' : 'keys.showKey')"
      :aria-label="t(revealed ? 'keys.hideKey' : 'keys.showKey')"
      @click.stop="toggleReveal"
    >
      <Icon :name="revealed ? 'eyeOff' : 'eye'" size="xs" :stroke-width="1.75" />
    </button>
    <button
      type="button"
      class="inline-flex h-5 w-5 shrink-0 items-center justify-center rounded transition-colors duration-150 hover:bg-surface-3 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 motion-reduce:transition-none"
      :class="copied ? 'text-emerald-700 dark:text-emerald-300' : 'text-ink-3 hover:text-primary-700'"
      :title="copied ? t('keys.copied') : t('keys.copyToClipboard')"
      :aria-label="t('keys.copyToClipboard')"
      @click.stop="$emit('copy')"
    >
      <Icon :name="copied ? 'check' : 'copy'" size="xs" :stroke-width="1.8" />
    </button>
  </div>
</template>

<script setup lang="ts">
import { onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { maskApiKey } from '@/utils/maskApiKey'

const props = withDefaults(
  defineProps<{
    value: string
    copied: boolean
    variant?: 'inline' | 'box'
  }>(),
  {
    variant: 'inline'
  }
)

defineEmits<{ copy: [] }>()

const { t } = useI18n()
const revealed = ref(false)
let timer: ReturnType<typeof setTimeout> | undefined

function hide() {
  clearTimeout(timer)
  revealed.value = false
}

function toggleReveal() {
  if (revealed.value) return hide()
  revealed.value = true
  timer = setTimeout(hide, 10_000)
}

watch(() => props.value, hide)
onUnmounted(hide)
</script>
