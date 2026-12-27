<template>
  <section class="w-full space-y-4">
    <div
      v-if="loading && !draft"
      class="flex min-h-[220px] items-center justify-center rounded-card border border-edge bg-surface text-sm text-ink-3 shadow-xs"
    >
      <span class="animate-pulse">{{ t('common.loading') }}</span>
    </div>

    <template v-else-if="draft">
      <!-- Compact Save & Action Strip -->
      <div
        class="flex flex-wrap items-center justify-between gap-3 rounded-card border border-edge bg-surface px-4 py-3 shadow-xs sm:px-5"
      >
        <div class="min-w-0">
          <div class="flex flex-wrap items-center gap-2">
            <h2 class="text-[14px] font-semibold text-ink">
              {{ t('iqDetection.settings.title') }}
            </h2>
            <span
              v-if="dirty"
              class="inline-flex items-center gap-1 rounded-full bg-amber-500/10 px-2 py-0.5 text-[11px] font-semibold text-amber-700 ring-1 ring-inset ring-amber-600/25 dark:bg-amber-500/15 dark:text-amber-300"
            >
              <span class="h-1.5 w-1.5 rounded-full bg-amber-500" />
              {{ t('iqDetection.settings.unsavedBadge') }}
            </span>
          </div>
          <p class="mt-0.5 text-xs text-ink-2">
            {{ t('iqDetection.settings.description') }}
          </p>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            data-testid="iq-save-and-run-btn"
            :disabled="saveBlocked || running || draft.group_ids.length === 0"
            @click="handleSaveAndRun"
          >
            <Icon name="play" size="xs" />
            {{ t('iqDetection.settings.saveAndRun') }}
          </button>
          <button
            type="button"
            class="btn btn-primary btn-sm"
            data-testid="iq-save-config-btn"
            :disabled="saveBlocked || !dirty"
            @click="handleSave"
          >
            <Icon name="check" size="sm" />
            {{ saving ? t('iqDetection.settings.saving') : t('iqDetection.settings.save') }}
          </button>
        </div>
        <div v-if="conflict" class="strip strip-warn w-full text-xs" role="alert">
          {{ t('iqDetection.settings.conflictError') }}
          <button type="button" class="btn btn-secondary btn-sm" :disabled="loading" @click="loadConfig(true)">
            {{ t('iqDetection.settings.reloadConfig') }}
          </button>
        </div>
      </div>

      <!-- Asymmetric 2-Column Workspace: Target Groups (Left) + Probe/Schedule/Methodology (Right) -->
      <div
        class="grid grid-cols-1 gap-4 xl:grid-cols-[minmax(0,1.18fr)_minmax(0,1fr)] xl:items-start"
        :inert="saving || (loading && conflict)"
      >
        <!-- Left Column: Target Groups Multi-Select -->
        <div class="overflow-hidden rounded-card border border-edge bg-surface shadow-xs">
          <div class="border-b border-edge bg-surface-2 px-4 py-3 sm:px-5">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h3 class="text-[13.5px] font-semibold text-ink">
                  {{ t('iqDetection.settings.groupsSectionTitle') }}
                </h3>
                <p class="mt-0.5 text-xs text-ink-2">
                  {{ t('iqDetection.settings.groupsSectionHint') }}
                </p>
              </div>
              <span
                class="inline-flex items-center rounded-full bg-primary-50 px-2.5 py-0.5 text-xs font-semibold tabular-nums text-primary-700 ring-1 ring-inset ring-primary-500/25"
              >
                {{ t('iqDetection.settings.selectedGroupsCount', { count: draft.group_ids.length }) }}
              </span>
            </div>

            <div class="mt-3 flex flex-wrap items-center gap-2">
              <div class="relative min-w-[200px] flex-1">
                <Icon
                  name="search"
                  size="xs"
                  class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-ink-3"
                />
                <input
                  v-model="groupSearch"
                  type="search"
                  class="h-8 w-full rounded-lg border border-edge-strong bg-surface pl-8 pr-3 text-xs text-ink placeholder:text-ink-3 focus:border-primary-500 focus:outline-none focus:ring-[3px] focus:ring-primary-500/15"
                  :placeholder="t('iqDetection.settings.searchGroupsPlaceholder')"
                />
              </div>
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                data-testid="iq-select-active-groups-btn"
                :disabled="!groupsReady || filteredGroups.length === 0"
                @click="selectActiveGroups"
              >
                {{ t('iqDetection.settings.selectActiveGroups') }}
              </button>
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                data-testid="iq-clear-groups-btn"
                :disabled="draft.group_ids.length === 0"
                @click="clearSelectedGroups"
              >
                {{ t('iqDetection.settings.clearGroups') }}
              </button>
            </div>

            <!-- Platform filter tabs (only shown when groups span 2+ platforms) -->
            <div
              v-if="availablePlatforms.length > 1"
              class="mt-2.5 flex flex-wrap items-center gap-1.5"
              role="tablist"
              aria-label="Platform filter"
            >
              <button
                type="button"
                role="tab"
                data-testid="iq-platform-filter-all"
                :aria-selected="selectedPlatformFilter === ''"
                class="inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-[11px] font-medium transition-colors"
                :class="
                  selectedPlatformFilter === ''
                    ? 'border-primary-500 bg-primary-600 text-white'
                    : 'border-edge bg-surface text-ink-2 hover:border-edge-strong hover:text-ink'
                "
                @click="selectedPlatformFilter = ''"
              >
                <span>{{ t('iqDetection.settings.platformFilterAll') }}</span>
                <span class="font-mono text-[10px] opacity-80">{{ catalogGroups.length }}</span>
              </button>
              <button
                v-for="item in availablePlatforms"
                :key="item.platform"
                type="button"
                role="tab"
                :data-testid="`iq-platform-filter-${item.platform}`"
                :aria-selected="selectedPlatformFilter === item.platform"
                class="inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-[11px] font-medium transition-colors"
                :class="
                  selectedPlatformFilter === item.platform
                    ? 'border-primary-500 bg-primary-600 text-white'
                    : 'border-edge bg-surface text-ink-2 hover:border-edge-strong hover:text-ink'
                "
                @click="selectedPlatformFilter = item.platform"
              >
                <span>{{ platformLabel(item.platform) }}</span>
                <span class="font-mono text-[10px] opacity-80">
                  {{ item.selectedCount > 0 ? `${item.selectedCount}/${item.count}` : item.count }}
                </span>
              </button>
            </div>

            <!-- Batch per-group benchmark helper for currently visible selected groups -->
            <div
              v-if="selectedVisibleGroupIds.length > 0"
              class="mt-2.5 flex flex-wrap items-center justify-between gap-2 border-t border-edge/70 pt-2.5 text-[11px]"
              data-testid="iq-batch-benchmark-bar"
            >
              <span class="font-medium text-ink-2">
                {{
                  t('iqDetection.settings.batchBenchmarkLabel', {
                    count: selectedVisibleGroupIds.length
                  })
                }}
              </span>
              <div class="flex flex-wrap items-center gap-1">
                <button
                  v-for="benchmark in IQ_DETECTION_BENCHMARK_OPTIONS"
                  :key="benchmark" type="button" :data-testid="'iq-batch-benchmark-' + benchmark"
                  class="inline-flex items-center gap-1 rounded-md border border-edge bg-surface px-2 py-0.5 text-[11px] font-medium text-ink-2 transition-colors hover:border-primary-500/60 hover:text-primary-700 dark:hover:text-primary-300"
                  @click="applyBatchBenchmarks(benchmark)"
                >
                  <Icon :name="benchmark === 'pelican_svg' ? 'sparkles' : 'brain'" size="xs" />
                  <span>{{ t('iqDetection.benchmark.' + benchmark) }}</span>
                </button>
                <button
                  type="button"
                  data-testid="iq-batch-benchmark-both"
                  class="inline-flex items-center gap-1 rounded-md border border-edge bg-surface px-2 py-0.5 text-[11px] font-medium text-ink-2 transition-colors hover:border-primary-500/60 hover:text-primary-700 dark:hover:text-primary-300"
                  @click="applyBatchBenchmarks('both')"
                >
                  <Icon name="grid" size="xs" />
                  <span>{{ t('iqDetection.settings.batchBenchmarkBoth') }}</span>
                </button>
              </div>
            </div>
          </div>

          <div class="max-h-[620px] overflow-y-auto p-4 sm:p-5">
            <div v-if="groupsFailed" class="space-y-2 py-6 text-center text-xs text-ink-2" role="alert">
              <p>{{ t('admin.groups.failedToLoad') }}</p>
              <button type="button" class="btn btn-secondary btn-sm" @click="loadGroups">
                {{ t('common.tryAgain') }}
              </button>
            </div>
            <div v-else-if="loadingGroups" class="py-10 text-center text-xs text-ink-3">
              {{ t('iqDetection.settings.loadingGroups') }}
            </div>
            <div
              v-else-if="filteredGroups.length === 0 && staleSelectedIds.length === 0"
              class="py-10 text-center text-xs text-ink-3"
            >
              {{ t('iqDetection.settings.noMatchingGroups') }}
            </div>
            <div v-else class="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
              <!-- Stale group IDs that no longer exist in catalog -->
              <label
                v-for="staleId in staleSelectedIds"
                :key="`stale-${staleId}`"
                class="flex cursor-pointer items-start gap-2.5 rounded-field border border-amber-500/35 bg-amber-500/10 p-2.5 text-xs transition-colors hover:border-amber-500/60"
              >
                <input
                  type="checkbox"
                  class="mt-0.5 h-4 w-4 rounded border-edge-strong accent-primary-600"
                  :checked="selectedSet.has(staleId)"
                  @change="toggleGroup(staleId)"
                />
                <span class="font-medium text-amber-800 dark:text-amber-200">
                  {{ t('iqDetection.settings.staleGroupHint', { id: staleId }) }}
                </span>
              </label>

              <!-- Supported multi-platform catalog groups -->
              <div
                v-for="group in filteredGroups"
                :key="group.id"
                :data-group-id="group.id"
                class="flex flex-col rounded-field border transition-colors"
                :class="
                  selectedSet.has(group.id)
                    ? 'border-primary-500 bg-primary-50/50 dark:bg-primary-950/25'
                    : 'border-edge bg-surface hover:border-edge-strong hover:bg-surface-2'
                "
              >
                <label class="flex cursor-pointer items-start gap-2.5 p-2.5">
                  <input
                    type="checkbox"
                    class="mt-0.5 h-4 w-4 shrink-0 rounded border-edge-strong accent-primary-600"
                    :data-testid="`iq-group-checkbox-${group.id}`"
                    :checked="selectedSet.has(group.id)"
                    :disabled="isReservedGroup(group.id)"
                    @change="toggleGroup(group.id, group.platform)"
                  />
                  <div class="min-w-0 flex-1">
                    <div class="flex items-center justify-between gap-2">
                      <span class="truncate text-[13px] font-semibold text-ink">
                        {{ group.name }}
                      </span>
                      <span class="shrink-0 font-mono text-[11px] text-ink-3">#{{ group.id }}</span>
                    </div>
                    <div class="mt-1 flex flex-wrap items-center gap-1.5 text-[11px]">
                      <span
                        class="inline-flex items-center rounded border px-1.5 py-0.5 text-[10.5px] font-medium"
                        :class="platformBadgeClass(group.platform)"
                      >
                        {{ platformLabel(group.platform) }}
                      </span>
                      <span
                        class="inline-flex items-center rounded px-1.5 py-0.5 font-medium"
                        :class="
                          group.status === 'active'
                            ? 'bg-emerald-500/10 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
                            : 'bg-surface-3 text-ink-3'
                        "
                      >
                        {{
                          group.status === 'active'
                            ? t('iqDetection.groupStatus.active')
                            : t('iqDetection.groupStatus.inactive')
                        }}
                      </span>
                      <span class="font-mono tabular-nums text-ink-2">
                        {{
                          t('iqDetection.settings.accountCountBadge', {
                            active: group.active_account_count ?? group.account_count ?? 0,
                            total: group.account_count ?? 0
                          })
                        }}
                      </span>
                      <span v-if="isReservedGroup(group.id)" class="text-amber-700 dark:text-amber-300">
                        {{ t('iqDetection.quarantine.group') }}
                      </span>
                    </div>
                  </div>
                </label>

                <!-- Per-group independent probe model & benchmark editor -->
                <div
                  v-if="selectedSet.has(group.id)"
                  class="space-y-2 border-t border-primary-500/20 bg-surface/80 px-2.5 pb-2.5 pt-2 dark:bg-surface/40"
                >
                  <div class="space-y-1.5">
                    <div class="flex items-center justify-between gap-2">
                      <label
                        :for="`iq-group-model-${group.id}`"
                        class="text-[11px] font-semibold text-ink-2"
                      >
                        {{ t('iqDetection.settings.groupModelLabel') }}
                      </label>
                    </div>
                    <input
                      :id="`iq-group-model-${group.id}`"
                      :data-testid="`iq-group-model-input-${group.id}`"
                      type="text"
                      maxlength="128"
                      :value="getGroupModel(group.id, group.platform)"
                      :placeholder="defaultIQDetectionModelForPlatform(group.platform, draft.model)"
                      class="h-7 w-full rounded-md border border-edge-strong bg-surface px-2 font-mono text-[11.5px] text-ink placeholder:text-ink-3 focus:border-primary-500 focus:outline-none focus:ring-2 focus:ring-primary-500/15"
                      @input="setGroupModel(group.id, ($event.target as HTMLInputElement).value)"
                    />
                    <div class="flex flex-wrap items-center gap-1">
                      <button
                        v-for="preset in getIQDetectionPlatformModelPresets(group.platform)"
                        :key="`${group.id}-${preset}`"
                        type="button"
                        :data-testid="`iq-group-model-preset-${group.id}-${preset}`"
                        class="rounded px-1.5 py-0.5 font-mono text-[10.5px] font-medium transition-colors"
                        :class="
                          getGroupModel(group.id, group.platform) === preset
                            ? 'bg-primary-600 text-white'
                            : 'bg-surface-3 text-ink-2 hover:text-ink'
                        "
                        @click="setGroupModel(group.id, preset)"
                      >
                        {{ preset }}
                      </button>
                    </div>
                  </div>

                  <div class="space-y-1.5 border-t border-edge/60 pt-2">
                    <div class="flex items-center justify-between gap-2">
                      <span class="text-[11px] font-semibold text-ink-2">
                        {{ t('iqDetection.settings.groupBenchmarksLabel') }}
                      </span>
                      <span class="text-[10.5px] text-ink-3">
                        {{ t('iqDetection.settings.groupBenchmarksMinHint') }}
                      </span>
                    </div>
                    <div
                      class="grid grid-cols-[repeat(auto-fit,minmax(128px,1fr))] gap-1.5"
                      role="group"
                      :aria-label="t('iqDetection.settings.groupBenchmarksLabel')"
                    >
                      <button
                        v-for="bench in IQ_DETECTION_BENCHMARK_OPTIONS"
                        :key="`${group.id}-bench-${bench}`"
                        type="button"
                        role="checkbox"
                        :data-testid="`iq-group-benchmark-${group.id}-${bench}`"
                        :aria-checked="isGroupBenchmarkEnabled(group.id, bench)"
                        :title="
                          bench === 'dubias_fingerprint' ? t('iqDetection.fingerprint.round') : bench === 'pelican_svg'
                            ? t('iqDetection.benchmark.pelicanFixedBadge')
                            : t('iqDetection.benchmark.candyDesc')
                        "
                        class="flex items-center justify-between gap-1.5 rounded-md border px-2 py-1.5 text-left text-[11px] font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/35"
                        :class="
                          isGroupBenchmarkEnabled(group.id, bench)
                            ? 'border-primary-500 bg-primary-50/75 text-primary-700 dark:bg-primary-950/40 dark:text-primary-300'
                            : 'border-edge bg-surface text-ink-2 hover:border-edge-strong hover:text-ink'
                        "
                        @click="toggleGroupBenchmark(group.id, bench)"
                      >
                        <span class="inline-flex min-w-0 items-center gap-1">
                          <Icon
                            :name="bench === 'pelican_svg' ? 'sparkles' : 'brain'"
                            size="xs"
                            class="shrink-0"
                            :class="
                              isGroupBenchmarkEnabled(group.id, bench)
                                ? 'text-primary-600 dark:text-primary-400'
                                : 'text-ink-3'
                            "
                          />
                          <span class="truncate">{{ t(`iqDetection.benchmark.${bench}`) }}</span>
                        </span>
                        <Icon
                          v-if="isGroupBenchmarkEnabled(group.id, bench)"
                          name="checkCircle"
                          size="xs"
                          class="shrink-0 text-primary-600 dark:text-primary-400"
                        />
                        <span
                          v-else
                          class="h-3.5 w-3.5 shrink-0 rounded-full border border-edge-strong bg-surface"
                          aria-hidden="true"
                        />
                      </button>
                    </div>
                  </div>
                  <div class="grid grid-cols-[repeat(auto-fit,minmax(145px,1fr))] gap-2 border-t border-edge pt-2 text-xs text-ink-2">
                    <label>{{ t('iqDetection.fingerprint.cadence') }}
                      <select class="input mt-1 w-full !py-1 !text-xs" :data-testid="'iq-group-interval-' + group.id"
                        :value="draft.group_intervals[group.id] ?? ''" @change="setIntervalOverride(group.id, $event)">
                        <option value="">{{ t('iqDetection.fingerprint.inherit') }}</option>
                        <option value="0">{{ t('iqDetection.fingerprint.manualOnly') }}</option>
                        <option v-for="mins in IQ_DETECTION_INTERVAL_OPTIONS" :key="mins" :value="mins">{{ formatIntervalOption(mins) }}</option>
                      </select>
                    </label>
                    <label v-if="isGroupBenchmarkEnabled(group.id, 'dubias_fingerprint')">{{ t('iqDetection.fingerprint.mode') }}
                      <select class="input mt-1 w-full !py-1 !text-xs" :data-testid="'iq-group-mode-' + group.id"
                        :value="draft.group_fingerprint_modes[group.id] || 'account_patrol'"
                        @change="draft.group_fingerprint_modes[group.id] = ($event.target as HTMLSelectElement).value === 'group_sample' ? 'group_sample' : 'account_patrol'">
                        <option value="account_patrol">{{ t('iqDetection.fingerprint.patrol') }}</option>
                        <option value="group_sample">{{ t('iqDetection.fingerprint.sample') }}</option>
                      </select>
                    </label>
                    <label>{{ t('iqDetection.fingerprint.target') }}
                      <select class="input mt-1 w-full !py-1 !text-xs" :data-testid="'iq-group-target-' + group.id"
                        :value="draft.group_quarantine_groups[group.id] ?? ''" @change="setTargetOverride(group.id, $event)">
                        <option value="">{{ t('iqDetection.fingerprint.inherit') }}</option>
                        <option v-for="target in targetOptions(group)" :key="target.id" :value="target.id">{{ target.name }} · #{{ target.id }}</option>
                      </select>
                    </label>
                    <label class="flex items-center justify-between gap-2">
                      {{ t('iqDetection.fingerprint.visible') }}
                      <Toggle class="disabled:cursor-not-allowed disabled:opacity-40" :model-value="!!draft.user_visible && draft.group_user_visible[group.id] !== false" :disabled="!draft.user_visible"
                        :aria-label="t('iqDetection.fingerprint.visible')" :data-testid="'iq-group-visible-' + group.id"
                        @update:model-value="draft.group_user_visible[group.id] = $event" />
                    </label>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>

        <div class="min-w-0 space-y-4">
          <!-- 2. Shared Probe Parameters -->
          <div class="divide-y divide-edge overflow-hidden rounded-card border border-edge bg-surface shadow-xs">
            <div class="bg-surface-2 px-4 py-3 sm:px-5">
              <h3 class="text-[13.5px] font-semibold text-ink">
                {{ t('iqDetection.settings.probeSectionTitle') }}
              </h3>
              <p class="mt-0.5 text-xs text-ink-2">
                {{ t('iqDetection.settings.probeSectionHint') }}
              </p>
            </div>

            <!-- Reasoning Effort & Samples Per Group -->
            <div class="space-y-3 px-4 py-3.5 sm:px-5">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <div class="text-[13px] font-semibold text-ink">
                    {{ t('iqDetection.settings.effortLabel') }}
                  </div>
                  <p class="mt-0.5 text-xs text-ink-2">
                    {{ t('iqDetection.settings.effortHint') }}
                  </p>
                </div>
                <div class="seg flex-wrap" role="group" :aria-label="t('iqDetection.settings.effortLabel')">
                  <button
                    v-for="eff in EFFORT_OPTIONS"
                    :key="eff"
                    type="button"
                    class="font-mono uppercase"
                    :class="{ on: draft.reasoning_effort === eff }"
                    :aria-pressed="draft.reasoning_effort === eff"
                    @click="draft.reasoning_effort = eff"
                  >
                    {{ eff }}
                  </button>
                </div>
              </div>

              <div class="flex flex-wrap items-center justify-between gap-2 border-t border-edge pt-3">
                <div>
                  <div class="text-[13px] font-semibold text-ink">
                    {{ t('iqDetection.settings.testsPerGroupLabel') }}
                  </div>
                  <p class="mt-0.5 text-xs text-ink-2">
                    {{ t('iqDetection.settings.testsPerGroupHint') }}
                  </p>
                </div>
                <div
                  v-if="isCandyEnabled"
                  class="seg flex-wrap"
                  role="group"
                  :aria-label="t('iqDetection.settings.testsPerGroupLabel')"
                >
                  <button
                    v-for="n in TESTS_PER_GROUP_OPTIONS"
                    :key="n"
                    type="button"
                    class="font-mono tabular-nums"
                    :class="{ on: draft.tests_per_group === n }"
                    :aria-pressed="draft.tests_per_group === n"
                    @click="draft.tests_per_group = n"
                  >
                    {{ t('iqDetection.settings.testsPerGroupUnit', { n }) }}
                  </button>
                </div>
                <span v-else class="chip font-mono text-xs">
                  {{ t('iqDetection.settings.testsPerGroupPelicanOnlyNote') }}
                </span>
              </div>
            </div>
          </div>

          <!-- 3. Scheduled Background Patrol -->
          <div class="divide-y divide-edge overflow-hidden rounded-card border border-edge bg-surface shadow-xs">
            <div class="flex items-center justify-between gap-4 bg-surface-2 px-4 py-3 sm:px-5">
              <div class="min-w-0">
                <h3 class="text-[13.5px] font-semibold text-ink">
                  {{ t('iqDetection.settings.scheduleSectionTitle') }}
                </h3>
                <p class="mt-0.5 text-xs text-ink-2">
                  {{ t('iqDetection.settings.scheduleSectionHint') }}
                </p>
              </div>
              <Toggle v-model="draft.enabled" :aria-label="t('iqDetection.settings.scheduleEnableLabel')" />
            </div>

            <div class="flex flex-wrap items-center justify-between gap-3 px-4 py-3.5 sm:px-5">
              <div>
                <div class="text-[13px] font-semibold text-ink">
                  {{ t('iqDetection.settings.intervalLabel') }}
                </div>
                <p class="mt-0.5 font-mono text-[11px] tabular-nums text-ink-3">
                  {{
                    draft.last_scheduled_at
                      ? t('iqDetection.settings.lastScheduledAt', {
                          time: formatDateTime(draft.last_scheduled_at)
                        })
                      : t('iqDetection.settings.neverScheduled')
                  }}
                </p>
              </div>
              <div class="seg flex-wrap" role="group" :aria-label="t('iqDetection.settings.intervalLabel')">
                <button
                  v-for="mins in IQ_DETECTION_INTERVAL_OPTIONS"
                  :key="mins"
                  type="button"
                  :data-testid="`iq-interval-opt-${mins}`"
                  class="tabular-nums"
                  :class="{ on: draft.interval_minutes === mins }"
                  :aria-pressed="draft.interval_minutes === mins"
                  @click="draft.interval_minutes = mins"
                >
                  {{ formatIntervalOption(mins) }}
                </button>
              </div>
            </div>
          </div>

          <section class="overflow-hidden rounded-card border border-edge bg-surface shadow-xs">
            <h3 class="border-b border-edge bg-surface-2 px-4 py-3 text-[13.5px] font-semibold text-ink">{{ t('iqDetection.fingerprint.settings') }}</h3>
            <div class="grid gap-3 p-4 text-xs font-medium text-ink-2 sm:grid-cols-3">
              <label>{{ t('iqDetection.fingerprint.matchMode') }}
                <select v-model="draft.fingerprint_match_mode" class="input mt-1 w-full" data-testid="iq-match-mode">
                  <option value="family">{{ t('iqDetection.fingerprint.family') }}</option>
                  <option value="exact">{{ t('iqDetection.fingerprint.exact') }}</option>
                </select>
              </label>
              <label>{{ t('iqDetection.fingerprint.threshold') }}
                <input v-model.number="draft.fingerprint_confidence_threshold" type="number" min="0" max="100" required class="input mt-1 w-full invalid:border-rose-500" data-testid="iq-confidence" />
              </label>
              <label>{{ t('iqDetection.fingerprint.streak') }}
                <input v-model.number="draft.fingerprint_fail_streak" type="number" min="1" max="10" required class="input mt-1 w-full invalid:border-rose-500" data-testid="iq-fail-streak" />
              </label>
            </div>
          </section>

          <section
            aria-labelledby="iq-quarantine-heading"
            class="overflow-hidden rounded-card border border-edge bg-surface shadow-xs"
            data-testid="iq-quarantine-settings"
          >
            <div class="bg-surface-2 px-4 py-3 sm:px-5">
              <h3 id="iq-quarantine-heading" class="text-[13.5px] font-semibold text-ink">
                {{ t('iqDetection.quarantine.title') }}
              </h3>
              <p id="iq-quarantine-hint" class="mt-0.5 text-xs leading-relaxed text-ink-2">
                {{ t('iqDetection.quarantine.hint') }}
              </p>
            </div>
            <div class="space-y-3.5 border-t border-edge px-4 py-3.5 sm:px-5">
              <div class="flex items-center justify-between gap-3">
                <label for="iq-quarantine-toggle" class="cursor-pointer text-[13px] font-semibold text-ink">
                  {{ t('iqDetection.quarantine.enable') }}
                </label>
                <Toggle
                  id="iq-quarantine-toggle"
                  data-testid="iq-quarantine-toggle"
                  :model-value="draft.auto_quarantine_enabled"
                  aria-describedby="iq-quarantine-hint"
                  @update:model-value="toggleQuarantine"
                />
              </div>
              <template v-if="draft.auto_quarantine_enabled">
                <div class="space-y-1.5">
                  <label for="iq-quarantine-group" class="text-xs font-semibold text-ink">
                    {{ t('iqDetection.quarantine.group') }} <span v-if="!allTargetsSet">· {{ t('common.required') }}</span>
                  </label>
                  <Select
                    id="iq-quarantine-group"
                    data-testid="iq-quarantine-group"
                    :model-value="draft.quarantine_group_id"
                    :options="quarantineOptions"
                    :disabled="!groupsReady"
                    :error="invalidQuarantineGroup"
                    :placeholder="t('common.selectOption')"
                    :empty-text="t('common.noGroupsAvailable')"
                    :aria-label="groupSelectLabel(t('iqDetection.quarantine.group'), quarantineGroup)"
                    aria-describedby="iq-quarantine-group-hint"
                    @update:model-value="setQuarantineGroup"
                  />
                  <p id="iq-quarantine-group-hint" class="text-xs leading-relaxed text-ink-2">
                    {{ t('iqDetection.quarantine.groupHint') }}
                    <span v-if="invalidQuarantineGroup" class="block text-red-700 dark:text-red-300" role="alert">
                      {{ t('iqDetection.quarantine.groupRequired') }}
                    </span>
                  </p>
                </div>
                <div class="space-y-1.5">
                  <label for="iq-recovery-group" class="text-xs font-semibold text-ink">
                    {{ t('iqDetection.quarantine.recovery') }}
                  </label>
                  <Select
                    id="iq-recovery-group"
                    v-model="draft.recovery_group_id"
                    data-testid="iq-recovery-group"
                    :options="recoveryOptions"
                    :disabled="!groupsReady || (!quarantineGroup && !allTargetsSet)"
                    :error="invalidRecoveryGroup"
                    :aria-label="groupSelectLabel(t('iqDetection.quarantine.recovery'), recoveryGroup)"
                    aria-describedby="iq-recovery-group-hint"
                  />
                  <p id="iq-recovery-group-hint" class="text-xs leading-relaxed text-ink-2">
                    {{ t('iqDetection.quarantine.recoveryHint') }}
                    <span v-if="invalidRecoveryGroup" class="block text-red-700 dark:text-red-300" role="alert">
                      {{ t('iqDetection.quarantine.recoveryInvalid') }}
                    </span>
                  </p>
                </div>
                <div class="grid gap-x-3 gap-y-1.5 sm:grid-cols-2">
                  <div class="grid gap-y-1.5 sm:row-span-3 sm:grid-rows-subgrid">
                    <label for="iq-quarantine-min-available" class="block text-xs font-semibold text-ink">
                      {{ t('iqDetection.quarantine.minimum') }}
                    </label>
                    <input
                      id="iq-quarantine-min-available"
                      v-model.number="draft.quarantine_min_available"
                      data-testid="iq-quarantine-min-available"
                      class="input font-mono tabular-nums"
                      type="number"
                      min="0"
                      max="1000"
                      step="1"
                      required
                      :aria-invalid="!validMinimum"
                      aria-describedby="iq-quarantine-min-hint"
                    />
                    <p id="iq-quarantine-min-hint" class="text-xs leading-relaxed text-ink-2">
                      {{ t('iqDetection.quarantine.minimumHint') }}
                      <span v-if="!validMinimum" class="block text-red-700 dark:text-red-300" role="alert">
                        {{ t('iqDetection.quarantine.rangeError', { min: 0, max: 1000 }) }}
                      </span>
                    </p>
                  </div>
                  <div class="mt-2 grid gap-y-1.5 sm:row-span-3 sm:mt-0 sm:grid-rows-subgrid">
                    <label for="iq-quarantine-duration" class="block text-xs font-semibold text-ink">
                      {{ t('iqDetection.quarantine.duration') }}
                    </label>
                    <input
                      id="iq-quarantine-duration"
                      v-model.number="draft.quarantine_duration_minutes"
                      data-testid="iq-quarantine-duration"
                      class="input font-mono tabular-nums"
                      type="number"
                      min="15"
                      max="1440"
                      step="1"
                      required
                      :aria-invalid="!validDuration"
                      aria-describedby="iq-quarantine-duration-hint"
                    />
                    <p id="iq-quarantine-duration-hint" class="text-xs leading-relaxed text-ink-2">
                      {{ t('iqDetection.quarantine.durationHint') }}
                      <span v-if="!validDuration" class="block text-red-700 dark:text-red-300" role="alert">
                        {{ t('iqDetection.quarantine.rangeError', { min: 15, max: 1440 }) }}
                      </span>
                    </p>
                  </div>
                </div>
              </template>
              <label class="flex items-center justify-between gap-3 border-t border-edge pt-3 text-xs font-semibold text-ink">
                {{ t('iqDetection.fingerprint.keep') }}
                <Toggle v-model="draft.quarantine_keep_schedulable" data-testid="iq-keep-schedulable" :aria-label="t('iqDetection.fingerprint.keep')" />
              </label>
              <label class="flex items-center justify-between gap-3 text-xs font-semibold text-ink">
                {{ t('iqDetection.fingerprint.auto') }}
                <Toggle v-model="draft.quarantine_recheck_enabled" data-testid="iq-auto-recheck" :aria-label="t('iqDetection.fingerprint.auto')" />
              </label>
              <div v-if="draft.quarantine_recheck_enabled" class="grid grid-cols-2 gap-3 text-xs font-medium text-ink-2">
                <label>{{ t('iqDetection.fingerprint.recheckInterval') }}
                  <input v-model.number="draft.quarantine_recheck_interval_minutes" type="number" min="5" max="1440" required list="iq-recheck-options" class="input mt-1 w-full invalid:border-rose-500" data-testid="iq-recheck-interval" />
                  <datalist id="iq-recheck-options"><option v-for="minutes in IQ_DETECTION_INTERVAL_OPTIONS" :key="minutes" :value="minutes" /></datalist>
                </label>
                <label>{{ t('iqDetection.fingerprint.passes') }}
                  <input v-model.number="draft.quarantine_recheck_required_passes" type="number" min="1" max="10" required class="input mt-1 w-full invalid:border-rose-500" data-testid="iq-recheck-passes" />
                </label>
              </div>
            </div>
          </section>

          <!-- Read-only user page visibility -->
          <div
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
              <router-link
                to="/monitor"
                data-testid="iq-user-visible-link"
                class="btn btn-secondary btn-sm shrink-0"
              >
                {{ t('iqDetection.settings.userVisibleOpenLink') }}
                <Icon name="arrowRight" size="xs" />
              </router-link>
            </div>
          </div>

          <!-- 5. Built-in Benchmark Methodology & Prompt Preview -->
          <div class="overflow-hidden rounded-card border border-edge bg-surface shadow-xs">
            <div class="flex flex-wrap items-center justify-between gap-2 border-b border-edge bg-surface-2 px-4 py-3 sm:px-5">
              <h3 class="flex items-center gap-2 text-[13.5px] font-semibold text-ink">
                <Icon name="infoCircle" size="sm" class="text-primary-600 dark:text-primary-400" />
                {{
                  methodologyBenchmark === 'dubias_fingerprint' ? t('iqDetection.fingerprint.settings') : methodologyBenchmark === 'pelican_svg'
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
                    :class="{ on: methodologyBenchmark === bench }"
                    @click="previewBenchmark = bench"
                  >
                    {{ t(`iqDetection.benchmark.${bench}`) }}
                  </button>
                </div>
                <button
                  type="button"
                  class="btn btn-secondary btn-sm !h-7 !px-2.5 text-xs"
                  v-if="methodologyBenchmark !== 'dubias_fingerprint'"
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
              <p v-if="methodologyBenchmark === 'dubias_fingerprint'" class="text-xs leading-relaxed text-ink-2">{{ t('iqDetection.fingerprint.closed') }}</p>
              <ul
                v-else-if="methodologyBenchmark === 'pelican_svg'"
                class="list-disc space-y-1.5 pl-4 text-xs leading-relaxed text-ink-2"
              >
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
                v-if="methodologyBenchmark !== 'dubias_fingerprint' && showPromptPreview && activePromptPreview"
                class="mt-3 overflow-x-auto whitespace-pre-wrap rounded-field border border-edge bg-surface-3 p-3.5 font-mono text-xs leading-relaxed text-ink"
              >{{ activePromptPreview }}</pre>
            </div>
          </div>
        </div>
      </div>
    </template>
    <button v-else type="button" class="btn btn-secondary" @click="loadConfig()">
      {{ t('common.tryAgain') }}
    </button>
  </section>
</template>

<script setup lang="ts">
import { computed, onActivated, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import axios from 'axios'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import Toggle from '@/components/common/Toggle.vue'
import Select, { type SelectOption } from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import { listPlatformIds } from '@/constants/platformCatalog'
import { platformBadgeClass, platformLabel } from '@/utils/platformColors'
import type { AdminGroup } from '@/types'
import {
  fetchAllIQDetectionGroups,
  getIQDetectionConfig,
  updateIQDetectionConfig
} from './api'
import {
  defaultIQDetectionModelForPlatform,
  getIQDetectionPlatformModelPresets
} from './platformModels'
import type {
  IQDetectionBenchmarkType,
  IQDetectionConfig,
  IQDetectionEffort,
  IQDetectionIntervalMinutes
} from './types'
import {
  formatDateTime,
  IQ_DETECTION_BENCHMARK_OPTIONS,
  IQ_DETECTION_INTERVAL_OPTIONS,
  normalizeBenchmarkList,
  resolveConfigIntervalMinutes,
  resolveGroupConfigBenchmarks,
  resolveUnionConfigBenchmarks
} from './verdictMeta'
import { setIQDetectionVisibility } from './user/useIQDetectionVisibility'

const EFFORT_OPTIONS: readonly IQDetectionEffort[] = ['low', 'medium', 'high', 'xhigh', 'max']
const TESTS_PER_GROUP_OPTIONS = [1, 2, 3, 4, 5] as const

const props = withDefaults(
  defineProps<{
    initialConfig?: IQDetectionConfig | null
    running?: boolean
  }>(),
  {
    initialConfig: null,
    running: false
  }
)

const emit = defineEmits<{
  (e: 'saved', cfg: IQDetectionConfig): void
  (e: 'saved-and-run', cfg: IQDetectionConfig): void
}>()

const { t } = useI18n()
const appStore = useAppStore()

const loading = ref(false)
const saving = ref(false)
const conflict = ref(false)
const loadingGroups = ref(true)
const groupsFailed = ref(false)
const groupsReady = computed(() => !loadingGroups.value && !groupsFailed.value)
const showPromptPreview = ref(false)
const groupSearch = ref('')
const selectedPlatformFilter = ref('')

const savedSnapshot = ref<string>('')
const savedUserVisible = ref(false)
function fingerprintSettings(cfg: IQDetectionConfig) {
  const selected = new Set(cfg.group_ids)
  function overrides<T>(values?: Record<string, T>) {
    return Object.fromEntries(Object.entries(values ?? {}).filter(([id]) => selected.has(Number(id)))) as Record<string, T>
  }
  return {
    group_intervals: overrides(cfg.group_intervals),
    group_fingerprint_modes: overrides(cfg.group_fingerprint_modes),
    group_user_visible: overrides(cfg.group_user_visible),
    group_quarantine_groups: overrides(cfg.group_quarantine_groups),
    fingerprint_match_mode: cfg.fingerprint_match_mode ?? 'family',
    fingerprint_confidence_threshold: cfg.fingerprint_confidence_threshold ?? 75,
    fingerprint_fail_streak: cfg.fingerprint_fail_streak ?? 1,
    quarantine_keep_schedulable: cfg.quarantine_keep_schedulable === true,
    quarantine_recheck_enabled: cfg.quarantine_recheck_enabled === true,
    quarantine_recheck_interval_minutes: cfg.quarantine_recheck_interval_minutes ?? 15,
    quarantine_recheck_required_passes: cfg.quarantine_recheck_required_passes ?? 2
  }
}

type SettingsDraft = IQDetectionConfig & ReturnType<typeof fingerprintSettings>
const draft = ref<SettingsDraft | null>(null)
const catalogGroups = ref<AdminGroup[]>([])
const previewBenchmark = ref<IQDetectionBenchmarkType>('candy_logic')

let groupsAbortController: AbortController | null = null
let configAbortController: AbortController | null = null

function formatIntervalOption(mins: IQDetectionIntervalMinutes): string {
  if (mins < 60) {
    return t('iqDetection.settings.intervalMinutesOption', { minutes: mins })
  }
  return t('iqDetection.settings.intervalHoursOption', { hours: mins / 60 })
}

function normalizedGroupModelsForComparable(cfg: IQDetectionConfig): Record<string, string> {
  const out: Record<string, string> = {}
  const sortedIds = [...cfg.group_ids].sort((a, b) => a - b)
  const rawMap = cfg.group_models ?? {}
  for (const id of sortedIds) {
    const key = String(id)
    const val = (rawMap[key] ?? '').trim()
    if (val) {
      out[key] = val
    }
  }
  return out
}

function normalizedGroupBenchmarksForComparable(
  cfg: IQDetectionConfig
): Record<string, IQDetectionBenchmarkType[]> {
  const out: Record<string, IQDetectionBenchmarkType[]> = {}
  const sortedIds = [...cfg.group_ids].sort((a, b) => a - b)
  for (const id of sortedIds) {
    out[String(id)] = resolveGroupConfigBenchmarks(cfg, id)
  }
  return out
}

function serializeComparable(cfg: IQDetectionConfig): string {
  return JSON.stringify({
    enabled: cfg.enabled,
    interval_minutes: cfg.interval_minutes,
    benchmark_types: resolveUnionConfigBenchmarks(cfg),
    group_ids: [...cfg.group_ids].sort((a, b) => a - b),
    group_models: normalizedGroupModelsForComparable(cfg),
    group_benchmarks: normalizedGroupBenchmarksForComparable(cfg),
    ...fingerprintSettings(cfg),
    model: cfg.model.trim(),
    reasoning_effort: cfg.reasoning_effort,
    tests_per_group: cfg.tests_per_group,
    user_visible: cfg.user_visible === true,
    auto_quarantine_enabled: cfg.auto_quarantine_enabled,
    quarantine_group_id: cfg.quarantine_group_id,
    recovery_group_id: cfg.recovery_group_id,
    quarantine_duration_minutes: cfg.quarantine_duration_minutes,
    quarantine_min_available: cfg.quarantine_min_available
  })
}

function applyServerConfig(cfg: IQDetectionConfig) {
  const groupIds = Array.isArray(cfg.group_ids) ? [...cfg.group_ids] : []
  const clonedGroupModels: Record<string, string> = {}
  if (cfg.group_models && typeof cfg.group_models === 'object') {
    for (const [k, v] of Object.entries(cfg.group_models)) {
      if (typeof v === 'string' && v.trim()) {
        clonedGroupModels[k] = v.trim()
      }
    }
  }
  const clonedGroupBenchmarks: Record<string, IQDetectionBenchmarkType[]> = {}
  if (cfg.group_benchmarks && typeof cfg.group_benchmarks === 'object') {
    for (const [k, v] of Object.entries(cfg.group_benchmarks)) {
      const normalized = normalizeBenchmarkList(v)
      if (normalized.length > 0) {
        clonedGroupBenchmarks[k] = normalized
      }
    }
  }
  for (const gid of groupIds) {
    const key = String(gid)
    if (!clonedGroupBenchmarks[key]?.length) {
      clonedGroupBenchmarks[key] = resolveGroupConfigBenchmarks(cfg, gid)
    }
  }
  const unionBenchTypes = resolveUnionConfigBenchmarks({
    group_ids: groupIds,
    benchmark_types: cfg.benchmark_types,
    benchmark_type: cfg.benchmark_type,
    group_benchmarks: clonedGroupBenchmarks
  })
  const cloned: SettingsDraft = {
    ...cfg,
    ...fingerprintSettings(cfg),
    interval_minutes: resolveConfigIntervalMinutes(cfg),
    benchmark_types: unionBenchTypes,
    benchmark_type: unionBenchTypes[0],
    group_ids: groupIds,
    group_models: clonedGroupModels,
    group_benchmarks: clonedGroupBenchmarks,
    user_visible: cfg.user_visible === true,
    auto_quarantine_enabled: cfg.auto_quarantine_enabled === true,
    quarantine_group_id: cfg.quarantine_group_id ?? null,
    recovery_group_id: cfg.recovery_group_id ?? null,
    quarantine_duration_minutes: cfg.quarantine_duration_minutes ?? 180,
    quarantine_min_available: cfg.quarantine_min_available ?? 10
  }
  conflict.value = false
  draft.value = cloned
  savedUserVisible.value = cloned.user_visible === true
  previewBenchmark.value = unionBenchTypes[unionBenchTypes.length - 1] ?? 'candy_logic'
  savedSnapshot.value = serializeComparable(cloned)
}

/** `user_visible` is optional on older payloads; the switch always reads a boolean. */
const userVisibleModel = computed<boolean>({
  get: () => draft.value?.user_visible === true,
  set: (value) => {
    if (draft.value) draft.value.user_visible = value
  }
})

const isCandyEnabled = computed(() => {
  if (!draft.value || draft.value.group_ids.length === 0) {
    return true
  }
  return draft.value.group_ids.some((gid) => getGroupBenchmarks(gid).includes('candy_logic'))
})

const methodologyBenchmark = computed<IQDetectionBenchmarkType>(() => previewBenchmark.value)

const activePromptPreview = computed(() => {
  if (!draft.value) return ''
  const map = draft.value.builtin_prompts
  if (map && map[methodologyBenchmark.value]) {
    return map[methodologyBenchmark.value]
  }
  return draft.value.builtin_prompt
})

const selectedSet = computed(() => new Set<number>(draft.value?.group_ids ?? []))

const quarantineCandidates = computed(() =>
  catalogGroups.value.filter((group) => !selectedSet.value.has(group.id))
)
const quarantineGroup = computed(() =>
  quarantineCandidates.value.find((group) => group.id === draft.value?.quarantine_group_id)
)
const recoveryCandidates = computed(() => {
  const targets = draft.value?.group_ids.map(id => draft.value?.group_quarantine_groups[id]).filter(Boolean) ?? []
  const target = quarantineGroup.value ?? catalogGroups.value.find(group => targets.includes(group.id))
  if (!target) return []
  if (!quarantineGroup.value && targets.some(id => id && groupPlatformMap.value.get(id) !== target.platform)) return []
  return catalogGroups.value.filter((group) =>
    group.status === 'active' && group.platform === target.platform && group.id !== target.id && !targets.includes(group.id)
  )
})
const recoveryGroup = computed(() =>
  recoveryCandidates.value.find((group) => group.id === draft.value?.recovery_group_id)
)

function groupOption(group: AdminGroup): SelectOption {
  const status = group.status === 'active' ? '' : ' · ' + t('iqDetection.groupStatus.inactive')
  return { value: group.id, label: `${platformLabel(group.platform)} · ${group.name} #${group.id}${status}` }
}

function groupSelectLabel(label: string, group?: AdminGroup): string {
  return `${label}, ${group ? groupOption(group).label : t('common.none')}`
}

const allTargetsSet = computed(() => {
  const cfg = draft.value
  return !!cfg?.group_ids.length && cfg.group_ids.every(id => cfg.group_quarantine_groups[id] > 0)
})
const quarantineOptions = computed(() => [
  ...(allTargetsSet.value ? [{ value: null, label: t('common.none') }] : []),
  ...quarantineCandidates.value.map(groupOption)
])
const recoveryOptions = computed(() => [
  { value: null, label: t('common.none') },
  ...recoveryCandidates.value.map(groupOption)
])

const invalidQuarantineGroup = computed(() => groupsReady.value && !quarantineGroup.value && !allTargetsSet.value)
const invalidRecoveryGroup = computed(() =>
  groupsReady.value && (!!quarantineGroup.value || allTargetsSet.value) && draft.value?.recovery_group_id != null && !recoveryGroup.value
)
const validMinimum = computed(() => {
  const value = draft.value?.quarantine_min_available
  return value != null && Number.isInteger(value) && value >= 0 && value <= 1000
})
const validDuration = computed(() => {
  const value = draft.value?.quarantine_duration_minutes
  return value != null && Number.isInteger(value) && value >= 15 && value <= 1440
})
const saveBlocked = computed(() => {
  if (saving.value || loading.value || conflict.value || !groupsReady.value) return true
  const cfg = draft.value
  if (!cfg || !validMinimum.value || !validDuration.value) return true
  const within = (value: number, min: number, max: number) => Number.isInteger(value) && value >= min && value <= max
  if (!within(cfg.fingerprint_confidence_threshold, 0, 100) || !within(cfg.fingerprint_fail_streak, 1, 10) ||
      !within(cfg.quarantine_recheck_interval_minutes, 5, 1440) || !within(cfg.quarantine_recheck_required_passes, 1, 10)) return true
  return draft.value?.auto_quarantine_enabled === true &&
    (invalidQuarantineGroup.value || invalidRecoveryGroup.value)
})
const dirty = computed(() =>
  draft.value !== null && serializeComparable(draft.value) !== savedSnapshot.value
)

function toggleQuarantine(enabled: boolean) {
  if (!draft.value) return
  draft.value.auto_quarantine_enabled = enabled
  if (!enabled) {
    if (!validMinimum.value) draft.value.quarantine_min_available = 10
    if (!validDuration.value) draft.value.quarantine_duration_minutes = 180
  }
}

function setQuarantineGroup(value: SelectOption['value']) {
  if (!draft.value) return
  draft.value.quarantine_group_id = typeof value === 'number' ? value : null
  if (!recoveryGroup.value) draft.value.recovery_group_id = null
}

function isReservedGroup(id: number): boolean {
  return draft.value?.auto_quarantine_enabled === true && quarantineGroup.value?.id === id
}

const groupPlatformMap = computed(() => {
  const map = new Map<number, string>()
  for (const g of catalogGroups.value) {
    map.set(g.id, g.platform)
  }
  return map
})

const availablePlatforms = computed(() => {
  const counts = new Map<string, { count: number; selectedCount: number }>()
  for (const g of catalogGroups.value) {
    const entry = counts.get(g.platform) ?? { count: 0, selectedCount: 0 }
    entry.count += 1
    if (selectedSet.value.has(g.id)) {
      entry.selectedCount += 1
    }
    counts.set(g.platform, entry)
  }
  const order = listPlatformIds()
  return Array.from(counts.entries())
    .sort((a, b) => {
      const ia = order.indexOf(a[0])
      const ib = order.indexOf(b[0])
      if (ia === -1 && ib === -1) return a[0].localeCompare(b[0])
      if (ia === -1) return 1
      if (ib === -1) return -1
      return ia - ib
    })
    .map(([platform, info]) => ({ platform, ...info }))
})

const filteredGroups = computed(() => {
  const q = groupSearch.value.trim().toLowerCase()
  const pf = selectedPlatformFilter.value
  return catalogGroups.value.filter((g) => {
    if (pf && g.platform !== pf) return false
    if (!q) return true
    return (
      g.name.toLowerCase().includes(q) ||
      String(g.id).includes(q) ||
      g.platform.toLowerCase().includes(q) ||
      platformLabel(g.platform).toLowerCase().includes(q)
    )
  })
})

const selectedVisibleGroupIds = computed(() =>
  filteredGroups.value.filter((g) => selectedSet.value.has(g.id)).map((g) => g.id)
)

const staleSelectedIds = computed(() => {
  if (!draft.value || loadingGroups.value) return []
  const known = new Set(catalogGroups.value.map((g) => g.id))
  return draft.value.group_ids.filter((id) => !known.has(id))
})

function ensureGroupModelMap(): Record<string, string> {
  if (!draft.value) return {}
  if (!draft.value.group_models) {
    draft.value.group_models = {}
  }
  return draft.value.group_models
}

function ensureGroupBenchmarkMap(): Record<string, IQDetectionBenchmarkType[]> {
  if (!draft.value) return {}
  if (!draft.value.group_benchmarks) {
    draft.value.group_benchmarks = {}
  }
  return draft.value.group_benchmarks
}

function syncDraftUnionBenchmarks(): void {
  if (!draft.value) return
  const union = resolveUnionConfigBenchmarks(draft.value)
  draft.value.benchmark_types = union
  draft.value.benchmark_type = union[0]
}

function getGroupModel(groupId: number, platform?: string): string {
  if (!draft.value) return ''
  const key = String(groupId)
  const existing = draft.value.group_models?.[key]
  if (typeof existing === 'string') {
    return existing
  }
  return defaultIQDetectionModelForPlatform(platform ?? groupPlatformMap.value.get(groupId), draft.value.model)
}

function setGroupModel(groupId: number, value: string): void {
  if (!draft.value) return
  const map = ensureGroupModelMap()
  map[String(groupId)] = value
}

function getGroupBenchmarks(groupId: number): IQDetectionBenchmarkType[] {
  if (!draft.value) return ['candy_logic']
  return resolveGroupConfigBenchmarks(draft.value, groupId)
}

function isGroupBenchmarkEnabled(groupId: number, bench: IQDetectionBenchmarkType): boolean {
  return getGroupBenchmarks(groupId).includes(bench)
}

function toggleGroupBenchmark(groupId: number, bench: IQDetectionBenchmarkType): void {
  if (!draft.value) return
  const current = new Set<IQDetectionBenchmarkType>(getGroupBenchmarks(groupId))
  if (current.has(bench)) {
    if (current.size <= 1) {
      previewBenchmark.value = bench
      return
    }
    current.delete(bench)
  } else {
    current.add(bench)
    previewBenchmark.value = bench
  }
  const ordered = IQ_DETECTION_BENCHMARK_OPTIONS.filter((b) => current.has(b))
  const map = ensureGroupBenchmarkMap()
  map[String(groupId)] = ordered
  syncDraftUnionBenchmarks()
}

function setIntervalOverride(id: number, event: Event) {
  if (!draft.value) return
  const value = (event.target as HTMLSelectElement).value
  if (value === '') delete draft.value.group_intervals[id]
  else draft.value.group_intervals[id] = Number(value) as IQDetectionIntervalMinutes | 0
}

function setTargetOverride(id: number, event: Event) {
  if (!draft.value) return
  const value = (event.target as HTMLSelectElement).value
  if (value === '') delete draft.value.group_quarantine_groups[id]
  else draft.value.group_quarantine_groups[id] = Number(value)
}

function targetOptions(source: AdminGroup) {
  return catalogGroups.value.filter(group => group.platform === source.platform && group.id !== source.id &&
    group.id !== draft.value?.recovery_group_id)
}

function applyBatchBenchmarks(target: IQDetectionBenchmarkType | 'both'): void {
  if (!draft.value || selectedVisibleGroupIds.value.length === 0) return
  const nextList: IQDetectionBenchmarkType[] =
    target === 'both' ? ['candy_logic', 'pelican_svg'] : [target]
  const map = ensureGroupBenchmarkMap()
  for (const gid of selectedVisibleGroupIds.value) {
    map[String(gid)] = [...nextList]
  }
  previewBenchmark.value = nextList[nextList.length - 1]
  syncDraftUnionBenchmarks()
}

function toggleGroup(groupId: number, platform?: string) {
  if (!draft.value) return
  const next = new Set(draft.value.group_ids)
  const modelMap = ensureGroupModelMap()
  const benchMap = ensureGroupBenchmarkMap()
  if (next.has(groupId)) {
    next.delete(groupId)
  } else {
    next.add(groupId)
    const key = String(groupId)
    if (!modelMap[key]?.trim()) {
      modelMap[key] = defaultIQDetectionModelForPlatform(
        platform ?? groupPlatformMap.value.get(groupId),
        draft.value.model
      )
    }
    if (!benchMap[key]?.length) {
      benchMap[key] = ['candy_logic']
    }
  }
  draft.value.group_ids = Array.from(next)
  syncDraftUnionBenchmarks()
}

function selectActiveGroups() {
  if (!draft.value) return
  const next = new Set(draft.value.group_ids)
  const modelMap = ensureGroupModelMap()
  const benchMap = ensureGroupBenchmarkMap()
  for (const g of filteredGroups.value) {
    if (g.status === 'active' && !isReservedGroup(g.id)) {
      next.add(g.id)
      const key = String(g.id)
      if (!modelMap[key]?.trim()) {
        modelMap[key] = defaultIQDetectionModelForPlatform(g.platform, draft.value.model)
      }
      if (!benchMap[key]?.length) {
        benchMap[key] = ['candy_logic']
      }
    }
  }
  draft.value.group_ids = Array.from(next)
  syncDraftUnionBenchmarks()
}

function clearSelectedGroups() {
  if (!draft.value) return
  draft.value.group_ids = []
  syncDraftUnionBenchmarks()
}

async function loadConfig(discardChanges = false) {
  configAbortController?.abort()
  const controller = new AbortController()
  configAbortController = controller
  loading.value = true
  try {
    const cfg = await getIQDetectionConfig(controller.signal)
    if (controller.signal.aborted || cfg.version < (draft.value?.version ?? 0)) return
    if (discardChanges || !dirty.value) applyServerConfig(cfg)
  } catch (err) {
    if (!controller.signal.aborted) appStore.showError(extractApiErrorMessage(err))
  } finally {
    if (configAbortController === controller) loading.value = false
  }
}

async function loadGroups() {
  groupsAbortController?.abort()
  const controller = new AbortController()
  groupsAbortController = controller
  loadingGroups.value = true
  groupsFailed.value = false
  try {
    const groups = await fetchAllIQDetectionGroups(controller.signal)
    if (!controller.signal.aborted) catalogGroups.value = groups
  } catch (err) {
    if (!controller.signal.aborted && !axios.isCancel(err)) groupsFailed.value = true
  } finally {
    if (groupsAbortController === controller) loadingGroups.value = false
  }
}

async function persistDraft(): Promise<IQDetectionConfig | null> {
  if (!draft.value || saveBlocked.value) return null
  if (!dirty.value) {
    return draft.value
  }
  saving.value = true
  try {
    const cleanGroupModels: Record<string, string> = {}
    const cleanGroupBenchmarks: Record<string, IQDetectionBenchmarkType[]> = {}
    for (const gid of draft.value.group_ids) {
      const key = String(gid)
      const raw = draft.value.group_models?.[key]?.trim()
      const platform = groupPlatformMap.value.get(gid)
      cleanGroupModels[key] =
        raw || defaultIQDetectionModelForPlatform(platform, draft.value.model)
      cleanGroupBenchmarks[key] = getGroupBenchmarks(gid)
    }
    const unionBenchmarks = resolveUnionConfigBenchmarks({
      group_ids: draft.value.group_ids,
      benchmark_types: draft.value.benchmark_types,
      benchmark_type: draft.value.benchmark_type,
      group_benchmarks: cleanGroupBenchmarks
    })
    const payload: IQDetectionConfig = {
      ...draft.value,
      ...fingerprintSettings(draft.value),
      // Disabled settings can still point to deleted groups or a newly selected probe target.
      quarantine_group_id: quarantineGroup.value?.id ?? null,
      recovery_group_id: recoveryGroup.value?.id ?? null,
      benchmark_types: unionBenchmarks,
      benchmark_type: unionBenchmarks[0],
      group_models: cleanGroupModels,
      group_benchmarks: cleanGroupBenchmarks
    }
    const updated = await updateIQDetectionConfig(payload)
    applyServerConfig(updated)
    setIQDetectionVisibility(updated.user_visible === true)
    appStore.showSuccess(t('iqDetection.settings.savedSuccess'))
    return updated
  } catch (err) {
    if (
      (axios.isAxiosError(err) && err.response?.status === 409) ||
      (err && typeof err === 'object' && 'status' in err && err.status === 409)
    ) {
      conflict.value = true
    } else {
      appStore.showError(extractApiErrorMessage(err))
    }
    return null
  } finally {
    saving.value = false
  }
}

async function handleSave() {
  if (!dirty.value) return
  const updated = await persistDraft()
  if (updated) {
    emit('saved', updated)
  }
}

async function handleSaveAndRun() {
  if (!draft.value || draft.value.group_ids.length === 0) return
  const updated = await persistDraft()
  if (updated) {
    emit('saved-and-run', updated)
  }
}

watch(
  () => props.initialConfig,
  (next) => {
    if (next && !saving.value && !dirty.value && next.version >= (draft.value?.version ?? 0)) {
      applyServerConfig(next)
    }
  },
  { immediate: true }
)

onMounted(() => {
  if (!draft.value) {
    void loadConfig()
  }
  void loadGroups()
})

onActivated(() => {
  if (!loadingGroups.value) void loadGroups()
})

onUnmounted(() => {
  configAbortController?.abort()
  groupsAbortController?.abort()
})
</script>
