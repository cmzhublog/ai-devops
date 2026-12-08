/* eslint-disable vue/one-component-per-file -- Modal stub and app harness exercise real schedule form validation. */
import { createApp, h, nextTick, shallowRef, type App } from 'vue'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import CloudScheduleForm from './CloudScheduleForm.vue'
import type { CloudSchedule } from '../../api/cloud'
const mocks = vi.hoisted(() => ({ save: vi.fn() }))
vi.mock('../../api/cloud', () => ({ saveCloudSchedule: mocks.save }))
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
let root: HTMLDivElement, app: App | undefined
beforeEach(() => {
  mocks.save.mockReset().mockResolvedValue({ id: 'schedule' })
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
  root = document.createElement('div')
  document.body.appendChild(root)
})
afterEach(() => {
  app?.unmount()
  root.remove()
  vi.unstubAllGlobals()
})
async function mount(record: CloudSchedule | null) {
  const open = shallowRef(false)
  app = createApp({
    render: () =>
      h(CloudScheduleForm, {
        open: open.value,
        record,
        accounts: [],
        canRun: true,
      }),
  })
  app.mount(root)
  open.value = true
  await nextTick()
  await nextTick()
}
const schedule: CloudSchedule = {
  id: 'schedule',
  name: '每天采集',
  account_id: 'account',
  account_name: '云账号',
  type_code: 'ecs',
  cron_expression: '0 2 * * *',
  timezone: 'Asia/Shanghai',
  enabled: true,
  version: 4,
  actor_name: 'admin',
  next_run_at: '2026-12-09T18:00:00Z',
  last_triggered_at: null,
  last_result: '',
}
it('defaults to a paused plan and explains the five-field cron and manual confirmation boundary', async () => {
  await mount(null)
  expect(
    root.querySelector('[role="switch"]')?.getAttribute('aria-checked'),
  ).toBe('false')
  expect(
    root.querySelector<HTMLInputElement>('input[placeholder="0 2 * * *"]')
      ?.value,
  ).toBe('0 */6 * * *')
  expect(
    root.querySelector<HTMLInputElement>('input[placeholder="Asia/Shanghai"]')
      ?.value,
  ).toBe('Asia/Shanghai')
  expect(root.textContent).toContain('不自动入库')
  expect(root.textContent).toContain('不支持秒或 @every')
  root
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
  await vi.waitFor(() => expect(root.textContent).toContain('请输入计划名称'))
  expect(mocks.save).not.toHaveBeenCalled()
})
it('sends timezone, cron and version and shows server validation without closing the editor', async () => {
  mocks.save.mockRejectedValueOnce(new Error('Cron 格式或数值范围无效'))
  await mount(schedule)
  root
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
  await vi.waitFor(() => expect(mocks.save).toHaveBeenCalledOnce())
  expect(mocks.save).toHaveBeenCalledWith(
    'schedule',
    expect.objectContaining({
      cron_expression: '0 2 * * *',
      timezone: 'Asia/Shanghai',
      version: 4,
      enabled: true,
    }),
  )
  await vi.waitFor(() =>
    expect(root.textContent).toContain('Cron 格式或数值范围无效'),
  )
  expect(root.querySelector('form')).not.toBeNull()
})
