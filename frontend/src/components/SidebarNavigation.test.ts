/* eslint-disable vue/one-component-per-file -- Route and app harnesses exercise the real sidebar with Vue Router. */
import {
  createApp,
  defineComponent,
  h,
  nextTick,
  shallowRef,
  type App,
} from 'vue'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'
import { afterEach, expect, it } from 'vitest'
import SidebarNavigation from './SidebarNavigation.vue'
import { navigationGroups } from '../navigation'
let app: App | undefined, root: HTMLDivElement, router: Router
const capabilities = shallowRef<string[]>([])
async function mount(path: string, allowed: string[]) {
  capabilities.value = allowed
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component: defineComponent({ render: () => null }) },
      ...navigationGroups
        .flatMap((group) => group.children)
        .map((entry) => ({
          path: entry.path,
          component: defineComponent({ render: () => null }),
        })),
    ],
  })
  await router.push(path)
  await router.isReady()
  root = document.createElement('div')
  document.body.appendChild(root)
  app = createApp({
    render: () => h(SidebarNavigation, { capabilities: capabilities.value }),
  })
  app.use(router)
  app.mount(root)
  await nextTick()
}
afterEach(() => {
  app?.unmount()
  root?.remove()
})
function button(name: string) {
  return [...root.querySelectorAll<HTMLButtonElement>('button')].find(
    (button) => button.textContent?.includes(name),
  )!
}
it('shows only authorized children, hides empty groups and opens the active group', async () => {
  await mount('/assets', ['cmdb.asset.read', 'notification.read'])
  expect(
    [...root.querySelectorAll('section')].map((section) =>
      section.getAttribute('aria-label'),
    ),
  ).toEqual(['资产管理', '系统管理'])
  expect(
    [...root.querySelectorAll('a')].map((link) => link.getAttribute('href')),
  ).toEqual(['/', '/assets', '/notifications'])
  expect(button('资产管理').getAttribute('aria-expanded')).toBe('true')
  expect(
    root.querySelector('a[aria-current="page"]')?.getAttribute('href'),
  ).toBe('/assets')
  expect(button('系统管理').getAttribute('aria-expanded')).toBe('false')
})
it('supports collapse and expands the destination group on direct navigation and browser back', async () => {
  await mount('/assets', ['cmdb.asset.read', 'request.read'])
  button('资产管理').click()
  await nextTick()
  expect(button('资产管理').getAttribute('aria-expanded')).toBe('false')
  await router.push('/requests')
  await nextTick()
  expect(button('审批流程').getAttribute('aria-expanded')).toBe('true')
  expect(
    root.querySelector('a[aria-current="page"]')?.getAttribute('href'),
  ).toBe('/requests')
  await router.push('/assets/')
  await nextTick()
  expect(button('资产管理').getAttribute('aria-expanded')).toBe('true')
  expect(
    root.querySelector('a[aria-current="page"]')?.getAttribute('href'),
  ).toBe('/assets')
  await new Promise<void>((resolve) => {
    const stop = router.afterEach(() => {
      stop()
      resolve()
    })
    router.back()
  })
  await nextTick()
  expect(
    root.querySelector('a[aria-current="page"]')?.getAttribute('href'),
  ).toBe('/requests')
  expect(button('审批流程').getAttribute('aria-expanded')).toBe('true')
})
it('removes revoked groups and does not treat a write permission as read access', async () => {
  await mount('/users', ['iam.user.read', 'iam.role.read'])
  capabilities.value = ['cmdb.asset.create']
  await nextTick()
  expect(root.querySelectorAll('section')).toHaveLength(0)
  expect(
    [...root.querySelectorAll('a')].map((link) => link.getAttribute('href')),
  ).toEqual(['/'])
})
