<template>
  <BaseDialog
    :show="show"
    :title="isEdit ? t('admin.groups.editPool') : t('admin.groups.createPool')"
    width="normal"
    @close="handleClose"
  >
    <form
      id="account-pool-form"
      data-testid="account-pool-form"
      class="space-y-5"
      @submit.prevent="handleSubmit"
    >
      <div>
        <GroupI18nField
          v-model="form.name"
          v-model:i18n="form.i18n"
          :label="t('admin.groups.form.name')"
          field="name"
          required
          :placeholder="t('admin.groups.enterGroupName')"
          data-testid="pool-form-name"
        />
      </div>

      <div>
        <GroupI18nField
          v-model="form.description"
          v-model:i18n="form.i18n"
          :label="t('admin.groups.form.description')"
          field="description"
          multiline
          rows="3"
          :placeholder="t('admin.groups.optionalDescription')"
          data-testid="pool-form-description"
        />
      </div>

      <div>
        <label class="input-label">{{ t('admin.groups.form.platform') }}</label>
        <div
          class="flex items-center justify-between rounded-lg border border-gray-200 bg-gray-50 px-3 py-2 dark:border-dark-600 dark:bg-dark-800"
          data-testid="pool-form-platform-locked"
        >
          <span class="inline-flex items-center gap-1.5 text-sm font-medium text-gray-900 dark:text-white">
            <PlatformIcon platform="openai" size="xs" />
            <span>{{ t('admin.groups.platforms.openai') }}</span>
          </span>
          <span class="rounded bg-indigo-100 px-2 py-0.5 text-xs font-medium text-indigo-700 dark:bg-indigo-900/40 dark:text-indigo-300">
            {{ t('admin.groups.kindBadge.pool') }}
          </span>
        </div>
        <p class="input-hint">{{ t('admin.groups.poolPlatformLockedHint') }}</p>
      </div>

      <div v-if="isEdit">
        <label class="input-label">{{ t('admin.groups.form.status') }}</label>
        <Select
          v-model="form.status"
          :options="statusOptions"
          data-testid="pool-form-status"
        />
      </div>

      <div v-if="copyOptions.length > 0">
        <div class="mb-1.5 flex items-center gap-1">
          <label class="text-sm font-medium text-gray-700 dark:text-gray-300">
            {{ t('admin.groups.copyAccounts.title') }}
          </label>
          <HelpTooltip
            :content="isEdit ? t('admin.groups.copyAccounts.tooltipEdit') : t('admin.groups.copyAccounts.tooltip')"
            width-class="w-72"
          >
            <template #trigger>
              <Icon
                name="questionCircle"
                size="sm"
                :stroke-width="2"
                class="cursor-help text-gray-400 transition-colors hover:text-primary-500 dark:text-gray-500 dark:hover:text-primary-400"
              />
            </template>
          </HelpTooltip>
        </div>

        <div
          v-if="form.copy_accounts_from_group_ids.length > 0"
          class="mb-2 flex flex-wrap gap-1.5"
        >
          <span
            v-for="gid in form.copy_accounts_from_group_ids"
            :key="gid"
            class="inline-flex items-center gap-1 rounded-full bg-primary-100 px-2.5 py-1 text-xs font-medium text-primary-700 dark:bg-primary-900/30 dark:text-primary-300"
          >
            {{ copyOptions.find((o) => o.value === gid)?.label || `#${gid}` }}
            <button
              type="button"
              class="ml-0.5 text-primary-500 hover:text-primary-700 dark:hover:text-primary-200"
              @click="removeCopySource(gid)"
            >
              <Icon name="x" size="xs" />
            </button>
          </span>
        </div>

        <select
          class="input"
          data-testid="pool-form-copy-accounts"
          @change="handleSelectCopySource"
        >
          <option value="">{{ t('admin.groups.copyAccounts.selectPlaceholder') }}</option>
          <option
            v-for="opt in copyOptions"
            :key="opt.value"
            :value="opt.value"
            :disabled="form.copy_accounts_from_group_ids.includes(opt.value)"
          >
            {{ opt.label }}
          </option>
        </select>
        <p class="input-hint">
          {{ isEdit ? t('admin.groups.copyAccounts.hintEdit') : t('admin.groups.copyAccounts.hint') }}
        </p>
      </div>
    </form>

    <template #footer>
      <div class="flex justify-end gap-3 pt-4">
        <button type="button" class="btn btn-secondary" @click="handleClose">
          {{ t('common.cancel') }}
        </button>
        <button
          type="submit"
          form="account-pool-form"
          data-testid="pool-form-submit"
          :disabled="submitting"
          class="btn btn-primary"
        >
          {{
            submitting
              ? isEdit
                ? t('admin.groups.updating')
                : t('admin.groups.creating')
              : isEdit
                ? t('common.update')
                : t('common.create')
          }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { adminAPI } from '@/api/admin'
import type { AdminGroup, GroupI18n } from '@/types'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Select from '@/components/common/Select.vue'
import HelpTooltip from '@/components/common/HelpTooltip.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import Icon from '@/components/icons/Icon.vue'
import GroupI18nField from './GroupI18nField.vue'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{
  show: boolean
  pool: AdminGroup | null
  copySourceGroups: AdminGroup[]
}>()

const emit = defineEmits<{
  close: []
  saved: []
}>()

const { t } = useI18n()
const appStore = useAppStore()
const submitting = ref(false)
const fetchedOpenAIGroups = ref<AdminGroup[]>([])

const isEdit = computed(() => Boolean(props.pool))

const form = reactive<{
  name: string
  description: string
  i18n: GroupI18n
  status: 'active' | 'inactive'
  copy_accounts_from_group_ids: number[]
}>({
  name: '',
  description: '',
  i18n: {},
  status: 'active',
  copy_accounts_from_group_ids: []
})

const statusOptions = computed(() => [
  { value: 'active', label: t('admin.accounts.status.active') },
  { value: 'inactive', label: t('admin.accounts.status.inactive') }
])

const getDirectCount = (g: AdminGroup) =>
  typeof g.direct_account_count === 'number' ? g.direct_account_count : g.account_count || 0

const mergedCopyCandidateGroups = computed(() => {
  const byId = new Map<number, AdminGroup>()
  for (const g of props.copySourceGroups) {
    byId.set(g.id, g)
  }
  for (const g of fetchedOpenAIGroups.value) {
    byId.set(g.id, g)
  }
  return Array.from(byId.values())
})

const copyOptions = computed(() =>
  mergedCopyCandidateGroups.value
    .filter((g) => g.platform === 'openai' && getDirectCount(g) > 0 && g.id !== props.pool?.id)
    .map((g) => ({
      value: g.id,
      label: `${g.name} - ${t('admin.groups.platforms.openai')} (${t('admin.groups.accountsCount', { count: getDirectCount(g) })})`
    }))
)

const loadAllOpenAICopySources = async () => {
  try {
    const allGroups = await adminAPI.groups.getAll('openai', {
      kind: 'all',
      include_inactive: true
    })
    fetchedOpenAIGroups.value = Array.isArray(allGroups) ? allGroups : []
  } catch {
    fetchedOpenAIGroups.value = []
  }
}

const syncFromProps = () => {
  if (props.pool) {
    form.name = props.pool.name
    form.description = props.pool.description || ''
    form.i18n = Object.fromEntries(
      Object.entries(props.pool.i18n ?? {}).map(([locale, text]) => [locale, { ...text }])
    )
    form.status = props.pool.status
    form.copy_accounts_from_group_ids = []
  } else {
    form.name = ''
    form.description = ''
    form.i18n = {}
    form.status = 'active'
    form.copy_accounts_from_group_ids = []
  }
}

watch(
  () => [props.show, props.pool?.id] as const,
  ([visible]) => {
    if (visible) {
      syncFromProps()
      void loadAllOpenAICopySources()
    }
  },
  { immediate: true }
)

const handleSelectCopySource = (event: Event) => {
  const select = event.target as HTMLSelectElement
  const val = Number(select.value)
  if (val && !form.copy_accounts_from_group_ids.includes(val)) {
    form.copy_accounts_from_group_ids.push(val)
  }
  select.value = ''
}

const removeCopySource = (id: number) => {
  form.copy_accounts_from_group_ids = form.copy_accounts_from_group_ids.filter((item) => item !== id)
}

const handleClose = () => {
  if (submitting.value) return
  emit('close')
}

const handleSubmit = async () => {
  if (!form.name.trim()) {
    appStore.showError(t('admin.groups.nameRequired'))
    return
  }
  submitting.value = true
  try {
    if (props.pool) {
      await adminAPI.groups.update(props.pool.id, {
        name: form.name.trim(),
        description: form.description,
        i18n: form.i18n,
        status: form.status,
        ...(form.copy_accounts_from_group_ids.length > 0
          ? { copy_accounts_from_group_ids: [...form.copy_accounts_from_group_ids] }
          : {})
      })
      appStore.showSuccess(t('admin.groups.poolUpdated'))
    } else {
      await adminAPI.groups.create({
        name: form.name.trim(),
        description: form.description,
        i18n: form.i18n,
        kind: 'pool',
        platform: 'openai',
        ...(form.copy_accounts_from_group_ids.length > 0
          ? { copy_accounts_from_group_ids: [...form.copy_accounts_from_group_ids] }
          : {})
      })
      appStore.showSuccess(t('admin.groups.poolCreated'))
    }
    emit('saved')
    emit('close')
  } catch (error: unknown) {
    appStore.showError(
      extractApiErrorMessage(
        error,
        props.pool ? t('admin.groups.failedToUpdate') : t('admin.groups.failedToCreate')
      )
    )
  } finally {
    submitting.value = false
  }
}
</script>
