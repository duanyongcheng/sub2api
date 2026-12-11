<template>
  <div class="flex flex-col gap-3">
    <!-- Loading skeleton -->
    <template v-if="loading && keys.length === 0">
      <section
        v-for="n in 2"
        :key="n"
        class="overflow-hidden rounded-card border border-edge bg-surface shadow-xs"
      >
        <div class="flex items-center justify-between border-b border-edge bg-surface-2 px-4 py-3">
          <div class="flex items-center gap-2.5">
            <div class="h-6 w-6 animate-pulse rounded-lg bg-surface-3" />
            <div class="h-4 w-32 animate-pulse rounded bg-surface-3" />
          </div>
          <div class="h-4 w-44 animate-pulse rounded bg-surface-3" />
        </div>
        <div v-if="viewMode === 'cards'" class="grid grid-cols-1 gap-3 bg-surface-2/40 p-3.5 md:grid-cols-2 xl:grid-cols-3">
          <div v-for="c in 3" :key="c" class="rounded-xl border border-edge bg-surface p-3.5 space-y-3">
            <div class="flex items-center justify-between">
              <div class="h-4 w-28 animate-pulse rounded bg-surface-3" />
              <div class="h-5 w-14 animate-pulse rounded-full bg-surface-3" />
            </div>
            <div class="h-8 w-full animate-pulse rounded-lg bg-surface-3" />
            <div class="grid grid-cols-3 gap-2">
              <div class="h-8 animate-pulse rounded bg-surface-3" />
              <div class="h-8 animate-pulse rounded bg-surface-3" />
              <div class="h-8 animate-pulse rounded bg-surface-3" />
            </div>
          </div>
        </div>
        <div v-else class="divide-y divide-edge">
          <div v-for="r in 3" :key="r" class="flex items-center justify-between gap-4 px-4 py-3.5">
            <div class="flex items-center gap-3">
              <div class="h-4 w-4 animate-pulse rounded bg-surface-3" />
              <div class="space-y-1.5">
                <div class="h-4 w-36 animate-pulse rounded bg-surface-3" />
                <div class="h-3 w-28 animate-pulse rounded bg-surface-3" />
              </div>
            </div>
            <div class="h-5 w-16 animate-pulse rounded-full bg-surface-3" />
            <div class="h-4 w-24 animate-pulse rounded bg-surface-3" />
            <div class="h-7 w-28 animate-pulse rounded-lg bg-surface-3" />
          </div>
        </div>
      </section>
    </template>

    <!-- Empty state -->
    <div
      v-else-if="keys.length === 0"
      class="rounded-card border border-edge bg-surface py-12 shadow-xs"
    >
      <slot name="empty" />
    </div>

    <!-- Flat Card Vault (when grouped === false && viewMode === 'cards') -->
    <section
      v-else-if="!grouped && viewMode === 'cards'"
      class="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3"
      data-test="keys-flat-cards"
    >
      <article
        v-for="row in keys"
        :key="row.id"
        class="flex flex-col overflow-hidden rounded-card border bg-surface shadow-xs transition-colors duration-150 motion-reduce:transition-none"
        :class="
          isSelected(row.id)
            ? 'border-primary-500/60 bg-primary-50/25'
            : 'border-edge hover:border-edge-strong'
        "
        data-test="key-card"
      >
        <div class="flex items-center justify-between gap-2 px-4 pt-3.5 pb-2">
          <div class="flex min-w-0 items-center gap-2">
            <input
              type="checkbox"
              class="h-4 w-4 shrink-0 rounded border-edge-strong text-primary-600 focus:ring-primary-500"
              :checked="isSelected(row.id)"
              :aria-label="t('keys.bulkEdit.selectKey', { name: row.name })"
              @change="toggleRow(row.id, ($event.target as HTMLInputElement).checked)"
            />
            <span class="truncate text-[13.5px] font-bold text-ink" :title="row.name">{{ row.name }}</span>
            <Icon
              v-if="hasIpRestriction(row)"
              name="shield"
              size="xs"
              class="shrink-0 text-blue-600 dark:text-blue-400"
              :title="t('keys.ipRestrictionEnabled')"
            />
          </div>
          <StatusPill :tone="statusTone(row)">
            {{ statusLabel(row) }}
          </StatusPill>
        </div>

        <div class="flex flex-1 flex-col gap-2.5 px-4 pb-3">
          <div class="flex items-center justify-between gap-2">
            <button
              type="button"
              class="-ml-1 inline-flex max-w-full items-center gap-1 rounded-lg px-1 py-0.5 transition-colors hover:bg-surface-3 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40"
              :title="t('keys.clickToChangeGroup')"
              @click="(e) => emit('openGroupSelector', row, e.currentTarget as HTMLElement)"
            >
              <GroupBadge
                v-if="row.group"
                class="min-w-0 max-w-full"
                :name="row.group.name"
                :platform="row.group.platform"
                :subscription-type="row.group.subscription_type"
                :rate-multiplier="row.group.rate_multiplier"
                :user-rate-multiplier="userGroupRates[row.group.id]"
                :peak-rate-enabled="row.group.peak_rate_enabled"
                :peak-start="row.group.peak_start"
                :peak-end="row.group.peak_end"
                :peak-rate-multiplier="row.group.peak_rate_multiplier"
              />
              <span v-else class="text-[12px] text-ink-3">{{ t('keys.noGroup') }}</span>
              <Icon name="sort" size="xs" class="shrink-0 text-ink-3" />
            </button>
            <span
              v-if="row.last_used_at"
              class="shrink-0 text-[11px] text-ink-3"
              :title="formatDateTime(row.last_used_at)"
            >
              {{ formatRelativeTime(row.last_used_at) }}
            </span>
          </div>

          <KeySecretCell
            variant="box"
            :value="row.key"
            :copied="copiedKeyId === row.id"
            @copy="emit('copy', row)"
          />

          <div class="grid grid-cols-3 gap-2 tabular-nums">
            <div>
              <div class="text-[10.5px] font-semibold text-ink-3">{{ t('keys.today') }}</div>
              <div
                v-if="usageLoading"
                data-test="usage-pending"
                class="mt-1 h-4 w-14 animate-pulse rounded bg-surface-3"
              />
              <div v-else-if="usageStats[row.id]" class="mt-0.5 text-[13px] font-bold text-ink">
                ${{ usageStats[row.id].today_actual_cost.toFixed(4) }}
              </div>
              <div v-else class="mt-0.5 text-[13px] font-bold text-ink-2" :title="t('usage.statsUnavailable')">—</div>
            </div>
            <div>
              <div class="text-[10.5px] font-semibold text-ink-3">{{ t('keys.total') }}</div>
              <div
                v-if="usageLoading"
                class="mt-1 h-4 w-14 animate-pulse rounded bg-surface-3"
              />
              <div v-else-if="usageStats[row.id]" class="mt-0.5 text-[13px] font-bold text-ink">
                ${{ usageStats[row.id].total_actual_cost.toFixed(4) }}
              </div>
              <div v-else class="mt-0.5 text-[13px] font-bold text-ink-2" :title="t('usage.statsUnavailable')">—</div>
            </div>
            <div>
              <div class="text-[10.5px] font-semibold text-ink-3">{{ t('keys.concurrencyShort') }}</div>
              <div
                data-test="current-concurrency"
                class="mt-0.5 text-[13px] font-bold"
                :class="(row.current_concurrency ?? 0) > 0 ? 'text-emerald-700 dark:text-emerald-300' : 'text-ink-2'"
              >
                {{ row.current_concurrency ?? 0 }}
              </div>
            </div>
          </div>

          <!-- Conditional quota / rate limit / expiration -->
          <div v-if="row.quota > 0 || hasRateLimits(row) || row.expires_at" class="space-y-2 border-t border-edge/70 pt-2">
            <div v-if="row.quota > 0" class="space-y-1">
              <div class="flex items-center justify-between text-[11px] tabular-nums">
                <span class="text-ink-3">{{ t('keys.quota') }}</span>
                <span :class="quotaTextClass(row)" class="font-semibold">
                  ${{ (row.quota_used ?? 0).toFixed(2) }} / ${{ row.quota.toFixed(2) }}
                </span>
              </div>
              <div class="h-1.5 w-full overflow-hidden rounded-full bg-surface-3">
                <div
                  class="h-full rounded-full transition-[width] duration-150 motion-reduce:transition-none"
                  :class="quotaBarClass(row)"
                  :style="{ width: `${quotaPercent(row)}%` }"
                />
              </div>
            </div>

            <KeyRateLimitCell
              v-if="hasRateLimits(row)"
              :api-key="row"
              :format-reset="formatReset"
              compact
              :show-reset="false"
              hide-empty
            />

            <div
              v-if="row.expires_at"
              class="flex items-center justify-between text-[11px] tabular-nums"
              :class="isExpired(row.expires_at) ? 'font-medium text-red-700 dark:text-red-300' : 'text-ink-2'"
            >
              <span>{{ t('keys.expiresAt') }}</span>
              <span :title="formatDateTime(row.expires_at)">{{ formatDateTime(row.expires_at).split(' ')[0] }}</span>
            </div>
          </div>
        </div>

        <div class="border-t border-edge bg-surface-2/60 px-4 py-2.5">
          <KeyActionsCell
            variant="card"
            :active="row.status === 'active'"
            :hide-import="hideCcsImport"
            :show-change-group="true"
            :can-reset-rate-limit="hasRateLimitUsage(row)"
            @use="emit('use', row)"
            @import="emit('import', row)"
            @toggle="emit('toggle', row)"
            @edit="emit('edit', row)"
            @change-group="emit('openGroupSelector', row, null)"
            @reset-rate-limit="emit('resetRateLimit', row)"
            @delete="emit('delete', row)"
          />
        </div>
      </article>
    </section>

    <!-- Grouped Bands (both List mode and Cards mode!) -->
    <template v-else>
      <section
        v-for="band in bands"
        :key="band.key"
        class="overflow-hidden rounded-card border border-edge bg-surface shadow-xs"
        data-test="key-group-band"
      >
        <!-- Band Header -->
        <div
          class="flex flex-wrap items-center gap-x-3 gap-y-2 bg-surface-2 px-4 py-2.5"
          :class="{ 'border-b border-edge': !isCollapsed(band.key) }"
        >
          <div class="order-1 flex min-w-0 flex-1 items-center gap-2 md:flex-initial">
            <input
              type="checkbox"
              class="h-4 w-4 shrink-0 rounded border-edge-strong text-primary-600 focus:ring-primary-500"
              :checked="isBandAllSelected(band)"
              :indeterminate.prop="isBandSomeSelected(band)"
              :aria-label="t('keys.selectGroupBand', { group: band.name })"
              @click.stop
              @change="toggleBandSelection(band, ($event.target as HTMLInputElement).checked)"
            />

            <button
              type="button"
              class="flex min-w-0 items-center gap-2 rounded-lg text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40"
              :aria-expanded="!isCollapsed(band.key)"
              @click="toggleBand(band.key)"
            >
              <Icon
                name="chevronDown"
                size="xs"
                :stroke-width="2"
                class="shrink-0 text-ink-3 transition-transform duration-150 motion-reduce:transition-none"
                :class="isCollapsed(band.key) ? '-rotate-90' : ''"
              />
              <span
                v-if="band.platform"
                class="flex h-6 w-6 shrink-0 items-center justify-center rounded-lg"
                :class="platformBadgeLightClass(band.platform)"
              >
                <PlatformIcon :platform="band.platform" size="sm" />
              </span>
              <span
                v-else
                class="flex h-6 w-6 shrink-0 items-center justify-center rounded-lg bg-surface-3 text-ink-3"
              >
                <Icon name="key" size="xs" />
              </span>

              <span class="truncate text-[13.5px] font-bold text-ink">
                {{ band.name }}
              </span>

              <span
                v-if="band.rateLabel"
                class="shrink-0 rounded-md bg-surface-3 px-1.5 py-0.5 text-[11px] font-semibold tabular-nums text-ink-2"
              >
                <template v-if="band.customRate !== null && band.baseRate !== undefined && band.customRate !== band.baseRate">
                  <span class="mr-1 line-through opacity-55">{{ band.baseRate }}x</span>
                  <span class="font-bold text-primary-700">{{ band.customRate }}x</span>
                </template>
                <template v-else>
                  {{ band.rateLabel }}
                </template>
              </span>

              <span
                v-if="band.isSubscription"
                class="shrink-0 rounded-md bg-primary-50 px-1.5 py-0.5 text-[10.5px] font-semibold text-primary-700"
              >
                {{ t('groups.subscription') }}
              </span>
            </button>
          </div>

          <div class="order-3 flex w-full flex-wrap items-center gap-x-2.5 gap-y-1 text-[12px] tabular-nums text-ink-2 md:order-2 md:ml-auto md:w-auto">
            <span>{{ t('keys.bandKeyCount', { count: band.keys.length }) }}</span>
            <span class="h-3 w-px bg-edge" aria-hidden="true" />
            <span>{{ t('keys.bandActiveCount', { count: band.activeCount }) }}</span>
            <template v-if="band.concurrency > 0">
              <span class="h-3 w-px bg-edge" aria-hidden="true" />
              <span class="font-semibold text-emerald-700 dark:text-emerald-300">
                {{ t('keys.bandConcurrency', { count: band.concurrency }) }}
              </span>
            </template>
            <template v-if="band.warningCount > 0">
              <span class="h-3 w-px bg-edge" aria-hidden="true" />
              <span class="font-semibold text-amber-700 dark:text-amber-300">
                {{ t('keys.quotaWarningCount', { count: band.warningCount }) }}
              </span>
            </template>
            <span class="h-3 w-px bg-edge" aria-hidden="true" />
            <span>
              {{ t('keys.today') }}
              <strong class="ml-0.5 font-semibold text-ink">${{ band.todayCost.toFixed(4) }}</strong>
            </span>
          </div>

          <button
            v-if="band.groupId !== null"
            type="button"
            class="order-2 inline-flex h-[26px] shrink-0 items-center gap-1 whitespace-nowrap rounded-lg border border-edge-strong bg-surface px-2 text-[11.5px] font-semibold text-ink-2 transition-colors duration-150 hover:bg-surface-3 hover:text-ink focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 motion-reduce:transition-none md:order-3"
            :title="t('keys.createInGroup', { group: band.name })"
            @click="emit('createInGroup', band.groupId)"
          >
            <Icon name="plus" size="xs" :stroke-width="2" />
            <span>{{ t('keys.newShort') }}</span>
          </button>
        </div>

        <!-- Band Body -->
        <template v-if="!isCollapsed(band.key)">
          <!-- Cards View inside Band -->
          <div
            v-if="viewMode === 'cards'"
            class="grid grid-cols-1 gap-3 bg-canvas p-3.5 md:grid-cols-2 xl:grid-cols-3"
          >
            <article
              v-for="row in band.keys"
              :key="row.id"
              class="flex flex-col overflow-hidden rounded-xl border bg-surface shadow-xs transition-colors duration-150 motion-reduce:transition-none"
              :class="
                isSelected(row.id)
                  ? 'border-primary-500/60 bg-primary-50/25'
                  : 'border-edge hover:border-edge-strong'
              "
              data-test="key-card"
            >
              <div class="flex items-center justify-between gap-2 px-3.5 pt-3 pb-2">
                <div class="flex min-w-0 items-center gap-2">
                  <input
                    type="checkbox"
                    class="h-4 w-4 shrink-0 rounded border-edge-strong text-primary-600 focus:ring-primary-500"
                    :checked="isSelected(row.id)"
                    :aria-label="t('keys.bulkEdit.selectKey', { name: row.name })"
                    @change="toggleRow(row.id, ($event.target as HTMLInputElement).checked)"
                  />
                  <span class="truncate text-[13.5px] font-bold text-ink" :title="row.name">{{ row.name }}</span>
                  <Icon
                    v-if="hasIpRestriction(row)"
                    name="shield"
                    size="xs"
                    class="shrink-0 text-blue-600 dark:text-blue-400"
                    :title="t('keys.ipRestrictionEnabled')"
                  />
                </div>
                <StatusPill :tone="statusTone(row)">
                  {{ statusLabel(row) }}
                </StatusPill>
              </div>

              <div class="flex flex-1 flex-col gap-2.5 px-3.5 pb-3">
                <KeySecretCell
                  variant="box"
                  :value="row.key"
                  :copied="copiedKeyId === row.id"
                  @copy="emit('copy', row)"
                />

                <div class="grid grid-cols-3 gap-2 tabular-nums">
                  <div>
                    <div class="text-[10.5px] font-semibold text-ink-3">{{ t('keys.today') }}</div>
                    <div
                      v-if="usageLoading"
                      data-test="usage-pending"
                      class="mt-1 h-4 w-14 animate-pulse rounded bg-surface-3"
                    />
                    <div v-else-if="usageStats[row.id]" class="mt-0.5 text-[13px] font-bold text-ink">
                      ${{ usageStats[row.id].today_actual_cost.toFixed(4) }}
                    </div>
                    <div v-else class="mt-0.5 text-[13px] font-bold text-ink-2" :title="t('usage.statsUnavailable')">—</div>
                  </div>
                  <div>
                    <div class="text-[10.5px] font-semibold text-ink-3">{{ t('keys.total') }}</div>
                    <div
                      v-if="usageLoading"
                      class="mt-1 h-4 w-14 animate-pulse rounded bg-surface-3"
                    />
                    <div v-else-if="usageStats[row.id]" class="mt-0.5 text-[13px] font-bold text-ink">
                      ${{ usageStats[row.id].total_actual_cost.toFixed(4) }}
                    </div>
                    <div v-else class="mt-0.5 text-[13px] font-bold text-ink-2" :title="t('usage.statsUnavailable')">—</div>
                  </div>
                  <div>
                    <div class="text-[10.5px] font-semibold text-ink-3">{{ t('keys.concurrencyShort') }}</div>
                    <div
                      data-test="current-concurrency"
                      class="mt-0.5 text-[13px] font-bold"
                      :class="(row.current_concurrency ?? 0) > 0 ? 'text-emerald-700 dark:text-emerald-300' : 'text-ink-2'"
                    >
                      {{ row.current_concurrency ?? 0 }}
                    </div>
                  </div>
                </div>

                <div class="flex items-center justify-between gap-2 text-[11px] text-ink-2">
                  <span class="text-ink-3">{{ t('keys.lastUsedAt') }}</span>
                  <span class="truncate font-medium" :title="row.last_used_at ? formatDateTime(row.last_used_at) : undefined">
                    {{ row.last_used_at ? formatRelativeTime(row.last_used_at) : '—' }}
                  </span>
                </div>

                <div v-if="row.quota > 0 || hasRateLimits(row) || row.expires_at" class="space-y-2 border-t border-edge/70 pt-2">
                  <div v-if="row.quota > 0" class="space-y-1">
                    <div class="flex items-center justify-between text-[11px] tabular-nums">
                      <span class="text-ink-3">{{ t('keys.quota') }}</span>
                      <span :class="quotaTextClass(row)" class="font-semibold">
                        ${{ (row.quota_used ?? 0).toFixed(2) }} / ${{ row.quota.toFixed(2) }}
                      </span>
                    </div>
                    <div class="h-1.5 w-full overflow-hidden rounded-full bg-surface-3">
                      <div
                        class="h-full rounded-full transition-[width] duration-150 motion-reduce:transition-none"
                        :class="quotaBarClass(row)"
                        :style="{ width: `${quotaPercent(row)}%` }"
                      />
                    </div>
                  </div>

                  <KeyRateLimitCell
                    v-if="hasRateLimits(row)"
                    :api-key="row"
                    :format-reset="formatReset"
                    compact
                    :show-reset="false"
                    hide-empty
                  />

                  <div
                    v-if="row.expires_at"
                    class="flex items-center justify-between text-[11px] tabular-nums"
                    :class="isExpired(row.expires_at) ? 'font-medium text-red-700 dark:text-red-300' : 'text-ink-2'"
                  >
                    <span class="text-ink-3">{{ t('keys.expiresAt') }}</span>
                    <span :title="formatDateTime(row.expires_at)">{{ formatDateTime(row.expires_at).split(' ')[0] }}</span>
                  </div>
                </div>
              </div>

              <div class="border-t border-edge bg-surface-2/50 px-3.5 py-2">
                <KeyActionsCell
                  variant="card"
                  :active="row.status === 'active'"
                  :hide-import="hideCcsImport"
                  :show-change-group="true"
                  :can-reset-rate-limit="hasRateLimitUsage(row)"
                  @use="emit('use', row)"
                  @import="emit('import', row)"
                  @toggle="emit('toggle', row)"
                  @edit="emit('edit', row)"
                  @change-group="emit('openGroupSelector', row, null)"
                  @reset-rate-limit="emit('resetRateLimit', row)"
                  @delete="emit('delete', row)"
                />
              </div>
            </article>
          </div>

          <!-- Hairline List View inside Band (DEFAULT!) -->
          <div v-else>
            <!-- Desktop Zero-Scroll Fluid Table -->
            <div class="hidden md:block">
              <table class="w-full table-fixed border-collapse tabular-nums">
                <colgroup>
                  <col class="w-10" />
                  <col v-if="showIdColumn" class="w-16" />
                  <col />
                  <col class="w-[180px]" />
                  <col class="w-20" />
                  <col class="w-36" />
                  <col class="w-28" />
                  <col v-if="showCreatedColumn" class="w-32" />
                  <col class="w-[172px]" />
                </colgroup>
                <thead v-if="band.key === firstExpandedBandKey">
                  <tr class="border-b border-edge bg-surface text-left text-[11px] font-semibold text-ink-3">
                    <th class="py-2 pl-4 pr-2" aria-label="" />
                    <th v-if="showIdColumn" class="py-2 px-2">{{ t('keys.id') }}</th>
                    <th class="py-2 px-3">{{ t('keys.nameAndKey') }}</th>
                    <th class="py-2 px-3">{{ t('keys.statusAndLimits') }}</th>
                    <th class="py-2 px-3 text-right">{{ t('keys.concurrencyShort') }}</th>
                    <th class="py-2 px-3 text-right">{{ t('keys.usageTodayAnd30d') }}</th>
                    <th class="py-2 px-3">{{ t('keys.lastUsedAt') }}</th>
                    <th v-if="showCreatedColumn" class="py-2 px-3">{{ t('keys.created') }}</th>
                    <th class="whitespace-nowrap py-2 pl-3 pr-4 text-right">{{ t('common.actions') }}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-edge/70">
                  <tr
                    v-for="row in band.keys"
                    :key="row.id"
                    class="transition-colors duration-150 motion-reduce:transition-none"
                    :class="
                      isSelected(row.id)
                        ? 'bg-primary-50/40'
                        : 'hover:bg-surface-2/80'
                    "
                    data-test="key-band-row"
                  >
                    <td class="py-2.5 pl-4 pr-2 align-middle">
                      <input
                        type="checkbox"
                        class="h-4 w-4 rounded border-edge-strong text-primary-600 focus:ring-primary-500"
                        :checked="isSelected(row.id)"
                        :aria-label="t('keys.bulkEdit.selectKey', { name: row.name })"
                        @change="toggleRow(row.id, ($event.target as HTMLInputElement).checked)"
                      />
                    </td>

                    <td v-if="showIdColumn" data-test="key-id" class="py-2.5 px-2 align-middle font-mono text-[11.5px] text-ink-3">
                      #{{ row.id }}
                    </td>

                    <td class="min-w-0 py-2.5 px-3 align-middle">
                      <div class="flex min-w-0 items-center gap-1.5">
                        <span class="truncate text-[13px] font-semibold text-ink" :title="row.name">{{ row.name }}</span>
                        <Icon
                          v-if="hasIpRestriction(row)"
                          name="shield"
                          size="xs"
                          class="shrink-0 text-blue-600 dark:text-blue-400"
                          :title="t('keys.ipRestrictionEnabled')"
                        />
                        <span
                          v-if="row.expires_at"
                          class="shrink-0 rounded px-1.5 py-px text-[10.5px] font-medium"
                          :class="
                            isExpired(row.expires_at)
                              ? 'bg-red-500/10 text-red-700 dark:text-red-300'
                              : 'bg-surface-3 text-ink-2'
                          "
                          :title="`${t('keys.expiresAt')}: ${formatDateTime(row.expires_at)}`"
                        >
                          {{ formatDateTime(row.expires_at).split(' ')[0] }}
                        </span>
                      </div>
                      <KeySecretCell
                        :value="row.key"
                        :copied="copiedKeyId === row.id"
                        @copy="emit('copy', row)"
                      />
                    </td>

                    <td class="py-2.5 px-3 align-middle">
                      <div class="flex flex-col items-start gap-1">
                        <StatusPill :tone="statusTone(row)">
                          {{ statusLabel(row) }}
                        </StatusPill>

                        <div v-if="row.quota > 0" class="w-full max-w-[148px]">
                          <div class="flex items-center justify-between text-[10.5px] tabular-nums">
                            <span class="text-ink-3">{{ t('keys.quota') }}</span>
                            <span :class="quotaTextClass(row)" class="font-semibold">
                              ${{ (row.quota_used ?? 0).toFixed(2) }} / ${{ row.quota.toFixed(2) }}
                            </span>
                          </div>
                          <div class="mt-0.5 h-1 w-full overflow-hidden rounded-full bg-surface-3">
                            <div
                              class="h-full rounded-full"
                              :class="quotaBarClass(row)"
                              :style="{ width: `${quotaPercent(row)}%` }"
                            />
                          </div>
                        </div>

                        <KeyRateLimitCell
                          v-if="hasRateLimits(row)"
                          :api-key="row"
                          :format-reset="formatReset"
                          compact
                          :show-reset="false"
                          hide-empty
                        />
                      </div>
                    </td>

                    <td class="py-2.5 px-3 text-right align-middle" data-test="current-concurrency">
                      <span
                        v-if="(row.current_concurrency ?? 0) > 0"
                        class="inline-flex min-w-7 items-center justify-center rounded-md bg-emerald-500/15 px-1.5 py-0.5 text-[12px] font-bold text-emerald-700 dark:text-emerald-300"
                      >
                        {{ row.current_concurrency }}
                      </span>
                      <span v-else class="text-[12px] text-ink-3">0</span>
                    </td>

                    <td class="py-2.5 px-3 text-right align-middle" data-test="usage">
                      <template v-if="usageLoading">
                        <div data-test="usage-pending" class="ml-auto h-3.5 w-14 animate-pulse rounded bg-surface-3" />
                        <div class="ml-auto mt-1 h-3 w-12 animate-pulse rounded bg-surface-3" />
                      </template>
                      <template v-else-if="usageStats[row.id]">
                        <div class="text-[12.5px] font-semibold text-ink">
                          ${{ usageStats[row.id].today_actual_cost.toFixed(4) }}
                        </div>
                        <div class="mt-0.5 text-[11px] text-ink-2">
                          ${{ usageStats[row.id].total_actual_cost.toFixed(4) }}
                        </div>
                      </template>
                      <template v-else>
                        <div class="text-[12.5px] font-semibold text-ink-2" :title="t('usage.statsUnavailable')">—</div>
                        <div class="mt-0.5 text-[11px] text-ink-2" :title="t('usage.statsUnavailable')">—</div>
                      </template>
                    </td>

                    <td class="py-2.5 px-3 align-middle">
                      <div
                        class="truncate text-[12px]"
                        :class="row.last_used_at ? 'text-ink-2' : 'text-ink-3'"
                        :title="row.last_used_at ? formatDateTime(row.last_used_at) : undefined"
                      >
                        {{ row.last_used_at ? formatRelativeTime(row.last_used_at) : '—' }}
                      </div>
                      <div
                        v-if="showLastUsedIpColumn && row.last_used_ip"
                        data-test="last-used-ip"
                        class="mt-0.5 truncate font-mono text-[10.5px] text-ink-3"
                      >
                        {{ row.last_used_ip }}
                      </div>
                    </td>

                    <td v-if="showCreatedColumn" class="py-2.5 px-3 align-middle text-[11.5px] text-ink-3">
                      {{ formatDateTime(row.created_at).split(' ')[0] }}
                    </td>

                    <td class="whitespace-nowrap py-2.5 pl-3 pr-4 text-right align-middle">
                      <KeyActionsCell
                        :active="row.status === 'active'"
                        :hide-import="hideCcsImport"
                        :show-change-group="true"
                        :can-reset-rate-limit="hasRateLimitUsage(row)"
                        @use="emit('use', row)"
                        @import="emit('import', row)"
                        @toggle="emit('toggle', row)"
                        @edit="emit('edit', row)"
                        @change-group="emit('openGroupSelector', row, null)"
                        @reset-rate-limit="emit('resetRateLimit', row)"
                        @delete="emit('delete', row)"
                      />
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>

            <!-- Mobile Stacked Rows (< md) -->
            <div class="divide-y divide-edge md:hidden">
              <div
                v-for="row in band.keys"
                :key="row.id"
                class="space-y-2.5 px-4 py-3"
                :class="isSelected(row.id) ? 'bg-primary-50/35' : ''"
              >
                <div class="flex items-center justify-between gap-2">
                  <div class="flex min-w-0 items-center gap-2">
                    <input
                      type="checkbox"
                      class="h-4 w-4 shrink-0 rounded border-edge-strong text-primary-600 focus:ring-primary-500"
                      :checked="isSelected(row.id)"
                      :aria-label="t('keys.bulkEdit.selectKey', { name: row.name })"
                      @change="toggleRow(row.id, ($event.target as HTMLInputElement).checked)"
                    />
                    <span class="truncate text-[13.5px] font-semibold text-ink">{{ row.name }}</span>
                    <Icon
                      v-if="hasIpRestriction(row)"
                      name="shield"
                      size="xs"
                      class="shrink-0 text-blue-600 dark:text-blue-400"
                    />
                  </div>
                  <StatusPill :tone="statusTone(row)">
                    {{ statusLabel(row) }}
                  </StatusPill>
                </div>

                <KeySecretCell
                  variant="box"
                  :value="row.key"
                  :copied="copiedKeyId === row.id"
                  @copy="emit('copy', row)"
                />

                <div class="grid grid-cols-3 gap-2 text-[12px] tabular-nums">
                  <div>
                    <span class="block text-[10.5px] text-ink-3">{{ t('keys.today') }}</span>
                    <strong v-if="usageStats[row.id]" class="font-semibold text-ink">
                      ${{ usageStats[row.id].today_actual_cost.toFixed(4) }}
                    </strong>
                    <strong v-else class="font-semibold text-ink-2" :title="t('usage.statsUnavailable')">—</strong>
                  </div>
                  <div>
                    <span class="block text-[10.5px] text-ink-3">{{ t('keys.total') }}</span>
                    <strong v-if="usageStats[row.id]" class="font-semibold text-ink">
                      ${{ usageStats[row.id].total_actual_cost.toFixed(4) }}
                    </strong>
                    <strong v-else class="font-semibold text-ink-2" :title="t('usage.statsUnavailable')">—</strong>
                  </div>
                  <div>
                    <span class="block text-[10.5px] text-ink-3">{{ t('keys.concurrencyShort') }}</span>
                    <strong :class="(row.current_concurrency ?? 0) > 0 ? 'text-emerald-700 dark:text-emerald-300' : 'text-ink-2'">
                      {{ row.current_concurrency ?? 0 }}
                    </strong>
                  </div>
                </div>

                <div class="flex flex-wrap items-center justify-between gap-2 text-[11.5px] text-ink-2">
                  <span>
                    <span class="text-ink-3">{{ t('keys.lastUsedAt') }}:</span>
                    <span class="ml-1 font-medium" :title="row.last_used_at ? formatDateTime(row.last_used_at) : undefined">
                      {{ row.last_used_at ? formatRelativeTime(row.last_used_at) : '—' }}
                    </span>
                  </span>
                  <span
                    v-if="row.expires_at"
                    class="tabular-nums"
                    :class="isExpired(row.expires_at) ? 'font-medium text-red-700 dark:text-red-300' : 'text-ink-2'"
                    :title="`${t('keys.expiresAt')}: ${formatDateTime(row.expires_at)}`"
                  >
                    {{ t('keys.expiresAt') }}: {{ formatDateTime(row.expires_at).split(' ')[0] }}
                  </span>
                </div>

                <div v-if="row.quota > 0 || hasRateLimits(row)" class="space-y-2 border-t border-edge/70 pt-2">
                  <div v-if="row.quota > 0" class="space-y-1">
                    <div class="flex items-center justify-between text-[11px] tabular-nums">
                      <span class="text-ink-3">{{ t('keys.quota') }}</span>
                      <span :class="quotaTextClass(row)" class="font-semibold">
                        ${{ (row.quota_used ?? 0).toFixed(2) }} / ${{ row.quota.toFixed(2) }}
                      </span>
                    </div>
                    <div class="h-1.5 w-full overflow-hidden rounded-full bg-surface-3">
                      <div
                        class="h-full rounded-full"
                        :class="quotaBarClass(row)"
                        :style="{ width: `${quotaPercent(row)}%` }"
                      />
                    </div>
                  </div>

                  <KeyRateLimitCell
                    v-if="hasRateLimits(row)"
                    :api-key="row"
                    :format-reset="formatReset"
                    compact
                    :show-reset="false"
                    hide-empty
                  />
                </div>

                <KeyActionsCell
                  variant="card"
                  :active="row.status === 'active'"
                  :hide-import="hideCcsImport"
                  :show-change-group="true"
                  :can-reset-rate-limit="hasRateLimitUsage(row)"
                  @use="emit('use', row)"
                  @import="emit('import', row)"
                  @toggle="emit('toggle', row)"
                  @edit="emit('edit', row)"
                  @change-group="emit('openGroupSelector', row, null)"
                  @reset-rate-limit="emit('resetRateLimit', row)"
                  @delete="emit('delete', row)"
                />
              </div>
            </div>
          </div>
        </template>
      </section>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import GroupBadge from '@/components/common/GroupBadge.vue'
import StatusPill from '@/components/common/StatusPill.vue'
import KeySecretCell from '@/components/keys/KeySecretCell.vue'
import KeyActionsCell from '@/components/keys/KeyActionsCell.vue'
import KeyRateLimitCell from '@/components/keys/KeyRateLimitCell.vue'
import { formatDateTime, formatRelativeTime } from '@/utils/format'
import { platformBadgeLightClass } from '@/utils/platformColors'
import type { ApiKey, GroupPlatform } from '@/types'
import type { BatchApiKeyUsageStats } from '@/api/usage'

export interface KeyGroupBand {
  key: string
  groupId: number | null
  name: string
  platform: GroupPlatform | null
  isSubscription: boolean
  baseRate?: number
  customRate: number | null
  rateLabel: string
  keys: ApiKey[]
  activeCount: number
  concurrency: number
  warningCount: number
  todayCost: number
}

const props = withDefaults(
  defineProps<{
    keys: ApiKey[]
    viewMode: 'list' | 'cards'
    grouped: boolean
    loading: boolean
    selectedIds: number[]
    usageStats: Record<string, BatchApiKeyUsageStats>
    usageLoading: boolean
    copiedKeyId: number | null
    userGroupRates: Record<number, number>
    hideCcsImport?: boolean
    showIdColumn?: boolean
    showLastUsedIpColumn?: boolean
    showCreatedColumn?: boolean
    formatReset: (value: string | null) => string
  }>(),
  {
    hideCcsImport: false,
    showIdColumn: false,
    showLastUsedIpColumn: false,
    showCreatedColumn: false
  }
)

const emit = defineEmits<{
  'update:selectedIds': [ids: number[]]
  copy: [key: ApiKey]
  use: [key: ApiKey]
  import: [key: ApiKey]
  toggle: [key: ApiKey]
  edit: [key: ApiKey]
  delete: [key: ApiKey]
  resetRateLimit: [key: ApiKey]
  createInGroup: [groupId: number]
  openGroupSelector: [key: ApiKey, anchor: HTMLElement | null]
}>()

const { t } = useI18n()
const collapsedBands = reactive<Set<string>>(new Set())

const selectedSet = computed(() => new Set(props.selectedIds))

function isSelected(id: number): boolean {
  return selectedSet.value.has(id)
}

function toggleRow(id: number, checked: boolean) {
  const next = new Set(props.selectedIds)
  if (checked) {
    next.add(id)
  } else {
    next.delete(id)
  }
  emit('update:selectedIds', [...next])
}

function isBandAllSelected(band: KeyGroupBand): boolean {
  return band.keys.length > 0 && band.keys.every((k) => selectedSet.value.has(k.id))
}

function isBandSomeSelected(band: KeyGroupBand): boolean {
  const count = band.keys.filter((k) => selectedSet.value.has(k.id)).length
  return count > 0 && count < band.keys.length
}

function toggleBandSelection(band: KeyGroupBand, checked: boolean) {
  const next = new Set(props.selectedIds)
  for (const key of band.keys) {
    if (checked) next.add(key.id)
    else next.delete(key.id)
  }
  emit('update:selectedIds', [...next])
}

function isCollapsed(bandKey: string): boolean {
  return collapsedBands.has(bandKey)
}

function toggleBand(bandKey: string) {
  if (collapsedBands.has(bandKey)) {
    collapsedBands.delete(bandKey)
  } else {
    collapsedBands.add(bandKey)
  }
}

function hasIpRestriction(key: ApiKey): boolean {
  return (key.ip_whitelist?.length ?? 0) > 0 || (key.ip_blacklist?.length ?? 0) > 0
}

function hasRateLimits(key: ApiKey): boolean {
  return (key.rate_limit_5h ?? 0) > 0 || (key.rate_limit_1d ?? 0) > 0 || (key.rate_limit_7d ?? 0) > 0
}

function hasRateLimitUsage(key: ApiKey): boolean {
  return (
    (key.rate_limit_5h > 0 && (key.usage_5h ?? 0) > 0) ||
    (key.rate_limit_1d > 0 && (key.usage_1d ?? 0) > 0) ||
    (key.rate_limit_7d > 0 && (key.usage_7d ?? 0) > 0)
  )
}

function isQuotaNearLimit(key: ApiKey): boolean {
  return key.quota > 0 && (key.quota_used ?? 0) >= key.quota * 0.8
}

function quotaPercent(key: ApiKey): number {
  if (!key.quota || key.quota <= 0) return 0
  return Math.min(100, Math.max(0, Math.round(((key.quota_used ?? 0) / key.quota) * 100)))
}

function quotaTextClass(key: ApiKey): string {
  if (key.quota > 0 && (key.quota_used ?? 0) >= key.quota) return 'text-red-700 dark:text-red-300'
  if (isQuotaNearLimit(key)) return 'text-amber-700 dark:text-amber-300'
  return 'text-ink-2'
}

function quotaBarClass(key: ApiKey): string {
  if (key.quota > 0 && (key.quota_used ?? 0) >= key.quota) return 'bg-red-500'
  if (isQuotaNearLimit(key)) return 'bg-amber-500'
  return 'bg-primary-500'
}

function isExpired(expiresAt: string | null): boolean {
  if (!expiresAt) return false
  return new Date(expiresAt).getTime() < Date.now()
}

function statusTone(key: ApiKey): 'ok' | 'warn' | 'bad' | 'neutral' {
  if (key.status === 'expired') return 'bad'
  if (key.status === 'quota_exhausted') return 'warn'
  if (key.status === 'active') {
    return isQuotaNearLimit(key) ? 'warn' : 'ok'
  }
  return 'neutral'
}

function statusLabel(key: ApiKey): string {
  if (key.status === 'active' && isQuotaNearLimit(key)) {
    return t('keys.quotaNearPct', { percent: quotaPercent(key) })
  }
  return t(`keys.status.${key.status}`)
}

const bands = computed<KeyGroupBand[]>(() => {
  const map = new Map<string, KeyGroupBand>()
  for (const item of props.keys) {
    const groupId = item.group?.id ?? null
    const bandKey = groupId !== null ? `group-${groupId}` : 'ungrouped'
    let band = map.get(bandKey)
    if (!band) {
      const customRate = groupId !== null ? (props.userGroupRates[groupId] ?? null) : null
      const baseRate = item.group?.rate_multiplier
      band = {
        key: bandKey,
        groupId,
        name: item.group?.name || t('keys.noGroup'),
        platform: item.group?.platform ?? null,
        isSubscription: item.group?.subscription_type === 'subscription',
        baseRate,
        customRate,
        rateLabel: baseRate !== undefined ? `${baseRate}x` : '',
        keys: [],
        activeCount: 0,
        concurrency: 0,
        warningCount: 0,
        todayCost: 0
      }
      map.set(bandKey, band)
    }
    band.keys.push(item)
    if (item.status === 'active') band.activeCount += 1
    band.concurrency += item.current_concurrency ?? 0
    if (item.status === 'quota_exhausted' || isQuotaNearLimit(item)) {
      band.warningCount += 1
    }
    band.todayCost += props.usageStats[item.id]?.today_actual_cost ?? 0
  }
  return [...map.values()]
})

const firstExpandedBandKey = computed<string | null>(() => {
  const first = bands.value.find((band) => !isCollapsed(band.key))
  return first ? first.key : null
})
</script>
