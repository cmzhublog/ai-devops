import { request } from './client'
import type { components } from './generated/schema'
export type WorkflowTemplate = components['schemas']['WorkflowTemplate']
export type WorkflowTemplateInput =
  components['schemas']['WorkflowTemplateInput']
export type WorkflowNode = components['schemas']['WorkflowNode']
export type RequestDraft = components['schemas']['RequestDraft']
export type WorkflowRequest = components['schemas']['Request']
export type RequestDetail = components['schemas']['RequestDetail']
export type WorkflowTask = components['schemas']['WorkflowTask']
export type WorkflowCommand = components['schemas']['WorkflowCommand']
export type DeliveryManifest = components['schemas']['DeliveryManifest']
export type Notification = components['schemas']['Notification']
export const requestKinds = [
  { value: 'resource', label: '资源申请' },
  { value: 'access', label: '临时访问' },
  { value: 'change', label: '生产变更' },
  { value: 'renewal', label: '资源续期' },
  { value: 'retirement', label: '资产下线' },
  { value: 'transfer', label: '资产转移' },
]
export const stateLabels: Record<string, string> = {
  DRAFT: '草稿',
  IN_APPROVAL: '审批中',
  RETURNED: '已退回',
  REJECTED: '已拒绝',
  APPROVED: '待运维认领',
  FULFILLING: '运维处理中',
  WAITING_ACCEPTANCE: '待开发验收',
  COMPLETED: '已完成',
  CANCELLED: '已取消',
  TERMINATION_PENDING: '待确认终止',
  TERMINATED: '已终止',
}
export const listTemplates = (signal?: AbortSignal) =>
  request<{ items: WorkflowTemplate[] }>('/workflow-templates', { signal })
export const publishTemplate = (
  id: string | undefined,
  input: WorkflowTemplateInput,
) =>
  request<{ id: string }>(
    id ? `/workflow-templates/${id}/versions` : '/workflow-templates',
    { method: 'POST', body: JSON.stringify(input) },
  )
export const enableTemplate = (id: string, enabled: boolean) =>
  request<void>(`/workflow-templates/${id}/enabled`, {
    method: 'PUT',
    body: JSON.stringify({ enabled }),
  })
export const listRequests = (
  page: number,
  mine: boolean,
  signal?: AbortSignal,
) =>
  request<{ items: WorkflowRequest[]; total: number }>(
    `/requests?page=${page}&page_size=20&mine=${mine}`,
    { signal },
  )
export const getRequest = (id: string, signal?: AbortSignal) =>
  request<RequestDetail>(`/requests/${id}`, { signal })
export const saveRequest = (id: string | undefined, input: RequestDraft) =>
  request<{ id: string }>(id ? `/requests/${id}` : '/requests', {
    method: id ? 'PUT' : 'POST',
    body: JSON.stringify(input),
  })
export const command = (
  id: string,
  operation: string,
  input: WorkflowCommand,
) =>
  request<{ version: number; replayed: boolean }>(
    `/requests/${id}/commands/${operation}`,
    { method: 'POST', body: JSON.stringify(input) },
  )
export const listNotifications = (signal?: AbortSignal) =>
  request<{ items: Notification[] }>('/notifications', { signal })
export const readNotification = (id: string) =>
  request<void>(`/notifications/${id}/read`, { method: 'POST', body: '{}' })

export type WorkflowConfigurationReport =
  components['schemas']['WorkflowConfigurationReport']
export const validateWorkflowConfiguration = (
  input: WorkflowTemplateInput,
  signal?: AbortSignal,
) =>
  request<WorkflowConfigurationReport>('/workflow-templates/validate', {
    method: 'POST',
    body: JSON.stringify(input),
    signal,
  })
