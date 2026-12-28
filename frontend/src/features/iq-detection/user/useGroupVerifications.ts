import { computed, ref, watch } from 'vue'
import { getIQDetectionPublicOverview, listIQDetectionPublicRuns, isIQDetectionNotPublicError } from './publicApi'
import {
  pickPublicArtifactHtml,
  resolvePublicBenchmarks,
  resolvePublicFingerprintModels,
  resolvePublicGroupBenchmarks,
  runTimestamp
} from './publicMeta'
import type {
  IQDetectionPublicOverview,
  IQDetectionPublicRun,
  PublicGroupVerificationData,
  VerificationMap
} from './publicTypes'
import { useIQDetectionVisibility } from './useIQDetectionVisibility'

const SLOT_COUNT = 18

function newestFirst(runs: IQDetectionPublicRun[]): IQDetectionPublicRun[] {
  return [...runs].sort((a, b) => Date.parse(runTimestamp(b)) - Date.parse(runTimestamp(a)))
}

/** Re-merge per-model histories into the aggregate newest-first list. */
function mergeModelRuns(entry: PublicGroupVerificationData) {
  if (!entry.models?.length) return
  const merged = newestFirst(entry.models.flatMap((item) => item.runs))
  if (merged.length) entry.runs = merged
}

export function useGroupVerifications() {
  const { iqDetectionPublic, setIQDetectionVisibility } = useIQDetectionVisibility()
  const overview = ref<IQDetectionPublicOverview | null>(null)
  const verifications = ref<VerificationMap>({})
  const failed = ref(false)
  const revision = ref(0)
  let loading = false
  const pelicanGalleryRuns = computed(() => Object.values(verifications.value)
    .map(data => data.group.latest_runs_by_benchmark.pelican_svg)
    .filter((run): run is IQDetectionPublicRun => !!pickPublicArtifactHtml(run)))

  watch([iqDetectionPublic, revision], async ([visible], _, onCleanup) => {
    failed.value = false
    loading = visible
    if (!visible) {
      overview.value = null
      verifications.value = {}
      return
    }
    const controller = new AbortController()
    onCleanup(() => controller.abort())
    const { signal } = controller
    try {
      const result = await getIQDetectionPublicOverview(signal)
      if (signal.aborted) return
      const fallback = resolvePublicBenchmarks(result)
      const data: VerificationMap = {}
      const jobs: Array<{ id: number; model?: string }> = []
      for (const group of result.groups) {
        const benchmarks = resolvePublicGroupBenchmarks(group, fallback)
        const latest = group.latest_runs_by_benchmark.dubias_fingerprint
        const entry: PublicGroupVerificationData = { group, benchmarks, runs: latest ? [latest] : [] }
        const models = resolvePublicFingerprintModels(group)
        if (models.length > 0) {
          const latestByModel = group.latest_runs_by_benchmark_model?.dubias_fingerprint ?? {}
          entry.models = models.map((model) => ({ model, runs: latestByModel[model] ? [latestByModel[model]] : [] }))
          mergeModelRuns(entry)
        }
        data[group.group_id] = entry
        if (!benchmarks.includes('dubias_fingerprint')) continue
        if (models.length === 0) jobs.push({ id: group.group_id })
        else models.forEach((model) => jobs.push({ id: group.group_id, model }))
      }
      overview.value = result
      verifications.value = data
      let cursor = 0
      const worker = async () => {
        while (!signal.aborted && cursor < jobs.length) {
          const { id, model } = jobs[cursor++]
          const entry = verifications.value[id]
          const slot = model ? entry.models?.find((item) => item.model === model) : undefined
          try {
            const page = await listIQDetectionPublicRuns({
              group_id: id, benchmark_type: 'dubias_fingerprint', page_size: SLOT_COUNT, ...(model ? { model } : {})
            }, signal)
            if (signal.aborted) return
            const runs = page.items.filter(run => run.group_id === id && run.benchmark_type === 'dubias_fingerprint' &&
              (!model || run.requested_model === model))
            if (!runs.length) continue
            const sorted = newestFirst(runs).slice(0, SLOT_COUNT)
            if (slot) {
              slot.runs = sorted
              mergeModelRuns(entry)
            } else {
              entry.runs = sorted
            }
          } catch (err) {
            if (signal.aborted) return
            if (isIQDetectionNotPublicError(err)) throw err
            if (slot) slot.historyFailed = true
            entry.historyFailed = true
          }
        }
      }
      await Promise.all(Array.from({ length: Math.min(4, jobs.length) }, worker))
    } catch (err) {
      if (signal.aborted) return
      controller.abort()
      if (isIQDetectionNotPublicError(err)) setIQDetectionVisibility(false)
      else failed.value = true
    } finally {
      if (!signal.aborted || failed.value) loading = false
    }
  }, { immediate: true })

  function refreshVerification() {
    if (iqDetectionPublic.value && !loading) revision.value++
  }
  return { iqDetectionPublic, overview, verifications, failed, pelicanGalleryRuns, refreshVerification }
}
