export class ApiError extends Error {
  constructor(
    public readonly code: string,
    message: string,
    public readonly requestId = '',
    public readonly fieldErrors: Readonly<Record<string, string>> = {},
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

let csrfToken = ''
let onUnauthorized: (() => void) | undefined

export function configureSession(token: string, expired?: () => void) {
  csrfToken = token
  onUnauthorized = expired
}

export async function request<T>(
  path: string,
  options: RequestInit = {},
): Promise<T> {
  if (window.location.protocol !== 'https:')
    throw new ApiError('TLS_REQUIRED', '请通过 HTTPS 访问管理台')
  if (!path.startsWith('/') || path.startsWith('//'))
    throw new Error('API path must be relative')
  const method = options.method ?? 'GET'
  const headers = new Headers(options.headers)
  if (method !== 'GET') {
    headers.set('Content-Type', 'application/json')
    headers.set('X-Requested-With', 'ai-devops')
    if (csrfToken) headers.set('X-CSRF-Token', csrfToken)
  }
  const timeout = AbortSignal.timeout(15000)
  const signal = options.signal
    ? AbortSignal.any([options.signal, timeout])
    : timeout
  const response = await fetch(`/api/v1${path}`, {
    ...options,
    method,
    headers,
    signal,
    credentials: 'same-origin',
    redirect: 'error',
  })
  if (!response.ok) {
    const body: unknown = await response.json().catch(() => null)
    const detail = body && typeof body === 'object' ? body : {}
    const code =
      'code' in detail && typeof detail.code === 'string'
        ? detail.code
        : 'REQUEST_FAILED'
    const message =
      'message' in detail && typeof detail.message === 'string'
        ? detail.message
        : '请求未完成，请稍后重试'
    const id =
      'request_id' in detail && typeof detail.request_id === 'string'
        ? detail.request_id
        : ''
    if (response.status === 401 && path !== '/auth/login') onUnauthorized?.()
    const fields: Record<string, string> = {}
    if (
      'field_errors' in detail &&
      detail.field_errors &&
      typeof detail.field_errors === 'object' &&
      !Array.isArray(detail.field_errors)
    ) {
      for (const [field, value] of Object.entries(detail.field_errors))
        if (typeof value === 'string') fields[field] = value
    }
    throw new ApiError(code, message, id, fields)
  }
  if (response.status === 204) return undefined as T
  return response.json() as Promise<T>
}
