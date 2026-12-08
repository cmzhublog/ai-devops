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
