import type { components, operations } from './generated/schema'
import { request } from './client'

export type User = components['schemas']['User']
export type Department = components['schemas']['Department']
export type Role = components['schemas']['Role']
export type UserRecord = components['schemas']['UserRecord']
export type LoginInput = components['schemas']['LoginInput']
export type Session = components['schemas']['Session']
export type CreateUserInput = components['schemas']['CreateUserInput']
export type CreateDepartmentInput =
  components['schemas']['CreateDepartmentInput']
export type UserPage =
  operations['listUsers']['responses'][200]['content']['application/json']

export const login = (input: LoginInput) =>
  request<Session>('/auth/login', {
    method: 'POST',
    body: JSON.stringify(input),
  })
export const logout = () =>
  request<void>('/auth/logout', { method: 'POST', body: '{}' })
export const getMe = () => request<Session>('/me')
export const getCapabilities = () =>
  request<{ items: string[] }>('/me/capabilities')
export const listDepartments = (signal?: AbortSignal) =>
  request<{ items: Department[]; total: number }>('/departments', { signal })
export const listUsers = (page: number, signal?: AbortSignal) =>
  request<UserPage>(`/users?page=${page}&page_size=20`, { signal })
export const listRoles = (signal?: AbortSignal) =>
  request<{ items: Role[] }>('/roles', { signal })
export const createUser = (input: CreateUserInput) =>
  request<User>('/users', { method: 'POST', body: JSON.stringify(input) })
export const createDepartment = (input: CreateDepartmentInput) =>
  request<Department>('/departments', {
    method: 'POST',
    body: JSON.stringify(input),
  })
