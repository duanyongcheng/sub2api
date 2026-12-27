import { computed, ref, watch } from 'vue'
import { getIQDetectionPublicOverview, listIQDetectionPublicRuns, isIQDetectionNotPublicError } from './publicApi'
import { pickPublicArtifactHtml, resolvePublicBenchmarks, resolvePublicGroupBenchmarks, runTimestamp } from './publicMeta'
import type { IQDetectionPublicOverview, IQDetectionPublicRun, VerificationMap } from './publicTypes'
import { useIQDetectionVisibility } from './useIQDetectionVisibility'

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
      const jobs: number[] = []
      for (const group of result.groups) {
        const benchmarks = resolvePublicGroupBenchmarks(group, fallback)
        const latest = group.latest_runs_by_benchmark.dubias_fingerprint
        data[group.group_id] = { group, benchmarks, runs: latest ? [latest] : [] }
        if (benchmarks.includes('dubias_fingerprint')) jobs.push(group.group_id)
      }
      overview.value = result
      verifications.value = data
      let cursor = 0
      const worker = async () => {
        while (!signal.aborted && cursor < jobs.length) {
          const id = jobs[cursor++]
          const entry = verifications.value[id]
          try {
            const page = await listIQDetectionPublicRuns({
              group_id: id, benchmark_type: 'dubias_fingerprint', page_size: 18
            }, signal)
            if (signal.aborted) return
            const runs = page.items.filter(run => run.group_id === id && run.benchmark_type === 'dubias_fingerprint')
            if (runs.length) entry.runs = runs.sort((a, b) => Date.parse(runTimestamp(b)) - Date.parse(runTimestamp(a))).slice(0, 18)
          } catch (err) {
            if (signal.aborted) return
            if (isIQDetectionNotPublicError(err)) throw err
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
