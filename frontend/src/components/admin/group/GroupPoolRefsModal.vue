<template>
  <BaseDialog
    :show="show"
    :title="t('admin.groups.poolRefs.title', { name: group?.name || '' })"
    width="wide"
    @close="handleClose"
  >
    <div class="space-y-5" data-testid="group-pool-refs-modal">
      <p class="text-xs text-gray-500 dark:text-gray-400">
        {{ t('admin.groups.poolRefs.description') }}
      </p>

      <div v-if="loading" class="flex items-center justify-center py-10 text-sm text-gray-500 dark:text-gray-400">
        {{ t('common.loading') }}
      </div>

      <template v-else>
        <!-- Effective deduplicated health summary -->
        <div
          class="rounded-xl border border-gray-200 bg-gray-50 p-4 dark:border-dark-600 dark:bg-dark-800"
          data-testid="pool-refs-effective-summary"
        >
          <div class="mb-2.5 flex flex-wrap items-center justify-between gap-2">
            <div class="flex flex-wrap items-center gap-2">
              <h4 class="text-xs font-semibold uppercase tracking-wide text-gray-600 dark:text-gray-300">
                {{ t('admin.groups.poolRefs.effectiveSummaryTitle') }}
              </h4>
              <span
                v-if="isDirty"
                data-testid="pool-refs-summary-dirty-hint"
                class="rounded-full bg-amber-100 px-2 py-0.5 text-[11px] font-medium text-amber-800 dark:bg-amber-900/40 dark:text-amber-300"
              >
                {{ t('admin.groups.poolRefs.summaryPendingSaveHint') }}
              </span>
            </div>
            <span class="text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.groups.accountsDirect') }}
              <strong class="text-gray-800 dark:text-gray-200">{{ effectiveSummary.direct_account_count }}</strong>
              ·
              {{ t('admin.groups.accountsTotal') }}
              <strong class="text-gray-800 dark:text-gray-200">{{ effectiveSummary.account_count }}</strong>
            </span>
          </div>
          <div class="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
            <div class="rounded-lg border border-emerald-200 bg-white px-3 py-2 dark:border-emerald-800/50 dark:bg-dark-700">
              <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('admin.groups.accountsAvailable') }}</div>
              <div class="mt-0.5 text-base font-semibold text-emerald-600 dark:text-emerald-400">
                {{ effectiveSummary.available_account_count ?? effectiveSummary.active_account_count ?? 0 }}
              </div>
            </div>
            <div class="rounded-lg border border-red-200 bg-white px-3 py-2 dark:border-red-800/50 dark:bg-dark-700">
              <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('admin.groups.accounts401') }}</div>
              <div class="mt-0.5 text-base font-semibold text-red-600 dark:text-red-400">
                {{ effectiveSummary.auth_failed_401_count ?? 0 }}
              </div>
            </div>
            <div class="rounded-lg border border-amber-200 bg-white px-3 py-2 dark:border-amber-800/50 dark:bg-dark-700">
              <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('admin.groups.accountsRateLimited') }}</div>
              <div class="mt-0.5 text-base font-semibold text-amber-600 dark:text-amber-400">
                {{ effectiveSummary.rate_limited_account_count ?? 0 }}
              </div>
            </div>
            <div class="rounded-lg border border-gray-200 bg-white px-3 py-2 dark:border-dark-600 dark:bg-dark-700">
              <div class="text-[11px] text-gray-500 dark:text-gray-400">{{ t('admin.groups.accountsOtherUnavailable') }}</div>
              <div class="mt-0.5 text-base font-semibold text-gray-700 dark:text-gray-300">
                {{ effectiveSummary.other_unavailable_account_count ?? 0 }}
              </div>
            </div>
          </div>
        </div>

        <!-- Referenced pools list -->
        <div>
          <div class="mb-2 flex items-center justify-between">
            <h4 class="text-sm font-semibold text-gray-900 dark:text-white">
              {{ t('admin.groups.poolRefs.referencedPoolsTitle') }} ({{ draftRefs.length }})
            </h4>
          </div>

          <div
            v-if="draftRefs.length === 0"
            data-testid="pool-refs-empty"
            class="rounded-xl border border-dashed border-gray-300 bg-gray-50/70 px-4 py-6 text-center dark:border-dark-600 dark:bg-dark-800/50"
          >
            <p class="text-sm font-medium text-gray-700 dark:text-gray-300">
              {{ t('admin.groups.poolRefs.empty') }}
            </p>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
              {{ t('admin.groups.poolRefs.emptyHint') }}
            </p>
          </div>

          <div v-else class="space-y-2.5" data-testid="pool-refs-list">
            <div
              v-for="item in draftRefs"
              :key="item.pool_group_id"
              data-testid="pool-ref-card"
              class="flex flex-col justify-between gap-3 rounded-xl border border-gray-200 bg-white p-3.5 sm:flex-row sm:items-center dark:border-dark-600 dark:bg-dark-800"
            >
              <div class="min-w-0 flex-1">
                <div class="flex flex-wrap items-center gap-2">
                  <PlatformIcon platform="openai" size="xs" />
                  <span class="font-medium text-gray-900 dark:text-white">{{ item.name }}</span>
                  <span class="font-mono text-xs text-gray-400">#{{ item.pool_group_id }}</span>
                  <span class="rounded bg-indigo-100 px-1.5 py-0.5 text-[10px] font-semibold text-indigo-700 dark:bg-indigo-900/40 dark:text-indigo-300">
                    {{ t('admin.groups.kindBadge.pool') }}
                  </span>
                  <span
                    v-if="item.status === 'active'"
                    class="badge badge-success"
                  >
                    {{ t('admin.accounts.status.active') }}
                  </span>
                  <span
                    v-else
                    data-testid="pool-ref-inactive-badge"
                    class="rounded-full bg-amber-100 px-2 py-0.5 text-xs font-medium text-amber-800 dark:bg-amber-900/40 dark:text-amber-300"
                  >
                    {{ t('admin.groups.poolRefs.inactiveNotSupplying') }}
                  </span>
                </div>
                <div class="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-gray-500 dark:text-gray-400">
                  <span>
                    {{ t('admin.groups.accountsAvailable') }}
                    <strong class="text-emerald-600 dark:text-emerald-400">
                      {{ item.summary.available_account_count ?? item.summary.active_account_count ?? 0 }}
                    </strong>
                    / {{ item.summary.account_count ?? 0 }}
                  </span>
                  <span>
                    {{ t('admin.groups.accounts401') }}
                    <strong class="text-red-600 dark:text-red-400">{{ item.summary.auth_failed_401_count ?? 0 }}</strong>
                  </span>
                  <span>
                    {{ t('admin.groups.accountsRateLimited') }}
                    <strong class="text-amber-600 dark:text-amber-400">{{ item.summary.rate_limited_account_count ?? 0 }}</strong>
                  </span>
                  <span>
                    {{ t('admin.groups.accountsOtherUnavailable') }}
                    <strong class="text-gray-700 dark:text-gray-300">{{ item.summary.other_unavailable_account_count ?? 0 }}</strong>
                  </span>
                </div>
              </div>

              <div class="flex shrink-0 items-center gap-2">
                <button
                  type="button"
                  data-testid="pool-ref-view-accounts"
                  class="btn btn-secondary btn-sm text-xs"
                  @click="emit('view-pool-accounts', item.pool_group_id)"
                >
                  {{ t('admin.groups.poolRefs.viewAccounts') }}
                </button>
                <button
                  type="button"
                  data-testid="pool-ref-remove"
                  class="rounded-lg px-2.5 py-1.5 text-xs font-medium text-red-600 transition-colors hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/20"
                  @click="removeRef(item.pool_group_id)"
                >
                  {{ t('admin.groups.poolRefs.remove') }}
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- Add pool reference -->
        <div class="border-t border-gray-200 pt-4 dark:border-dark-600">
          <label class="input-label">{{ t('admin.groups.poolRefs.addPoolLabel') }}</label>
          <div class="flex flex-col gap-2 sm:flex-row">
            <select
              v-model="selectedPoolIdToAdd"
              data-testid="pool-ref-add-select"
              class="input flex-1"
              :disabled="availableToAddPools.length === 0"
            >
              <option value="">
                {{
                  availableToAddPools.length === 0
                    ? t('admin.groups.poolRefs.noAvailablePools')
                    : t('admin.groups.poolRefs.selectPoolPlaceholder')
                }}
              </option>
              <option
                v-for="pool in availableToAddPools"
                :key="pool.id"
                :value="String(pool.id)"
              >
                {{ poolOptionLabel(pool) }}
              </option>
            </select>
            <button
              type="button"
              data-testid="pool-ref-add-btn"
              class="btn btn-secondary"
              :disabled="!selectedPoolIdToAdd"
              @click="addSelectedPool"
            >
              <Icon name="plus" size="sm" class="mr-1.5" />
              {{ t('admin.groups.poolRefs.addPoolButton') }}
            </button>
          </div>
        </div>
      </template>
    </div>

    <template #footer>
      <div class="flex justify-end gap-3 pt-4">
        <button type="button" class="btn btn-secondary" @click="handleClose">
          {{ t('common.cancel') }}
        </button>
        <button
          type="button"
          data-testid="pool-refs-save-btn"
          :disabled="loading || saving"
          class="btn btn-primary"
          @click="handleSave"
        >
          {{ saving ? t('common.saving') : t('common.save') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { adminAPI } from '@/api/admin'
import type { AdminGroup, GroupHealthSummary, GroupPoolRefItem } from '@/types'
import BaseDialog from '@/components/common/BaseDialog.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import Icon from '@/components/icons/Icon.vue'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{
  show: boolean
  group: AdminGroup | null
}>()

const emit = defineEmits<{
  close: []
  saved: []
  'view-pool-accounts': [poolGroupId: number]
}>()

const { t } = useI18n()
const appStore = useAppStore()

const emptySummary = (): GroupHealthSummary => ({
  direct_account_count: 0,
  account_count: 0,
  available_account_count: 0,
  active_account_count: 0,
  rate_limited_account_count: 0,
  auth_failed_401_count: 0,
  other_unavailable_account_count: 0,
  pool_ref_count: 0
})

const loading = ref(false)
const saving = ref(false)
const draftRefs = ref<GroupPoolRefItem[]>([])
const savedPoolIds = ref<number[]>([])
const effectiveSummary = ref<GroupHealthSummary>(emptySummary())
const allOpenAIPools = ref<AdminGroup[]>([])
const selectedPoolIdToAdd = ref('')

const isDirty = computed(
  () =>
    draftRefs.value.length !== savedPoolIds.value.length ||
    draftRefs.value.some((item, idx) => item.pool_group_id !== savedPoolIds.value[idx])
)

const referencedPoolIds = computed(() => new Set(draftRefs.value.map((r) => r.pool_group_id)))

const availableToAddPools = computed(() =>
  allOpenAIPools.value.filter(
    (pool) =>
      pool.kind === 'pool' &&
      pool.platform === 'openai' &&
      pool.id !== props.group?.id &&
      !referencedPoolIds.value.has(pool.id)
  )
)

const poolOptionLabel = (pool: AdminGroup) => {
  const avail = pool.available_account_count ?? pool.active_account_count ?? 0
  const total = pool.account_count ?? 0
  const statusTag =
    pool.status === 'inactive' ? ` · ${t('admin.groups.poolRefs.inactiveNotSupplying')}` : ''
  return `${pool.name} (#${pool.id} · ${avail}/${total}${statusTag})`
}

const loadData = async () => {
  if (!props.group) return
  loading.value = true
  selectedPoolIdToAdd.value = ''
  try {
    const [refsView, poolsList] = await Promise.all([
      adminAPI.groups.getPoolRefs(props.group.id),
      adminAPI.groups.getAll('openai', { kind: 'pool', include_inactive: true })
    ])
    draftRefs.value = [...(refsView.refs || [])]
    savedPoolIds.value = draftRefs.value.map((r) => r.pool_group_id)
    effectiveSummary.value = refsView.effective_summary ?? emptySummary()
    allOpenAIPools.value = Array.isArray(poolsList) ? poolsList : []
  } catch (error: unknown) {
    appStore.showError(extractApiErrorMessage(error, t('admin.groups.poolRefs.failedToLoad')))
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.show, props.group?.id] as const,
  ([visible]) => {
    if (visible && props.group) {
      void loadData()
    }
  },
  { immediate: true }
)

const addSelectedPool = () => {
  const poolId = Number(selectedPoolIdToAdd.value)
  if (!poolId) return
  const pool = allOpenAIPools.value.find((p) => p.id === poolId)
  if (!pool || referencedPoolIds.value.has(pool.id)) return
  const avail = pool.available_account_count ?? pool.active_account_count ?? 0
  draftRefs.value.push({
    pool_group_id: pool.id,
    name: pool.name,
    description: pool.description || undefined,
    platform: pool.platform,
    status: pool.status,
    sort_order: draftRefs.value.length * 10,
    created_at: pool.created_at,
    summary: {
      direct_account_count: pool.direct_account_count ?? pool.account_count ?? 0,
      account_count: pool.account_count ?? 0,
      available_account_count: avail,
      active_account_count: avail,
      rate_limited_account_count: pool.rate_limited_account_count ?? 0,
      auth_failed_401_count: pool.auth_failed_401_count ?? 0,
      other_unavailable_account_count: pool.other_unavailable_account_count ?? 0,
      pool_ref_count: 0
    }
  })
  selectedPoolIdToAdd.value = ''
}

const removeRef = (poolGroupId: number) => {
  draftRefs.value = draftRefs.value.filter((item) => item.pool_group_id !== poolGroupId)
}

const handleClose = () => {
  if (saving.value) return
  emit('close')
}

const handleSave = async () => {
  if (!props.group) return
  saving.value = true
  try {
    const payload = draftRefs.value.map((item, index) => ({
      pool_group_id: item.pool_group_id,
      sort_order: index * 10
    }))
    const updated = await adminAPI.groups.updatePoolRefs(props.group.id, payload)
    draftRefs.value = [...(updated.refs || [])]
    savedPoolIds.value = draftRefs.value.map((r) => r.pool_group_id)
    effectiveSummary.value = updated.effective_summary ?? emptySummary()
    appStore.showSuccess(t('admin.groups.poolRefs.saved'))
    emit('saved')
    emit('close')
  } catch (error: unknown) {
    appStore.showError(extractApiErrorMessage(error, t('admin.groups.poolRefs.failedToSave')))
  } finally {
    saving.value = false
  }
}
</script>
