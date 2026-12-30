<template>
  <BaseDialog
    :show="show && Boolean(activeRun)"
    :title="dialogTitle"
    width="extra-wide"
    @close="emit('close')"
  >
    <div v-if="activeRun" class="space-y-4">
      <!-- Detection Batch & Probe Model Switcher -->
      <section
        class="space-y-2.5 rounded-card border border-edge bg-surface-2 p-3"
        data-testid="iq-detail-batch-bar"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex min-w-0 flex-wrap items-center gap-2">
            <span class="inline-flex items-center gap-1.5 text-xs font-semibold text-ink">
              <Icon name="clock" size="xs" class="text-primary-600 dark:text-primary-400" />
              <span>{{ t('iqDetection.detail.batchSwitcherTitle') }}</span>
            </span>

            <span
              v-if="batchRuns.length > 0"
              class="rounded-full bg-surface-3 px-2 py-0.5 font-mono text-[11px] font-medium tabular-nums text-ink-2"
              data-testid="iq-detail-batch-position"
            >
              {{
                t('iqDetection.detail.batchPosition', {
                  current: Math.max(1, activeBatchIndex + 1),
                  total: batchRuns.length
                })
              }}
            </span>

            <!-- Probe model tabs when multiple models have runs for this group + benchmark -->
            <div
              v-if="availableModels.length > 1"
              class="inline-flex flex-wrap items-center gap-1 rounded-lg border border-edge bg-surface p-0.5"
              role="tablist"
              :aria-label="t('iqDetection.detail.modelSwitcherAria')"
              data-testid="iq-detail-model-tabs"
            >
              <button
                v-for="model in availableModels"
                :key="model"
                type="button"
                role="tab"
                :aria-selected="selectedModel === model"
                :data-testid="`iq-detail-model-tab-${model}`"
                :data-model="model"
                class="inline-flex items-center gap-1.5 rounded-md px-2 py-1 font-mono text-xs transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500"
                :class="
                  selectedModel === model
                    ? 'bg-primary-50 font-semibold text-primary-800 ring-1 ring-inset ring-primary-500/30 dark:bg-primary-950/50 dark:text-primary-200'
                    : 'text-ink-2 hover:bg-surface-2 hover:text-ink'
                "
                @click="switchModel(model)"
              >
                <span
                  v-if="latestRunsByModel[model]"
                  class="h-1.5 w-1.5 shrink-0 rounded-full"
                  :class="verdictDotClasses(latestRunsByModel[model].verdict)"
                  aria-hidden="true"
                />
                <span>{{ model }}</span>
              </button>
            </div>

            <span
              v-if="loadingBatches"
              class="inline-flex items-center gap-1 text-[11px] text-ink-3"
              role="status"
            >
              <Icon name="refresh" size="xs" class="motion-safe:animate-spin" />
              <span>{{ t('iqDetection.detail.batchLoading') }}</span>
            </span>

            <span
              v-else-if="batchLoadError"
              class="inline-flex items-center gap-1.5 text-[11px] text-amber-700 dark:text-amber-300"
              role="status"
            >
              <span>{{ t('iqDetection.detail.batchLoadFailed') }}</span>
              <button
                type="button"
                class="font-semibold underline hover:text-ink"
                data-testid="iq-detail-batch-retry"
                @click="reloadCurrentBatches"
              >
                {{ t('iqDetection.public.states.retry') }}
              </button>
            </span>
          </div>

          <div class="flex flex-wrap items-center gap-1.5">
            <span class="rounded-full bg-surface-3 px-2 py-0.5 font-mono text-[11px] tabular-nums text-ink-2">
              #{{ activeRun.id }} · {{ runModeOrTriggerLabel(activeRun) }}
            </span>

            <template v-if="batchRuns.length > 1">
              <button
                type="button"
                class="btn btn-secondary btn-sm !h-7 !px-2 text-xs"
                data-testid="iq-detail-batch-newer"
                :disabled="activeBatchIndex <= 0"
                @click="stepBatch(-1)"
              >
                <Icon name="chevronLeft" size="xs" />
                <span>{{ t('iqDetection.detail.newerBatch') }}</span>
              </button>
              <button
                type="button"
                class="btn btn-secondary btn-sm !h-7 !px-2 text-xs"
                data-testid="iq-detail-batch-older"
                :disabled="activeBatchIndex < 0 || activeBatchIndex >= batchRuns.length - 1"
                @click="stepBatch(1)"
              >
                <span>{{ t('iqDetection.detail.olderBatch') }}</span>
                <Icon name="chevronRight" size="xs" />
              </button>
            </template>
          </div>
        </div>

        <!-- Horizontal Batch Timeline Cards (newest on the left) -->
        <div
          v-if="batchRuns.length > 0"
          class="flex gap-1.5 overflow-x-auto pb-0.5"
          role="listbox"
          :aria-label="t('iqDetection.detail.batchSwitcherTitle')"
          data-testid="iq-detail-batch-list"
        >
          <button
            v-for="(batch, idx) in batchRuns"
            :key="batch.id"
            type="button"
            role="option"
            :aria-selected="batch.id === activeRun.id"
            :data-testid="`iq-detail-batch-item-${batch.id}`"
            class="shrink-0 rounded-lg border px-2.5 py-1.5 text-left transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500"
            :class="
              batch.id === activeRun.id
                ? 'border-primary-500 bg-primary-50/70 text-ink ring-1 ring-inset ring-primary-500/25 dark:bg-primary-950/45'
                : 'border-edge bg-surface text-ink-2 hover:bg-surface-3 hover:text-ink'
            "
            @click="selectBatch(batch)"
          >
            <div class="flex items-center gap-1.5 text-[11.5px] font-medium tabular-nums">
              <span
                class="h-1.5 w-1.5 shrink-0 rounded-full"
                :class="verdictDotClasses(batch.verdict)"
                aria-hidden="true"
              />
              <span class="font-mono text-ink">{{ formatDateTime(batch.completed_at) }}</span>
              <span
                v-if="idx === 0"
                class="rounded bg-surface-3 px-1.5 py-0.2 text-[10px] font-semibold text-ink-2"
              >
                {{ t('iqDetection.detail.latestBatchBadge') }}
              </span>
            </div>
            <div class="mt-0.5 flex items-center justify-between gap-2 font-mono text-[11px] tabular-nums text-ink-3">
              <span class="text-ink-2">{{ formatBatchChipSummary(batch) }}</span>
              <span>#{{ batch.id }}</span>
            </div>
          </button>
        </div>
      </section>

      <!-- Hairline summary strip -->
      <div
        class="grid grid-cols-2 divide-y divide-edge overflow-hidden rounded-card border border-edge bg-surface-2 sm:grid-cols-4 lg:grid-cols-7 lg:divide-x lg:divide-y-0"
      >
        <div class="px-3.5 py-2.5">
          <div class="text-[11px] font-semibold text-ink-3">
            {{ t('iqDetection.detail.metaBenchmark') }}
          </div>
          <div class="mt-1">
            <span
              class="inline-flex items-center rounded-full px-2 py-0.5 text-xs font-semibold"
              :class="benchmarkBadgeClasses(benchmarkType)"
            >
              {{ t(`iqDetection.benchmark.${benchmarkType}`) }}
            </span>
          </div>
        </div>

        <div class="px-3.5 py-2.5">
          <div class="text-[11px] font-semibold text-ink-3">
            {{ t('iqDetection.overview.colVerdict') }}
          </div>
          <div class="mt-1">
            <span
              class="inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 text-xs font-semibold"
              :class="verdictBadgeClasses(activeRun.verdict)"
            >
              <span class="h-1.5 w-1.5 rounded-full" :class="verdictDotClasses(activeRun.verdict)" />
              {{ t(`iqDetection.verdict.${activeRun.verdict}`) }}
            </span>
          </div>
        </div>

        <div class="px-3.5 py-2.5">
          <div class="text-[11px] font-semibold text-ink-3">
            {{
              isPelican
                ? t('iqDetection.detail.metaScore')
                : t('iqDetection.detail.metaAccuracy')
            }}
          </div>
          <div class="mt-1 font-mono text-sm font-bold tabular-nums text-ink">
            <template v-if="isPelican">
              <span :class="scoreTextClasses(activeRun.avg_score ?? 0)">
                {{ t('iqDetection.pelican.scoreUnit', { score: Math.round(activeRun.avg_score ?? 0) }) }}
              </span>
              <span class="ml-1 text-xs font-normal text-ink-3">
                ({{ activeRun.correct_count }}/{{ activeRun.graded_count || activeRun.tests_count }})
              </span>
            </template>
            <template v-else>
              {{ activeRun.correct_count }}/{{ activeRun.graded_count || activeRun.tests_count }}
            </template>
          </div>
        </div>

        <div class="px-3.5 py-2.5">
          <div class="text-[11px] font-semibold text-ink-3">
            {{ t('iqDetection.detail.metaRequestedModel') }}
          </div>
          <div class="mt-1 truncate font-mono text-xs font-medium text-ink">
            {{ activeRun.requested_model || '—' }}
          </div>
        </div>

        <div class="px-3.5 py-2.5">
          <div class="text-[11px] font-semibold text-ink-3">
            {{ t('iqDetection.detail.metaResponseModel') }}
          </div>
          <div class="mt-1 truncate font-mono text-xs font-medium text-ink">
            {{ activeRun.response_model || '—' }}
          </div>
        </div>

        <div class="px-3.5 py-2.5">
          <div class="text-[11px] font-semibold text-ink-3">
            {{ t('iqDetection.detail.metaEffort') }}
          </div>
          <div class="mt-1 font-mono text-xs font-semibold uppercase text-ink">
            {{ activeRun.reasoning_effort }}
          </div>
        </div>

        <div class="col-span-2 px-3.5 py-2.5 sm:col-span-2 lg:col-span-1">
          <div class="text-[11px] font-semibold text-ink-3">
            {{ t('iqDetection.detail.metaCompletedAt') }}
          </div>
          <div class="mt-1 font-mono text-xs tabular-nums text-ink-2">
            {{ formatDateTime(activeRun.completed_at) }}
          </div>
        </div>
      </div>

      <!-- Run-level error banner -->
      <div
        v-if="activeRun.error_message"
        class="rounded-field border border-red-500/30 bg-red-500/10 px-4 py-2.5 text-xs text-red-700 dark:text-red-300"
      >
        {{ activeRun.error_message }}
      </div>

      <!-- Quick Sample Status Filter when a batch probed multiple accounts / rounds -->
      <div
        v-if="activeRun.samples && activeRun.samples.length > 1"
        class="flex flex-wrap items-center gap-1.5"
        data-testid="iq-detail-sample-filter"
      >
        <button
          v-for="filterOpt in sampleFilterOptions"
          :key="filterOpt.key"
          type="button"
          :data-testid="`iq-detail-sample-filter-${filterOpt.key}`"
          :aria-pressed="sampleFilter === filterOpt.key"
          class="inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-medium tabular-nums transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500"
          :class="
            sampleFilter === filterOpt.key
              ? 'border-primary-500/50 bg-primary-50 text-primary-800 dark:bg-primary-950/45 dark:text-primary-200'
              : 'border-edge bg-surface text-ink-2 hover:bg-surface-2 hover:text-ink'
          "
          @click="sampleFilter = filterOpt.key"
        >
          <span
            v-if="filterOpt.dotClass"
            class="h-1.5 w-1.5 shrink-0 rounded-full"
            :class="filterOpt.dotClass"
            aria-hidden="true"
          />
          <span>{{ filterOpt.label }}</span>
        </button>
      </div>

      <!-- Pelican SVG Interactive Stage & Diagnostic Breakdown -->
      <section
        v-if="isPelican && activePelicanSample"
        class="overflow-hidden rounded-card border border-edge bg-surface"
        data-testid="iq-pelican-detail-stage"
      >
        <!-- Stage toolbar -->
        <div
          class="flex flex-wrap items-center justify-between gap-2 border-b border-edge bg-surface-2 px-4 py-2.5"
        >
          <div class="flex flex-wrap items-center gap-2">
            <!-- Sample selector when tests_per_group > 1 -->
            <div v-if="activeRun.samples.length > 1" class="seg" role="tablist">
              <button
                v-for="s in activeRun.samples"
                :key="s.run_index"
                type="button"
                class="font-mono text-xs"
                :class="{ on: selectedSampleIndex === s.run_index }"
                :aria-pressed="selectedSampleIndex === s.run_index"
                @click="selectedSampleIndex = s.run_index"
              >
                #{{ s.run_index }}
                <span v-if="s.graded" class="ml-1 opacity-75">({{ s.score ?? s.pelican_eval?.score ?? 0 }})</span>
              </button>
            </div>

            <!-- Live Preview vs Source Code mode switch -->
            <div class="seg" role="tablist">
              <button
                type="button"
                data-testid="iq-pelican-mode-preview"
                :class="{ on: stageMode === 'preview' }"
                :aria-pressed="stageMode === 'preview'"
                @click="stageMode = 'preview'"
              >
                {{ t('iqDetection.pelican.previewTab') }}
              </button>
              <button
                type="button"
                data-testid="iq-pelican-mode-source"
                :class="{ on: stageMode === 'source' }"
                :aria-pressed="stageMode === 'source'"
                @click="stageMode = 'source'"
              >
                {{ t('iqDetection.pelican.sourceTab') }}
              </button>
            </div>
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <span class="hidden items-center gap-1 text-[11px] text-ink-2 sm:inline-flex">
              <Icon name="shield" size="xs" class="text-primary-600 dark:text-primary-400" />
              {{ t('iqDetection.pelican.sandboxNotice') }}
            </span>
            <button
              v-if="activePelicanHtml && stageMode === 'preview'"
              type="button"
              class="btn btn-secondary btn-sm !h-7 !px-2.5 text-xs"
              @click="replayTick += 1"
            >
              <Icon name="refresh" size="xs" />
              {{ t('iqDetection.pelican.replay') }}
            </button>
            <button
              v-if="activePelicanSample.artifact_html"
              type="button"
              class="btn btn-secondary btn-sm !h-7 !px-2.5 text-xs"
              @click="copyPelicanHTML"
            >
              <Icon name="copy" size="xs" />
              {{ t('iqDetection.pelican.copyHtml') }}
            </button>
          </div>
        </div>

        <!-- Stage Canvas or Source Code -->
        <div
          v-if="stageMode === 'preview'"
          class="relative aspect-[16/10] min-h-[280px] max-h-[520px] w-full overflow-hidden bg-surface-3"
        >
          <IQDetectionPelicanStage
            v-if="activePelicanHtml"
            :html="activePelicanHtml"
            :title="`${activeRun.group_name} #${activePelicanSample.run_index} Pelican SVG`"
            :replay-key="`${activeRun.id}-${activePelicanSample.run_index}-${replayTick}`"
          />
          <div
            v-else
            class="flex h-full w-full items-center justify-center px-6 text-center text-xs text-ink-3"
          >
            {{ activePelicanSample.error_message || t('iqDetection.pelican.noArtifact') }}
          </div>
        </div>

        <pre
          v-else
          class="max-h-[420px] overflow-auto bg-slate-950 p-4 font-mono text-xs leading-relaxed text-slate-100"
          data-testid="iq-pelican-source-code"
        >{{ activePelicanSample.artifact_html || activePelicanSample.answer_text || t('iqDetection.detail.emptyAnswer') }}</pre>

        <!-- Structural Eval Breakdown -->
        <div
          v-if="activePelicanSample.pelican_eval"
          class="space-y-2 border-t border-edge px-4 py-3 text-xs"
        >
          <div class="flex flex-wrap items-center gap-1.5">
            <span
              class="rounded-md bg-surface-3 px-2.5 py-0.5 font-mono font-bold tabular-nums"
              :class="scoreTextClasses(activePelicanSample.pelican_eval.score)"
            >
              {{ t('iqDetection.pelican.scoreUnit', { score: activePelicanSample.pelican_eval.score }) }}
            </span>

            <span
              class="rounded-md px-2 py-0.5 font-medium"
              :class="
                activePelicanSample.pelican_eval.has_complete_html
                  ? 'bg-emerald-500/10 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
                  : 'bg-amber-500/10 text-amber-700 dark:bg-amber-500/15 dark:text-amber-300'
              "
            >
              {{
                activePelicanSample.pelican_eval.has_complete_html
                  ? t('iqDetection.pelican.htmlCompleteChip')
                  : t('iqDetection.pelican.htmlIncompleteChip')
              }}
            </span>

            <span
              class="rounded-md px-2 py-0.5 font-medium"
              :class="
                activePelicanSample.pelican_eval.offline_compliant
                  ? 'bg-emerald-500/10 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
                  : 'bg-red-500/10 text-red-700 dark:bg-red-500/15 dark:text-red-300'
              "
            >
              {{
                activePelicanSample.pelican_eval.offline_compliant
                  ? t('iqDetection.pelican.offlinePassChip')
                  : t('iqDetection.pelican.offlineFailChip')
              }}
            </span>

            <span class="rounded-md bg-surface-3 px-2 py-0.5 font-mono tabular-nums text-ink-2">
              {{ t('iqDetection.pelican.primitivesChip', { count: activePelicanSample.pelican_eval.primitive_count }) }}
            </span>
            <span class="rounded-md bg-surface-3 px-2 py-0.5 font-mono tabular-nums text-ink-2">
              {{ t('iqDetection.pelican.curvesChip', { count: activePelicanSample.pelican_eval.curve_command_count }) }}
            </span>
            <span class="rounded-md bg-surface-3 px-2 py-0.5 font-mono tabular-nums text-ink-2">
              {{ t('iqDetection.pelican.groupsChip', { count: activePelicanSample.pelican_eval.group_count }) }}
            </span>
            <span class="rounded-md bg-surface-3 px-2 py-0.5 font-mono tabular-nums text-ink-2">
              {{ t('iqDetection.pelican.colorsChip', { count: activePelicanSample.pelican_eval.unique_color_count }) }}
            </span>

            <span
              class="rounded-md px-2 py-0.5 font-medium"
              :class="
                activePelicanSample.pelican_eval.has_animation
                  ? 'bg-emerald-500/10 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
                  : 'bg-rose-500/10 text-rose-700 dark:bg-rose-500/15 dark:text-rose-300'
              "
            >
              {{
                activePelicanSample.pelican_eval.has_animation
                  ? t('iqDetection.pelican.animationsChip', {
                      count: activePelicanSample.pelican_eval.animation_driver_count
                    })
                  : t('iqDetection.pelican.noAnimationChip')
              }}
            </span>

            <span
              class="rounded-md px-2 py-0.5 font-medium"
              :class="
                activePelicanSample.pelican_eval.wheel_pair_detected
                  ? 'bg-emerald-500/10 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
                  : 'bg-amber-500/10 text-amber-700 dark:bg-amber-500/15 dark:text-amber-300'
              "
            >
              {{
                activePelicanSample.pelican_eval.wheel_pair_detected
                  ? t('iqDetection.pelican.wheelsPassChip')
                  : t('iqDetection.pelican.wheelsMissChip')
              }}
            </span>
          </div>

          <div
            v-if="activePelicanSample.pelican_eval.semantic_parts_detected?.length"
            class="flex flex-wrap items-center gap-1.5 text-[11px] text-ink-2"
          >
            <span class="font-medium text-ink-3">
              {{ t('iqDetection.pelican.semanticPartsLabel') }}
            </span>
            <span
              v-for="part in activePelicanSample.pelican_eval.semantic_parts_detected"
              :key="part"
              class="rounded bg-primary-50 px-2 py-0.5 font-medium text-primary-700"
            >
              {{ formatPelicanPart(part) }}
            </span>
          </div>

          <div
            v-if="activePelicanSample.pelican_eval.issues?.length"
            class="flex flex-wrap items-center gap-1.5 text-[11px]"
          >
            <span class="font-medium text-amber-700 dark:text-amber-300">
              {{ t('iqDetection.pelican.issuesLabel') }}
            </span>
            <span
              v-for="issue in activePelicanSample.pelican_eval.issues"
              :key="issue"
              class="rounded bg-amber-500/10 px-2 py-0.5 text-amber-800 dark:bg-amber-500/15 dark:text-amber-200"
            >
              {{ formatPelicanIssue(issue) }}
            </span>
          </div>
        </div>
      </section>

      <section v-if="benchmarkType === 'dubias_fingerprint'" class="space-y-3" data-testid="iq-fingerprint-detail">
        <p class="text-xs leading-relaxed text-ink-2">{{ t('iqDetection.fingerprint.closed') }}</p>
        <p
          v-if="fingerprintRunSummary && fingerprintRunSummary.graded > 0"
          class="rounded-lg bg-surface-2 px-3 py-2 text-xs font-semibold tabular-nums text-ink"
          data-testid="iq-fingerprint-run-summary"
        >
          {{
            t('iqDetection.fingerprint.rates', {
              passRate: formatProbability(fingerprintRunSummary.passRate ?? undefined),
              confidence: formatProbability(fingerprintRunSummary.avgConfidence ?? undefined)
            })
          }}
          · {{ fingerprintRunSummary.correct }}/{{ fingerprintRunSummary.graded }}
        </p>
        <p
          v-if="activeRun.samples.length > 0 && filteredSamples.length === 0"
          class="rounded-card border border-edge bg-surface-2 px-4 py-6 text-center text-xs text-ink-3"
          data-testid="iq-detail-sample-empty"
        >
          {{ t('iqDetection.detail.sampleFilterEmpty') }}
        </p>
        <article
          v-for="sample in filteredSamples"
          :key="sample.run_index"
          class="space-y-3 rounded-card border border-edge p-4 text-xs text-ink-2"
          :data-testid="`iq-fingerprint-sample-${sample.run_index}`"
        >
          <h4 class="font-semibold text-ink">#{{ sample.run_index }} · {{ sample.account_name || sample.account_id }}</h4>
          <template v-if="sample.fingerprint_eval">
            <div class="flex flex-wrap items-center gap-2">
              <span class="rounded-full px-2 py-1 font-semibold" :class="verdictBadgeClasses(sample.verdict || activeRun.verdict)">
                {{ fingerprintDecision(sample) }} · {{ sample.fingerprint_eval.decision }}
              </span>
              <span>{{ t('iqDetection.detail.metaRequestedModel') }} <b>{{ sample.fingerprint_eval.expected_model || activeRun.requested_model }}</b></span>
              <span>{{ t('iqDetection.fingerprint.prediction') }} <b>{{ sample.fingerprint_eval.prediction_name || sample.fingerprint_eval.prediction || '—' }}</b></span>
              <span>{{ t('iqDetection.fingerprint.confidence') }} <b>{{ formatProbability(sample.fingerprint_eval.match_probability ?? sample.fingerprint_eval.probability) }}</b></span>
            </div>
            <div v-if="sample.fingerprint_eval.sequence" class="flex flex-wrap gap-x-5 gap-y-1 rounded-lg bg-surface-2 p-2 tabular-nums">
              <span>{{ t('iqDetection.fingerprint.correlation') }} {{ sample.fingerprint_eval.sequence.autocorrelation.toFixed(3) }}</span>
              <span>{{ t('iqDetection.fingerprint.steps') }} {{ formatProbability(sample.fingerprint_eval.sequence.small_step_share) }}</span>
              <span>model_like · {{ sample.fingerprint_eval.sequence.model_like }}</span>
            </div>
            <div v-if="sample.fingerprint_eval.candidates?.length" class="space-y-2">
              <h5 class="font-semibold text-ink">{{ t('iqDetection.fingerprint.ranking') }}</h5>
              <div v-for="candidate in sample.fingerprint_eval.candidates.slice(0, 4)" :key="candidate.model" class="flex items-center gap-3">
                <span class="w-1/3 truncate" :title="candidate.model">{{ candidate.display_name || candidate.model }}</span>
                <span class="h-2 flex-1 overflow-hidden rounded-full bg-surface-3">
                  <span class="block h-full bg-primary-500" :style="{ width: formatProbability(candidate.probability ?? candidate.score) }" />
                </span>
                <span class="w-14 text-right font-mono">{{ candidate.probability == null ? candidate.score.toFixed(3) : formatProbability(candidate.probability) }}</span>
              </div>
            </div>
            <div class="grid gap-2 sm:grid-cols-3">
              <div v-for="challenge in sample.fingerprint_eval.challenges" :key="challenge.index" class="space-y-1 rounded-field border border-edge p-3 tabular-nums">
                <h5 class="font-semibold" :class="challenge.accepted ? 'text-emerald-600' : 'text-amber-600'">
                  {{ t('iqDetection.fingerprint.challenge', { n: challenge.index + 1 }) }} · {{ challenge.challenge_id }}
                </h5>
                <div>{{ t('iqDetection.fingerprint.parsed', { count: challenge.parsed_numbers, total: challenge.expected_count }) }}</div>
                <div>{{ formatLatencyMs(challenge.latency_ms) }} · {{ formatTps(challenge.tps) }}</div>
                <div v-if="challenge.min_number_anomaly" class="font-semibold text-amber-600">{{ t('iqDetection.fingerprint.anomaly') }}</div>
                <p v-if="challenge.error_message" class="break-words text-rose-600">{{ challenge.error_message }}</p>
              </div>
            </div>
          </template>
          <p v-else>{{ sample.error_message || t('iqDetection.fingerprint.unscorable') }}</p>
        </article>
      </section>

      <!-- Samples table -->
      <div
        v-if="activeRun.samples && activeRun.samples.length > 0 && filteredSamples.length > 0"
        class="overflow-x-auto rounded-card border border-edge bg-surface"
      >
        <table class="min-w-full divide-y divide-edge text-left text-xs">
          <thead class="bg-surface-2 text-[11.5px] font-semibold text-ink-3">
            <tr>
              <th class="whitespace-nowrap px-3.5 py-2.5">{{ t('iqDetection.detail.colRun') }}</th>
              <th class="whitespace-nowrap px-3.5 py-2.5">{{ t('iqDetection.detail.colAccount') }}</th>
              <th class="whitespace-nowrap px-3.5 py-2.5">{{ t('iqDetection.detail.colProtocol') }}</th>
              <th class="whitespace-nowrap px-3.5 py-2.5">{{ t('iqDetection.detail.colOk') }}</th>
              <th class="whitespace-nowrap px-3.5 py-2.5">{{ t('iqDetection.detail.colTokens') }}</th>
              <th class="whitespace-nowrap px-3.5 py-2.5">{{ t('iqDetection.detail.colPerf') }}</th>
              <th class="whitespace-nowrap px-3.5 py-2.5">{{ t('iqDetection.detail.colModel') }}</th>
              <th class="whitespace-nowrap px-3.5 py-2.5">{{ t('iqDetection.detail.colOutput') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-edge bg-surface">
            <tr
              v-for="sample in filteredSamples"
              :key="sample.run_index"
              class="align-top transition-colors hover:bg-surface-2"
            >
              <td class="whitespace-nowrap px-3.5 py-3 font-mono font-semibold tabular-nums text-ink">
                #{{ sample.run_index }}
              </td>

              <td class="whitespace-nowrap px-3.5 py-3">
                <div class="font-medium text-ink">
                  {{ sample.account_name || `#${sample.account_id || '—'}` }}
                </div>
                <div v-if="sample.account_id" class="font-mono text-[11px] text-ink-3">
                  ID {{ sample.account_id }} · {{ sample.account_type || 'oauth' }}
                </div>
              </td>

              <td class="whitespace-nowrap px-3.5 py-3 font-mono text-[11px] text-ink-2">
                {{ sample.protocol || '—' }}
              </td>

              <td class="whitespace-nowrap px-3.5 py-3">
                <span
                  v-if="benchmarkType === 'dubias_fingerprint'"
                  class="rounded-full px-2 py-1 text-xs"
                  :class="verdictBadgeClasses(sample.verdict || activeRun.verdict)"
                >{{ fingerprintDecision(sample) }}</span>
                <span
                  v-else-if="!sample.graded"
                  class="inline-flex items-center gap-1 rounded-md bg-red-500/10 px-2 py-0.5 text-[11px] font-semibold text-red-700 dark:bg-red-500/15 dark:text-red-300"
                >
                  <Icon name="xCircle" size="xs" />
                  {{ t('iqDetection.detail.errorBadge') }}
                </span>
                <template v-else-if="isPelican">
                  <span
                    class="inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[11px] font-semibold"
                    :class="pelicanSampleBadgeClasses(sample.score ?? sample.pelican_eval?.score ?? 0, sample.ok)"
                  >
                    <Icon :name="sample.ok ? 'checkCircle' : 'exclamationTriangle'" size="xs" />
                    {{ formatPelicanSampleBadge(sample.score ?? sample.pelican_eval?.score ?? 0, sample.ok) }}
                  </span>
                </template>
                <span
                  v-else-if="sample.ok"
                  class="inline-flex items-center gap-1 rounded-md bg-emerald-500/10 px-2 py-0.5 text-[11px] font-semibold text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300"
                >
                  <Icon name="checkCircle" size="xs" />
                  {{ t('iqDetection.detail.passBadge') }}
                </span>
                <span
                  v-else
                  class="inline-flex items-center gap-1 rounded-md bg-rose-500/10 px-2 py-0.5 text-[11px] font-semibold text-rose-700 dark:bg-rose-500/15 dark:text-rose-300"
                >
                  <Icon name="xCircle" size="xs" />
                  {{ t('iqDetection.detail.failBadge') }}
                </span>
              </td>

              <td class="whitespace-nowrap px-3.5 py-3 font-mono tabular-nums text-ink-2">
                {{ sample.input_tokens }} / {{ sample.output_tokens }} /
                <span class="font-bold text-primary-700">
                  {{ sample.reasoning_tokens }}
                </span>
              </td>

              <td class="whitespace-nowrap px-3.5 py-3 font-mono tabular-nums text-ink-2">
                <div>{{ formatLatencyMs(sample.latency_ms) }}</div>
                <div class="text-[11px] text-ink-3">{{ formatTps(sample.tps) }}</div>
              </td>

              <td class="whitespace-nowrap px-3.5 py-3 font-mono text-[11px] text-ink-2">
                {{ sample.response_model || '—' }}
              </td>

              <td class="min-w-[260px] max-w-md px-3.5 py-3">
                <div
                  v-if="sample.error_message"
                  class="whitespace-pre-wrap break-words font-mono text-[11px] text-red-700 dark:text-red-300"
                >
                  {{ sample.error_message }}
                </div>
                <div
                  v-else
                  class="max-h-36 overflow-y-auto whitespace-pre-wrap break-words rounded-lg border border-edge bg-surface-2 px-2.5 py-1.5 text-[11px] leading-relaxed text-ink"
                >
                  {{ sample.answer_text || t('iqDetection.detail.emptyAnswer') }}
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p
        v-else-if="benchmarkType !== 'dubias_fingerprint' && activeRun.samples.length > 0 && filteredSamples.length === 0"
        class="rounded-card border border-edge bg-surface-2 px-4 py-6 text-center text-xs text-ink-3"
        data-testid="iq-detail-sample-empty"
      >
        {{ t('iqDetection.detail.sampleFilterEmpty') }}
      </p>
    </div>

    <template #footer>
      <div class="flex justify-end">
        <button type="button" class="btn btn-secondary btn-sm" @click="emit('close')">
          {{ t('common.close') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import axios from 'axios'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'
import { listIQDetectionRuns } from './api'
import type { IQDetectionGroupStatus, IQDetectionRun, IQDetectionSample } from './types'
import IQDetectionPelicanStage from './IQDetectionPelicanStage.vue'
import { summarizeFingerprintRun } from './fingerprintSummary'
import {
  benchmarkBadgeClasses,
  formatDateTime,
  formatProbability,
  formatLatencyMs,
  formatTps,
  normalizeBenchmarkType,
  scoreTextClasses,
  verdictBadgeClasses,
  verdictDotClasses
} from './verdictMeta'

const BATCH_HISTORY_PAGE_SIZE = 24
type SampleFilterKey = 'all' | 'abnormal' | 'passed'

const props = withDefaults(
  defineProps<{
    show: boolean
    run: IQDetectionRun | null
    groupStatus?: IQDetectionGroupStatus | null
  }>(),
  {
    groupStatus: null
  }
)

const emit = defineEmits<{
  (e: 'close'): void
}>()

const { t } = useI18n()
const appStore = useAppStore()

const stageMode = ref<'preview' | 'source'>('preview')
const selectedSampleIndex = ref<number>(1)
const replayTick = ref<number>(0)

const selectedModel = ref<string>('')
const selectedRunId = ref<number>(0)
const fetchedBatchesByModel = ref<Record<string, IQDetectionRun[]>>({})
const discoveredModels = ref<Record<string, IQDetectionRun>>({})
const loadingBatches = ref(false)
const batchLoadError = ref(false)
const sampleFilter = ref<SampleFilterKey>('all')

let batchAbort: AbortController | null = null

const benchmarkType = computed(() => normalizeBenchmarkType(props.run?.benchmark_type))
const isPelican = computed(() => benchmarkType.value === 'pelican_svg')

const latestRunsByModel = computed<Record<string, IQDetectionRun>>(() => {
  const map: Record<string, IQDetectionRun> = {
    ...discoveredModels.value
  }
  const fromGroup = props.groupStatus?.latest_runs_by_benchmark_model?.[benchmarkType.value]
  if (fromGroup) {
    for (const [model, r] of Object.entries(fromGroup)) {
      if (r) map[model] = r
    }
  }
  if (props.run) {
    const key = props.run.requested_model || ''
    const existing = map[key]
    if (!existing || props.run.id >= existing.id) {
      map[key] = props.run
    }
  }
  for (const [model, list] of Object.entries(fetchedBatchesByModel.value)) {
    if (list[0]) {
      const existing = map[model]
      if (!existing || list[0].id >= existing.id) {
        map[model] = list[0]
      }
    }
  }
  return map
})

const availableModels = computed<string[]>(() =>
  Object.keys(latestRunsByModel.value)
    .filter((m) => m.trim() !== '')
    .sort((a, b) => a.localeCompare(b))
)

const batchRuns = computed<IQDetectionRun[]>(() => {
  if (!props.run) return []
  const modelKey = selectedModel.value
  const byId = new Map<number, IQDetectionRun>()

  const fetched = fetchedBatchesByModel.value[modelKey] ?? []
  for (const item of fetched) {
    if (
      item.group_id === props.run.group_id &&
      normalizeBenchmarkType(item.benchmark_type) === benchmarkType.value &&
      (!modelKey || (item.requested_model || '') === modelKey)
    ) {
      byId.set(item.id, item)
    }
  }

  const latestForModel = latestRunsByModel.value[modelKey]
  if (
    latestForModel &&
    latestForModel.group_id === props.run.group_id &&
    normalizeBenchmarkType(latestForModel.benchmark_type) === benchmarkType.value &&
    (!byId.has(latestForModel.id) ||
      (latestForModel.samples?.length ?? 0) > (byId.get(latestForModel.id)?.samples?.length ?? 0))
  ) {
    byId.set(latestForModel.id, latestForModel)
  }

  if ((props.run.requested_model || '') === modelKey && !byId.has(props.run.id)) {
    byId.set(props.run.id, props.run)
  }

  return Array.from(byId.values()).sort((a, b) => {
    const ta = Date.parse(a.completed_at || a.created_at || '')
    const tb = Date.parse(b.completed_at || b.created_at || '')
    if (Number.isFinite(ta) && Number.isFinite(tb) && tb !== ta) {
      return tb - ta
    }
    return b.id - a.id
  })
})

const activeRun = computed<IQDetectionRun | null>(() => {
  if (!props.run) return null
  if (selectedRunId.value > 0) {
    const matched = batchRuns.value.find((item) => item.id === selectedRunId.value)
    if (matched) return matched
  }
  return batchRuns.value[0] ?? props.run
})

const activeBatchIndex = computed<number>(() => {
  if (!activeRun.value) return -1
  return batchRuns.value.findIndex((item) => item.id === activeRun.value?.id)
})

async function fetchBatches(modelKey: string, useUnfilteredDiscovery = false): Promise<void> {
  if (!props.run) return
  batchAbort?.abort()
  const controller = new AbortController()
  batchAbort = controller
  loadingBatches.value = true
  batchLoadError.value = false

  const targetGroupId = props.run.group_id
  const targetBenchmark = benchmarkType.value
  try {
    const resp = await listIQDetectionRuns(
      {
        group_id: targetGroupId,
        benchmark_type: targetBenchmark,
        model: !useUnfilteredDiscovery && modelKey ? modelKey : undefined,
        page: 1,
        page_size: BATCH_HISTORY_PAGE_SIZE
      },
      controller.signal
    )
    if (controller.signal.aborted) return
    const items = (resp.items ?? []).filter(
      (item) =>
        item.group_id === targetGroupId &&
        normalizeBenchmarkType(item.benchmark_type) === targetBenchmark
    )

    if (useUnfilteredDiscovery) {
      const nextByModel: Record<string, IQDetectionRun[]> = { ...fetchedBatchesByModel.value }
      const nextDiscovered: Record<string, IQDetectionRun> = { ...discoveredModels.value }
      for (const item of items) {
        const key = item.requested_model || ''
        if (!nextByModel[key]) nextByModel[key] = []
        nextByModel[key].push(item)
        const prev = nextDiscovered[key]
        if (!prev || item.id > prev.id) {
          nextDiscovered[key] = item
        }
      }
      fetchedBatchesByModel.value = nextByModel
      discoveredModels.value = nextDiscovered
    } else {
      fetchedBatchesByModel.value = {
        ...fetchedBatchesByModel.value,
        [modelKey]: items.filter((item) => !modelKey || (item.requested_model || '') === modelKey)
      }
    }

    if (selectedRunId.value <= 0 && batchRuns.value[0]) {
      selectedRunId.value = batchRuns.value[0].id
    }
  } catch (err) {
    if (!controller.signal.aborted && !axios.isCancel(err)) {
      batchLoadError.value = true
    }
  } finally {
    if (batchAbort === controller) {
      loadingBatches.value = false
    }
  }
}

function reloadCurrentBatches(): void {
  const hasOverviewModelMap = Boolean(
    props.groupStatus?.latest_runs_by_benchmark_model?.[benchmarkType.value]
  )
  void fetchBatches(selectedModel.value, !hasOverviewModelMap && !selectedModel.value)
}

function switchModel(model: string): void {
  if (selectedModel.value === model) return
  selectedModel.value = model
  sampleFilter.value = 'all'
  const cachedList = fetchedBatchesByModel.value[model]
  const seed = cachedList?.[0] ?? latestRunsByModel.value[model]
  selectedRunId.value = seed?.id ?? 0
  void fetchBatches(model, false)
}

function selectBatch(batch: IQDetectionRun): void {
  if (selectedRunId.value === batch.id) return
  selectedRunId.value = batch.id
  sampleFilter.value = 'all'
}

function stepBatch(delta: -1 | 1): void {
  const nextIdx = activeBatchIndex.value + delta
  if (nextIdx < 0 || nextIdx >= batchRuns.value.length) return
  selectBatch(batchRuns.value[nextIdx])
}

watch(
  () => [props.show, props.run?.id] as const,
  ([isOpen, runId]) => {
    if (!isOpen || !props.run || !runId) {
      batchAbort?.abort()
      loadingBatches.value = false
      return
    }
    const initialModel = props.run.requested_model || ''
    selectedModel.value = initialModel
    selectedRunId.value = props.run.id
    sampleFilter.value = 'all'
    fetchedBatchesByModel.value = {}
    discoveredModels.value = {}
    batchLoadError.value = false

    const hasOverviewModelMap = Boolean(
      props.groupStatus?.latest_runs_by_benchmark_model?.[benchmarkType.value]
    )
    void fetchBatches(initialModel, !hasOverviewModelMap)
  },
  { immediate: true }
)

watch(
  () => activeRun.value?.id,
  () => {
    stageMode.value = 'preview'
    replayTick.value = 0
    const firstWithArtifact = activeRun.value?.samples?.find((s) => Boolean(s.artifact_html))
    selectedSampleIndex.value =
      firstWithArtifact?.run_index ?? activeRun.value?.samples?.[0]?.run_index ?? 1
  },
  { immediate: true }
)

onUnmounted(() => {
  batchAbort?.abort()
})

const fingerprintRunSummary = computed(() =>
  activeRun.value && benchmarkType.value === 'dubias_fingerprint'
    ? summarizeFingerprintRun(activeRun.value)
    : null
)

const dialogTitle = computed(() =>
  t('iqDetection.detail.title', {
    group: activeRun.value?.group_name || `#${activeRun.value?.group_id ?? ''}`
  })
)

function isSamplePassed(sample: IQDetectionSample): boolean {
  if (!sample.graded) return false
  if (benchmarkType.value === 'dubias_fingerprint') {
    const result = sample.fingerprint_eval
    if (
      !result ||
      result.decision === 'unscorable' ||
      result.decision === 'not_model' ||
      result.decision === 'partial'
    ) {
      return false
    }
    if (sample.verdict && sample.verdict !== 'normal') return false
    if (!result.matched) return false
    const confidence = result.match_probability ?? result.probability
    if (confidence != null && confidence * 100 < result.confidence_threshold) return false
    return true
  }
  return Boolean(sample.ok)
}

const passedSamplesCount = computed(
  () => (activeRun.value?.samples ?? []).filter((s) => isSamplePassed(s)).length
)
const abnormalSamplesCount = computed(
  () => (activeRun.value?.samples?.length ?? 0) - passedSamplesCount.value
)

const sampleFilterOptions = computed(() => {
  const total = activeRun.value?.samples?.length ?? 0
  return [
    {
      key: 'all' as SampleFilterKey,
      label: t('iqDetection.detail.sampleFilterAll', { count: total }),
      dotClass: ''
    },
    {
      key: 'abnormal' as SampleFilterKey,
      label: t('iqDetection.detail.sampleFilterAbnormal', { count: abnormalSamplesCount.value }),
      dotClass: 'bg-rose-500'
    },
    {
      key: 'passed' as SampleFilterKey,
      label: t('iqDetection.detail.sampleFilterPassed', { count: passedSamplesCount.value }),
      dotClass: 'bg-emerald-500'
    }
  ]
})

const filteredSamples = computed<IQDetectionSample[]>(() => {
  const samples = activeRun.value?.samples ?? []
  if (sampleFilter.value === 'passed') {
    return samples.filter((s) => isSamplePassed(s))
  }
  if (sampleFilter.value === 'abnormal') {
    return samples.filter((s) => !isSamplePassed(s))
  }
  return samples
})

const activePelicanSample = computed<IQDetectionSample | null>(() => {
  if (!isPelican.value || !activeRun.value?.samples?.length) {
    return null
  }
  return (
    activeRun.value.samples.find((s) => s.run_index === selectedSampleIndex.value) ??
    activeRun.value.samples[0] ??
    null
  )
})

const activePelicanHtml = computed(() => activePelicanSample.value?.artifact_html?.trim() ?? '')

function runModeOrTriggerLabel(run: IQDetectionRun): string {
  if (run.trigger_type === 'quarantine_recheck' || !run.run_mode) {
    return t(`iqDetection.trigger.${run.trigger_type}`)
  }
  return t(`iqDetection.fingerprint.${run.run_mode}`)
}

function formatBatchChipSummary(batch: IQDetectionRun): string {
  const bt = normalizeBenchmarkType(batch.benchmark_type)
  if (bt === 'dubias_fingerprint') {
    const summary = summarizeFingerprintRun(batch)
    if (summary.graded === 0) {
      return t(`iqDetection.verdict.${batch.verdict}`)
    }
    return `${formatProbability(summary.passRate ?? undefined)} · ${summary.correct}/${summary.graded}`
  }
  if (bt === 'pelican_svg') {
    return t('iqDetection.pelican.scoreUnit', { score: Math.round(batch.avg_score ?? 0) })
  }
  return `${batch.correct_count}/${batch.graded_count || batch.tests_count} · ${t(`iqDetection.verdict.${batch.verdict}`)}`
}

function fingerprintDecision(sample: IQDetectionSample) {
  const result = sample.fingerprint_eval
  if (!result || result.decision === 'unscorable') return t('iqDetection.fingerprint.unscorable')
  if (result.decision === 'not_model') return t('iqDetection.fingerprint.not_model')
  const confidence = result.matched ? result.match_probability ?? result.probability : result.probability
  if (
    sample.verdict === 'warning' ||
    result.decision === 'partial' ||
    confidence == null ||
    confidence * 100 < result.confidence_threshold
  ) {
    return t('iqDetection.fingerprint.uncertain')
  }
  return t(result.matched ? 'iqDetection.fingerprint.matched' : 'iqDetection.fingerprint.mismatch')
}

function pelicanSampleBadgeClasses(score: number, ok: boolean): string {
  if (ok) {
    return 'bg-emerald-500/10 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
  }
  if (score >= 45) {
    return 'bg-amber-500/10 text-amber-700 dark:bg-amber-500/15 dark:text-amber-300'
  }
  return 'bg-rose-500/10 text-rose-700 dark:bg-rose-500/15 dark:text-rose-300'
}

function formatPelicanSampleBadge(score: number, ok: boolean): string {
  if (ok) return t('iqDetection.detail.pelicanPassBadge', { score })
  if (score >= 45) return t('iqDetection.detail.pelicanWarnBadge', { score })
  return t('iqDetection.detail.pelicanFailBadge', { score })
}

function formatPelicanPart(part: string): string {
  const known = ['pelican', 'beak_pouch', 'wing_body', 'bike_frame', 'pedal_crank']
  return known.includes(part) ? t(`iqDetection.pelican.parts.${part}`) : part
}

function formatPelicanIssue(issue: string): string {
  const known = [
    'missing_html_svg',
    'external_network_resource',
    'missing_svg_element',
    'missing_viewbox',
    'missing_animation',
    'wheel_pair_not_detected',
    'incomplete_html_wrapper',
    'low_svg_complexity',
    'lacks_bezier_curves'
  ]
  return known.includes(issue) ? t(`iqDetection.pelican.issues.${issue}`) : issue
}

async function copyPelicanHTML() {
  const html = activePelicanSample.value?.artifact_html
  if (!html) return
  try {
    await navigator.clipboard.writeText(html)
    appStore.showSuccess(t('iqDetection.pelican.copiedHtml'))
  } catch {
    // 忽略无剪贴板权限环境
  }
}
</script>
