/* eslint-disable vue/one-component-per-file -- Native selectors keep the real Ant Form validation. */
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import {
  createApp,
  h,
  nextTick,
  shallowRef,
  type App,
  type PropType,
} from 'vue'
import RequestFormDialog from './RequestFormDialog.vue'
const mocks = vi.hoisted(() => ({ save: vi.fn(), projects: vi.fn() }))
vi.mock('../api/workflow', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api/workflow')>()),
  saveRequest: mocks.save,
}))
vi.mock('../api/cmdb', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api/cmdb')>()),
  listProjects: mocks.projects,
}))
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
    Select: defineComponent({
      props: {
        value: { type: String, default: '' },
        disabled: Boolean,
        options: {
          type: Array as PropType<{ value: string; label: string }[]>,
          default: () => [],
        },
      },
      emits: ['update:value'],
      setup:
        (props, { emit }) =>
        () =>
          h(
            'select',
            {
              value: props.value,
              disabled: props.disabled,
              onChange: (e: Event) =>
                emit('update:value', (e.target as HTMLSelectElement).value),
            },
            [
              h('option', { value: '' }, '请选择'),
              ...props.options.map((item) =>
                h('option', { value: item.value }, item.label),
              ),
            ],
          ),
    }),
  }
})
let app: App, root: HTMLDivElement
async function settle() {
  await new Promise((resolve) => setTimeout(resolve, 40))
  await nextTick()
}
beforeEach(async () => {
  mocks.save.mockReset().mockResolvedValue({ id: 'request' })
  mocks.projects.mockResolvedValue({
    items: [
      {
        id: 'project',
        name: '已授权项目',
        environment: 'production',
        archived: false,
      },
    ],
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
  const open = shallowRef(false)
  app = createApp({
    setup: () => () => h(RequestFormDialog, { open: open.value, record: null }),
  })
  app.mount(root)
  open.value = true
  await settle()
})
afterEach(() => {
  app.unmount()
  root.remove()
  vi.unstubAllGlobals()
})
function choose(index: number, value: string) {
  const select = root.querySelectorAll('select')[index]!
  select.value = value
  select.dispatchEvent(new Event('change', { bubbles: true }))
}
async function enterDetails() {
  const title = root.querySelector('input')!
  title.value = '申请开发机'
  title.dispatchEvent(new Event('input', { bubbles: true }))
  const fields = root.querySelectorAll('textarea')
  for (const field of [fields[0]!, fields[1]!]) {
    field.value = '真实业务说明'
    field.dispatchEvent(new Event('input', { bubbles: true }))
  }
  await nextTick()
}
it('personal applications submit without a project and cannot name another beneficiary', async () => {
  choose(0, 'personal')
  await settle()
  expect(root.textContent).toContain('验收通过后资源单独授权本人')
  expect(root.textContent).not.toContain('所属项目')
  await enterDetails()
  root
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
  await settle()
  expect(mocks.save).toHaveBeenCalledTimes(1)
  expect(mocks.save.mock.calls[0]![1]).toMatchObject({
    application_scope: 'personal',
    project_id: '',
    environment: 'development',
  })
  expect(mocks.save.mock.calls[0]![1]).not.toHaveProperty('owner_id')
})
it('project applications require choosing an authorized project', async () => {
  await enterDetails()
  root
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
  await settle()
  expect(mocks.save).not.toHaveBeenCalled()
  choose(2, 'project')
  await settle()
  root
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
  await settle()
  expect(mocks.save.mock.calls[0]![1]).toMatchObject({
    application_scope: 'project',
    project_id: 'project',
  })
})
