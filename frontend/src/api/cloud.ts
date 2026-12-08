import type { components } from './generated/schema'
import { request } from './client'
export type CloudAccount = components['schemas']['CloudAccount']
export type CloudAccountInput = components['schemas']['CloudAccountInput']
export type CloudJob = components['schemas']['CloudJob']
export type CloudDiff = components['schemas']['CloudDiff']
export type CloudPreview = components['schemas']['CloudPreview']
export const listCloudAccounts = (signal?: AbortSignal) =>
  request<{ items: CloudAccount[] }>('/cloud/accounts', { signal })
export const saveCloudAccount = (
  id: string | undefined,
  input: CloudAccountInput,
) =>
  request<{ id: string }>(id ? `/cloud/accounts/${id}` : '/cloud/accounts', {
    method: id ? 'PUT' : 'POST',
    body: JSON.stringify(input),
  })
export const listCloudJobs = (signal?: AbortSignal) =>
  request<{ items: CloudJob[] }>('/cloud/jobs', { signal })
export const enqueueCloudJob = (account_id: string, type_code: string) =>
  request<{ id: string }>('/cloud/jobs', {
    method: 'POST',
    body: JSON.stringify({ account_id, type_code }),
  })
export const getCloudPreview = (
  id: string,
  page: number,
  signal?: AbortSignal,
) => request<CloudPreview>(`/cloud/jobs/${id}/preview?page=${page}`, { signal })
export const applyCloudDiffs = (
  id: string,
  version: number,
  diff_ids: string[],
) =>
  request<void>(`/cloud/jobs/${id}/apply`, {
    method: 'POST',
    body: JSON.stringify({ version, diff_ids }),
  })
export const cancelCloudJob = (job: CloudJob) =>
  request<void>(`/cloud/jobs/${job.id}/cancel`, {
    method: 'POST',
    body: JSON.stringify({ version: job.version }),
  })
export const cloudJobLabels: Record<string, string> = {
  QUEUED: '排队中',
  RUNNING: '拉取中',
  PREVIEW: '待确认差异',
  APPLIED: '已应用',
  FAILED: '失败',
  CANCELLED: '已取消',
}
export const cloudErrors: Record<string, string> = {
  credentials_unavailable:
    '凭据不可用，请检查 AK/SK 或联系管理员检查加密主密钥',
  provider_request_failed: '云 API 请求失败（网络、凭据或 RAM 权限）',
  scope_revoked: '账号已停用或发起人权限已撤销',
  connector_unavailable: '连接器不可用',
  discovery_limit: '超出单轮 5000 条限制',
  lease_exhausted: '多次运行中断，需要新建同步任务',
}
