<template>
  <BaseDialog
    :show="show"
    :title="isEdit ? t('keys.editKey') : t('keys.createKey')"
    width="normal"
    variant="drawer"
    :close-on-click-outside="false"
    @close="emit('close')"
  >
    <form id="key-form" class="space-y-4" @submit.prevent="emit('submit')">
      <!-- Section 1: Identity & Group Routing -->
      <section class="space-y-4 rounded-xl border border-edge bg-surface-2/60 p-4">
        <h3 class="text-[12.5px] font-semibold text-ink">{{ t('keys.drawer.basicSection') }}</h3>

        <div>
          <label class="input-label" for="key-form-name-input">{{ t('keys.nameLabel') }}</label>
          <input
            id="key-form-name-input"
            :value="formData.name"
            type="text"
            required
            class="input"
            :placeholder="t('keys.namePlaceholder')"
            data-tour="key-form-name"
            @input="patch('name', ($event.target as HTMLInputElement).value)"
          />
        </div>

        <fieldset v-if="!isEdit" data-tour="key-form-provider" class="space-y-2">
          <legend class="input-label">{{ t('keys.providerLabel') }}</legend>
          <div class="grid grid-cols-2 gap-2 sm:grid-cols-4">
            <label
              v-for="provider in createProviderOptions"
              :key="provider.value"
              class="relative min-w-0"
              :class="provider.count === 0 ? 'cursor-not-allowed' : 'cursor-pointer'"
            >
              <input
                type="radio"
                name="key-provider"
                :value="provider.value"
                :checked="createProvider === provider.value"
                :disabled="provider.count === 0"
                class="peer sr-only"
                @change="emit('selectProvider', provider.value)"
              />
              <span
                class="flex h-full flex-col items-center gap-1.5 rounded-xl border border-edge-strong bg-surface px-2 py-2.5 text-center transition-colors duration-150 peer-checked:border-primary-500 peer-checked:bg-primary-50/70 peer-checked:ring-1 peer-checked:ring-primary-500 peer-focus-visible:outline peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-primary-500 peer-disabled:opacity-40 motion-reduce:transition-none"
                :class="provider.count > 0 && 'hover:border-primary-500/60'"
              >
                <span class="flex h-7 items-center justify-center gap-1" aria-hidden="true">
                  <span
                    v-for="platform in KEY_GROUP_PROVIDER_ICONS[provider.value]"
                    :key="platform"
                    class="flex h-7 w-7 items-center justify-center rounded-lg"
                    :class="platformBadgeLightClass(platform)"
                  >
                    <PlatformIcon :platform="platform" size="md" />
                  </span>
                </span>
                <span
                  class="text-[12.5px] font-semibold"
                  :class="createProvider === provider.value ? 'text-primary-700' : 'text-ink'"
                >
                  {{ provider.label }}
                </span>
              </span>
            </label>
          </div>
          <p class="text-[11.5px] leading-5 text-ink-3" aria-live="polite">
            {{ groupsCount === 0 ? t('common.noGroupsAvailable') : t(`keys.providerHints.${createProvider}`) }}
          </p>
        </fieldset>

        <div>
          <label class="input-label" for="key-form-group">{{ t('keys.groupLabel') }}</label>
          <Select
            :key="isEdit ? 'edit' : createProvider"
            id="key-form-group"
            class="drawer-select"
            :aria-label="t('keys.groupLabel')"
            :model-value="formData.group_id"
            :options="formGroupOptions"
            :placeholder="t('keys.selectGroup')"
            :empty-text="t('common.noGroupsAvailable')"
            :searchable="true"
            :search-placeholder="t('keys.searchGroup')"
            data-tour="key-form-group"
            @update:model-value="patch('group_id', $event === null || $event === '' ? null : Number($event))"
          >
            <template #selected="{ option }">
              <GroupBadge
                v-if="option"
                :name="(option as unknown as KeyFormGroupOption).label"
                :platform="(option as unknown as KeyFormGroupOption).platform"
                :subscription-type="(option as unknown as KeyFormGroupOption).subscriptionType"
                :rate-multiplier="(option as unknown as KeyFormGroupOption).rate"
                :user-rate-multiplier="(option as unknown as KeyFormGroupOption).userRate"
                :peak-rate-enabled="(option as unknown as KeyFormGroupOption).peakRateEnabled"
                :peak-start="(option as unknown as KeyFormGroupOption).peakStart"
                :peak-end="(option as unknown as KeyFormGroupOption).peakEnd"
                :peak-rate-multiplier="(option as unknown as KeyFormGroupOption).peakRateMultiplier"
              />
              <span v-else class="text-ink-3">{{ t('keys.selectGroup') }}</span>
            </template>
            <template #option="{ option, selected }">
              <GroupOptionItem
                :name="(option as unknown as KeyFormGroupOption).label"
                :platform="(option as unknown as KeyFormGroupOption).platform"
                :subscription-type="(option as unknown as KeyFormGroupOption).subscriptionType"
                :rate-multiplier="(option as unknown as KeyFormGroupOption).rate"
                :user-rate-multiplier="(option as unknown as KeyFormGroupOption).userRate"
                :peak-rate-enabled="(option as unknown as KeyFormGroupOption).peakRateEnabled"
                :peak-start="(option as unknown as KeyFormGroupOption).peakStart"
                :peak-end="(option as unknown as KeyFormGroupOption).peakEnd"
                :peak-rate-multiplier="(option as unknown as KeyFormGroupOption).peakRateMultiplier"
                :description="(option as unknown as KeyFormGroupOption).description"
                :selected="selected"
              />
            </template>
          </Select>
        </div>

        <div v-if="isEdit">
          <label class="input-label">{{ t('keys.statusLabel') }}</label>
          <Select
            class="drawer-select"
            :model-value="formData.status"
            :options="statusOptions"
            :placeholder="t('keys.selectStatus')"
            @update:model-value="patch('status', $event === 'inactive' ? 'inactive' : 'active')"
          />
        </div>
      </section>

      <!-- Section 2: Quota Limit -->
      <section class="space-y-3 rounded-xl border border-edge bg-surface-2/60 p-4">
        <div class="flex items-center justify-between gap-2">
          <label class="text-[12.5px] font-semibold text-ink" for="key-form-quota">{{ t('keys.quotaLimit') }}</label>
          <span class="text-[11px] text-ink-3">{{ t('keys.drawer.zeroUnlimited') }}</span>
        </div>

        <div>
          <div class="relative">
            <span class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-[13px] font-medium text-ink-3">$</span>
            <input
              id="key-form-quota"
              :value="formData.quota ?? ''"
              type="number"
              step="0.01"
              min="0"
              class="input pl-7 tabular-nums"
              :placeholder="t('keys.quotaAmountPlaceholder')"
              @input="patchNumber('quota', ($event.target as HTMLInputElement).value)"
            />
          </div>
          <p class="input-hint">{{ t('keys.quotaAmountHint') }}</p>
        </div>

        <div v-if="isEdit && selectedKey && selectedKey.quota > 0" class="space-y-2 border-t border-edge pt-3">
          <div class="flex items-center justify-between gap-2 text-[12px]">
            <span class="font-medium text-ink-2">{{ t('keys.quotaUsed') }}</span>
            <span class="tabular-nums">
              <strong :class="quotaTextClass(selectedKey.quota_used, selectedKey.quota)">
                ${{ selectedKey.quota_used?.toFixed(4) || '0.0000' }}
              </strong>
              <span class="mx-1 text-ink-3">/</span>
              <span class="text-ink-2">${{ selectedKey.quota?.toFixed(2) || '0.00' }}</span>
            </span>
          </div>
          <div class="h-1.5 w-full overflow-hidden rounded-full bg-surface-3">
            <div
              class="h-full rounded-full transition-[width] duration-150 motion-reduce:transition-none"
              :class="quotaBarClass(selectedKey.quota_used, selectedKey.quota)"
              :style="{ width: `${Math.min(((selectedKey.quota_used ?? 0) / selectedKey.quota) * 100, 100)}%` }"
            />
          </div>
          <div class="flex justify-end">
            <button
              type="button"
              class="btn btn-secondary btn-sm"
              :title="t('keys.resetQuotaUsed')"
              @click="emit('resetQuota')"
            >
              <Icon name="refresh" size="xs" />
              {{ t('keys.reset') }}
            </button>
          </div>
        </div>
      </section>

      <!-- Section 3: Optional Policy Toggle Cards -->
      <div class="space-y-2.5">
        <p class="px-0.5 text-[11.5px] font-semibold text-ink-2">{{ t('keys.drawer.policiesSection') }}</p>

        <!-- Custom Key (Create only) -->
        <div v-if="!isEdit" class="rounded-xl border border-edge bg-surface p-3.5">
          <div class="flex items-center justify-between gap-3">
            <div>
              <p class="text-[13px] font-semibold text-ink">{{ t('keys.customKeyLabel') }}</p>
              <p class="text-[11.5px] text-ink-3">{{ t('keys.customKeyHint') }}</p>
            </div>
            <button
              type="button"
              role="switch"
              :aria-checked="formData.use_custom_key"
              :aria-label="t('keys.customKeyLabel')"
              :class="switchTrackClass(formData.use_custom_key)"
              @click="patch('use_custom_key', !formData.use_custom_key)"
            >
              <span :class="switchThumbClass(formData.use_custom_key)" />
            </button>
          </div>
          <div v-if="formData.use_custom_key" class="mt-3 border-t border-edge pt-3">
            <input
              :value="formData.custom_key"
              type="text"
              class="input font-mono text-[12.5px]"
              :placeholder="t('keys.customKeyPlaceholder')"
              :class="{ 'border-red-500 focus:ring-red-500/30': customKeyError }"
              @input="patch('custom_key', ($event.target as HTMLInputElement).value)"
            />
            <p v-if="customKeyError" class="mt-1.5 text-[12px] font-medium text-red-700 dark:text-red-300">
              {{ customKeyError }}
            </p>
          </div>
        </div>

        <!-- Rate Limit -->
        <div class="rounded-xl border border-edge bg-surface p-3.5">
          <div class="flex items-center justify-between gap-3">
            <div>
              <p class="text-[13px] font-semibold text-ink">{{ t('keys.rateLimitSection') }}</p>
              <p class="text-[11.5px] text-ink-3">{{ t('keys.rateLimitHint') }}</p>
            </div>
            <button
              type="button"
              role="switch"
              :aria-checked="formData.enable_rate_limit"
              :aria-label="t('keys.rateLimitSection')"
              :class="switchTrackClass(formData.enable_rate_limit)"
              @click="patch('enable_rate_limit', !formData.enable_rate_limit)"
            >
              <span :class="switchThumbClass(formData.enable_rate_limit)" />
            </button>
          </div>

          <div v-if="formData.enable_rate_limit" class="mt-3 space-y-3 border-t border-edge pt-3">
            <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
              <div>
                <label class="input-label">{{ t('keys.rateLimit5h') }}</label>
                <div class="relative">
                  <span class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-[12.5px] text-ink-3">$</span>
                  <input
                    :value="formData.rate_limit_5h ?? ''"
                    type="number"
                    step="0.01"
                    min="0"
                    class="input pl-6 tabular-nums"
                    placeholder="0"
                    @input="patchNumber('rate_limit_5h', ($event.target as HTMLInputElement).value)"
                  />
                </div>
              </div>
              <div>
                <label class="input-label">{{ t('keys.rateLimit1d') }}</label>
                <div class="relative">
                  <span class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-[12.5px] text-ink-3">$</span>
                  <input
                    :value="formData.rate_limit_1d ?? ''"
                    type="number"
                    step="0.01"
                    min="0"
                    class="input pl-6 tabular-nums"
                    placeholder="0"
                    @input="patchNumber('rate_limit_1d', ($event.target as HTMLInputElement).value)"
                  />
                </div>
              </div>
              <div>
                <label class="input-label">{{ t('keys.rateLimit7d') }}</label>
                <div class="relative">
                  <span class="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-[12.5px] text-ink-3">$</span>
                  <input
                    :value="formData.rate_limit_7d ?? ''"
                    type="number"
                    step="0.01"
                    min="0"
                    class="input pl-6 tabular-nums"
                    placeholder="0"
                    @input="patchNumber('rate_limit_7d', ($event.target as HTMLInputElement).value)"
                  />
                </div>
              </div>
            </div>

            <div
              v-if="isEdit && selectedKey && hasConfiguredRateLimits"
              class="space-y-2 rounded-lg border border-edge bg-surface-2 p-3"
            >
              <div
                v-for="win in editRateWindows"
                :key="win.label"
                class="space-y-1"
              >
                <div class="flex items-center justify-between text-[11.5px] tabular-nums">
                  <span class="font-semibold text-ink-2">{{ win.label }}</span>
                  <span>
                    <strong :class="quotaTextClass(win.used, win.limit)">${{ win.used.toFixed(4) }}</strong>
                    <span class="mx-1 text-ink-3">/</span>
                    <span class="text-ink-2">${{ win.limit.toFixed(2) }}</span>
                  </span>
                </div>
                <div class="h-1.5 w-full overflow-hidden rounded-full bg-surface-3">
                  <div
                    class="h-full rounded-full"
                    :class="quotaBarClass(win.used, win.limit)"
                    :style="{ width: `${Math.min((win.used / win.limit) * 100, 100)}%` }"
                  />
                </div>
              </div>

              <div class="flex justify-end pt-1">
                <button
                  type="button"
                  class="btn btn-secondary btn-sm"
                  @click="emit('resetRateLimit')"
                >
                  <Icon name="refresh" size="xs" />
                  {{ t('keys.resetRateLimitUsage') }}
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- Expiration -->
        <div class="rounded-xl border border-edge bg-surface p-3.5">
          <div class="flex items-center justify-between gap-3">
            <div>
              <p class="text-[13px] font-semibold text-ink">{{ t('keys.expiration') }}</p>
              <p class="text-[11.5px] text-ink-3">{{ t('keys.expirationDateHint') }}</p>
            </div>
            <button
              type="button"
              role="switch"
              :aria-checked="formData.enable_expiration"
              :aria-label="t('keys.expiration')"
              :class="switchTrackClass(formData.enable_expiration)"
              @click="patch('enable_expiration', !formData.enable_expiration)"
            >
              <span :class="switchThumbClass(formData.enable_expiration)" />
            </button>
          </div>

          <div v-if="formData.enable_expiration" class="mt-3 space-y-3 border-t border-edge pt-3">
            <div class="flex flex-wrap gap-1.5">
              <button
                v-for="days in (['7', '30', '90'] as const)"
                :key="days"
                type="button"
                class="rounded-lg border px-2.5 py-1 text-[12px] font-semibold transition-colors duration-150 motion-reduce:transition-none"
                :class="
                  formData.expiration_preset === days
                    ? 'border-primary-500/40 bg-primary-50 text-primary-700'
                    : 'border-edge-strong bg-surface text-ink-2 hover:bg-surface-2 hover:text-ink'
                "
                @click="emit('setExpirationDays', parseInt(days, 10))"
              >
                {{ isEdit ? t('keys.extendDays', { days }) : t('keys.expiresInDays', { days }) }}
              </button>
              <button
                type="button"
                class="rounded-lg border px-2.5 py-1 text-[12px] font-semibold transition-colors duration-150 motion-reduce:transition-none"
                :class="
                  formData.expiration_preset === 'custom'
                    ? 'border-primary-500/40 bg-primary-50 text-primary-700'
                    : 'border-edge-strong bg-surface text-ink-2 hover:bg-surface-2 hover:text-ink'
                "
                @click="patch('expiration_preset', 'custom')"
              >
                {{ t('keys.customDate') }}
              </button>
            </div>

            <div>
              <label class="input-label">{{ t('keys.expirationDate') }}</label>
              <input
                :value="formData.expiration_date"
                type="datetime-local"
                class="input"
                @input="patch('expiration_date', ($event.target as HTMLInputElement).value)"
              />
            </div>

            <div v-if="isEdit && selectedKey?.expires_at" class="text-[12px] tabular-nums text-ink-2">
              <span class="text-ink-3">{{ t('keys.currentExpiration') }}: </span>
              <strong class="font-semibold text-ink">{{ formatDateTime(selectedKey.expires_at) }}</strong>
            </div>
          </div>
        </div>

        <!-- IP Restriction -->
        <div class="rounded-xl border border-edge bg-surface p-3.5">
          <div class="flex items-center justify-between gap-3">
            <div>
              <p class="text-[13px] font-semibold text-ink">{{ t('keys.ipRestriction') }}</p>
              <p class="text-[11.5px] text-ink-3">{{ t('keys.ipWhitelistHint') }}</p>
            </div>
            <button
              type="button"
              role="switch"
              :aria-checked="formData.enable_ip_restriction"
              :aria-label="t('keys.ipRestriction')"
              :class="switchTrackClass(formData.enable_ip_restriction)"
              @click="patch('enable_ip_restriction', !formData.enable_ip_restriction)"
            >
              <span :class="switchThumbClass(formData.enable_ip_restriction)" />
            </button>
          </div>

          <div v-if="formData.enable_ip_restriction" class="mt-3 space-y-3 border-t border-edge pt-3">
            <div>
              <label class="input-label">{{ t('keys.ipWhitelist') }}</label>
              <textarea
                :value="formData.ip_whitelist"
                rows="3"
                class="input font-mono text-[12px]"
                :placeholder="t('keys.ipWhitelistPlaceholder')"
                @input="patch('ip_whitelist', ($event.target as HTMLTextAreaElement).value)"
              />
              <p class="input-hint">{{ t('keys.ipWhitelistHint') }}</p>
            </div>
            <div>
              <label class="input-label">{{ t('keys.ipBlacklist') }}</label>
              <textarea
                :value="formData.ip_blacklist"
                rows="3"
                class="input font-mono text-[12px]"
                :placeholder="t('keys.ipBlacklistPlaceholder')"
                @input="patch('ip_blacklist', ($event.target as HTMLTextAreaElement).value)"
              />
              <p class="input-hint">{{ t('keys.ipBlacklistHint') }}</p>
            </div>
          </div>
        </div>
      </div>
    </form>

    <template #footer>
      <div class="flex justify-end gap-2.5">
        <button type="button" class="btn btn-secondary" @click="emit('close')">
          {{ t('common.cancel') }}
        </button>
        <button
          form="key-form"
          type="submit"
          :disabled="submitting"
          class="btn btn-primary"
          data-tour="key-form-submit"
        >
          <Icon v-if="submitting" name="refresh" size="sm" class="animate-spin" />
          {{
            submitting
              ? t('keys.saving')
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
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import GroupBadge from '@/components/common/GroupBadge.vue'
import GroupOptionItem from '@/components/common/GroupOptionItem.vue'
import { formatDateTime } from '@/utils/format'
import { platformBadgeLightClass } from '@/utils/platformColors'
import { KEY_GROUP_PROVIDER_ICONS, type KeyGroupProvider } from '@/utils/keyGroupProviders'
import type { ApiKey, GroupPlatform, SubscriptionType } from '@/types'

export interface KeyFormData {
  name: string
  group_id: number | null
  status: 'active' | 'inactive'
  use_custom_key: boolean
  custom_key: string
  enable_ip_restriction: boolean
  ip_whitelist: string
  ip_blacklist: string
  enable_quota: boolean
  quota: number | null
  enable_rate_limit: boolean
  rate_limit_5h: number | null
  rate_limit_1d: number | null
  rate_limit_7d: number | null
  enable_expiration: boolean
  expiration_preset: '7' | '30' | '90' | 'custom'
  expiration_date: string
}

export interface KeyFormGroupOption {
  [key: string]: unknown
  value: number
  label: string
  description: string | null
  rate: number
  userRate: number | null
  peakRateEnabled: boolean
  peakStart: string
  peakEnd: string
  peakRateMultiplier: number
  subscriptionType: SubscriptionType
  platform: GroupPlatform
}

const props = defineProps<{
  show: boolean
  isEdit: boolean
  submitting: boolean
  formData: KeyFormData
  selectedKey: ApiKey | null
  createProvider: KeyGroupProvider
  createProviderOptions: Array<{ value: KeyGroupProvider; label: string; count: number }>
  formGroupOptions: KeyFormGroupOption[]
  statusOptions: Array<{ value: string; label: string }>
  groupsCount: number
  customKeyError: string
}>()

const emit = defineEmits<{
  'update:formData': [value: KeyFormData]
  close: []
  submit: []
  selectProvider: [provider: KeyGroupProvider]
  setExpirationDays: [days: number]
  resetQuota: []
  resetRateLimit: []
}>()

const { t } = useI18n()

function patch<K extends keyof KeyFormData>(key: K, value: KeyFormData[K]) {
  emit('update:formData', { ...props.formData, [key]: value })
}

function patchNumber(key: 'quota' | 'rate_limit_5h' | 'rate_limit_1d' | 'rate_limit_7d', raw: string) {
  const trimmed = raw.trim()
  if (!trimmed) {
    patch(key, null)
    return
  }
  const parsed = Number(trimmed)
  patch(key, Number.isFinite(parsed) ? parsed : null)
}

const hasConfiguredRateLimits = computed(() => {
  const k = props.selectedKey
  if (!k) return false
  return k.rate_limit_5h > 0 || k.rate_limit_1d > 0 || k.rate_limit_7d > 0
})

const editRateWindows = computed(() => {
  const k = props.selectedKey
  if (!k) return []
  return [
    { label: t('keys.rateLimit5h'), used: k.usage_5h ?? 0, limit: k.rate_limit_5h },
    { label: t('keys.rateLimit1d'), used: k.usage_1d ?? 0, limit: k.rate_limit_1d },
    { label: t('keys.rateLimit7d'), used: k.usage_7d ?? 0, limit: k.rate_limit_7d }
  ].filter((w) => w.limit > 0)
})

function switchTrackClass(checked: boolean): string {
  return [
    'relative inline-flex h-5 w-9 shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/40 motion-reduce:transition-none',
    checked ? 'bg-primary-600' : 'bg-slate-500/80 dark:bg-slate-600'
  ].join(' ')
}

function switchThumbClass(checked: boolean): string {
  return [
    'pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow-sm ring-1 ring-black/10 transition-transform duration-150 motion-reduce:transition-none',
    checked ? 'translate-x-4' : 'translate-x-0'
  ].join(' ')
}

function quotaTextClass(used: number | undefined, limit: number): string {
  const v = used ?? 0
  if (v >= limit) return 'text-red-700 dark:text-red-300'
  if (v >= limit * 0.8) return 'text-amber-700 dark:text-amber-300'
  return 'text-ink'
}

function quotaBarClass(used: number | undefined, limit: number): string {
  const v = used ?? 0
  if (v >= limit) return 'bg-red-500'
  if (v >= limit * 0.8) return 'bg-amber-500'
  return 'bg-primary-500'
}
</script>

<style scoped>
.drawer-select :deep(.select-trigger) {
  border-radius: 10px;
  padding: 0.5rem 0.875rem;
  min-height: 38px;
  font-size: 0.875rem;
  line-height: 1.25rem;
}
</style>
