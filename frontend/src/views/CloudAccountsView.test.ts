/* eslint-disable vue/one-component-per-file -- Modal stub and app harness exercise the real cloud account form together. */
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, type App } from 'vue'
import CloudAccountsView from './CloudAccountsView.vue'
const mocks = vi.hoisted(() => ({ list: vi.fn(), save: vi.fn() }))
vi.mock('../api/cloud', () => ({
  listCloudAccounts: mocks.list,
  saveCloudAccount: mocks.save,
}))
vi.mock('../api/cmdb', () => ({
  listProjects: vi.fn(async () => ({ items: [] })),
}))
vi.mock('ant-design-vue', async (importOriginal) => {
  const actual = await importOriginal<typeof import('ant-design-vue')>()
  const { defineComponent, h } = await import('vue')
  return {
    ...actual,
    message: { ...actual.message, success: vi.fn() },
    Modal: defineComponent({
      props: { open: Boolean },
      setup:
        (props, { slots }) =>
        () =>
          props.open ? h('div', slots.default?.()) : null,
    }),
  }
})
let app: App, root: HTMLDivElement
beforeEach(() => {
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
  mocks.list.mockResolvedValue({
    items: [
      {
        id: 'account',
        code: 'aliyun-test',
        name: '阿里云测试',
        access_key_id: 'TestAccessKeyID0001',
        has_access_key: true,
        department_id: 'department',
        project_id: 'project',
        environment: 'development',
        region: 'cn-hangzhou',
        enabled: true,
        version: 3,
      },
    ],
  })
  mocks.save.mockReset().mockResolvedValue({ id: 'account' })
  root = document.createElement('div')
  document.body.appendChild(root)
  app = createApp({
    render: () =>
      h(CloudAccountsView, { capabilities: ['cloud.account.manage'] }),
  })
  app.mount(root)
})
afterEach(() => {
  app.unmount()
  root.remove()
  vi.unstubAllGlobals()
})
async function click(text: string) {
  await vi.waitFor(() =>
    expect(
      [...root.querySelectorAll('button')].some((button) =>
        button.textContent?.includes(text),
      ),
    ).toBe(true),
  )
  const button = [...root.querySelectorAll('button')].find((button) =>
    button.textContent?.includes(text),
  )!
  button.click()
  await nextTick()
}
it('never prefills SK and clears a typed secret when the editor is cancelled', async () => {
  await click('编辑 / 停用')
  const secret = root.querySelector<HTMLInputElement>('input[type="password"]')!
  expect(secret.value).toBe('')
  expect(root.textContent).toContain('已加密保存，不回显')
  secret.value = 'TestSecret0000000001'
  secret.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  await click('取 消')
  await click('编辑 / 停用')
  expect(
    root.querySelector<HTMLInputElement>('input[type="password"]')!.value,
  ).toBe('')
})
it('preserves an existing SK on an ordinary account edit by sending an empty secret', async () => {
  await click('编辑 / 停用')
  root
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
  await vi.waitFor(() => expect(mocks.save).toHaveBeenCalledOnce())
  expect(mocks.save).toHaveBeenCalledWith(
    'account',
    expect.objectContaining({
      access_key_id: 'TestAccessKeyID0001',
      access_key_secret: '',
      version: 3,
    }),
  )
})
