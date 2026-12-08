import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, configureSession, request } from './client'

describe('API security boundary', () => {
  beforeEach(() => {
    configureSession('')
    vi.unstubAllGlobals()
  })

  it('sends cookie credentials and CSRF tokens through the central client', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValue(
        new Response(JSON.stringify({ id: 'new-user' }), { status: 201 }),
      )
    vi.stubGlobal('fetch', fetchMock)
    configureSession('session-bound-csrf')
    await request('/users', { method: 'POST', body: '{}' })
    const [path, options] = fetchMock.mock.calls[0] ?? []
    expect(path).toBe('/api/v1/users')
    expect(options.credentials).toBe('same-origin')
    expect(options.redirect).toBe('error')
    expect(options.headers.get('X-CSRF-Token')).toBe('session-bound-csrf')
    expect(options.headers.get('X-Requested-With')).toBe('ai-devops')
  })

  it('clears client identity when an existing session has expired', async () => {
    const expired = vi.fn()
    configureSession('csrf', expired)
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            code: 'UNAUTHORIZED',
            message: '重新登录',
            request_id: 'request-id',
          }),
          { status: 401 },
        ),
      ),
    )
    await expect(request('/me')).rejects.toMatchObject({
      code: 'UNAUTHORIZED',
      requestId: 'request-id',
    })
    expect(expired).toHaveBeenCalledOnce()
  })

  it.each(['PUT', 'DELETE'])(
    'protects %s requests and preserves version preconditions',
    async (method) => {
      const fetchMock = vi
        .fn()
        .mockResolvedValue(new Response(null, { status: 204 }))
      vi.stubGlobal('fetch', fetchMock)
      configureSession('csrf-update')
      await request('/users/user-id', { method, headers: { 'If-Match': '3' } })
      const options = fetchMock.mock.calls[0]?.[1]
      expect(options.headers.get('X-CSRF-Token')).toBe('csrf-update')
      expect(options.headers.get('If-Match')).toBe('3')
      expect(options.credentials).toBe('same-origin')
    },
  )

  it('preserves safe server field errors for inline form feedback', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            code: 'INVALID_INPUT',
            message: '业务负责人必须属于所选部门',
            request_id: 'validation-request',
            field_errors: {
              owner_id: '业务负责人必须属于所选部门',
              ignored: { unexpected: true },
            },
          }),
          { status: 400 },
        ),
      ),
    )
    const failure: unknown = await request('/projects', {
      method: 'POST',
      body: '{}',
    }).catch((cause: unknown) => cause)
    expect(failure).toBeInstanceOf(ApiError)
    if (failure instanceof ApiError) {
      expect(failure.code).toBe('INVALID_INPUT')
      expect(failure.requestId).toBe('validation-request')
      expect(failure.fieldErrors).toEqual({
        owner_id: '业务负责人必须属于所选部门',
      })
    }
  })

  it('rejects plaintext and external API paths before sending credentials', async () => {
    const fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
    await expect(request('//attacker.example')).rejects.toThrow(
      'API path must be relative',
    )
    vi.stubGlobal('window', { location: { protocol: 'http:' } })
    await expect(request('/me')).rejects.toBeInstanceOf(ApiError)
    expect(fetchMock).not.toHaveBeenCalled()
  })
})
