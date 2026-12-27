<template>
  <AppLayout>
    <div class="min-w-0 space-y-4 pb-8">
      <p
        v-if="probeListState === 'loading'"
        class="text-sm text-ink-3"
        role="status"
        data-testid="probe-list-loading"
      >
        {{ t('channelMonitorV2.statusTabs.probesLoading') }}
      </p>
      <div
        v-else-if="probeListState === 'error'"
        class="strip strip-bad"
        role="alert"
        data-testid="probe-list-error"
      >
        <span>{{ t('channelMonitorV2.statusTabs.probesLoadError') }}</span>
        <button
          type="button"
          class="btn btn-secondary btn-sm ml-auto"
          data-testid="probe-list-retry"
          @click="refreshProbeCount"
        >
          {{ t('common.tryAgain') }}
        </button>
      </div>
      <div v-if="failed" class="strip strip-bad" role="alert">
        {{ t('iqDetection.public.states.errorTitle') }}
        <button class="btn btn-secondary btn-sm ml-auto" @click="refreshVerification">{{ t('common.tryAgain') }}</button>
      </div>
      <div
        v-if="showTabs"
        class="tabs inline-flex max-w-full flex-wrap"
        role="tablist"
        :aria-label="t('channelMonitorV2.statusTabs.aria')"
        data-testid="status-tabs"
      >
        <button
          v-for="tab in availableTabs"
          :key="tab.value"
          type="button"
          role="tab"
          class="tab"
          :class="activeTab === tab.value ? 'tab-active' : ''"
          :aria-selected="activeTab === tab.value"
          :data-status-tab="tab.value"
          @click="activeTab = tab.value"
        >
          {{ t(tab.labelKey) }}
        </button>
      </div>

      <IQDetectionPublicGallery v-if="activeTab === 'gallery' && pelicanGalleryRuns.length" :runs="pelicanGalleryRuns" />
      <ServiceStatusView v-else-if="activeTab === 'traffic' && trafficAvailable" embedded
        :verifications="verifications" @verify-details="selectedGroup = $event" @refresh="refreshAll" />
      <IQDetectionPublicView v-else-if="verificationOnly" embedded
        :verifications="overview || failed ? verifications : undefined" @verify-details="selectedGroup = $event" @refresh="refreshAll" />
      <ChannelStatusV1View v-else-if="probesEnabled" embedded :verifications="verifications"
        @verify-details="selectedGroup = $event" @loaded="updateProbeCount" @refresh="refreshVerification" />
      <p v-else class="text-sm text-ink-3" role="status">{{ t('channelMonitorV2.statusTabs.noSources') }}</p>
      <GroupVerificationPublicDrawer v-if="selectedGroup && verifications[selectedGroup]"
        :verification="verifications[selectedGroup]" @close="selectedGroup = null" @gallery="openGallery" />
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import { isChannelMonitorProbesEnabled, isChannelMonitorV2Mode } from '@/utils/featureFlags'
import * as monitorApi from '@/api/channelMonitor'
import ChannelStatusV1View from './ChannelStatusV1View.vue'
import ServiceStatusView from './ServiceStatusView.vue'

import { useGroupVerifications } from '@/features/iq-detection/user/useGroupVerifications'
import IQDetectionPublicView from '@/features/iq-detection/user/IQDetectionPublicView.vue'
import IQDetectionPublicGallery from '@/features/iq-detection/user/IQDetectionPublicGallery.vue'
import GroupVerificationPublicDrawer from '@/features/iq-detection/user/GroupVerificationPublicDrawer.vue'

type StatusTab = 'traffic' | 'probes' | 'verification' | 'gallery'
const { iqDetectionPublic, overview, verifications, failed, pelicanGalleryRuns, refreshVerification } = useGroupVerifications()
const selectedGroup = ref<number | null>(null)
watch(verifications, data => {
  if (selectedGroup.value && !data[selectedGroup.value]) selectedGroup.value = null
})

function openGallery() {
  selectedGroup.value = null
  activeTab.value = 'gallery'
}

function refreshAll() {
  refreshVerification()
  void refreshProbeCount()
}

const { t } = useI18n()
const activeTab = ref<StatusTab>(isChannelMonitorV2Mode() ? 'traffic' : 'probes')
const probeCount = ref<number | null>(null)
const probeListState = ref<'idle' | 'loading' | 'success' | 'error'>('idle')
let probeController: AbortController | null = null
let probeRequest: Promise<void> | null = null
let disposed = false

// The passive view needs the V2 aggregator, which only runs in v2 mode.
const trafficAvailable = computed(() => isChannelMonitorV2Mode())
const probesEnabled = computed(() => isChannelMonitorProbesEnabled())
// Probes are an independent switch. The tab appears once the site actually has
// at least one probe: an empty tab would only puzzle users, and the count is
// unknown until fetched, so stay hidden meanwhile.
const probesAvailable = computed(
  () => probesEnabled.value && (probeCount.value ?? 0) > 0
)

const verificationOnly = computed(() => iqDetectionPublic.value && !trafficAvailable.value && !probesAvailable.value)
const availableTabs = computed(() => {
  const tabs: { value: StatusTab; labelKey: string }[] = []
  if (trafficAvailable.value) tabs.push({ value: 'traffic', labelKey: 'channelMonitorV2.statusTabs.traffic' })
  if (probesAvailable.value) tabs.push({ value: 'probes', labelKey: 'channelMonitorV2.statusTabs.probes' })
  if (verificationOnly.value) tabs.push({ value: 'verification', labelKey: 'iqDetection.fingerprint.verify' })
  if (iqDetectionPublic.value && pelicanGalleryRuns.value.length) {
    tabs.push({ value: 'gallery', labelKey: 'iqDetection.public.gallery.tabTitle' })
  }
  return tabs
})
const showTabs = computed(() => availableTabs.value.length > 1)

// Keep the selection valid when a tab disappears (e.g. probes were removed).
watch(availableTabs, (tabs) => {
  if (tabs.length && !tabs.some((tab) => tab.value === activeTab.value)) {
    activeTab.value = tabs[0].value
  }
}, { immediate: true })

function cancelProbeRequest() {
  probeController?.abort()
  probeController = null
  probeRequest = null
}

function refreshProbeCount(): Promise<void> {
  if (disposed || !probesEnabled.value || (!trafficAvailable.value && !iqDetectionPublic.value)) return Promise.resolve()
  if (probeRequest) return probeRequest
  const controller = new AbortController()
  probeController = controller
  const current = () => !disposed && probeController === controller && !controller.signal.aborted
  probeListState.value = 'loading'
  const request = monitorApi
    .list({ signal: controller.signal })
    .then((result) => {
      if (!current()) return
      probeCount.value = result.items?.length ?? 0
      probeListState.value = 'success'
    })
    .catch(() => {
      if (current()) probeListState.value = 'error'
    })
    .finally(() => {
      if (!current()) return
      probeController = null
      probeRequest = null
    })
  probeRequest = request
  return request
}

// The probe view already fetches this list; reuse its successful result.
function updateProbeCount(count: number) {
  if (disposed || !probesEnabled.value) return
  cancelProbeRequest()
  probeCount.value = count
  probeListState.value = 'success'
}

watch([probesEnabled, trafficAvailable, iqDetectionPublic], ([enabled, traffic, visible]) => {
  cancelProbeRequest()
  probeListState.value = 'idle'
  if (!enabled) probeCount.value = null
  else if (traffic || visible) void refreshProbeCount()
}, { immediate: true, flush: 'sync' })

onBeforeUnmount(() => {
  disposed = true
  cancelProbeRequest()
})
</script>
