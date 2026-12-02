<template>
  <div v-if="allEndpoints.length > 0" class="relative inline-flex">
    <button
      ref="triggerRef"
      type="button"
      class="inline-flex h-[34px] items-center gap-1.5 rounded-field border border-primary-500/35 bg-primary-50 px-2.5 text-[12px] font-semibold text-primary-700 transition-colors duration-150 hover:bg-primary-100/80 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 focus-visible:ring-offset-2 focus-visible:ring-offset-surface motion-reduce:transition-none"
      :aria-expanded="open"
      aria-haspopup="dialog"
      data-test="endpoint-popover-trigger"
      @click="toggle"
    >
      <Icon name="globe" size="xs" :stroke-width="1.8" class="shrink-0" />
      <span>{{ t('keys.endpoints.title') }}</span>
      <span class="rounded-full bg-primary-500/15 px-1.5 py-px text-[11px] font-bold tabular-nums text-primary-700">
        {{ allEndpoints.length }}
      </span>
      <Icon
        name="chevronDown"
        size="xs"
        :stroke-width="2"
        class="shrink-0 transition-transform duration-150 motion-reduce:transition-none"
        :class="open ? 'rotate-180' : ''"
      />
    </button>

    <Teleport to="body">
      <div
        v-if="open"
        class="fixed inset-0 z-[9990]"
        aria-hidden="true"
        @click="close"
      />
      <div
        v-if="open"
        ref="panelRef"
        role="dialog"
        :aria-label="t('keys.endpoints.title')"
        data-test="endpoint-popover-panel"
        class="fixed z-[9991] w-[min(420px,calc(100vw-24px))] overflow-hidden rounded-card border border-edge bg-surface shadow-lg"
        :style="panelStyle"
      >
        <div class="flex items-center justify-between border-b border-edge bg-surface-2 px-4 py-2.5">
          <div class="flex items-center gap-2">
            <Icon name="globe" size="sm" class="text-primary-700" />
            <span class="text-[13px] font-semibold text-ink">{{ t('keys.endpoints.title') }}</span>
          </div>
          <span class="text-[11px] text-ink-3">{{ t('keys.endpoints.clickToCopy') }}</span>
        </div>

        <div class="max-h-[340px] divide-y divide-edge overflow-y-auto">
          <div
            v-for="(item, index) in allEndpoints"
            :key="`${item.endpoint}-${index}`"
            class="px-4 py-3 transition-colors duration-150 hover:bg-surface-2/70 motion-reduce:transition-none"
          >
            <div class="flex items-center justify-between gap-2">
              <div class="flex min-w-0 items-center gap-1.5">
                <span class="truncate text-[12.5px] font-semibold text-ink">{{ item.name }}</span>
                <span
                  v-if="item.isDefault"
                  class="shrink-0 rounded-full bg-primary-50 px-2 py-px text-[10.5px] font-semibold text-primary-700"
                >
                  {{ t('keys.endpoints.default') }}
                </span>
              </div>

              <div class="flex shrink-0 items-center gap-1.5">
                <button
                  type="button"
                  class="inline-flex h-7 items-center gap-1 rounded-lg border px-2 text-[11.5px] font-semibold transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 motion-reduce:transition-none"
                  :class="
                    copiedEndpoint === item.endpoint
                      ? 'border-emerald-500/35 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
                      : 'border-edge-strong bg-surface text-ink-2 hover:bg-surface-2 hover:text-ink'
                  "
                  :aria-label="tooltipHint(item.endpoint)"
                  @click="copy(item.endpoint)"
                >
                  <Icon
                    :name="copiedEndpoint === item.endpoint ? 'check' : 'copy'"
                    size="xs"
                    :stroke-width="2"
                  />
                  <span>{{ copiedEndpoint === item.endpoint ? t('keys.endpoints.copied') : t('keys.useKeyModal.copy') }}</span>
                </button>

                <a
                  :href="speedTestUrl(item.endpoint)"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="inline-flex h-7 items-center gap-1 rounded-lg border border-edge-strong bg-surface px-2 text-[11.5px] font-semibold text-ink-2 transition-colors duration-150 hover:bg-surface-2 hover:text-ink focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 motion-reduce:transition-none"
                  :title="t('keys.endpoints.speedTest')"
                >
                  <Icon name="bolt" size="xs" :stroke-width="1.8" />
                  <span>{{ t('keys.endpoints.speedTest') }}</span>
                </a>
              </div>
            </div>

            <div class="mt-1.5 flex items-center justify-between gap-2">
              <code
                class="min-w-0 flex-1 cursor-pointer truncate rounded-lg bg-surface-3 px-2 py-1 font-mono text-[11.5px] text-ink-2 transition-colors hover:text-primary-700 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40"
                role="button"
                tabindex="0"
                @click="copy(item.endpoint)"
                @keydown.enter.prevent="copy(item.endpoint)"
                @keydown.space.prevent="copy(item.endpoint)"
              >{{ item.endpoint }}</code>
              <span
                v-if="copiedEndpoint === item.endpoint"
                class="shrink-0 text-[11px] font-medium text-emerald-700 dark:text-emerald-300"
              >
                {{ t('keys.endpoints.copiedHint') }}
              </span>
            </div>

            <p
              v-if="item.description"
              class="mt-1.5 break-words text-[11.5px] leading-4 text-ink-3"
            >
              {{ item.description }}
            </p>
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { useEventListener } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { useClipboard } from '@/composables/useClipboard'
import Icon from '@/components/icons/Icon.vue'
import type { CustomEndpoint } from '@/types'

const props = defineProps<{
  apiBaseUrl: string
  customEndpoints: CustomEndpoint[]
}>()

const { t } = useI18n()
const { copyToClipboard } = useClipboard()

const open = ref(false)
const triggerRef = ref<HTMLButtonElement | null>(null)
const panelRef = ref<HTMLElement | null>(null)
const panelStyle = ref<Record<string, string>>({})
const copiedEndpoint = ref<string | null>(null)

let copiedResetTimer: number | undefined

const allEndpoints = computed(() => {
  const items: Array<{ name: string; endpoint: string; description: string; isDefault: boolean }> = []
  if (props.apiBaseUrl) {
    items.push({
      name: t('keys.endpoints.defaultRoute'),
      endpoint: props.apiBaseUrl,
      description: '',
      isDefault: true
    })
  }
  for (const ep of props.customEndpoints) {
    items.push({ ...ep, isDefault: false })
  }
  return items
})

function updatePosition() {
  const rect = triggerRef.value?.getBoundingClientRect()
  if (!rect) return
  const panelWidth = Math.min(420, window.innerWidth - 24)
  const left = Math.max(12, Math.min(rect.right - panelWidth, window.innerWidth - panelWidth - 12))
  const top = Math.min(rect.bottom + 6, Math.max(12, window.innerHeight - 220))
  panelStyle.value = {
    top: `${top}px`,
    left: `${left}px`
  }
}

function toggle() {
  if (open.value) {
    close()
    return
  }
  updatePosition()
  open.value = true
}

function close() {
  open.value = false
}

async function copy(url: string) {
  const success = await copyToClipboard(url, t('keys.endpoints.copied'))
  if (!success) return

  copiedEndpoint.value = url
  if (copiedResetTimer !== undefined) {
    window.clearTimeout(copiedResetTimer)
  }
  copiedResetTimer = window.setTimeout(() => {
    if (copiedEndpoint.value === url) {
      copiedEndpoint.value = null
    }
  }, 1800)
}

function tooltipHint(endpoint: string): string {
  return copiedEndpoint.value === endpoint
    ? t('keys.endpoints.copiedHint')
    : t('keys.endpoints.clickToCopy')
}

function speedTestUrl(endpoint: string): string {
  return `https://www.tcptest.cn/http/${encodeURIComponent(endpoint)}`
}

useEventListener(document, 'keydown', (event: KeyboardEvent) => {
  if (event.key === 'Escape' && open.value) {
    close()
    triggerRef.value?.focus()
  }
})

useEventListener(window, 'resize', () => {
  if (open.value) updatePosition()
})

onBeforeUnmount(() => {
  if (copiedResetTimer !== undefined) {
    window.clearTimeout(copiedResetTimer)
  }
})
</script>
