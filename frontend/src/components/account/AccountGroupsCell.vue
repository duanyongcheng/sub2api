<template>
  <div v-if="(groups && groups.length > 0) || supplySource" class="relative max-w-64 space-y-1">
    <div v-if="supplySource">
      <span
        data-testid="account-supply-source-tag"
        :class="[
          'inline-flex items-center rounded px-1.5 py-0.5 text-[11px] font-semibold whitespace-nowrap',
          supplySource.kind === 'direct'
            ? 'bg-emerald-50 text-emerald-700 ring-1 ring-inset ring-emerald-600/20 dark:bg-emerald-950/40 dark:text-emerald-300 dark:ring-emerald-500/25'
            : 'bg-indigo-50 text-indigo-700 ring-1 ring-inset ring-indigo-600/20 dark:bg-indigo-950/40 dark:text-indigo-300 dark:ring-indigo-500/25'
        ]"
      >
        {{ supplySource.label }}
      </span>
    </div>

    <!-- 限制列宽但不裁切行高，完整显示分组名称和 +N 按钮 -->
    <div v-if="groups && groups.length > 0" class="flex flex-wrap items-center gap-1">
      <GroupBadge
        v-for="group in displayGroups"
        :key="group.id"
        :name="group.name"
        :platform="group.platform"
        :kind="(group as AdminGroup).kind"
        :subscription-type="group.subscription_type"
        :rate-multiplier="group.rate_multiplier"
        :show-rate="false"
        :truncate="false"
        class="min-w-0 max-w-full"
      />
      <!-- 更多数量徽章 -->
      <button
        v-if="hiddenCount > 0"
        ref="moreButtonRef"
        type="button"
        @click.stop="openPopover($event)"
        class="inline-flex items-center gap-0.5 rounded-md px-1.5 py-0.5 text-xs font-medium bg-gray-100 text-gray-600 hover:bg-gray-200 dark:bg-dark-600 dark:text-gray-300 dark:hover:bg-dark-500 transition-colors cursor-pointer whitespace-nowrap"
      >
        <span>+{{ hiddenCount }}</span>
      </button>
    </div>

    <!-- 号池反向供号去向（被哪些用户分组引用） -->
    <div v-if="referencingUserGroups.length > 0" class="flex flex-wrap items-center gap-1">
      <button
        type="button"
        data-testid="account-pool-referencing-groups"
        :title="t('admin.accounts.poolReferencingGroupsHint', { names: referencingUserGroups.map((g) => g.name).join('、') })"
        class="inline-flex max-w-full items-center gap-1 rounded-md border border-dashed border-gray-300 px-1.5 py-0.5 text-[11px] font-medium text-gray-600 transition-colors hover:border-indigo-400 hover:text-indigo-700 dark:border-dark-500 dark:text-gray-300 dark:hover:border-indigo-400 dark:hover:text-indigo-300"
        @click.stop="openPopover($event)"
      >
        <svg
          class="h-3 w-3 shrink-0"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.75"
          stroke-linecap="round"
          stroke-linejoin="round"
          aria-hidden="true"
        >
          <path d="m15 10 5 5-5 5" />
          <path d="M4 4v7a4 4 0 0 0 4 4h12" />
        </svg>
        <span class="min-w-0 truncate">{{ inlineReferencingNames }}</span>
        <span
          v-if="hiddenReferencingCount > 0"
          class="shrink-0 font-semibold tabular-nums text-indigo-600 dark:text-indigo-400"
        >
          +{{ hiddenReferencingCount }}
        </span>
      </button>
    </div>

    <!-- Popover 显示完整列表 -->
    <Teleport to="body">
      <Transition
        enter-active-class="transition duration-150 ease-out"
        enter-from-class="opacity-0 scale-95"
        enter-to-class="opacity-100 scale-100"
        leave-active-class="transition duration-100 ease-in"
        leave-from-class="opacity-100 scale-100"
        leave-to-class="opacity-0 scale-95"
      >
        <div
          v-if="showPopover"
          ref="popoverRef"
          class="fixed z-50 min-w-52 max-w-96 rounded-lg border border-gray-200 bg-white p-3 shadow-lg dark:border-dark-600 dark:bg-dark-800"
          :style="popoverStyle"
        >
          <div class="mb-2 flex items-center justify-between gap-2">
            <span class="text-xs font-medium text-gray-500 dark:text-gray-400">
              {{ t('admin.accounts.groupCountTotal', { count: groups?.length ?? 0 }) }}
            </span>
            <button
              type="button"
              @click="showPopover = false"
              class="rounded p-0.5 text-gray-400 hover:bg-gray-100 hover:text-gray-600 dark:hover:bg-dark-700 dark:hover:text-gray-300"
            >
              <svg class="h-3.5 w-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
                <path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12" />
              </svg>
            </button>
          </div>
          <div v-if="groups && groups.length > 0" class="flex flex-wrap gap-1.5 max-h-48 overflow-y-auto">
            <GroupBadge
              v-for="group in groups"
              :key="group.id"
              :name="group.name"
              :platform="group.platform"
              :kind="(group as AdminGroup).kind"
              :subscription-type="group.subscription_type"
              :rate-multiplier="group.rate_multiplier"
              :show-rate="false"
              :truncate="false"
              class="min-w-0 max-w-full"
            />
          </div>
          <div
            v-if="referencingUserGroups.length > 0"
            class="mt-2.5 border-t border-gray-100 pt-2.5 dark:border-dark-700"
          >
            <div class="mb-1.5 text-[11px] font-medium text-gray-500 dark:text-gray-400">
              {{ t('admin.accounts.poolReferencingGroupsSection') }} ({{ referencingUserGroups.length }})
            </div>
            <div class="flex flex-wrap gap-1.5 max-h-40 overflow-y-auto">
              <GroupBadge
                v-for="refGroup in referencingUserGroups"
                :key="`ref-${refGroup.id}`"
                :name="refGroup.name"
                :platform="refGroup.platform"
                :kind="refGroup.kind"
                :subscription-type="refGroup.subscription_type"
                :rate-multiplier="refGroup.rate_multiplier"
                :show-rate="false"
                :truncate="false"
                class="min-w-0 max-w-full"
              />
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>

    <!-- 点击外部关闭 popover -->
    <div
      v-if="showPopover"
      class="fixed inset-0 z-40"
      @click="showPopover = false"
    />
  </div>
  <span v-else class="text-sm text-gray-400 dark:text-dark-500">-</span>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import GroupBadge from '@/components/common/GroupBadge.vue'
import type { AdminGroup, Group } from '@/types'

export interface AccountGroupSupplySource {
  kind: 'direct' | 'pool'
  label: string
}

interface Props {
  groups: (Group | AdminGroup)[] | null | undefined
  maxDisplay?: number
  supplySource?: AccountGroupSupplySource | null
  referencingGroupsByPoolId?: ReadonlyMap<number, AdminGroup[]> | null
}

const props = withDefaults(defineProps<Props>(), {
  maxDisplay: 4,
  supplySource: null,
  referencingGroupsByPoolId: null
})

const { t } = useI18n()

const moreButtonRef = ref<HTMLElement | null>(null)
const anchorElementRef = ref<HTMLElement | null>(null)
const popoverRef = ref<HTMLElement | null>(null)
const showPopover = ref(false)

const openPopover = (event: MouseEvent) => {
  anchorElementRef.value = (event.currentTarget as HTMLElement | null) ?? moreButtonRef.value
  showPopover.value = !showPopover.value
}

// 显示的分组（最多显示 maxDisplay 个）
const displayGroups = computed(() => {
  if (!props.groups) return []
  if (props.groups.length <= props.maxDisplay) {
    return props.groups
  }
  // 留一个位置给 +N 按钮
  return props.groups.slice(0, props.maxDisplay - 1)
})

// 隐藏的数量
const hiddenCount = computed(() => {
  if (!props.groups) return 0
  if (props.groups.length <= props.maxDisplay) return 0
  return props.groups.length - (props.maxDisplay - 1)
})

const referencingUserGroups = computed<AdminGroup[]>(() => {
  if (!props.groups || !props.referencingGroupsByPoolId) return []
  const seen = new Set<number>()
  const result: AdminGroup[] = []
  for (const group of props.groups) {
    if ((group as AdminGroup).kind !== 'pool') continue
    const refs = props.referencingGroupsByPoolId.get(group.id) ?? []
    for (const refGroup of refs) {
      if (!seen.has(refGroup.id)) {
        seen.add(refGroup.id)
        result.push(refGroup)
      }
    }
  }
  return result
})

const MAX_INLINE_REFERENCING = 2
const inlineReferencingNames = computed(() =>
  referencingUserGroups.value
    .slice(0, MAX_INLINE_REFERENCING)
    .map((g) => g.name)
    .join(' · ')
)
const hiddenReferencingCount = computed(() =>
  Math.max(0, referencingUserGroups.value.length - MAX_INLINE_REFERENCING)
)

// Popover 位置样式
const popoverStyle = computed(() => {
  const anchor = anchorElementRef.value ?? moreButtonRef.value
  if (!anchor) return {}
  const rect = anchor.getBoundingClientRect()
  const viewportHeight = window.innerHeight
  const viewportWidth = window.innerWidth

  let top = rect.bottom + 8
  let left = rect.left

  // 如果下方空间不足，显示在上方
  if (top + 280 > viewportHeight) {
    top = Math.max(8, rect.top - 280)
  }

  // 如果右侧空间不足，向左偏移
  if (left + 384 > viewportWidth) {
    left = Math.max(8, viewportWidth - 392)
  }

  return {
    top: `${top}px`,
    left: `${left}px`
  }
})

// 关闭 popover 的键盘事件
const handleKeydown = (e: KeyboardEvent) => {
  if (e.key === 'Escape') {
    showPopover.value = false
  }
}

onMounted(() => {
  window.addEventListener('keydown', handleKeydown)
})

onUnmounted(() => {
  window.removeEventListener('keydown', handleKeydown)
})
</script>
