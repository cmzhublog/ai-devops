import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, shallowRef, type App } from 'vue'
import DynamicAssetFields from './DynamicAssetFields.vue'
beforeEach(() => {
  vi.stubGlobal(
    'matchMedia',
    vi.fn().mockImplementation(() => ({
      matches: false,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    })),
  )
})
let app: App | undefined
let root: HTMLDivElement | undefined
afterEach(() => {
  app?.unmount()
  root?.remove()
  vi.unstubAllGlobals()
})
describe('model-driven asset form', () => {
  it('renders a new type without changing the form and treats model labels as text', async () => {
    const value = shallowRef<Record<string, unknown>>({})
    root = document.createElement('div')
    document.body.appendChild(root)
    app = createApp({
      setup: () => () =>
        h(DynamicAssetFields, {
          schema: {
            type: 'object',
            required: ['endpoint'],
            properties: {
              endpoint: {
                type: 'string',
                title: '<img src=x onerror=alert(1)>',
                maxLength: 253,
              },
            },
          },
          modelValue: value.value,
          'onUpdate:modelValue': (updated: Record<string, unknown>) => {
            value.value = updated
          },
        }),
    })
    app.mount(root)
    await nextTick()
    const input = root.querySelector('input')
    expect(input).not.toBeNull()
    expect(root.querySelector('img')).toBeNull()
    expect(root.textContent).toContain('<img src=x onerror=alert(1)>')
    input!.value = 'redis.example'
    input!.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    expect(value.value).toEqual({ endpoint: 'redis.example' })
    input!.value = ''
    input!.dispatchEvent(new Event('input', { bubbles: true }))
    await nextTick()
    expect(value.value).toEqual({})
  })
})
