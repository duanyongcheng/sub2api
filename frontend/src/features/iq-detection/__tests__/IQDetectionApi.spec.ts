import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  listIQDetectionGroupAccounts, recheckIQDetectionQuarantineLog, recoverIQDetectionQuarantineLog,
  listIQDetectionGroupModels, fetchAllIQDetectionGroups, listIQDetectionQuarantineLogs, updateIQDetectionConfig } from '../api'
import type { IQDetectionConfigUpdate } from '../types'

const { get, put, list, post } = vi.hoisted(() => ({ post: vi.fn(), get: vi.fn(), put: vi.fn(), list: vi.fn() }))
vi.mock('@/api/client', () => ({ apiClient: { get, put, post } }))
vi.mock('@/api/admin', () => ({ adminAPI: { groups: { list } } }))

beforeEach(() => {
  vi.resetAllMocks()
})

describe('IQ detection admin API', () => {
  it('lists eligible accounts and unwraps both log actions', async () => {
    const accounts = [{ id: 4, name: 'A', type: 'oauth', priority: 10 }]
    const signal = new AbortController().signal
    get.mockResolvedValue({ data: accounts })
    expect(await listIQDetectionGroupAccounts(7, signal)).toEqual(accounts)
    expect(get).toHaveBeenCalledWith('/admin/iq-detection/groups/7/accounts', { signal })
    const result = { log: { id: 5 }, recovered: true }
    post.mockResolvedValue({ data: result })
    expect(await recheckIQDetectionQuarantineLog(5)).toEqual(result)
    expect(await recoverIQDetectionQuarantineLog(5)).toEqual(result)
    expect(post.mock.calls.map(call => call[0])).toEqual([
      '/admin/iq-detection/quarantine-logs/5/recheck', '/admin/iq-detection/quarantine-logs/5/recover'
    ])
  })

  it('lists the group model catalog with the default model', async () => {
    const response = { default_model: 'gpt-5.4', models: ['gpt-5.4', 'custom-model'] }
    const signal = new AbortController().signal
    get.mockResolvedValue({ data: response })
    expect(await listIQDetectionGroupModels(7, signal)).toEqual(response)
    expect(get).toHaveBeenCalledWith('/admin/iq-detection/groups/7/models', { signal })
  })

  it('uses admin-only pagination and omits empty filters', async () => {
    const signal = new AbortController().signal
    const data = { items: [], page: 1, page_size: 20, total: 0, pages: 0 }
    get.mockResolvedValue({ data })
    expect(await listIQDetectionQuarantineLogs({ status: '', trigger_reason: '' }, signal)).toEqual(data)
    expect(get).toHaveBeenCalledWith('/admin/iq-detection/quarantine-logs', {
      signal, params: { page: 1, page_size: 20 }
    })
    const params = { page: 2, page_size: 50, status: 'recovered', trigger_reason: 'manual_quarantine' } as const
    await listIQDetectionQuarantineLogs(params, signal)
    expect(get).toHaveBeenLastCalledWith('/admin/iq-detection/quarantine-logs', { signal, params })
    await listIQDetectionQuarantineLogs({ page_size: 500 })
    expect(get.mock.calls[2][1].params.page_size).toBe(100)
  })

  it('distinguishes omitted fields from null and zero on PUT', async () => {
    const legacy: IQDetectionConfigUpdate = {
      version: 1, enabled: false, interval_minutes: 30, group_ids: [1], model: 'gpt-5.4',
      reasoning_effort: 'high', tests_per_group: 1, last_scheduled_at: null,
      updated_at: '2026-12-16T08:00:00Z', updated_by: null, builtin_prompt: 'test'
    }
    put.mockResolvedValue({ data: legacy })
    await updateIQDetectionConfig(legacy)
    expect(put.mock.calls[0][1]).not.toHaveProperty('quarantine_group_id')
    expect(put.mock.calls[0][1]).not.toHaveProperty('recovery_group_id')
    const cleared = {
      ...legacy, auto_quarantine_enabled: false, quarantine_group_id: null, recovery_group_id: null,
      quarantine_min_available: 0, quarantine_duration_minutes: 180
    }
    await updateIQDetectionConfig(cleared)
    expect(put).toHaveBeenLastCalledWith('/admin/iq-detection/config', cleared)
  })

  it('checks the full catalogue before filtering, retries duplicate pages and follows the server page size', async () => {
    const signal = new AbortController().signal
    const first = Array.from({ length: 1000 }, (_, i) => ({
      id: i + 1,
      platform: 'openai',
      status: 'active',
      ...(i === 0 ? { kind: 'pool' as const } : {})
    }))
    const inactive = { id: 1001, platform: 'openai', status: 'inactive' }
    const unsupported = [{ id: 1002, platform: 'typesafe' }, { id: 1003, platform: 'composite' }]
    const responses = [
      first.slice(0, 500), first.slice(500), [first[999], ...unsupported],
      first.slice(0, 500), first.slice(500), [inactive, ...unsupported]
    ]
    for (const items of responses) {
      list.mockResolvedValueOnce({ items, page_size: 500, total: 1003, pages: 3 })
    }
    expect(await fetchAllIQDetectionGroups(signal)).toEqual([...first, inactive])
    expect(list.mock.calls.map(([page, size]) => [page, size])).toEqual([
      [1, 1000], [2, 500], [3, 500], [1, 1000], [2, 500], [3, 500]
    ])
    for (const [, , filter, options] of list.mock.calls) {
      expect(filter).not.toHaveProperty('status')
      expect(filter).toHaveProperty('kind', 'all')
      expect(options.signal).toBe(signal)
    }
  })

  it('rejects incomplete catalogues after three attempts and never returns an aborted collection', async () => {
    const partial = { items: [{ id: 1, platform: 'openai' }], page_size: 1, total: 2, pages: 1 }
    list.mockResolvedValue(partial)
    await expect(fetchAllIQDetectionGroups()).rejects.toThrow('Incomplete')
    expect(list).toHaveBeenCalledTimes(3)
    const controller = new AbortController()
    list.mockResolvedValueOnce({ ...partial, pages: 2 }).mockImplementationOnce(async () => {
      controller.abort()
      return { ...partial, items: [{ id: 2, platform: 'openai' }], pages: 2 }
    })
    await expect(fetchAllIQDetectionGroups(controller.signal)).rejects.toMatchObject({ name: 'AbortError' })
  })
})
