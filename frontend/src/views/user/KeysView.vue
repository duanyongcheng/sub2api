<template>
  <AppLayout>
    <div class="flex flex-col gap-3">
      <!-- Row 1: Single-row Control Bar (AppHeader carries page title) -->
      <div class="flex flex-wrap items-center justify-between gap-2 xl:flex-nowrap" data-test="keys-control-bar">
        <div class="flex w-full min-w-0 items-center gap-2 sm:w-auto sm:flex-initial">
          <SearchInput
            v-model="filterSearch"
            size="sm"
            :placeholder="t('keys.searchPlaceholder')"
            class="min-w-0 flex-1 sm:w-52 sm:flex-initial lg:w-56"
            @search="onFilterChange"
          />
          <Select
            size="sm"
            :model-value="filterGroupId"
            class="toolbar-select w-36 shrink-0"
            :options="groupFilterOptions"
            @update:model-value="onGroupFilterChange"
          />
        </div>

        <div class="flex w-full min-w-0 flex-wrap items-center gap-1.5 sm:w-auto sm:shrink-0 sm:flex-nowrap">
          <EndpointPopover
            v-if="publicSettings?.api_base_url || (publicSettings?.custom_endpoints?.length ?? 0) > 0"
            :api-base-url="publicSettings?.api_base_url || ''"
            :custom-endpoints="publicSettings?.custom_endpoints || []"
          />

          <button
            type="button"
            data-test="toggle-group-by"
            :aria-pressed="groupByGroup"
            class="inline-flex h-[34px] shrink-0 items-center gap-1.5 whitespace-nowrap rounded-field border px-2.5 text-[12px] font-semibold transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 motion-reduce:transition-none"
            :class="
              groupByGroup
                ? 'border-primary-500/35 bg-primary-50 text-primary-700 hover:bg-primary-100/80'
                : 'border-edge-strong bg-surface text-ink-2 hover:bg-surface-2 hover:text-ink'
            "
            @click="toggleGroupBy"
          >
            <Icon name="layers" size="xs" :stroke-width="1.8" />
            <span>{{ t('keys.groupByGroup') }}</span>
          </button>

          <div
            class="seg !h-[34px] shrink-0"
            role="group"
            :aria-label="t('keys.viewList')"
          >
            <button
              type="button"
              data-test="view-mode-cards"
              :class="{ on: viewMode === 'cards' }"
              :aria-pressed="viewMode === 'cards'"
              :title="t('keys.viewCards')"
              :aria-label="t('keys.viewCards')"
              class="!px-2"
              @click="setViewMode('cards')"
            >
              <Icon name="grid" size="xs" :stroke-width="1.8" />
            </button>
            <button
              type="button"
              data-test="view-mode-list"
              :class="{ on: viewMode === 'list' }"
              :aria-pressed="viewMode === 'list'"
              :title="t('keys.viewList')"
              :aria-label="t('keys.viewList')"
              class="!px-2"
              @click="setViewMode('list')"
            >
              <Icon name="list" size="xs" :stroke-width="1.8" />
            </button>
          </div>

          <div v-if="viewMode === 'list'" ref="columnDropdownRef" class="relative hidden md:block">
            <button
              type="button"
              class="inline-flex h-[34px] w-[34px] items-center justify-center rounded-field border border-edge-strong bg-surface text-ink-2 shadow-xs transition-colors duration-150 hover:bg-surface-2 hover:text-ink focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 motion-reduce:transition-none"
              :title="t('keys.columnSettings')"
              :aria-label="t('keys.columnSettings')"
              :aria-expanded="showColumnDropdown"
              @click="showColumnDropdown = !showColumnDropdown"
            >
              <Icon name="cog" size="sm" :stroke-width="1.75" />
            </button>
            <div
              v-if="showColumnDropdown"
              data-test="column-settings-menu"
              class="absolute right-0 top-full z-50 mt-1.5 max-h-80 w-48 overflow-y-auto rounded-field border border-edge bg-surface p-1 shadow-lg"
            >
              <button
                v-for="col in activeToggleableColumns"
                :key="col.key"
                type="button"
                class="flex w-full items-center justify-between rounded-lg px-3 py-2 text-left text-[12.5px] font-medium text-ink-2 transition-colors hover:bg-surface-3 hover:text-ink"
                @click="toggleColumn(col.key)"
              >
                <span>{{ col.label }}</span>
                <Icon
                  v-if="isColumnVisible(col.key)"
                  name="check"
                  size="xs"
                  class="text-primary-700"
                  :stroke-width="2.2"
                />
              </button>
            </div>
          </div>

          <button
            type="button"
            :disabled="loading"
            class="inline-flex h-[34px] w-[34px] shrink-0 items-center justify-center rounded-field border border-edge-strong bg-surface text-ink-2 shadow-xs transition-colors duration-150 hover:bg-surface-2 hover:text-ink focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 disabled:opacity-45 motion-reduce:transition-none"
            :title="t('common.refresh')"
            :aria-label="t('common.refresh')"
            @click="loadApiKeys"
          >
            <Icon name="refresh" size="sm" :class="loading ? 'animate-spin' : ''" />
          </button>

          <button
            type="button"
            class="btn btn-primary ml-auto !h-[34px] shrink-0 whitespace-nowrap !px-3 !text-[12.5px] sm:ml-0"
            data-tour="keys-create-btn"
            @click="openCreateDefault"
          >
            <Icon name="plus" size="sm" :stroke-width="2" />
            <span>{{ t('keys.createKey') }}</span>
          </button>
        </div>
      </div>

      <!-- Row 2: Unified Status Tabs & Live Operational Summary Strip -->
      <section
        class="flex flex-wrap items-center justify-between gap-2.5 rounded-card border border-edge bg-surface px-3.5 py-2 shadow-xs"
        data-test="keys-status-strip"
      >
        <div class="flex flex-wrap items-center gap-1" role="tablist" :aria-label="t('common.status')">
          <button
            v-for="tab in statusTabs"
            :key="tab.value || 'all'"
            type="button"
            role="tab"
            :aria-selected="filterStatus === tab.value && !onlyQuotaWarnings"
            class="inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1 text-[12px] font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 motion-reduce:transition-none"
            :class="
              filterStatus === tab.value && !onlyQuotaWarnings
                ? 'bg-primary-50 font-semibold text-primary-700'
                : 'text-ink-2 hover:bg-surface-2 hover:text-ink'
            "
            @click="selectStatusTab(tab.value)"
          >
            <span>{{ tab.label }}</span>
            <span
              v-if="tab.value === '' && pagination.total > 0"
              class="text-[11px] tabular-nums"
              :class="filterStatus === '' && !onlyQuotaWarnings ? 'text-primary-700/80' : 'text-ink-3'"
            >
              {{ pagination.total }}
            </span>
          </button>
        </div>

        <div class="flex flex-wrap items-center gap-3 text-[12px] tabular-nums text-ink-2">
          <span>
            {{ t('keys.totalCount', { count: pagination.total }) }}
          </span>
          <span class="h-3 w-px bg-edge" aria-hidden="true" />
          <span
            v-if="pagination.pages > 1"
            data-test="page-scope-badge"
            class="rounded bg-surface-3 px-1.5 py-0.5 text-[10.5px] font-semibold text-ink-2"
          >
            {{ t('keys.currentPageScope') }}
          </span>
          <span>
            {{ t('keys.summaryConcurrency') }}
            <strong
              class="ml-0.5 font-bold"
              :class="pageConcurrency > 0 ? 'text-emerald-700 dark:text-emerald-300' : 'text-ink'"
            >
              {{ pageConcurrency }}
            </strong>
          </span>
          <span class="h-3 w-px bg-edge" aria-hidden="true" />
          <span class="inline-flex items-center gap-1">
            <span>{{ t('keys.today') }}</span>
            <span
              v-if="usageLoading && apiKeys.length > 0 && !hasAnyUsageLoaded"
              class="inline-block h-3.5 w-12 animate-pulse rounded bg-surface-3"
            />
            <strong v-else class="font-bold text-ink">${{ pageTodayCost.toFixed(4) }}</strong>
          </span>
          <span class="h-3 w-px bg-edge" aria-hidden="true" />
          <span class="inline-flex items-center gap-1">
            <span>{{ t('keys.total') }}</span>
            <span
              v-if="usageLoading && apiKeys.length > 0 && !hasAnyUsageLoaded"
              class="inline-block h-3.5 w-14 animate-pulse rounded bg-surface-3"
            />
            <strong v-else class="font-bold text-ink">${{ pageTotalCost.toFixed(4) }}</strong>
          </span>
          <template v-if="quotaWarningCount > 0">
            <span class="h-3 w-px bg-edge" aria-hidden="true" />
            <button
              type="button"
              data-test="quota-warning-filter"
              :aria-pressed="onlyQuotaWarnings"
              class="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11.5px] font-semibold transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-amber-500/40 motion-reduce:transition-none"
              :class="
                onlyQuotaWarnings
                  ? 'bg-amber-500/20 text-amber-800 ring-1 ring-amber-500/40 dark:text-amber-200'
                  : 'bg-amber-500/10 text-amber-700 hover:bg-amber-500/20 dark:text-amber-300'
              "
              @click="onlyQuotaWarnings = !onlyQuotaWarnings"
            >
              <Icon name="exclamationTriangle" size="xs" :stroke-width="2" />
              <span>{{ t('keys.quotaWarningCount', { count: quotaWarningCount }) }}</span>
            </button>
          </template>
        </div>
      </section>

      <!-- Conditional Bulk Selection Bar -->
      <div
        v-if="selectedIds.length"
        class="flex flex-wrap items-center justify-between gap-2 rounded-card border border-primary-500/35 bg-primary-50/75 px-4 py-2 text-[12.5px]"
      >
        <span class="font-semibold text-primary-700">
          {{ t('keys.bulkEdit.selectedCount', { count: selectedIds.length }) }}
        </span>
        <div class="flex items-center gap-2">
          <button
            type="button"
            class="btn btn-primary btn-sm"
            :disabled="loading"
            data-test="bulk-edit-keys"
            @click="showBulkEditModal = true"
          >
            {{ t('keys.bulkEdit.title') }}
          </button>
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            @click="selectedIds = []"
          >
            {{ t('keys.bulkEdit.clearSelection') }}
          </button>
        </div>
      </div>

      <!-- Main Workspace: Group-Banded List / Credential Card Vault OR Flat Sortable DataTable -->
      <KeysGroupedBands
        v-if="viewMode === 'cards' || groupByGroup"
        :keys="displayedKeys"
        :view-mode="viewMode"
        :grouped="groupByGroup"
        :loading="loading"
        :selected-ids="selectedIds"
        :usage-stats="usageStats"
        :usage-loading="usageLoading"
        :copied-key-id="copiedKeyId"
        :user-group-rates="userGroupRates"
        :hide-ccs-import="publicSettings?.hide_ccs_import_button"
        :show-id-column="isColumnVisible('id')"
        :show-last-used-ip-column="isColumnVisible('last_used_ip')"
        :show-created-column="isColumnVisible('created_at')"
        :format-reset="formatResetTime"
        @update:selected-ids="handleSelectionChange"
        @copy="(row) => copyToClipboard(row.key, row.id)"
        @use="openUseKeyModal"
        @import="importToCcswitch"
        @toggle="toggleKeyStatus"
        @edit="editKey"
        @delete="confirmDelete"
        @reset-rate-limit="confirmResetRateLimitFromTable"
        @create-in-group="openCreateInGroup"
        @open-group-selector="openGroupSelectorAtAnchor"
      >
        <template #empty>
          <EmptyState
            :title="t(hasKeyFilters ? 'keys.noMatchingKeys' : 'keys.noKeysYet')"
            :description="t(hasKeyFilters ? 'keys.adjustFilters' : 'keys.createFirstKey')"
            :action-text="t(hasKeyFilters ? 'keys.clearFilters' : 'keys.createKey')"
            @action="hasKeyFilters ? clearKeyFilters() : openCreateDefault()"
          />
        </template>
      </KeysGroupedBands>

      <!-- Flat Sortable Table (when viewMode === 'list' && !groupByGroup) -->
      <section
        v-else
        class="overflow-hidden rounded-card border border-edge bg-surface shadow-xs"
        data-test="keys-flat-table"
      >
        <DataTable
          :columns="columns"
          :data="displayedKeys"
          :loading="loading"
          fixed-layout
          selectable
          row-key="id"
          :selected-keys="selectedIds"
          :selection-label="(key: ApiKey) => t('keys.bulkEdit.selectKey', { name: key.name })"
          @update:selected-keys="handleSelectionChange"
          :server-side-sort="true"
          default-sort-key="created_at"
          default-sort-order="desc"
          @sort="handleSort"
        >
          <template #cell-id="{ value }">
            <span class="font-mono text-xs text-ink-3">#{{ value }}</span>
          </template>

          <template #cell-key="{ value, row }">
            <div class="flex items-center gap-1.5">
              <code class="code text-xs">{{ maskApiKey(value) }}</code>
              <button
                type="button"
                class="rounded-lg p-1 transition-colors hover:bg-surface-3"
                :class="copiedKeyId === row.id ? 'text-emerald-700 dark:text-emerald-300' : 'text-ink-3 hover:text-ink'"
                :title="copiedKeyId === row.id ? t('keys.copied') : t('keys.copyToClipboard')"
                @click="copyToClipboard(value, row.id)"
              >
                <Icon :name="copiedKeyId === row.id ? 'check' : 'clipboard'" size="sm" :stroke-width="2" />
              </button>
            </div>
          </template>

          <template #cell-name="{ value, row }">
            <div class="min-w-0">
              <div class="flex items-center gap-1.5">
                <span class="truncate font-semibold text-ink" :title="value">{{ value }}</span>
                <Icon
                  v-if="row.ip_whitelist?.length > 0 || row.ip_blacklist?.length > 0"
                  name="shield"
                  size="xs"
                  class="shrink-0 text-blue-600 dark:text-blue-400"
                  :title="t('keys.ipRestrictionEnabled')"
                />
              </div>
              <KeySecretCell
                v-if="!isColumnVisible('key')"
                :value="row.key"
                :copied="copiedKeyId === row.id"
                @copy="copyToClipboard(row.key, row.id)"
              />
            </div>
          </template>

          <template #cell-group="{ row }">
            <div class="group/dropdown relative">
              <button
                :ref="(el) => setGroupButtonRef(row.id, el)"
                type="button"
                class="-mx-1 -my-1 flex max-w-full cursor-pointer items-center gap-1 rounded-lg px-1 py-1 transition-colors hover:bg-surface-3"
                :title="t('keys.clickToChangeGroup')"
                @click="openGroupSelector(row)"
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
                <span v-else class="text-xs text-ink-3">{{ t('keys.noGroup') }}</span>
                <Icon name="sort" size="xs" class="shrink-0 text-ink-3" />
              </button>
            </div>
          </template>

          <template #cell-current_concurrency="{ value }">
            <span
              :class="[
                'inline-flex min-w-7 items-center justify-center rounded-md px-1.5 py-0.5 text-[12px] font-bold tabular-nums',
                (value ?? 0) > 0
                  ? 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300'
                  : 'bg-surface-3 text-ink-3'
              ]"
            >
              {{ value ?? 0 }}
            </span>
          </template>

          <template #cell-usage="{ row }">
            <div class="text-[12px] tabular-nums">
              <div class="flex items-center gap-1.5">
                <span class="text-ink-3">{{ t('keys.today') }}:</span>
                <span
                  v-if="usageLoading"
                  data-test="usage-pending"
                  class="inline-block h-3 w-14 animate-pulse rounded bg-surface-3"
                />
                <span v-else-if="usageStats[row.id]" class="font-semibold text-ink">
                  ${{ usageStats[row.id].today_actual_cost.toFixed(4) }}
                </span>
                <span v-else :title="t('usage.statsUnavailable')">—</span>
              </div>
              <div class="mt-0.5 flex items-center gap-1.5">
                <span class="text-ink-3">{{ t('keys.total') }}:</span>
                <span
                  v-if="usageLoading"
                  class="inline-block h-3 w-14 animate-pulse rounded bg-surface-3"
                />
                <span v-else-if="usageStats[row.id]" class="font-medium text-ink-2">
                  ${{ usageStats[row.id].total_actual_cost.toFixed(4) }}
                </span>
                <span v-else :title="t('usage.statsUnavailable')">—</span>
              </div>
              <div v-if="row.quota > 0" class="mt-1.5">
                <div class="flex items-center gap-1.5">
                  <span class="text-ink-3">{{ t('keys.quota') }}:</span>
                  <span
                    :class="[
                      'font-semibold',
                      row.quota_used >= row.quota
                        ? 'text-red-700 dark:text-red-300'
                        : row.quota_used >= row.quota * 0.8
                          ? 'text-amber-700 dark:text-amber-300'
                          : 'text-ink'
                    ]"
                  >
                    ${{ row.quota_used?.toFixed(2) || '0.00' }} / ${{ row.quota?.toFixed(2) }}
                  </span>
                </div>
                <div class="mt-1 h-1.5 w-full overflow-hidden rounded-full bg-surface-3">
                  <div
                    :class="[
                      'h-full rounded-full transition-[width] duration-150',
                      row.quota_used >= row.quota
                        ? 'bg-red-500'
                        : row.quota_used >= row.quota * 0.8
                          ? 'bg-amber-500'
                          : 'bg-primary-500'
                    ]"
                    :style="{ width: Math.min((row.quota_used / row.quota) * 100, 100) + '%' }"
                  />
                </div>
              </div>
            </div>
          </template>

          <template #cell-rate_limit="{ row }">
            <KeyRateLimitCell
              :api-key="row"
              :format-reset="formatResetTime"
              @reset="confirmResetRateLimitFromTable(row)"
            />
          </template>

          <template #cell-expires_at="{ value }">
            <span
              v-if="value"
              :class="[
                'block truncate text-xs tabular-nums',
                new Date(value) < new Date() ? 'font-medium text-red-700 dark:text-red-300' : 'text-ink-2'
              ]"
              :title="formatDateTime(value)"
            >
              {{ formatDateTime(value).split(' ')[0] }}
            </span>
            <span v-else class="text-xs text-ink-3">{{ t('keys.noExpiration') }}</span>
          </template>

          <template #cell-status="{ value }">
            <StatusPill
              :tone="value === 'active' ? 'ok' : value === 'quota_exhausted' ? 'warn' : value === 'expired' ? 'bad' : 'neutral'"
            >
              {{ t('keys.status.' + value) }}
            </StatusPill>
          </template>

          <template #cell-last_used_at="{ value }">
            <span v-if="value" class="block truncate text-xs text-ink-2" :title="formatDateTime(value)">
              {{ formatRelativeTime(value) }}
            </span>
            <span v-else class="text-xs text-ink-3">—</span>
          </template>

          <template #cell-last_used_ip="{ value }">
            <span v-if="value" class="font-mono text-xs text-ink-2">{{ value }}</span>
            <span v-else class="text-xs text-ink-3">—</span>
          </template>

          <template #cell-created_at="{ value }">
            <span class="text-xs tabular-nums text-ink-2">{{ formatDateTime(value) }}</span>
          </template>

          <template #cell-actions="{ row }">
            <KeyActionsCell
              :active="row.status === 'active'"
              :hide-import="publicSettings?.hide_ccs_import_button"
              :can-reset-rate-limit="hasRateLimitUsage(row)"
              @use="openUseKeyModal(row)"
              @import="importToCcswitch(row)"
              @toggle="toggleKeyStatus(row)"
              @edit="editKey(row)"
              @reset-rate-limit="confirmResetRateLimitFromTable(row)"
              @delete="confirmDelete(row)"
            />
          </template>

          <template #empty>
            <EmptyState
              :title="t(hasKeyFilters ? 'keys.noMatchingKeys' : 'keys.noKeysYet')"
              :description="t(hasKeyFilters ? 'keys.adjustFilters' : 'keys.createFirstKey')"
              :action-text="t(hasKeyFilters ? 'keys.clearFilters' : 'keys.createKey')"
              @action="hasKeyFilters ? clearKeyFilters() : openCreateDefault()"
            />
          </template>
        </DataTable>
      </section>

      <!-- Pagination -->
      <Pagination
        v-if="pagination.total > 0"
        :page="pagination.page"
        :total="pagination.total"
        :page-size="pagination.page_size"
        @update:page="handlePageChange"
        @update:pageSize="handlePageSizeChange"
      />
    </div>

    <!-- Redesigned Create / Edit Drawer -->
    <KeyFormDrawer
      v-model:form-data="formData"
      :show="showCreateModal || showEditModal"
      :is-edit="showEditModal"
      :submitting="submitting"
      :selected-key="selectedKey"
      :create-provider="createProvider"
      :create-provider-options="createProviderOptions"
      :form-group-options="formGroupOptions"
      :status-options="statusOptions"
      :groups-count="groups.length"
      :custom-key-error="customKeyError"
      @close="closeModals"
      @submit="handleSubmit"
      @select-provider="selectCreateProvider"
      @set-expiration-days="setExpirationDays"
      @reset-quota="confirmResetQuota"
      @reset-rate-limit="confirmResetRateLimit"
    />

    <BulkEditKeysModal
      :show="showBulkEditModal"
      :selected-keys="selectedApiKeys"
      :groups="groups"
      @close="showBulkEditModal = false"
      @updated="handleBulkUpdated"
    />

    <ConfirmDialog
      :show="showDeleteDialog"
      :title="t('keys.deleteKey')"
      :message="t('keys.deleteConfirmMessage', { name: selectedKey?.name })"
      :confirm-text="t('common.delete')"
      :cancel-text="t('common.cancel')"
      :danger="true"
      @confirm="handleDelete"
      @cancel="showDeleteDialog = false"
    />

    <ConfirmDialog
      :show="showResetQuotaDialog"
      :title="t('keys.resetQuotaTitle')"
      :message="t('keys.resetQuotaConfirmMessage', { name: selectedKey?.name, used: selectedKey?.quota_used?.toFixed(4) })"
      :confirm-text="t('keys.reset')"
      :cancel-text="t('common.cancel')"
      :danger="true"
      @confirm="resetQuotaUsed"
      @cancel="showResetQuotaDialog = false"
    />

    <ConfirmDialog
      :show="showResetRateLimitDialog"
      :title="t('keys.resetRateLimitTitle')"
      :message="t('keys.resetRateLimitConfirmMessage', { name: selectedKey?.name })"
      :confirm-text="t('keys.reset')"
      :cancel-text="t('common.cancel')"
      :danger="true"
      @confirm="resetRateLimitUsage"
      @cancel="showResetRateLimitDialog = false"
    />

    <ConfirmDialog
      :show="pendingGroupChange !== null"
      :title="t('keys.confirmGroupChangeTitle')"
      :message="groupChangeImpactMessage"
      :confirm-text="t('keys.confirmGroupChange')"
      :cancel-text="t('common.cancel')"
      @confirm="confirmGroupChange"
      @cancel="pendingGroupChange = null"
    />

    <!-- Upgraded Quick Connect Modal (with live endpoint switcher) -->
    <UseKeyModal
      :show="showUseKeyModal"
      :api-key="selectedKey?.key || ''"
      :base-url="publicSettings?.api_base_url || ''"
      :custom-endpoints="publicSettings?.custom_endpoints || []"
      :platform="selectedKey?.group?.platform || null"
      :claude-code-only="selectedKey?.group?.claude_code_only || false"
      :allow-messages-dispatch="selectedKey?.group?.allow_messages_dispatch || false"
      :show-ccs-import="!publicSettings?.hide_ccs_import_button"
      @close="closeUseKeyModal"
      @import-ccs="selectedKey && importToCcswitch(selectedKey)"
    />

    <!-- CC Switch import options -->
    <BaseDialog
      :show="pendingCcsRow !== null"
      :title="t(selectingCodexTransport ? 'keys.ccsClientSelect.transportTitle' : 'keys.ccsClientSelect.title')"
      width="narrow"
      @close="closeCcsClientSelect"
    >
      <div class="space-y-4">
        <p v-if="!selectingCodexTransport" class="text-[13px] text-ink-2">
          {{ t('keys.ccsClientSelect.description') }}
        </p>
        <div class="grid grid-cols-2 gap-3">
          <button
            v-for="option in ccsClientOptions"
            :key="option.clientType"
            type="button"
            class="flex flex-col items-center gap-2 rounded-xl border border-edge-strong bg-surface p-4 transition-colors duration-150 hover:border-primary-500 hover:bg-primary-50/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 motion-reduce:transition-none"
            @click="handleCcsClientSelect(option.clientType)"
          >
            <Icon :name="option.icon" size="lg" class="text-ink-2" />
            <span class="text-[13px] font-semibold text-ink">{{
              t(`keys.ccsClientSelect.${option.label}`)
            }}</span>
            <span class="text-[11.5px] text-ink-2">{{
              t(`keys.ccsClientSelect.${option.label}Desc`)
            }}</span>
          </button>
        </div>
      </div>
      <template #footer>
        <div class="flex justify-end">
          <button type="button" class="btn btn-secondary" @click="closeCcsClientSelect">
            {{ t('common.cancel') }}
          </button>
        </div>
      </template>
    </BaseDialog>

    <!-- Group Selector Popover (Teleported to body to avoid overflow clipping) -->
    <Teleport to="body">
      <div
        v-if="groupSelectorKeyId !== null && groupSelectorCentered"
        class="fixed inset-0 z-[100000019] bg-slate-950/30 backdrop-blur-[1px]"
        aria-hidden="true"
        @click="closeGroupPicker"
      />
      <div
        v-if="groupSelectorKeyId !== null && dropdownPosition"
        ref="dropdownRef"
        class="fixed z-[100000020] w-[min(390px,calc(100vw-24px))] overflow-hidden rounded-card border border-edge bg-surface shadow-lg"
        style="pointer-events: auto !important;"
        :style="dropdownStyle"
      >
        <div class="border-b border-edge bg-surface-2 p-2.5">
          <div class="mb-2 flex items-center justify-between px-1" v-if="groupSelectorCentered && selectedKeyForGroup">
            <span class="truncate text-[12.5px] font-semibold text-ink">
              {{ t('keys.changeGroup') }} — {{ selectedKeyForGroup.name }}
            </span>
            <button
              type="button"
              class="rounded-md p-1 text-ink-3 hover:bg-surface-3 hover:text-ink"
              :aria-label="t('common.close')"
              @click="closeGroupPicker"
            >
              <Icon name="x" size="xs" />
            </button>
          </div>
          <div class="relative">
            <Icon name="search" size="xs" class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-ink-3" />
            <input
              v-model="groupSearchQuery"
              type="text"
              class="w-full rounded-lg border border-edge-strong bg-surface py-1.5 pl-8 pr-3 text-[12.5px] text-ink placeholder:text-ink-3 focus:border-primary-500 focus:outline-none focus:ring-2 focus:ring-primary-500/25"
              :placeholder="t('keys.searchGroup')"
              @click.stop
            />
          </div>
        </div>
        <div class="max-h-80 overflow-y-auto p-1.5">
          <button
            v-for="option in filteredGroupOptions"
            :key="option.value ?? 'null'"
            type="button"
            :class="[
              'flex w-full items-center justify-between rounded-lg border-b border-edge/60 px-3 py-2 text-left text-[12.5px] transition-colors last:border-0',
              selectedKeyForGroup?.group_id === option.value ||
              (!selectedKeyForGroup?.group_id && option.value === null)
                ? 'bg-primary-50'
                : 'hover:bg-surface-2'
            ]"
            :title="option.description || undefined"
            @click="requestGroupChange(selectedKeyForGroup!, option.value)"
          >
            <GroupOptionItem
              :name="option.label"
              :platform="option.platform"
              :subscription-type="option.subscriptionType"
              :rate-multiplier="option.rate"
              :user-rate-multiplier="option.userRate"
              :peak-rate-enabled="option.peakRateEnabled"
              :peak-start="option.peakStart"
              :peak-end="option.peakEnd"
              :peak-rate-multiplier="option.peakRateMultiplier"
              :description="option.description"
              :selected="
                selectedKeyForGroup?.group_id === option.value ||
                (!selectedKeyForGroup?.group_id && option.value === null)
              "
            />
          </button>
          <div v-if="filteredGroupOptions.length === 0" class="py-5 text-center text-[12.5px] text-ink-3">
            {{ t('keys.noGroupFound') }}
          </div>
        </div>
      </div>
    </Teleport>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, reactive, computed, watch, onMounted, onUnmounted, type ComponentPublicInstance } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { useOnboardingStore } from '@/stores/onboarding'
import { useClipboard } from '@/composables/useClipboard'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import { keysAPI, authAPI, usageAPI, userGroupsAPI } from '@/api'
import AppLayout from '@/components/layout/AppLayout.vue'
import StatusPill from '@/components/common/StatusPill.vue'
import BulkEditKeysModal from '@/components/keys/BulkEditKeysModal.vue'
import KeyRateLimitCell from '@/components/keys/KeyRateLimitCell.vue'
import KeySecretCell from '@/components/keys/KeySecretCell.vue'
import KeyActionsCell from '@/components/keys/KeyActionsCell.vue'
import KeysGroupedBands from '@/components/keys/KeysGroupedBands.vue'
import KeyFormDrawer, { type KeyFormData, type KeyFormGroupOption } from '@/components/keys/KeyFormDrawer.vue'
import DataTable from '@/components/common/DataTable.vue'
import Pagination from '@/components/common/Pagination.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import Select from '@/components/common/Select.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import Icon from '@/components/icons/Icon.vue'
import UseKeyModal from '@/components/keys/UseKeyModal.vue'
import EndpointPopover from '@/components/keys/EndpointPopover.vue'
import GroupBadge from '@/components/common/GroupBadge.vue'
import GroupOptionItem from '@/components/common/GroupOptionItem.vue'
import type { ApiKey, Group, PublicSettings, UpdateApiKeyRequest } from '@/types'
import type { Column } from '@/components/common/types'
import type { BatchApiKeyUsageStats } from '@/api/usage'
import { formatDateTime, formatRelativeTime } from '@/utils/format'
import { maskApiKey } from '@/utils/maskApiKey'
import { KEY_GROUP_PROVIDERS, getKeyGroupProvider, type KeyGroupProvider } from '@/utils/keyGroupProviders'
import {
  CC_SWITCH_USAGE_SCRIPT,
  buildCcSwitchImportDeeplink,
  type CcSwitchClientType
} from '@/utils/ccswitchImport'

const { t } = useI18n()
const appStore = useAppStore()
const onboardingStore = useOnboardingStore()
const { copyToClipboard: clipboardCopy } = useClipboard()

const formatDateTimeLocal = (isoDate: string): string => {
  const date = new Date(isoDate)
  const pad = (n: number) => n.toString().padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

// View mode & grouping preferences (default: grouped hairline list)
const VIEW_MODE_STORAGE_KEY = 'api-key-view-mode'
const GROUP_BY_STORAGE_KEY = 'api-key-group-by'

const viewMode = ref<'list' | 'cards'>('list')
const groupByGroup = ref<boolean>(true)
const onlyQuotaWarnings = ref<boolean>(false)

function loadViewPreferences() {
  try {
    const savedView = localStorage.getItem(VIEW_MODE_STORAGE_KEY)
    if (savedView === 'list' || savedView === 'cards') {
      viewMode.value = savedView
    }
    const savedGroup = localStorage.getItem(GROUP_BY_STORAGE_KEY)
    if (savedGroup === '0' || savedGroup === '1') {
      groupByGroup.value = savedGroup === '1'
    }
  } catch {
    // Ignore storage read errors
  }
}

function setViewMode(mode: 'list' | 'cards') {
  viewMode.value = mode
  showColumnDropdown.value = false
  try {
    localStorage.setItem(VIEW_MODE_STORAGE_KEY, mode)
  } catch {
    // Ignore storage write errors
  }
}

function toggleGroupBy() {
  groupByGroup.value = !groupByGroup.value
  try {
    localStorage.setItem(GROUP_BY_STORAGE_KEY, groupByGroup.value ? '1' : '0')
  } catch {
    // Ignore storage write errors
  }
}

// Flat table column configuration & persistence
const allColumns = computed<Column[]>(() => [
  { key: 'name', label: t('common.name'), sortable: true, width: '210px', mobilePrimary: true },
  { key: 'id', label: t('keys.id'), sortable: true, width: '80px' },
  { key: 'key', label: t('keys.apiKey'), sortable: false, width: '210px' },
  { key: 'group', label: t('keys.group'), sortable: true, width: '190px' },
  { key: 'current_concurrency', label: t('keys.currentConcurrency'), sortable: true, width: '92px' },
  { key: 'usage', label: t('keys.usage'), sortable: false, width: '176px' },
  { key: 'rate_limit', label: t('keys.rateLimitColumn'), sortable: false, width: '176px' },
  { key: 'expires_at', label: t('keys.expiresAt'), sortable: true, width: '116px' },
  { key: 'status', label: t('common.status'), sortable: true, width: '104px' },
  { key: 'last_used_at', label: t('keys.lastUsedAt'), sortable: true, width: '116px' },
  { key: 'last_used_ip', label: t('keys.lastUsedIP'), sortable: false, width: '128px' },
  { key: 'created_at', label: t('keys.created'), sortable: true, width: '124px' },
  { key: 'actions', label: t('common.actions'), sortable: false, width: '164px' }
])

const ALWAYS_VISIBLE_COLUMNS = new Set(['name', 'actions'])
const DEFAULT_HIDDEN_COLUMNS = ['id', 'key', 'last_used_ip', 'created_at']
const HIDDEN_COLUMNS_KEY = 'api-key-hidden-columns'
const COLUMN_SETTINGS_VERSION_KEY = 'api-key-column-settings-version'
const COLUMN_SETTINGS_VERSION = 3
const VERSION_NEW_HIDDEN_COLUMNS: Record<number, string[]> = {
  2: ['last_used_ip'],
  3: ['id']
}

const GROUPED_OPTIONAL_COLUMNS = new Set(['id', 'last_used_ip', 'created_at'])

const toggleableColumns = computed(() =>
  allColumns.value.filter((col) => !ALWAYS_VISIBLE_COLUMNS.has(col.key))
)

const activeToggleableColumns = computed(() =>
  groupByGroup.value
    ? toggleableColumns.value.filter((col) => GROUPED_OPTIONAL_COLUMNS.has(col.key))
    : toggleableColumns.value
)

const hiddenColumns = reactive<Set<string>>(new Set())

const saveColumnsToStorage = () => {
  try {
    localStorage.setItem(HIDDEN_COLUMNS_KEY, JSON.stringify([...hiddenColumns]))
    localStorage.setItem(COLUMN_SETTINGS_VERSION_KEY, String(COLUMN_SETTINGS_VERSION))
  } catch (error) {
    console.error('Failed to save API key table columns:', error)
  }
}

const loadSavedColumns = () => {
  hiddenColumns.clear()
  try {
    const saved = localStorage.getItem(HIDDEN_COLUMNS_KEY)
    if (saved) {
      const parsed = JSON.parse(saved) as string[]
      const validColumnKeys = new Set(allColumns.value.map((col) => col.key))
      parsed
        .filter(
          (key) =>
            typeof key === 'string' &&
            validColumnKeys.has(key) &&
            !ALWAYS_VISIBLE_COLUMNS.has(key)
        )
        .forEach((key) => hiddenColumns.add(key))
      const storedVersion = Number(localStorage.getItem(COLUMN_SETTINGS_VERSION_KEY) ?? '1')
      if (storedVersion < COLUMN_SETTINGS_VERSION) {
        for (let v = storedVersion + 1; v <= COLUMN_SETTINGS_VERSION; v++) {
          for (const key of VERSION_NEW_HIDDEN_COLUMNS[v] ?? []) {
            if (validColumnKeys.has(key) && !ALWAYS_VISIBLE_COLUMNS.has(key)) {
              hiddenColumns.add(key)
            }
          }
        }
        saveColumnsToStorage()
      } else {
        localStorage.setItem(COLUMN_SETTINGS_VERSION_KEY, String(COLUMN_SETTINGS_VERSION))
      }
    } else {
      DEFAULT_HIDDEN_COLUMNS.forEach((key) => hiddenColumns.add(key))
      localStorage.setItem(COLUMN_SETTINGS_VERSION_KEY, String(COLUMN_SETTINGS_VERSION))
    }
  } catch (error) {
    console.error('Failed to load API key table columns:', error)
    DEFAULT_HIDDEN_COLUMNS.forEach((key) => hiddenColumns.add(key))
  }
}

const toggleColumn = (key: string) => {
  if (ALWAYS_VISIBLE_COLUMNS.has(key)) return
  if (hiddenColumns.has(key)) {
    hiddenColumns.delete(key)
  } else {
    hiddenColumns.add(key)
  }
  saveColumnsToStorage()
}

const isColumnVisible = (key: string) => !hiddenColumns.has(key)

const columns = computed<Column[]>(() =>
  allColumns.value.filter((col) => ALWAYS_VISIBLE_COLUMNS.has(col.key) || !hiddenColumns.has(col.key))
)

// Core data & selection
const apiKeys = ref<ApiKey[]>([])
const selectedIds = ref<number[]>([])
const showBulkEditModal = ref(false)
const selectedApiKeys = computed(() => apiKeys.value.filter((key) => selectedIds.value.includes(key.id)))

const handleSelectionChange = (ids: Array<string | number>) => {
  const visibleIds = new Set(apiKeys.value.map((key) => key.id))
  selectedIds.value = [...new Set(ids.map(Number))].filter((id) => visibleIds.has(id))
}

const handleBulkUpdated = (succeededIds: number[]) => {
  const succeeded = new Set(succeededIds)
  selectedIds.value = selectedIds.value.filter((id) => !succeeded.has(id))
  loadApiKeys()
}

const groups = ref<Group[]>([])
const loading = ref(false)
const submitting = ref(false)
const now = ref(new Date())
let resetTimer: ReturnType<typeof setInterval> | null = null
const usageStats = ref<Record<string, BatchApiKeyUsageStats>>({})
const usageLoading = ref(false)
const userGroupRates = ref<Record<number, number>>({})

const pagination = ref({
  page: 1,
  page_size: getPersistedPageSize(),
  total: 0,
  pages: 0
})
const sortState = ref({
  sort_by: 'created_at',
  sort_order: 'desc' as 'asc' | 'desc'
})

// Filters & operational summary readouts
const filterSearch = ref('')
const filterStatus = ref('')
const filterGroupId = ref<string | number>('')

const isQuotaWarningKey = (key: ApiKey): boolean =>
  key.status === 'quota_exhausted' || (key.quota > 0 && (key.quota_used ?? 0) >= key.quota * 0.8)

const quotaWarningCount = computed(() => apiKeys.value.filter(isQuotaWarningKey).length)

const displayedKeys = computed(() =>
  onlyQuotaWarnings.value ? apiKeys.value.filter(isQuotaWarningKey) : apiKeys.value
)

const pageConcurrency = computed(() =>
  apiKeys.value.reduce((sum, key) => sum + (key.current_concurrency ?? 0), 0)
)

const hasAnyUsageLoaded = computed(() =>
  apiKeys.value.some((key) => Boolean(usageStats.value[key.id]))
)

const pageTodayCost = computed(() =>
  apiKeys.value.reduce((sum, key) => sum + (usageStats.value[key.id]?.today_actual_cost ?? 0), 0)
)

const pageTotalCost = computed(() =>
  apiKeys.value.reduce((sum, key) => sum + (usageStats.value[key.id]?.total_actual_cost ?? 0), 0)
)

const hasKeyFilters = computed(() =>
  Boolean(filterSearch.value.trim() || filterStatus.value || filterGroupId.value !== '' || onlyQuotaWarnings.value)
)

const clearKeyFilters = () => {
  filterSearch.value = ''
  filterStatus.value = ''
  filterGroupId.value = ''
  onlyQuotaWarnings.value = false
  onFilterChange()
}

const statusTabs = computed(() => [
  { value: '', label: t('keys.allTab') },
  { value: 'active', label: t('keys.status.active') },
  { value: 'inactive', label: t('keys.status.inactive') },
  { value: 'quota_exhausted', label: t('keys.status.quota_exhausted') },
  { value: 'expired', label: t('keys.status.expired') }
])

const selectStatusTab = (value: string) => {
  onlyQuotaWarnings.value = false
  if (filterStatus.value === value) return
  filterStatus.value = value
  onFilterChange()
}

const groupFilterOptions = computed(() => [
  { value: '', label: t('keys.allGroups') },
  { value: 0, label: t('keys.noGroup') },
  ...groups.value.map((g) => ({ value: g.id, label: g.name }))
])

const onFilterChange = () => {
  selectedIds.value = []
  pagination.value.page = 1
  loadApiKeys()
}

const onGroupFilterChange = (value: string | number | boolean | null) => {
  filterGroupId.value = value as string | number
  onFilterChange()
}

// Modals, drawers & popovers state
const showCreateModal = ref(false)
const showEditModal = ref(false)
const showDeleteDialog = ref(false)
const showResetQuotaDialog = ref(false)
const showResetRateLimitDialog = ref(false)
const showUseKeyModal = ref(false)
const showColumnDropdown = ref(false)
const pendingCcsRow = ref<ApiKey | null>(null)
const pendingCreateGroupId = ref<number | null>(null)
const selectingCodexTransport = computed(() => pendingCcsRow.value?.group?.platform === 'openai')
const ccsClientOptions = computed(() => {
  if (selectingCodexTransport.value) {
    return [
      { clientType: 'codex-http', icon: 'terminal', label: 'codexHttp' },
      { clientType: 'codex-websocket', icon: 'terminal', label: 'codexWebSocket' }
    ] as const
  }
  if (pendingCcsRow.value?.group?.platform === 'composite') {
    // Composite Responses WebSocket only reaches OpenAI/Grok targets, so Codex
    // is imported over HTTP (same as the composite Codex config in UseKeyModal).
    return [
      { clientType: 'claude', icon: 'terminal', label: 'claudeCode' },
      { clientType: 'codex-http', icon: 'terminal', label: 'codexHttp' },
      { clientType: 'gemini', icon: 'sparkles', label: 'geminiCli' }
    ] as const
  }
  return [
    { clientType: 'claude', icon: 'terminal', label: 'claudeCode' },
    { clientType: 'gemini', icon: 'sparkles', label: 'geminiCli' }
  ] as const
})
const selectedKey = ref<ApiKey | null>(null)
const copiedKeyId = ref<number | null>(null)
const groupSelectorKeyId = ref<number | null>(null)
const groupSelectorCentered = ref(false)
const pendingGroupChange = ref<{ key: ApiKey; groupId: number | null } | null>(null)
const publicSettings = ref<PublicSettings | null>(null)
const dropdownRef = ref<HTMLElement | null>(null)
const columnDropdownRef = ref<HTMLElement | null>(null)
const dropdownPosition = ref<{ top?: number; bottom?: number; left?: number } | null>(null)
const groupButtonRefs = ref<Map<number, HTMLElement>>(new Map())
let abortController: AbortController | null = null

const dropdownStyle = computed(() => {
  if (groupSelectorCentered.value) {
    return {
      top: '50%',
      left: '50%',
      transform: 'translate(-50%, -50%)'
    }
  }
  if (!dropdownPosition.value) return {}
  return {
    top: dropdownPosition.value.top !== undefined ? `${dropdownPosition.value.top}px` : undefined,
    bottom: dropdownPosition.value.bottom !== undefined ? `${dropdownPosition.value.bottom}px` : undefined,
    left: dropdownPosition.value.left !== undefined ? `${dropdownPosition.value.left}px` : undefined
  }
})

const selectedKeyForGroup = computed(() => {
  if (groupSelectorKeyId.value === null) return null
  return apiKeys.value.find((k) => k.id === groupSelectorKeyId.value) || null
})

const groupChangeImpactMessage = computed(() => {
  if (!pendingGroupChange.value) return ''
  const currentGroup = groups.value.find((group) => group.id === pendingGroupChange.value?.key.group_id)
  const nextGroup = groups.value.find((group) => group.id === pendingGroupChange.value?.groupId)
  return t('keys.confirmGroupChangeMessage', {
    name: pendingGroupChange.value.key.name,
    from: currentGroup?.name || t('keys.noGroup'),
    to: nextGroup?.name || t('keys.noGroup')
  })
})

const setGroupButtonRef = (keyId: number, el: Element | ComponentPublicInstance | null) => {
  if (el instanceof HTMLElement) {
    groupButtonRefs.value.set(keyId, el)
  } else {
    groupButtonRefs.value.delete(keyId)
  }
}

const formData = ref<KeyFormData>({
  name: '',
  group_id: null,
  status: 'active',
  use_custom_key: false,
  custom_key: '',
  enable_ip_restriction: false,
  ip_whitelist: '',
  ip_blacklist: '',
  enable_quota: false,
  quota: null,
  enable_rate_limit: false,
  rate_limit_5h: null,
  rate_limit_1d: null,
  rate_limit_7d: null,
  enable_expiration: false,
  expiration_preset: '30',
  expiration_date: ''
})

const customKeyError = computed(() => {
  if (!formData.value.use_custom_key || !formData.value.custom_key) return ''
  const key = formData.value.custom_key
  if (key.length < 16) return t('keys.customKeyTooShort')
  if (!/^[a-zA-Z0-9_-]+$/.test(key)) return t('keys.customKeyInvalidChars')
  return ''
})

const statusOptions = computed(() => [
  { value: 'active', label: t('common.active') },
  { value: 'inactive', label: t('common.inactive') }
])

const shouldSubmitEditStatus = (key: ApiKey, status: 'active' | 'inactive') => {
  if (key.status === 'quota_exhausted' || key.status === 'expired') {
    return status === 'active'
  }
  return true
}

const groupOptions = computed<KeyFormGroupOption[]>(() =>
  groups.value.map((group) => ({
    value: group.id,
    label: group.name,
    description: group.description,
    rate: group.rate_multiplier,
    userRate: userGroupRates.value[group.id] ?? null,
    peakRateEnabled: group.peak_rate_enabled,
    peakStart: group.peak_start,
    peakEnd: group.peak_end,
    peakRateMultiplier: group.peak_rate_multiplier,
    subscriptionType: group.subscription_type,
    platform: group.platform
  }))
)

const createProvider = ref<KeyGroupProvider>('anthropic')
const createProviderOptions = computed(() =>
  KEY_GROUP_PROVIDERS.map((value) => ({
    value,
    label: t(`keys.providers.${value}`),
    count: groups.value.filter((group) => getKeyGroupProvider(group.platform) === value).length
  }))
)

const formGroupOptions = computed(() =>
  showEditModal.value
    ? groupOptions.value
    : groupOptions.value.filter((group) => getKeyGroupProvider(group.platform) === createProvider.value)
)

const selectCreateProvider = (provider: KeyGroupProvider) => {
  if (createProvider.value === provider) return
  createProvider.value = provider
  formData.value.group_id = null
}

function openCreateDefault() {
  pendingCreateGroupId.value = null
  showCreateModal.value = true
}

function openCreateInGroup(groupId: number) {
  pendingCreateGroupId.value = groupId
  showCreateModal.value = true
}

watch([showCreateModal, createProviderOptions], ([isOpen, providers], [wasOpen]) => {
  if (!isOpen) return
  if (pendingCreateGroupId.value !== null) {
    const targetGroup = groups.value.find((g) => g.id === pendingCreateGroupId.value)
    if (targetGroup) {
      createProvider.value = getKeyGroupProvider(targetGroup.platform)
      formData.value.group_id = targetGroup.id
      pendingCreateGroupId.value = null
      return
    }
  }
  if (!wasOpen || !providers.some((provider) => provider.value === createProvider.value && provider.count > 0)) {
    selectCreateProvider(providers.find((provider) => provider.count > 0)?.value ?? 'anthropic')
  }
  if (!formGroupOptions.value.some((group) => group.value === formData.value.group_id)) {
    formData.value.group_id = null
  }
})

const groupSearchQuery = ref('')
const filteredGroupOptions = computed(() => {
  const query = groupSearchQuery.value.trim().toLowerCase()
  if (!query) return groupOptions.value
  return groupOptions.value.filter(
    (opt) =>
      opt.label.toLowerCase().includes(query) ||
      (opt.description && opt.description.toLowerCase().includes(query))
  )
})

const hasRateLimitUsage = (key: ApiKey): boolean =>
  (key.rate_limit_5h > 0 && (key.usage_5h ?? 0) > 0) ||
  (key.rate_limit_1d > 0 && (key.usage_1d ?? 0) > 0) ||
  (key.rate_limit_7d > 0 && (key.usage_7d ?? 0) > 0)

const copyToClipboard = async (text: string, keyId: number) => {
  const success = await clipboardCopy(text, t('keys.copied'))
  if (success) {
    copiedKeyId.value = keyId
    setTimeout(() => {
      copiedKeyId.value = null
    }, 800)
  }
}

const isAbortError = (error: unknown) => {
  if (!error || typeof error !== 'object') return false
  const { name, code } = error as { name?: string; code?: string }
  return name === 'AbortError' || code === 'ERR_CANCELED'
}

const loadApiKeys = async () => {
  abortController?.abort()
  const controller = new AbortController()
  abortController = controller
  const { signal } = controller
  loading.value = true
  usageStats.value = {}
  usageLoading.value = false
  try {
    const filters: {
      search?: string
      status?: string
      group_id?: number | string
      sort_by?: string
      sort_order?: 'asc' | 'desc'
    } = {}
    if (filterSearch.value) filters.search = filterSearch.value
    if (filterStatus.value) filters.status = filterStatus.value
    if (filterGroupId.value !== '') filters.group_id = filterGroupId.value
    filters.sort_by = sortState.value.sort_by
    filters.sort_order = sortState.value.sort_order

    const response = await keysAPI.list(pagination.value.page, pagination.value.page_size, filters, {
      signal
    })
    if (signal.aborted) return
    apiKeys.value = response.items
    handleSelectionChange(selectedIds.value)
    pagination.value.total = response.total
    pagination.value.pages = response.pages
    if (onlyQuotaWarnings.value && !response.items.some(isQuotaWarningKey)) {
      onlyQuotaWarnings.value = false
    }

    usageLoading.value = response.items.length > 0
    if (response.items.length > 0) {
      void loadUsageStats(
        response.items.map((k) => k.id),
        signal
      )
    }
  } catch (error) {
    if (isAbortError(error)) return
    appStore.showError(t('keys.failedToLoad'))
  } finally {
    if (abortController === controller) {
      loading.value = false
    }
  }
}

const loadUsageStats = async (keyIds: number[], signal: AbortSignal) => {
  try {
    const usageResponse = await usageAPI.getDashboardApiKeysUsage(keyIds, { signal })
    if (signal.aborted) return
    usageStats.value = usageResponse.stats
  } catch (e) {
    if (!isAbortError(e)) {
      console.error('Failed to load usage stats:', e)
    }
  } finally {
    if (!signal.aborted) {
      usageLoading.value = false
    }
  }
}

const loadGroups = async () => {
  try {
    groups.value = await userGroupsAPI.getAvailable()
  } catch (error) {
    console.error('Failed to load groups:', error)
  }
}

const loadUserGroupRates = async () => {
  try {
    userGroupRates.value = await userGroupsAPI.getUserGroupRates()
  } catch (error) {
    console.error('Failed to load user group rates:', error)
  }
}

const loadPublicSettings = async () => {
  try {
    publicSettings.value = await authAPI.getPublicSettings()
  } catch (error) {
    console.error('Failed to load public settings:', error)
  }
}

const openUseKeyModal = (key: ApiKey) => {
  selectedKey.value = key
  showUseKeyModal.value = true
}

const closeUseKeyModal = () => {
  showUseKeyModal.value = false
  selectedKey.value = null
}

const handlePageChange = (page: number) => {
  selectedIds.value = []
  pagination.value.page = page
  loadApiKeys()
}

const handlePageSizeChange = (pageSize: number) => {
  selectedIds.value = []
  pagination.value.page_size = pageSize
  pagination.value.page = 1
  loadApiKeys()
}

const handleSort = (key: string, order: 'asc' | 'desc') => {
  selectedIds.value = []
  sortState.value.sort_by = key
  sortState.value.sort_order = order
  pagination.value.page = 1
  loadApiKeys()
}

const editKey = (key: ApiKey) => {
  selectedKey.value = key
  const hasIPRestriction = (key.ip_whitelist?.length > 0) || (key.ip_blacklist?.length > 0)
  const hasExpiration = !!key.expires_at
  formData.value = {
    name: key.name,
    group_id: key.group_id,
    status: key.status === 'quota_exhausted' || key.status === 'expired' ? 'inactive' : key.status,
    use_custom_key: false,
    custom_key: '',
    enable_ip_restriction: hasIPRestriction,
    ip_whitelist: (key.ip_whitelist || []).join('\n'),
    ip_blacklist: (key.ip_blacklist || []).join('\n'),
    enable_quota: key.quota > 0,
    quota: key.quota > 0 ? key.quota : null,
    enable_rate_limit: key.rate_limit_5h > 0 || key.rate_limit_1d > 0 || key.rate_limit_7d > 0,
    rate_limit_5h: key.rate_limit_5h || null,
    rate_limit_1d: key.rate_limit_1d || null,
    rate_limit_7d: key.rate_limit_7d || null,
    enable_expiration: hasExpiration,
    expiration_preset: 'custom',
    expiration_date: key.expires_at ? formatDateTimeLocal(key.expires_at) : ''
  }
  showEditModal.value = true
}

const toggleKeyStatus = async (key: ApiKey) => {
  const newStatus = key.status === 'active' ? 'inactive' : 'active'
  try {
    await keysAPI.toggleStatus(key.id, newStatus)
    appStore.showSuccess(
      newStatus === 'active' ? t('keys.keyEnabledSuccess') : t('keys.keyDisabledSuccess')
    )
    loadApiKeys()
  } catch {
    appStore.showError(t('keys.failedToUpdateStatus'))
  }
}

const closeGroupPicker = () => {
  groupSelectorKeyId.value = null
  dropdownPosition.value = null
  groupSelectorCentered.value = false
}

const openGroupSelectorAtAnchor = (key: ApiKey, anchor: HTMLElement | null) => {
  if (groupSelectorKeyId.value === key.id) {
    closeGroupPicker()
    return
  }
  if (anchor) {
    groupSelectorCentered.value = false
    const rect = anchor.getBoundingClientRect()
    const dropdownEstHeight = 400
    const dropdownEstWidth = Math.min(390, window.innerWidth - 24)
    const spaceBelow = window.innerHeight - rect.bottom
    const spaceAbove = rect.top
    const left = Math.max(12, Math.min(rect.left, window.innerWidth - dropdownEstWidth - 12))
    if (spaceBelow < dropdownEstHeight && spaceAbove > spaceBelow) {
      dropdownPosition.value = { bottom: window.innerHeight - rect.top + 4, left }
    } else {
      dropdownPosition.value = { top: rect.bottom + 4, left }
    }
  } else {
    groupSelectorCentered.value = true
    dropdownPosition.value = { top: 0, left: 0 }
  }
  groupSelectorKeyId.value = key.id
  groupSearchQuery.value = ''
}

const openGroupSelector = (key: ApiKey) => {
  const buttonEl = groupButtonRefs.value.get(key.id) ?? null
  openGroupSelectorAtAnchor(key, buttonEl)
}

const requestGroupChange = (key: ApiKey, newGroupId: number | null) => {
  closeGroupPicker()
  if (key.group_id === newGroupId) return
  pendingGroupChange.value = { key, groupId: newGroupId }
}

const confirmGroupChange = async () => {
  const change = pendingGroupChange.value
  pendingGroupChange.value = null
  if (!change) return
  try {
    await keysAPI.update(change.key.id, { group_id: change.groupId })
    appStore.showSuccess(t('keys.groupChangedSuccess'))
    await loadApiKeys()
  } catch {
    appStore.showError(t('keys.failedToChangeGroup'))
  }
}

const closeGroupSelector = (event: MouseEvent) => {
  const target = event.target as HTMLElement
  if (!groupSelectorCentered.value && !target.closest('.group\\/dropdown') && !dropdownRef.value?.contains(target)) {
    closeGroupPicker()
  }
  if (columnDropdownRef.value && !columnDropdownRef.value.contains(target)) {
    showColumnDropdown.value = false
  }
}

const handleGlobalKeydown = (event: KeyboardEvent) => {
  if (event.key === 'Escape') {
    if (groupSelectorKeyId.value !== null) closeGroupPicker()
    if (showColumnDropdown.value) showColumnDropdown.value = false
  }
}

const confirmDelete = (key: ApiKey) => {
  selectedKey.value = key
  showDeleteDialog.value = true
}

const handleSubmit = async () => {
  if (formData.value.group_id === null) {
    appStore.showError(t('keys.groupRequired'))
    return
  }

  if (!showEditModal.value && formData.value.use_custom_key) {
    if (!formData.value.custom_key) {
      appStore.showError(t('keys.customKeyRequired'))
      return
    }
    if (customKeyError.value) {
      appStore.showError(customKeyError.value)
      return
    }
  }

  const parseIPList = (text: string): string[] =>
    text
      .split('\n')
      .map((ip) => ip.trim())
      .filter((ip) => ip.length > 0)
  const ipWhitelist = formData.value.enable_ip_restriction ? parseIPList(formData.value.ip_whitelist) : []
  const ipBlacklist = formData.value.enable_ip_restriction ? parseIPList(formData.value.ip_blacklist) : []

  const quota = formData.value.quota && formData.value.quota > 0 ? formData.value.quota : 0

  let expiresInDays: number | undefined
  let expiresAt: string | null | undefined
  if (formData.value.enable_expiration && formData.value.expiration_date) {
    if (!showEditModal.value) {
      const expDate = new Date(formData.value.expiration_date)
      const diffDays = Math.ceil((expDate.getTime() - Date.now()) / (1000 * 60 * 60 * 24))
      expiresInDays = diffDays > 0 ? diffDays : 1
    } else {
      expiresAt = new Date(formData.value.expiration_date).toISOString()
    }
  } else if (showEditModal.value) {
    expiresAt = ''
  }

  const rateLimitData = formData.value.enable_rate_limit
    ? {
        rate_limit_5h: formData.value.rate_limit_5h && formData.value.rate_limit_5h > 0 ? formData.value.rate_limit_5h : 0,
        rate_limit_1d: formData.value.rate_limit_1d && formData.value.rate_limit_1d > 0 ? formData.value.rate_limit_1d : 0,
        rate_limit_7d: formData.value.rate_limit_7d && formData.value.rate_limit_7d > 0 ? formData.value.rate_limit_7d : 0
      }
    : { rate_limit_5h: 0, rate_limit_1d: 0, rate_limit_7d: 0 }

  submitting.value = true
  try {
    if (showEditModal.value && selectedKey.value) {
      const updates: UpdateApiKeyRequest = {
        name: formData.value.name,
        group_id: formData.value.group_id,
        ip_whitelist: ipWhitelist,
        ip_blacklist: ipBlacklist,
        quota,
        expires_at: expiresAt,
        rate_limit_5h: rateLimitData.rate_limit_5h,
        rate_limit_1d: rateLimitData.rate_limit_1d,
        rate_limit_7d: rateLimitData.rate_limit_7d
      }
      if (shouldSubmitEditStatus(selectedKey.value, formData.value.status)) {
        updates.status = formData.value.status
      }
      await keysAPI.update(selectedKey.value.id, updates)
      appStore.showSuccess(t('keys.keyUpdatedSuccess'))
    } else {
      const customKey = formData.value.use_custom_key ? formData.value.custom_key : undefined
      await keysAPI.create(
        formData.value.name,
        formData.value.group_id,
        customKey,
        ipWhitelist,
        ipBlacklist,
        quota,
        expiresInDays,
        rateLimitData
      )
      appStore.showSuccess(t('keys.keyCreatedSuccess'))
      if (onboardingStore.isCurrentStep('[data-tour="key-form-submit"]')) {
        onboardingStore.nextStep(500)
      }
    }
    closeModals()
    loadApiKeys()
  } catch (error: unknown) {
    const detail = (error as { response?: { data?: { detail?: string } } })?.response?.data?.detail
    appStore.showError(detail || t('keys.failedToSave'))
  } finally {
    submitting.value = false
  }
}

const handleDelete = async () => {
  if (!selectedKey.value) return
  try {
    await keysAPI.delete(selectedKey.value.id)
    appStore.showSuccess(t('keys.keyDeletedSuccess'))
    showDeleteDialog.value = false
    loadApiKeys()
  } catch (error: unknown) {
    const message = (error as { message?: string })?.message
    appStore.showError(message || t('keys.failedToDelete'))
  }
}

const closeModals = () => {
  showCreateModal.value = false
  showEditModal.value = false
  pendingCreateGroupId.value = null
  selectedKey.value = null
  formData.value = {
    name: '',
    group_id: null,
    status: 'active',
    use_custom_key: false,
    custom_key: '',
    enable_ip_restriction: false,
    ip_whitelist: '',
    ip_blacklist: '',
    enable_quota: false,
    quota: null,
    enable_rate_limit: false,
    rate_limit_5h: null,
    rate_limit_1d: null,
    rate_limit_7d: null,
    enable_expiration: false,
    expiration_preset: '30',
    expiration_date: ''
  }
}

const confirmResetQuota = () => {
  showResetQuotaDialog.value = true
}

const setExpirationDays = (days: number) => {
  formData.value.expiration_preset = days.toString() as '7' | '30' | '90'
  const expDate = new Date()
  expDate.setDate(expDate.getDate() + days)
  formData.value.expiration_date = formatDateTimeLocal(expDate.toISOString())
}

const resetQuotaUsed = async () => {
  const key = selectedKey.value
  if (!key) return
  showResetQuotaDialog.value = false
  try {
    const updatedKey = await keysAPI.update(key.id, { reset_quota: true })
    appStore.showSuccess(t('keys.quotaResetSuccess'))
    key.quota_used = updatedKey.quota_used
    if (key.status !== updatedKey.status) {
      key.status = updatedKey.status
      if (selectedKey.value?.id === key.id) {
        formData.value.status = updatedKey.status === 'active' ? 'active' : 'inactive'
      }
    }
  } catch (error: unknown) {
    const detail = (error as { response?: { data?: { detail?: string } } })?.response?.data?.detail
    appStore.showError(detail || t('keys.failedToResetQuota'))
  }
}

const confirmResetRateLimit = () => {
  showResetRateLimitDialog.value = true
}

const confirmResetRateLimitFromTable = (row: ApiKey) => {
  selectedKey.value = row
  showResetRateLimitDialog.value = true
}

const resetRateLimitUsage = async () => {
  if (!selectedKey.value) return
  showResetRateLimitDialog.value = false
  try {
    await keysAPI.update(selectedKey.value.id, { reset_rate_limit_usage: true })
    appStore.showSuccess(t('keys.rateLimitResetSuccess'))
    await loadApiKeys()
    const refreshedKey = apiKeys.value.find((k) => k.id === selectedKey.value!.id)
    if (refreshedKey) {
      selectedKey.value = refreshedKey
    }
  } catch (error: unknown) {
    const detail = (error as { response?: { data?: { detail?: string } } })?.response?.data?.detail
    appStore.showError(detail || t('keys.failedToResetRateLimit'))
  }
}

const importToCcswitch = (row: ApiKey) => {
  const platform = row.group?.platform || 'anthropic'

  if (platform === 'antigravity' || platform === 'openai' || platform === 'composite') {
    pendingCcsRow.value = row
    return
  }

  executeCcsImport(row, platform === 'gemini' ? 'gemini' : 'claude')
}

const executeCcsImport = (row: ApiKey, clientType: CcSwitchClientType) => {
  const baseUrl = publicSettings.value?.api_base_url || window.location.origin
  const platform = row.group?.platform || 'anthropic'
  const providerName = (publicSettings.value?.site_name || 'sub2api').trim() || 'sub2api'
  const deeplink = buildCcSwitchImportDeeplink({
    baseUrl,
    platform,
    clientType,
    providerName,
    apiKey: row.key,
    usageScript: CC_SWITCH_USAGE_SCRIPT
  })

  try {
    window.open(deeplink, '_self')
    setTimeout(() => {
      if (document.hasFocus()) {
        appStore.showError(t('keys.ccSwitchNotInstalled'))
      }
    }, 100)
  } catch {
    appStore.showError(t('keys.ccSwitchNotInstalled'))
  }
}

const handleCcsClientSelect = (clientType: CcSwitchClientType) => {
  const row = pendingCcsRow.value
  closeCcsClientSelect()
  if (row) executeCcsImport(row, clientType)
}

const closeCcsClientSelect = () => {
  pendingCcsRow.value = null
}

function formatResetTime(resetAt: string | null): string {
  if (!resetAt) return ''
  const diff = new Date(resetAt).getTime() - now.value.getTime()
  if (diff <= 0) return t('keys.resetNow')
  const days = Math.floor(diff / 86400000)
  const hours = Math.floor((diff % 86400000) / 3600000)
  const mins = Math.floor((diff % 3600000) / 60000)
  if (days > 0) return `${days}d ${hours}h`
  if (hours > 0) return `${hours}h ${mins}m`
  return `${mins}m`
}

onMounted(() => {
  loadViewPreferences()
  loadSavedColumns()
  loadApiKeys()
  loadGroups()
  loadUserGroupRates()
  loadPublicSettings()
  document.addEventListener('click', closeGroupSelector)
  document.addEventListener('keydown', handleGlobalKeydown)
  resetTimer = setInterval(() => {
    now.value = new Date()
  }, 60000)
})

onUnmounted(() => {
  document.removeEventListener('click', closeGroupSelector)
  document.removeEventListener('keydown', handleGlobalKeydown)
  if (resetTimer) clearInterval(resetTimer)
})
</script>

<style scoped>
.toolbar-select :deep(.select-trigger) {
  height: 34px;
  border-radius: 10px;
}
</style>
