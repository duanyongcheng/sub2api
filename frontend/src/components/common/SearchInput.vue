<template>
  <div class="relative w-full">
    <div
      class="pointer-events-none absolute inset-y-0 left-0 flex items-center"
      :class="size === 'sm' ? 'pl-2.5' : 'pl-3'"
    >
      <Icon name="search" :size="size === 'sm' ? 'sm' : 'md'" class="text-ink-3" />
    </div>
    <input
      v-model="searchValue"
      type="text"
      class="input"
      :class="size === 'sm' ? '!h-[34px] !rounded-field !py-0 !pl-8 !pr-3 !text-[12.5px]' : 'pl-10'"
      :placeholder="placeholder"
    />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useDebounceFn } from '@vueuse/core'
import Icon from '@/components/icons/Icon.vue'

const props = withDefaults(defineProps<{
  modelValue: string
  placeholder?: string
  debounceMs?: number
  size?: 'md' | 'sm'
}>(), {
  placeholder: 'Search...',
  debounceMs: 300,
  size: 'md'
})

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
  (e: 'search', value: string): void
}>()

const debouncedEmitSearch = useDebounceFn((value: string) => {
  emit('search', value)
}, props.debounceMs)

const searchValue = computed({
  get: () => props.modelValue,
  set: (value: string) => {
    emit('update:modelValue', value)
    debouncedEmitSearch(value)
  }
})
</script>
