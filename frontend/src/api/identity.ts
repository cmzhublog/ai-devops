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
export const listUsers = (
  page: number,
  signal?: AbortSignal,
  search = '',
  pageSize = 20,
  filter: { departmentId?: string; activeOnly?: boolean } = {},
) =>
  request<UserPage>(
    `/users?page=${page}&page_size=${pageSize}&q=${encodeURIComponent(search)}&department_id=${encodeURIComponent(filter.departmentId ?? '')}&active_only=${filter.activeOnly ?? false}`,
    { signal },
  )
export const listRoles = (signal?: AbortSignal) =>
  request<{ items: Role[] }>('/roles', { signal })
export const createUser = (input: CreateUserInput) =>
  request<User>('/users', { method: 'POST', body: JSON.stringify(input) })
export const createDepartment = (input: CreateDepartmentInput) =>
  request<Department>('/departments', {
    method: 'POST',
    body: JSON.stringify(input),
  })

export type UpdateUserInput = components['schemas']['UpdateUserInput']
export type UpdateDepartmentInput =
  components['schemas']['UpdateDepartmentInput']
export type RoleInput = components['schemas']['RoleInput']
export type Group = components['schemas']['Group']
export type GroupInput = components['schemas']['GroupInput']
export type Binding = components['schemas']['Binding']
export type BindingInput = components['schemas']['BindingInput']
export const getUser = (id: string, signal?: AbortSignal) =>
  request<UserRecord>(`/users/${id}`, { signal })
export const getDepartment = (id: string, signal?: AbortSignal) =>
  request<Department>(`/departments/${id}`, { signal })
export const getRole = (id: string, signal?: AbortSignal) =>
  request<Role>(`/roles/${id}`, { signal })
export const getGroup = (id: string, signal?: AbortSignal) =>
  request<Group>(`/groups/${id}`, { signal })
export const getBinding = (id: string, signal?: AbortSignal) =>
  request<Binding>(`/role-bindings/${id}`, { signal })
export const updateUser = (id: string, input: UpdateUserInput) =>
  request<void>(`/users/${id}`, { method: 'PUT', body: JSON.stringify(input) })
export const updateDepartment = (id: string, input: UpdateDepartmentInput) =>
  request<void>(`/departments/${id}`, {
    method: 'PUT',
    body: JSON.stringify(input),
  })
export const listPermissions = () =>
  request<{ items: string[] }>('/permissions')
export const listGroups = (signal?: AbortSignal) =>
  request<{ items: Group[] }>('/groups', { signal })
export const listBindings = (signal?: AbortSignal) =>
  request<{ items: Binding[] }>('/role-bindings', { signal })
export const saveRole = (id: string | undefined, input: RoleInput) =>
  request<{ id: string }>(id ? `/roles/${id}` : '/roles', {
    method: id ? 'PUT' : 'POST',
    body: JSON.stringify(input),
  })
export const saveGroup = (id: string | undefined, input: GroupInput) =>
  request<{ id: string }>(id ? `/groups/${id}` : '/groups', {
    method: id ? 'PUT' : 'POST',
    body: JSON.stringify(input),
  })
export const saveBinding = (id: string | undefined, input: BindingInput) =>
  request<{ id: string }>(id ? `/role-bindings/${id}` : '/role-bindings', {
    method: id ? 'PUT' : 'POST',
    body: JSON.stringify(input),
  })
const remove = (path: string, version: number) =>
  request<void>(path, {
    method: 'DELETE',
    headers: { 'If-Match': String(version) },
  })
export const deleteUser = (item: UserRecord) =>
  remove(`/users/${item.id}`, item.version)
export const deleteDepartment = (item: Department) =>
  remove(`/departments/${item.id}`, item.version)
export const deleteRole = (item: Role) =>
  remove(`/roles/${item.id}`, item.version)
export const deleteGroup = (item: Group) =>
  remove(`/groups/${item.id}`, item.version)
export const deleteBinding = (item: Binding) =>
  remove(`/role-bindings/${item.id}`, item.version)

export const directoryStatus = () =>
  request<{ enabled: boolean }>('/directory/status')
export const createDirectoryUser = (username: string, department_id: string) =>
  request<User>('/directory/users', {
    method: 'POST',
    body: JSON.stringify({ username, department_id }),
  })
