<template>
  <div
    v-if="draft"
    class="overflow-hidden rounded-card border border-edge bg-surface shadow-xs"
    data-testid="iq-user-visible-section"
  >
    <div class="flex items-center justify-between gap-4 bg-surface-2 px-4 py-3 sm:px-5">
      <div class="min-w-0">
        <h3 id="iq-user-visible-title" class="text-[13.5px] font-semibold text-ink">
          {{ t('iqDetection.settings.userVisibleSectionTitle') }}
        </h3>
        <p class="mt-0.5 max-w-[72ch] text-xs leading-relaxed text-ink-2">
          {{ t('iqDetection.settings.userVisibleSectionHint') }}
        </p>
      </div>
      <Toggle
        v-model="userVisibleModel"
        data-testid="iq-user-visible-toggle"
        :aria-label="t('iqDetection.settings.userVisibleLabel')"
      />
    </div>

    <div
      v-if="savedUserVisible"
      class="flex flex-wrap items-center justify-between gap-3 border-t border-edge px-4 py-2.5 sm:px-5"
    >
      <code class="font-mono text-xs text-ink-2">/monitor</code>
      <router-link to="/monitor" data-testid="iq-user-visible-link" class="btn btn-secondary btn-sm shrink-0">
        {{ t('iqDetection.settings.userVisibleOpenLink') }}
        <Icon name="arrowRight" size="xs" />
      </router-link>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'
import { useIQSettingsContext } from './useIQSettingsDraft'

const { t } = useI18n()
const { draft, savedUserVisible } = useIQSettingsContext()

/** `user_visible` is optional on older payloads; the switch always reads a boolean. */
const userVisibleModel = computed<boolean>({
  get: () => draft.value?.user_visible === true,
  set: (value) => {
    if (draft.value) draft.value.user_visible = value
  }
})
</script>
