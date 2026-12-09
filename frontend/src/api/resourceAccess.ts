import { request } from './client'
import type { components } from './generated/schema'
export type ResourceGrant = components['schemas']['ResourceGrant']
export type ResourceGrantInput = components['schemas']['ResourceGrantInput']
export type ResourceKind = 'projects' | 'assets'
export const listResourceGrants = (kind: ResourceKind, id: string) =>
  request<{ items: ResourceGrant[] }>(`/${kind}/${id}/grants`)
export const grantResource = (
  kind: ResourceKind,
  id: string,
  input: ResourceGrantInput,
) =>
  request<{ id: string }>(`/${kind}/${id}/grants`, {
    method: 'POST',
    body: JSON.stringify(input),
  })
export const revokeResource = (kind: ResourceKind, id: string, grant: string) =>
  request<void>(`/${kind}/${id}/grants/${grant}`, { method: 'DELETE' })

export const releasePersonalAsset = (
  id: string,
  input: components['schemas']['ReleasePersonalAssetInput'],
) =>
  request<void>(`/assets/${id}/release-personal`, {
    method: 'POST',
    body: JSON.stringify(input),
  })
