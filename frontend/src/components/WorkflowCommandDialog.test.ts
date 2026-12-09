/* eslint-disable vue/one-component-per-file -- Native modal and selector fixtures preserve real Ant Form disabled propagation. */
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createApp, h, nextTick, shallowRef, type App } from 'vue'
import { ApiError } from '../api/client'
import type { RequestDetail, WorkflowTask } from '../api/workflow'
import WorkflowCommandDialog from './WorkflowCommandDialog.vue'
const mocks = vi.hoisted(() => ({ command: vi.fn() }))
vi.mock('../api/workflow', () => ({ command: mocks.command }))
vi.mock('ant-design-vue', async (importOriginal) => {
  const actual = await importOriginal<typeof import('ant-design-vue')>()
  const { defineComponent, h } = await import('vue')
  return {
    ...actual,
    message: { success: vi.fn() },
    Modal: defineComponent({
      props: { open: Boolean },
      setup:
        (props, { slots }) =>
        () =>
          props.open ? h('div', slots.default?.()) : null,
    }),
  }
})
vi.mock('./UserSelect.vue', () => ({ default: { render: () => null } }))
vi.mock('./assets/AssetSelect.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return {
    default: defineComponent({
      emits: ['update:value'],
      setup:
        (_, { emit }) =>
        () =>
          h(
            'button',
            {
              type: 'button',
              'data-asset': '',
              onClick: () =>
                emit('update:value', ['00000000-0000-4000-8000-000000000001']),
            },
            '选择资产',
          ),
    }),
  }
})
let app: App
let root: HTMLDivElement
async function settle() {
  await new Promise((resolve) => setTimeout(resolve, 20))
  await nextTick()
}
beforeEach(async () => {
  mocks.command.mockReset()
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
  const operation = shallowRef('')
  app = createApp({
    setup: () => () =>
      h(WorkflowCommandDialog, {
        operation: operation.value,
        detail: {
          request: { id: 'request', version: 3, department_id: 'department' },
        } as RequestDetail,
        task: { id: 'task', version: 2, name: '运维处理' } as WorkflowTask,
      }),
  })
  app.mount(root)
  operation.value = 'deliver'
  await settle()
})
afterEach(() => {
  app.unmount()
  root.remove()
  vi.unstubAllGlobals()
})
function save() {
  const buttons = [...root.querySelectorAll('button')]
  buttons.at(-1)!.click()
}
async function fill() {
  root.querySelector<HTMLButtonElement>('[data-asset]')!.click()
  for (const field of [...root.querySelectorAll('textarea')].slice(0, 5)) {
    field.value = '真实配置与说明'
    field.dispatchEvent(new Event('input', { bubbles: true }))
  }
  await nextTick()
}
it('blocks blank delivery before HTTP and keeps fields editable', async () => {
  save()
  await settle()
  expect(mocks.command).not.toHaveBeenCalled()
  expect(root.textContent).toContain('请填写配置与交付摘要')
  expect(root.textContent).toContain('请填写备份说明')
  expect(root.querySelector('textarea')!.disabled).toBe(false)
})
it('unlocks a definite field rejection and uses a new key after editing', async () => {
  mocks.command
    .mockRejectedValueOnce(
      new ApiError('INVALID_INPUT', '输入无效', '', {
        'manifest.backup': '请确认备份说明',
      }),
    )
    .mockResolvedValue({})
  await fill()
  save()
  await settle()
  expect(root.textContent).toContain('请确认备份说明')
  expect(root.querySelector('textarea')!.disabled).toBe(false)
  const first = mocks.command.mock.calls[0]![2]
  const backup = root.querySelectorAll('textarea')[3]!
  backup.value = '更新备份说明'
  backup.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  save()
  await settle()
  const second = mocks.command.mock.calls[1]![2]
  expect(second.idempotency_key).not.toBe(first.idempotency_key)
  expect(second.manifest.backup).toBe('更新备份说明')
})
it('retries an uncertain result with identical immutable payload and key', async () => {
  mocks.command
    .mockRejectedValueOnce(new Error('网络超时'))
    .mockResolvedValue({})
  await fill()
  save()
  await settle()
  expect(root.querySelector('textarea')!.disabled).toBe(true)
  expect(root.textContent).toContain('重试同一操作')
  save()
  await settle()
  expect(mocks.command.mock.calls[1]![2]).toEqual(
    mocks.command.mock.calls[0]![2],
  )
})

it('shows preflight guidance when there is no matching form control', async () => {
  mocks.command.mockRejectedValueOnce(
    new ApiError('INVALID_INPUT', '校验失败', '', {
      template: '请配置个人申请审批模板',
    }),
  )
  await fill()
  save()
  await settle()
  expect(root.textContent).toContain('请配置个人申请审批模板')
  expect(root.querySelector('textarea')!.disabled).toBe(false)
})
