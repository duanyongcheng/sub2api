<template>
  <div v-if="draft" class="overflow-hidden rounded-card border border-edge bg-surface shadow-xs" data-testid="iq-methodology">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-edge bg-surface-2 px-4 py-3 sm:px-5">
      <h3 class="flex items-center gap-2 text-[13.5px] font-semibold text-ink">
        <Icon name="infoCircle" size="sm" class="text-primary-600 dark:text-primary-400" />
        {{
          previewBenchmark === 'dubias_fingerprint' ? t('iqDetection.fingerprint.settings') : previewBenchmark === 'pelican_svg'
            ? t('iqDetection.settings.pelicanPromptPreviewTitle')
            : t('iqDetection.settings.promptPreviewTitle')
        }}
      </h3>
      <div class="flex flex-wrap items-center gap-2">
        <div class="seg flex-wrap">
          <button
            v-for="bench in IQ_DETECTION_BENCHMARK_OPTIONS"
            :key="`doc-${bench}`"
            type="button"
            :data-testid="`iq-methodology-tab-${bench}`"
            :class="{ on: previewBenchmark === bench }"
            @click="previewBenchmark = bench"
          >
            {{ t(`iqDetection.benchmark.${bench}`) }}
          </button>
        </div>
        <button
          v-if="previewBenchmark !== 'dubias_fingerprint'"
          type="button"
          class="btn btn-secondary btn-sm !h-7 !px-2.5 text-xs"
          @click="showPromptPreview = !showPromptPreview"
        >
          {{
            showPromptPreview
              ? t('iqDetection.settings.promptPreviewToggleHide')
              : t('iqDetection.settings.promptPreviewToggleShow')
          }}
        </button>
      </div>
    </div>

    <div class="px-4 py-3.5 sm:px-5">
      <p v-if="previewBenchmark === 'dubias_fingerprint'" class="text-xs leading-relaxed text-ink-2">{{ t('iqDetection.fingerprint.closed') }}</p>
      <ul v-else-if="previewBenchmark === 'pelican_svg'" class="list-disc space-y-1.5 pl-4 text-xs leading-relaxed text-ink-2">
        <li>{{ t('iqDetection.settings.pelicanMethodologyBullet1') }}</li>
        <li>{{ t('iqDetection.settings.pelicanMethodologyBullet2') }}</li>
        <li>{{ t('iqDetection.settings.pelicanMethodologyBullet3') }}</li>
      </ul>
      <ul v-else class="list-disc space-y-1.5 pl-4 text-xs leading-relaxed text-ink-2">
        <li>{{ t('iqDetection.settings.methodologyBullet1') }}</li>
        <li>{{ t('iqDetection.settings.methodologyBullet2') }}</li>
        <li>{{ t('iqDetection.settings.methodologyBullet3') }}</li>
      </ul>

      <pre
        v-if="previewBenchmark !== 'dubias_fingerprint' && showPromptPreview && activePromptPreview"
        class="mt-3 overflow-x-auto whitespace-pre-wrap rounded-field border border-edge bg-surface-3 p-3.5 font-mono text-xs leading-relaxed text-ink"
      >{{ activePromptPreview }}</pre>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { IQDetectionBenchmarkType } from '../types'
import { IQ_DETECTION_BENCHMARK_OPTIONS } from '../verdictMeta'
import { useIQSettingsContext } from './useIQSettingsDraft'

const { t } = useI18n()
const { draft } = useIQSettingsContext()
const previewBenchmark = ref<IQDetectionBenchmarkType>('candy_logic')
const showPromptPreview = ref(false)

const activePromptPreview = computed(() => {
  if (!draft.value) return ''
  const map = draft.value.builtin_prompts
  if (map && map[previewBenchmark.value]) return map[previewBenchmark.value]
  return draft.value.builtin_prompt
})
</script>
