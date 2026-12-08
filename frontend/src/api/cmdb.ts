import type { components } from './generated/schema'
import { request } from './client'
export type AssetType = components['schemas']['AssetType']
export type TypeInput = components['schemas']['TypeInput']
export type Asset = components['schemas']['Asset']
export type AssetInput = components['schemas']['AssetInput']
export type AssetPage = components['schemas']['AssetPage']
export type AssetRevision = components['schemas']['AssetRevision']
export type AssetGroup = components['schemas']['AssetGroup']
export type AssetGroupInput = components['schemas']['AssetGroupInput']
export type RelationType = components['schemas']['RelationType']
export type AssetRelation = components['schemas']['AssetRelation']
export type RelationInput = components['schemas']['RelationInput']
export type IPAddress = components['schemas']['IPAddress']
export type IPInput = components['schemas']['IPInput']
export type Project = components['schemas']['Project']
export type ProjectInput = components['schemas']['ProjectInput']
export type AuditEvent = components['schemas']['AuditEvent']
export const environments = [
  { value: 'development', label: '开发' },
  { value: 'testing', label: '测试' },
  { value: 'staging', label: '预发布' },
  { value: 'production', label: '生产' },
]
export const statuses = [
  { value: 'planned', label: '规划中' },
  { value: 'registered', label: '已登记' },
  { value: 'in_use', label: '使用中' },
  { value: 'maintenance', label: '维护中' },
  { value: 'pending_retirement', label: '待回收' },
  { value: 'retired', label: '已退役' },
]
export const listAssetTypes = (signal?: AbortSignal) =>
  request<{ items: AssetType[] }>('/asset-types', { signal })
export const publishType = (id: string | undefined, input: TypeInput) =>
  request<{ id: string }>(id ? `/asset-types/${id}/versions` : '/asset-types', {
    method: 'POST',
    body: JSON.stringify(input),
  })
export const retireType = (id: string) =>
  request<void>(`/asset-types/${id}`, { method: 'DELETE' })
export const listAssets = (
  query: URLSearchParams,
  signal?: AbortSignal,
  exporting = false,
) =>
  request<AssetPage>(`/assets${exporting ? '/export' : ''}?${query}`, {
    signal,
  })
export const getAsset = (id: string, signal?: AbortSignal) =>
  request<Asset>(`/assets/${id}`, { signal })
export const saveAsset = (id: string | undefined, input: AssetInput) =>
  request<{ id: string }>(id ? `/assets/${id}` : '/assets', {
    method: id ? 'PUT' : 'POST',
    body: JSON.stringify(input),
  })
export const setAssetDeleted = (
  asset: Asset,
  reason: string,
  deleted: boolean,
) =>
  request<void>(`/assets/${asset.id}${deleted ? '' : '/restore'}`, {
    method: deleted ? 'DELETE' : 'POST',
    headers: deleted ? { 'If-Match': String(asset.version) } : {},
    body: JSON.stringify({ reason, version: asset.version }),
  })
export const assetHistory = (id: string, signal?: AbortSignal) =>
  request<{ items: AssetRevision[] }>(`/assets/${id}/history`, { signal })
export const importAssets = (items: AssetInput[]) =>
  request<{ items: string[] }>('/assets/import', {
    method: 'POST',
    body: JSON.stringify({ items }),
  })
export const listAssetGroups = (signal?: AbortSignal) =>
  request<{ items: AssetGroup[] }>('/asset-groups', { signal })
export const saveAssetGroup = (
  id: string | undefined,
  input: AssetGroupInput,
) =>
  request<{ id: string }>(id ? `/asset-groups/${id}` : '/asset-groups', {
    method: id ? 'PUT' : 'POST',
    body: JSON.stringify(input),
  })
export const deleteAssetGroup = (row: AssetGroup) =>
  request<void>(`/asset-groups/${row.id}`, {
    method: 'DELETE',
    headers: { 'If-Match': String(row.version) },
  })
export const listRelationTypes = (signal?: AbortSignal) =>
  request<{ items: RelationType[] }>('/asset-relation-types', { signal })
export const createRelationType = (input: RelationType) =>
  request<{ id: string }>('/asset-relation-types', {
    method: 'POST',
    body: JSON.stringify(input),
  })
export const listRelations = (id: string, signal?: AbortSignal) =>
  request<{ items: AssetRelation[] }>(`/assets/${id}/relations`, { signal })
export const createRelation = (input: RelationInput) =>
  request<{ id: string }>('/asset-relations', {
    method: 'POST',
    body: JSON.stringify(input),
  })
export const deleteRelation = (id: string) =>
  request<void>(`/asset-relations/${id}`, { method: 'DELETE' })
export const listIPs = (signal?: AbortSignal) =>
  request<{ items: IPAddress[] }>('/ip-addresses', { signal })
export const saveIP = (id: string | undefined, input: IPInput) =>
  request<{ id: string }>(id ? `/ip-addresses/${id}` : '/ip-addresses', {
    method: id ? 'PUT' : 'POST',
    body: JSON.stringify(input),
  })
export const deleteIP = (row: IPAddress) =>
  request<void>(`/ip-addresses/${row.id}`, {
    method: 'DELETE',
    headers: { 'If-Match': String(row.version) },
  })
export const listProjects = (signal?: AbortSignal) =>
  request<{ items: Project[] }>('/projects', { signal })
export const saveProject = (id: string | undefined, input: ProjectInput) =>
  request<{ id: string }>(id ? `/projects/${id}` : '/projects', {
    method: id ? 'PUT' : 'POST',
    body: JSON.stringify(input),
  })
export const deleteProject = (row: Project) =>
  request<void>(`/projects/${row.id}`, {
    method: 'DELETE',
    headers: { 'If-Match': String(row.version) },
  })
export const listAudit = (page: number, signal?: AbortSignal) =>
  request<{ items: AuditEvent[]; total: number }>(
    `/audit-events?page=${page}&page_size=20`,
    { signal },
  )
