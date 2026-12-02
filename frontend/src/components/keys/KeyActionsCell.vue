<template>
  <div
    class="flex items-center gap-1.5"
    :class="variant === 'card' ? 'w-full justify-between' : 'justify-end'"
  >
    <button
      type="button"
      class="inline-flex h-7 shrink-0 items-center gap-1 whitespace-nowrap rounded-lg border border-primary-500/35 bg-primary-50 px-2.5 text-[11.5px] font-semibold text-primary-700 transition-colors duration-150 hover:bg-primary-100/80 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 motion-reduce:transition-none"
      :title="t('keys.useKey')"
      @click.stop="$emit('use')"
    >
      <Icon name="terminal" size="xs" :stroke-width="1.8" class="shrink-0" />
      <span>{{ variant === 'card' ? t('keys.quickConnect') : t('keys.connectShort') }}</span>
    </button>

    <div class="flex shrink-0 items-center gap-1">
      <button
        type="button"
        class="inline-flex h-7 shrink-0 items-center justify-center gap-1 whitespace-nowrap rounded-lg border border-edge-strong bg-surface text-[11.5px] font-semibold text-ink-2 transition-colors duration-150 hover:bg-surface-2 hover:text-ink focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 motion-reduce:transition-none"
        :class="variant === 'card' ? 'px-2.5' : 'w-7'"
        :title="t('common.edit')"
        @click.stop="$emit('edit')"
      >
        <Icon name="edit" size="xs" :stroke-width="1.75" class="shrink-0" />
        <span :class="variant === 'card' ? '' : 'sr-only'">{{ t('common.edit') }}</span>
      </button>

      <button
        ref="trigger"
        type="button"
        class="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-edge-strong bg-surface text-ink-2 transition-colors duration-150 hover:bg-surface-2 hover:text-ink focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 motion-reduce:transition-none"
        :title="t('common.more')"
        :aria-label="t('common.more')"
        :aria-expanded="open"
        aria-haspopup="menu"
        @click.stop="toggleMenu"
      >
        <Icon name="more" size="sm" :stroke-width="1.8" />
      </button>
    </div>

    <Teleport to="body">
      <div v-if="open" class="fixed inset-0 z-[9998]" aria-hidden="true" @click="closeMenu" />
      <div
        v-if="open"
        role="menu"
        class="fixed z-[9999] w-48 overflow-hidden rounded-field border border-edge bg-surface p-1 shadow-lg"
        :style="position"
      >
        <button
          v-if="showChangeGroup"
          :ref="(el) => setMenuRef(0, el)"
          type="button"
          role="menuitem"
          class="menu-item"
          @click="closeMenu(); $emit('changeGroup')"
        >
          <Icon name="swap" size="sm" class="text-ink-3" />
          <span>{{ t('keys.changeGroup') }}</span>
        </button>

        <button
          v-if="!hideImport"
          :ref="(el) => setMenuRef(1, el)"
          type="button"
          role="menuitem"
          class="menu-item"
          @click="closeMenu(); $emit('import')"
        >
          <Icon name="upload" size="sm" class="text-ink-3" />
          <span>{{ t('keys.importToCcSwitch') }}</span>
        </button>

        <button
          :ref="(el) => setMenuRef(2, el)"
          type="button"
          role="menuitem"
          class="menu-item"
          @click="closeMenu(); $emit('toggle')"
        >
          <Icon :name="active ? 'ban' : 'checkCircle'" size="sm" class="text-ink-3" />
          <span>{{ t(active ? 'keys.disable' : 'keys.enable') }}</span>
        </button>

        <button
          v-if="canResetRateLimit"
          type="button"
          role="menuitem"
          class="menu-item"
          @click="closeMenu(); $emit('resetRateLimit')"
        >
          <Icon name="refresh" size="sm" class="text-ink-3" />
          <span>{{ t('keys.resetRateLimitUsage') }}</span>
        </button>

        <div class="my-1 border-t border-edge" role="separator" />

        <button
          type="button"
          role="menuitem"
          class="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-[12px] font-medium text-red-700 transition-colors hover:bg-red-500/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-red-500/40 dark:text-red-300"
          @click="closeMenu(); $emit('delete')"
        >
          <Icon name="trash" size="sm" />
          <span>{{ t('common.delete') }}</span>
        </button>
      </div>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { nextTick, ref, type ComponentPublicInstance } from 'vue'
import { useEventListener } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

withDefaults(
  defineProps<{
    active: boolean
    hideImport?: boolean
    showChangeGroup?: boolean
    canResetRateLimit?: boolean
    variant?: 'row' | 'card'
  }>(),
  {
    hideImport: false,
    showChangeGroup: false,
    canResetRateLimit: false,
    variant: 'row'
  }
)

defineEmits<{
  use: []
  import: []
  toggle: []
  edit: []
  changeGroup: []
  resetRateLimit: []
  delete: []
}>()

const { t } = useI18n()
const open = ref(false)
const trigger = ref<HTMLButtonElement | null>(null)
const menuItems = ref<Map<number, HTMLButtonElement>>(new Map())
const position = ref({ top: '0px', left: '0px' })

function setMenuRef(index: number, el: Element | ComponentPublicInstance | null) {
  if (el instanceof HTMLButtonElement) {
    menuItems.value.set(index, el)
  } else {
    menuItems.value.delete(index)
  }
}

function closeMenu() {
  open.value = false
}

async function toggleMenu() {
  if (open.value) return closeMenu()
  const rect = trigger.value?.getBoundingClientRect()
  if (!rect) return
  const menuHeight = 200
  const menuWidth = 192
  const fitsBelow = window.innerHeight - rect.bottom >= menuHeight
  const top = fitsBelow
    ? rect.bottom + 4
    : Math.max(8, rect.top - menuHeight - 4)
  const left = Math.max(8, Math.min(rect.right - menuWidth, window.innerWidth - menuWidth - 8))
  position.value = { top: `${top}px`, left: `${left}px` }
  open.value = true
  await nextTick()
  const firstKey = [...menuItems.value.keys()].sort((a, b) => a - b)[0]
  if (firstKey !== undefined) {
    menuItems.value.get(firstKey)?.focus()
  }
}

useEventListener(window, 'scroll', closeMenu, true)
useEventListener(window, 'resize', closeMenu)
useEventListener(document, 'keydown', (event: KeyboardEvent) => {
  if (event.key === 'Escape' && open.value) {
    closeMenu()
    trigger.value?.focus()
  }
})
</script>

<style scoped>
.menu-item {
  @apply flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-[12px] font-medium text-ink-2 transition-colors hover:bg-surface-3 hover:text-ink focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40;
}
</style>
