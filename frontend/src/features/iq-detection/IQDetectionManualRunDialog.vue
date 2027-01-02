<template>
  <BaseDialog :show="true" :title="t('iqDetection.fingerprint.manual')" @close="emit('close')">
    <div class="space-y-4 text-sm text-ink">
      <label class="block font-medium">
        {{ t('iqDetection.overview.colGroup') }}
        <select v-model="groupId" class="input mt-1 w-full" data-testid="iq-manual-group" :disabled="busy">
          <option v-if="!groupId" :value="0" disabled>{{ t('common.selectOption') }}</option>
          <option v-for="group in groups" :key="group.id" :value="group.id">
            {{ group.name }}{{ group.kind === 'pool' ? ` [${t('admin.groups.kindBadge.pool')}]` : '' }} · #{{ group.id }}
          </option>
        </select>
      </label>
      <div class="grid gap-2 min-[480px]:grid-cols-2">
        <button v-for="option in modes" :key="option" type="button" :aria-pressed="mode === option"
          :data-testid="'iq-mode-' + option" class="rounded-field border px-3 py-2 text-xs font-semibold"
          :class="mode === option ? 'border-primary-500 bg-primary-50 text-primary-700' : 'border-edge text-ink-2'"
          :disabled="busy" @click="mode = option">
          {{ t(option === 'group_sample' ? 'iqDetection.fingerprint.quick' : 'iqDetection.fingerprint.deep') }}
        </button>
      </div>
      <p class="text-xs text-ink-2">{{ t(mode === 'group_sample' ? 'iqDetection.fingerprint.sampleHint' : 'iqDetection.fingerprint.round') }}</p>
      <div v-if="mode === 'account_patrol' && groupId" class="rounded-field border border-edge text-xs">
        <p v-if="loading" class="p-3" role="status">{{ t('common.loading') }}</p>
        <p v-else-if="!accounts.length" class="p-3 text-ink-2">{{ t('iqDetection.fingerprint.empty') }}</p>
        <template v-else>
          <label class="flex items-center gap-2 bg-surface-2 p-3 font-semibold">
            <input class="accent-primary-600" type="checkbox" :checked="selected.length === accounts.length" :disabled="busy"
              :indeterminate="selected.length > 0 && selected.length < accounts.length"
              @change="selected = ($event.target as HTMLInputElement).checked ? accounts.map(a => a.id) : []" />
            {{ t('common.selectAll') }} · {{ selected.length }}/{{ accounts.length }}
          </label>
          <div class="max-h-52 divide-y divide-edge overflow-y-auto">
            <label v-for="account in accounts" :key="account.id" class="flex items-center gap-2 px-3 py-2">
              <input v-model="selected" class="accent-primary-600" type="checkbox" :value="account.id" :disabled="busy" :data-testid="'iq-account-' + account.id" />
              <span class="min-w-0 flex-1 truncate">{{ account.name }} · #{{ account.id }}</span>
              <span class="text-ink-2">{{ account.type }} · {{ t('iqDetection.fingerprint.priority', { n: account.priority }) }}</span>
            </label>
          </div>
        </template>
      </div>
      <div class="space-y-3 text-xs">
        <div>
          <label class="font-medium">{{ t('iqDetection.settings.groupModelLabel') }}</label>
          <div class="mt-1 rounded-field border border-edge bg-surface p-2.5">
            <div class="flex items-center justify-between gap-2">
              <span v-if="selectedModels.length === 0" class="text-ink-2" data-testid="iq-model-inherit">
                {{ inheritLabel }}
              </span>
              <span v-else class="text-ink-2" data-testid="iq-model-selected-count">
                {{ t('iqDetection.fingerprint.selectedModels', { count: selectedModels.length }) }}
              </span>
              <span v-if="loadingModels" class="text-[11px] text-ink-3" role="status">{{ t('common.loading') }}</span>
            </div>
            <div v-if="selectedModels.length" class="mt-2 flex flex-wrap gap-1.5">
              <span v-for="modelName in selectedModels" :key="modelName" class="inline-flex items-center gap-1 rounded-full bg-primary-50 px-2 py-1 text-[11px] text-primary-700">
                {{ modelName }}
                <button type="button" :aria-label="t('iqDetection.fingerprint.removeModel', { model: modelName })" :disabled="busy"
                  @click="toggleModel(modelName)">×</button>
              </span>
            </div>
            <input v-model.trim="modelSearch" class="input mt-2 w-full" :disabled="busy"
              :placeholder="t('iqDetection.fingerprint.searchModels')" data-testid="iq-model-search" />
            <div class="mt-2 flex flex-wrap gap-2">
              <button type="button" class="btn btn-secondary btn-sm" :disabled="busy || !filteredModels.length" data-testid="iq-model-select-all"
                @click="selectAllModels">{{ t('iqDetection.fingerprint.selectAllModels') }}</button>
              <button type="button" class="btn btn-secondary btn-sm" :disabled="busy || !selectedModels.length" data-testid="iq-model-clear"
                @click="clearModels">{{ t('iqDetection.fingerprint.clearModels') }}</button>
            </div>
            <div v-if="filteredModels.length" class="mt-2 grid max-h-40 gap-x-2 overflow-y-auto rounded border border-edge p-1 min-[480px]:grid-cols-2">
              <label v-for="modelName in filteredModels" :key="modelName" class="flex items-center gap-2 px-2 py-1.5">
                <input type="checkbox" class="accent-primary-600" :checked="selectedModels.includes(modelName)" :disabled="busy"
                  data-testid="iq-model-option" :data-model="modelName" @change="toggleModel(modelName)" />
                <span class="truncate">{{ modelName }}</span>
              </label>
            </div>
            <div class="mt-2 flex gap-2">
              <input v-model="customModel" class="input min-w-0 flex-1" maxlength="128" :disabled="busy"
                :placeholder="t('iqDetection.fingerprint.customModelPlaceholder')" data-testid="iq-model-custom"
                @keydown.enter.prevent="addCustomModel" />
              <button type="button" class="btn btn-secondary btn-sm" :disabled="busy || !customModel.trim()" data-testid="iq-model-add-custom"
                @click="addCustomModel">{{ t('iqDetection.fingerprint.addCustomModel') }}</button>
            </div>
          </div>
        </div>
        <label>{{ t('iqDetection.detail.metaEffort') }}
          <select v-model="effort" class="input mt-1 w-full" :disabled="busy">
            <option value="">{{ t('iqDetection.fingerprint.inherit') }}</option>
            <option v-for="level in ['low', 'medium', 'high', 'xhigh', 'max']" :key="level">{{ level }}</option>
          </select>
        </label>
      </div>
      <p v-if="failure" role="alert" class="text-xs text-rose-600">{{ failure }}</p>
    </div>
    <template #footer>
      <button class="btn btn-secondary" @click="emit('close')">{{ t('common.cancel') }}</button>
      <button class="btn btn-primary" :disabled="!ready" data-testid="iq-manual-submit" @click="submit">
        {{ t(busy ? 'iqDetection.actions.runningGroup' : 'iqDetection.fingerprint.start') }}
      </button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { extractApiErrorMessage } from '@/utils/apiError'
import { fetchAllIQDetectionGroups, listIQDetectionGroupAccounts, listIQDetectionGroupModels } from './api'
import { getIQDetectionPlatformModelPresets } from './platformModels'
import type { IQDetectionEffort, IQDetectionGroupAccount, IQDetectionRunMode, IQDetectionRunNowInput } from './types'

const props = defineProps<{ initialGroupId: number; busy: boolean }>()
const emit = defineEmits<{ close: []; submit: [input: IQDetectionRunNowInput] }>()
const { t } = useI18n()
const groups = ref<{ id: number; name: string; platform: string; kind?: 'user' | 'pool' }[]>([])
const groupId = ref(0)
const modes: IQDetectionRunMode[] = ['group_sample', 'account_patrol']
const mode = ref<IQDetectionRunMode>('group_sample')
const accounts = ref<IQDetectionGroupAccount[]>([])
const selected = ref<number[]>([])
const loading = ref(false)
const loadingModels = ref(false)
const failure = ref('')
const defaultModel = ref('')
const modelCatalog = ref<string[]>([])
const selectedModels = ref<string[]>([])
const modelSearch = ref('')
const customModel = ref('')
const effort = ref<IQDetectionEffort | ''>('')
const catalog = new AbortController()

const selectedGroup = computed(() => groups.value.find(group => group.id === groupId.value))
const filteredModels = computed(() => {
  const query = modelSearch.value.trim().toLowerCase()
  if (!query) return modelCatalog.value
  return modelCatalog.value.filter(modelName => modelName.toLowerCase().includes(query))
})
const inheritLabel = computed(() => defaultModel.value
  ? t('iqDetection.fingerprint.inheritWithDefault', { model: defaultModel.value })
  : t('iqDetection.fingerprint.inherit'))
const ready = computed(() => groupId.value > 0 && !props.busy &&
  (mode.value === 'group_sample' || selected.value.length > 0))

onMounted(async () => {
  try {
    const items = await fetchAllIQDetectionGroups(catalog.signal)
    if (catalog.signal.aborted) return
    groups.value = items.map(({ id, name, platform, kind }) => ({ id, name, platform, kind }))
    const target = props.initialGroupId || items[0]?.id
    if (target && items.some(group => group.id === target)) groupId.value = target
    else failure.value = t('common.noGroupsAvailable')
  } catch (err) {
    if (!catalog.signal.aborted) failure.value = extractApiErrorMessage(err)
  }
})
onUnmounted(() => catalog.abort())

watch(groupId, () => {
  selectedModels.value = []
  defaultModel.value = ''
  modelSearch.value = ''
  customModel.value = ''
})

watch(groupId, async (id, _, onCleanup) => {
  modelCatalog.value = []
  if (!id) return
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  loadingModels.value = true
  try {
    const response = await listIQDetectionGroupModels(id, controller.signal)
    if (controller.signal.aborted) return
    defaultModel.value = response.default_model?.trim() ?? ''
    modelCatalog.value = response.models?.length
      ? [...response.models]
      : [...getIQDetectionPlatformModelPresets(selectedGroup.value?.platform)]
  } catch (err) {
    if (!controller.signal.aborted) {
      modelCatalog.value = [...getIQDetectionPlatformModelPresets(selectedGroup.value?.platform)]
      failure.value = extractApiErrorMessage(err)
    }
  } finally {
    if (!controller.signal.aborted) loadingModels.value = false
  }
})

watch([groupId, mode], async ([id, currentMode], _, onCleanup) => {
  accounts.value = []
  selected.value = []
  loading.value = false
  if (!id || currentMode !== 'account_patrol') return
  failure.value = ''
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  loading.value = true
  try {
    const items = await listIQDetectionGroupAccounts(id, controller.signal)
    if (controller.signal.aborted) return
    accounts.value = items
    selected.value = items.map(account => account.id)
  } catch (err) {
    if (!controller.signal.aborted) failure.value = extractApiErrorMessage(err)
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
})

function toggleModel(modelName: string) {
  if (selectedModels.value.includes(modelName)) {
    selectedModels.value = selectedModels.value.filter(model => model !== modelName)
    return
  }
  selectedModels.value = [...selectedModels.value, modelName]
}

function selectAllModels() {
  selectedModels.value = [...new Set([...selectedModels.value, ...filteredModels.value])]
}

function clearModels() {
  selectedModels.value = []
}

function addCustomModel() {
  const modelName = customModel.value.trim()
  if (!modelName) return
  if (modelName.length > 128) {
    failure.value = t('iqDetection.fingerprint.customModelTooLong')
    return
  }
  if (!modelCatalog.value.includes(modelName)) modelCatalog.value = [...modelCatalog.value, modelName]
  if (!selectedModels.value.includes(modelName)) selectedModels.value = [...selectedModels.value, modelName]
  customModel.value = ''
  failure.value = ''
}

function submit() {
  if (!ready.value) return
  const models = [...selectedModels.value]
  emit('submit', {
    group_ids: [groupId.value],
    benchmark_type: 'dubias_fingerprint',
    run_mode: mode.value,
    ...(mode.value === 'account_patrol' && { account_ids: [...selected.value] }),
    ...(models.length === 1 && { model: models[0], models }),
    ...(models.length >= 2 && { models }),
    ...(effort.value && { reasoning_effort: effort.value })
  })
}
</script>
