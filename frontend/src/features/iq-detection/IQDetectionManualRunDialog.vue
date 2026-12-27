<template>
  <BaseDialog :show="true" :title="t('iqDetection.fingerprint.manual')" @close="emit('close')">
    <div class="space-y-4 text-sm text-ink">
      <label class="block font-medium">
        {{ t('iqDetection.overview.colGroup') }}
        <select v-model="groupId" class="input mt-1 w-full" data-testid="iq-manual-group" :disabled="busy">
          <option v-if="!groupId" :value="0" disabled>{{ t('common.selectOption') }}</option>
          <option v-for="group in groups" :key="group.id" :value="group.id">{{ group.name }} · #{{ group.id }}</option>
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
      <div class="grid gap-3 text-xs min-[480px]:grid-cols-2">
        <label>{{ t('iqDetection.settings.groupModelLabel') }}
          <input v-model.trim="model" class="input mt-1 w-full" maxlength="128" :disabled="busy" :placeholder="t('iqDetection.fingerprint.inherit')" />
        </label>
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
import { fetchAllIQDetectionGroups, listIQDetectionGroupAccounts } from './api'
import type { IQDetectionEffort, IQDetectionGroupAccount, IQDetectionRunMode, IQDetectionRunNowInput } from './types'

const props = defineProps<{ initialGroupId: number; busy: boolean }>()
const emit = defineEmits<{ close: []; submit: [input: IQDetectionRunNowInput] }>()
const { t } = useI18n()
const groups = ref<{ id: number; name: string }[]>([])
const groupId = ref(0)
const modes: IQDetectionRunMode[] = ['group_sample', 'account_patrol']
const mode = ref<IQDetectionRunMode>('group_sample')
const accounts = ref<IQDetectionGroupAccount[]>([])
const selected = ref<number[]>([])
const loading = ref(false)
const failure = ref('')
const model = ref('')
const effort = ref<IQDetectionEffort | ''>('')
const ready = computed(() => groupId.value > 0 && !props.busy && !loading.value &&
  (mode.value === 'group_sample' || selected.value.length > 0))
const catalog = new AbortController()

onMounted(async () => {
  try {
    const items = await fetchAllIQDetectionGroups(catalog.signal)
    if (catalog.signal.aborted) return
    groups.value = items.map(({ id, name }) => ({ id, name }))
    const target = props.initialGroupId || items[0]?.id
    if (target && items.some(g => g.id === target)) groupId.value = target
    else failure.value = t('common.noGroupsAvailable')
  } catch (err) {
    if (!catalog.signal.aborted) failure.value = extractApiErrorMessage(err)
  }
})
onUnmounted(() => catalog.abort())
watch(groupId, () => { model.value = '' })
watch([groupId, mode], async ([id, currentMode], _, onCleanup) => {
  accounts.value = []
  selected.value = []
  loading.value = false
  if (!id) return
  failure.value = ''
  if (currentMode !== 'account_patrol') return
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

function submit() {
  if (!ready.value) return
  emit('submit', {
    group_ids: [groupId.value],
    benchmark_type: 'dubias_fingerprint',
    run_mode: mode.value,
    ...(mode.value === 'account_patrol' && { account_ids: [...selected.value] }),
    ...(model.value && { model: model.value }),
    ...(effort.value && { reasoning_effort: effort.value })
  })
}
</script>
