import { apiClient } from '@/api/client'
import { adminAPI } from '@/api/admin'
import type { AdminGroup, PaginatedResponse } from '@/types'
import { isIQDetectionSupportedPlatform } from './platformModels'
import type {
  IQDetectionGroupAccount,
  IQDetectionGroupModelsResponse,
  IQDetectionConfig,
  IQDetectionConfigUpdate,
  IQDetectionOverview,
  IQDetectionQuarantineLog,
  IQDetectionQuarantineLogListParams,
  IQDetectionRun,
  IQDetectionRunBatchResult,
  IQDetectionRunListParams,
  IQDetectionRunNowInput
} from './types'

const RUN_NOW_TIMEOUT_MS = 900_000
const GROUP_CATALOG_PAGE_SIZE = 1000

export async function getIQDetectionConfig(signal?: AbortSignal): Promise<IQDetectionConfig> {
  const { data } = await apiClient.get<IQDetectionConfig>('/admin/iq-detection/config', {
    signal
  })
  return data
}

export async function updateIQDetectionConfig(
  payload: IQDetectionConfigUpdate
): Promise<IQDetectionConfig> {
  const { data } = await apiClient.put<IQDetectionConfig>('/admin/iq-detection/config', payload)
  return data
}

export async function getIQDetectionOverview(signal?: AbortSignal): Promise<IQDetectionOverview> {
  const { data } = await apiClient.get<IQDetectionOverview>('/admin/iq-detection/overview', {
    signal
  })
  return data
}

export async function listIQDetectionRuns(
  params: IQDetectionRunListParams = {},
  signal?: AbortSignal
): Promise<PaginatedResponse<IQDetectionRun>> {
  const cleanParams: Record<string, unknown> = {
    page: params.page ?? 1,
    page_size: params.page_size ?? 20
  }
  if (params.group_id && params.group_id > 0) {
    cleanParams.group_id = params.group_id
  }
  if (params.verdict) {
    cleanParams.verdict = params.verdict
  }
  if (params.benchmark_type) {
    cleanParams.benchmark_type = params.benchmark_type
  }
  if (params.model?.trim()) {
    cleanParams.model = params.model.trim()
  }
  const { data } = await apiClient.get<PaginatedResponse<IQDetectionRun>>(
    '/admin/iq-detection/runs',
    {
      params: cleanParams,
      signal
    }
  )
  return data
}

export async function listIQDetectionQuarantineLogs(
  params: IQDetectionQuarantineLogListParams = {},
  signal?: AbortSignal
): Promise<PaginatedResponse<IQDetectionQuarantineLog>> {
  const { data } = await apiClient.get<PaginatedResponse<IQDetectionQuarantineLog>>(
    '/admin/iq-detection/quarantine-logs',
    {
      params: {
        page: params.page ?? 1,
        page_size: Math.min(100, Math.max(1, params.page_size ?? 20)),
        ...(params.status && { status: params.status }),
        ...(params.trigger_reason && { trigger_reason: params.trigger_reason })
      },
      signal
    }
  )
  return data
}

export async function listIQDetectionGroupAccounts(groupId: number, signal?: AbortSignal) {
  const { data } = await apiClient.get<IQDetectionGroupAccount[]>(
    `/admin/iq-detection/groups/${groupId}/accounts`, { signal }
  )
  return data
}

export async function listIQDetectionGroupModels(groupId: number, signal?: AbortSignal) {
  const { data } = await apiClient.get<IQDetectionGroupModelsResponse>(
    `/admin/iq-detection/groups/${groupId}/models`, { signal }
  )
  return data
}

type LogActionResult = { log: IQDetectionQuarantineLog; recovered: boolean }

export async function recheckIQDetectionQuarantineLog(id: number) {
  const { data } = await apiClient.post<LogActionResult>(
    `/admin/iq-detection/quarantine-logs/${id}/recheck`, undefined, { timeout: RUN_NOW_TIMEOUT_MS }
  )
  return data
}

export async function recoverIQDetectionQuarantineLog(id: number) {
  const { data } = await apiClient.post<LogActionResult>(`/admin/iq-detection/quarantine-logs/${id}/recover`)
  return data
}

export async function runIQDetectionNow(
  input: IQDetectionRunNowInput = {}
): Promise<IQDetectionRunBatchResult> {
  const { data } = await apiClient.post<IQDetectionRunBatchResult>(
    '/admin/iq-detection/run',
    input,
    {
      timeout: RUN_NOW_TIMEOUT_MS
    }
  )
  return data
}

/**
 * 分页拉取全部支持智商检测的具体 LLM 平台分组（排除 composite 与 typesafe，含未启用分组），
 * 遵循 .trellis/spec/frontend/groups-workspace.md 目录规范。
 */
export async function fetchAllIQDetectionGroups(signal?: AbortSignal): Promise<AdminGroup[]> {
  // Validate the unfiltered catalogue before deciding that a saved group has disappeared.
  for (let attempt = 0; attempt < 3; attempt++) {
    const collected = new Map<number, AdminGroup>()
    let pageSize = GROUP_CATALOG_PAGE_SIZE
    let pages = 1
    let total = 0
    for (let page = 1; page <= pages; page++) {
      signal?.throwIfAborted()
      const resp = await adminAPI.groups.list(
        page,
        pageSize,
        { kind: 'all', sort_by: 'sort_order', sort_order: 'asc' },
        { signal }
      )
      signal?.throwIfAborted()
      if (resp.page_size > 0) pageSize = resp.page_size
      pages = resp.pages
      total = resp.total
      for (const group of resp.items) collected.set(group.id, group)
    }
    if (collected.size === total) {
      return Array.from(collected.values()).filter(
        (group) =>
          ((group.kind ?? 'user') === 'user' || group.kind === 'pool') &&
          isIQDetectionSupportedPlatform(group.platform)
      )
    }
  }
  throw new Error('Incomplete IQ detection group catalogue')
}

/** @deprecated 请改用 fetchAllIQDetectionGroups。 */
export const fetchAllOpenAIGroups = fetchAllIQDetectionGroups
