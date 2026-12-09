/* eslint-disable vue/one-component-per-file -- Test modal preserves real Form behavior. */
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import {
  createApp,
  h,
  nextTick,
  shallowRef,
  type App,
  type ShallowRef,
} from 'vue'
import type { Asset } from '../../api/cmdb'
import AgentPanel from './AgentPanel.vue'
const mocks = vi.hoisted(() => ({
  agent: vi.fn(),
  metrics: vi.fn(),
  create: vi.fn(),
  status: vi.fn(),
  confirm: vi.fn(),
}))
vi.mock('../../api/agents', () => ({
  getAssetAgent: mocks.agent,
  getAgentMetrics: mocks.metrics,
  createEnrollment: mocks.create,
  changeAgentStatus: mocks.status,
}))
vi.mock('ant-design-vue', async (importOriginal) => {
  const actual = await importOriginal<typeof import('ant-design-vue')>()
  const { defineComponent, h } = await import('vue')
  const modal = defineComponent({
    props: { open: Boolean },
    setup:
      (props, { slots }) =>
      () =>
        props.open ? h('div', slots.default?.()) : null,
  })
  Object.assign(modal, { confirm: mocks.confirm })
  return { ...actual, Modal: modal, message: { success: vi.fn() } }
})
let app: App, root: HTMLDivElement
let asset: ShallowRef<Asset | null>
async function settle() {
  await new Promise((resolve) => setTimeout(resolve, 30))
  await nextTick()
}
beforeEach(async () => {
  for (const mock of Object.values(mocks)) mock.mockReset()
  mocks.agent.mockResolvedValue({ agent: null })
  mocks.create.mockResolvedValue({
    token: 'secret-test-token',
    expires_at: '2026-12-10T00:00:00Z',
    protocol: 1,
  })
  vi.stubGlobal(
    'matchMedia',
    vi.fn(() => ({
      matches: false,
      addListener: vi.fn(),
      removeListener: vi.fn(),
    })),
  )
  root = document.createElement('div')
  document.body.append(root)
  asset = shallowRef<Asset | null>(null)
  app = createApp({
    setup: () => () =>
      h(AgentPanel, {
        asset: asset.value,
        capabilities: ['agent.read', 'agent.enroll', 'agent.confirm'],
        onClose: () => {
          asset.value = null
        },
      }),
  })
  app.mount(root)
  asset.value = { id: 'asset', name: '服务器', version: 7 } as Asset
  await settle()
})
afterEach(() => {
  app.unmount()
  root.remove()
  vi.unstubAllGlobals()
})
it('requires a reason and never renders a registration token as page text', async () => {
  root
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
  await settle()
  expect(mocks.create).not.toHaveBeenCalled()
  const input = root.querySelector('input')!
  input.value = '受控安装'
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  root
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
  await settle()
  expect(mocks.create).toHaveBeenCalledWith('asset', {
    version: 7,
    reason: '受控安装',
    allow_rebind: false,
  })
  expect(root.textContent).toContain('下载 enrollment.json')
  expect(root.textContent).not.toContain('secret-test-token')
  asset.value = null
  await settle()
  asset.value = { id: 'other', name: '另一台', version: 1 } as Asset
  await settle()
  expect(root.textContent).not.toContain('下载 enrollment.json')
})
it('does not request monitor data without the separate metrics permission', async () => {
  mocks.agent.mockResolvedValue({
    agent: {
      id: 'registered',
      agent_id: 'agt_test',
      status: 'PENDING',
      version: 2,
      hostname: 'host',
      online: false,
    },
  })
  asset.value = { id: 'new', name: '主机', version: 1 } as Asset
  await settle()
  expect(mocks.metrics).not.toHaveBeenCalled()
  expect(root.textContent).toContain('待确认绑定')
  const input = root.querySelector('input')!
  input.value = '核对来源与主机'
  input.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  const button = [...root.querySelectorAll('button')].find((button) =>
    button.textContent?.includes('核验并确认绑定'),
  )!
  button.click()
  await settle()
  expect(mocks.confirm).toHaveBeenCalledTimes(1)
  await mocks.confirm.mock.calls[0]![0].onOk()
  await settle()
  expect(mocks.status).toHaveBeenCalledWith('new', 'confirm', {
    version: 2,
    reason: '核对来源与主机',
  })
})
