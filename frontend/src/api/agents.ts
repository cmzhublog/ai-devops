import { request } from './client'
import type { components } from './generated/schema'
export type Agent = components['schemas']['Agent']
export type MetricSample = components['schemas']['AgentMetricSample']
export type AgentLatest = components['schemas']['AgentLatest']
export type EnrollmentBundle = components['schemas']['AgentEnrollmentBundle']
export const getAssetAgent = async (id: string, signal?: AbortSignal) => {
  const result = await request<{ items: Agent[] }>(`/assets/${id}/agent`, {
    signal,
  })
  return { agent: result.items[0] ?? null }
}
export const getAgentMetrics = (id: string, signal?: AbortSignal) =>
  request<AgentLatest>(`/assets/${id}/agent/metrics`, { signal })
export const createEnrollment = (
  id: string,
  input: components['schemas']['AgentEnrollmentInput'],
) =>
  request<EnrollmentBundle>(`/assets/${id}/agent-enrollments`, {
    method: 'POST',
    body: JSON.stringify(input),
  })
export const changeAgentStatus = (
  id: string,
  action: 'confirm' | 'revoke',
  input: components['schemas']['AgentStatusInput'],
) =>
  request<void>(`/assets/${id}/agent/${action}`, {
    method: 'POST',
    body: JSON.stringify(input),
  })
