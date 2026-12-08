/* eslint-disable vue/one-component-per-file -- Lightweight layout and route fixtures isolate the application permission boundary. */
import {
  createApp,
  defineComponent,
  h,
  nextTick,
  shallowRef,
  type App,
} from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { afterEach, expect, it, vi } from 'vitest'
import AppRoot from './App.vue'
const session = {
  user: shallowRef({
    id: 'user',
    username: 'reader',
    display_name: '只读用户',
    department_id: 'department',
  }),
  capabilities: shallowRef<string[]>([]),
  loading: shallowRef(false),
  error: shallowRef(''),
  restore: vi.fn(async () => {}),
  signIn: vi.fn(async () => {}),
  signOut: vi.fn(async () => {}),
}
vi.mock('./composables/useSession', () => ({ useSession: () => session }))
vi.mock('./components/WorkspaceLayout.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return {
    default: defineComponent({
      setup:
        (_, { slots }) =>
        () =>
          h('div', slots.default?.()),
    }),
  }
})
let app: App | undefined, root: HTMLDivElement
const mounted = vi.fn()
afterEach(() => {
  app?.unmount()
  root?.remove()
  vi.unstubAllGlobals()
})
it('blocks direct access before mounting a business view, then renders it after permission is granted', async () => {
  mounted.mockReset()
  session.capabilities.value = []
  vi.stubGlobal(
    'matchMedia',
    vi.fn(() => ({
      matches: false,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    })),
  )
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      {
        path: '/',
        component: defineComponent({ render: () => h('p', '工作台') }),
      },
      {
        path: '/users',
        component: defineComponent({
          setup: () => {
            mounted()
            return () => h('p', '已授权的用户页面')
          },
        }),
      },
    ],
  })
  await router.push('/users')
  await router.isReady()
  root = document.createElement('div')
  document.body.appendChild(root)
  app = createApp(AppRoot)
  app.use(router)
  app.mount(root)
  await nextTick()
  expect(root.textContent).toContain('暂无访问权限')
  expect(mounted).not.toHaveBeenCalled()
  session.capabilities.value = ['iam.user.read']
  await nextTick()
  await nextTick()
  expect(root.textContent).toContain('已授权的用户页面')
  expect(mounted).toHaveBeenCalledOnce()
  session.capabilities.value = []
  await nextTick()
  expect(root.textContent).toContain('暂无访问权限')
  expect(root.textContent).not.toContain('已授权的用户页面')
})
