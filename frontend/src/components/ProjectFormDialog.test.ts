/* eslint-disable vue/one-component-per-file -- Test fixtures keep real Form validation with lightweight modal and selector controls. */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  createApp,
  h,
  nextTick,
  shallowRef,
  type App,
  type PropType,
} from 'vue'
import { ApiError } from '../api/client'
import ProjectFormDialog from './ProjectFormDialog.vue'
const mocks = vi.hoisted(() => ({ save: vi.fn(), getUser: vi.fn() }))
vi.mock('../api/cmdb', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api/cmdb')>()),
  saveProject: mocks.save,
}))
vi.mock('../api/identity', () => ({ getUser: mocks.getUser }))
// Keep Ant Form's real validation; native controls make user input deterministic in jsdom.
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
    Select: defineComponent({
      props: {
        value: { type: String, default: '' },
        options: {
          type: Array as PropType<{ value: string; label: string }[]>,
          default: () => [],
        },
        disabled: Boolean,
        placeholder: { type: String, default: '' },
      },
      emits: ['update:value', 'change'],
      setup:
        (props, { emit }) =>
        () =>
          h(
            'select',
            {
              'aria-label': props.placeholder,
              value: props.value,
              disabled: props.disabled,
              onChange: (event: Event) => {
                const value = (event.target as HTMLSelectElement).value
                emit('update:value', value)
                emit('change', value)
              },
            },
            [
              h('option', { value: '' }, '请选择'),
              ...(props.options ?? []).map(
                (option: { value: string; label: string }) =>
                  h('option', { value: option.value }, option.label),
              ),
            ],
          ),
    }),
  }
})
vi.mock('./UserSelect.vue', async () => {
  const { defineComponent, h } = await import('vue')
  return {
    default: defineComponent({
      props: {
        value: { type: Array as PropType<string[]>, default: () => [] },
        disabled: Boolean,
        departmentId: { type: String, default: '' },
        activeOnly: Boolean,
      },
      emits: ['update:value'],
      setup:
        (props, { emit }) =>
        () =>
          h('input', {
            'data-testid': 'owner',
            'data-department': props.departmentId,
            'data-active-only': String(props.activeOnly),
            value: props.value[0] ?? '',
            disabled: props.disabled,
            onInput: (event: Event) =>
              emit('update:value', [(event.target as HTMLInputElement).value]),
          }),
    }),
  }
})
let app: App | undefined
let root: HTMLDivElement
beforeEach(() => {
  mocks.save.mockReset()
  mocks.getUser.mockReset()
  mocks.getUser.mockResolvedValue({
    id: 'owner',
    active: true,
    department_id: 'department-a',
  })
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
async function mount() {
  const open = shallowRef(false)
  app = createApp({
    setup: () => () =>
      h(ProjectFormDialog, {
        open: open.value,
        record: null,
        departments: [
          { id: 'department-a', name: '开发一部', parent_id: '', version: 1 },
          { id: 'department-b', name: '开发二部', parent_id: '', version: 1 },
        ],
        groups: [
          {
            id: 'support',
            code: 'support',
            name: '支持组',
            member_ids: [],
            version: 1,
          },
        ],
      }),
  })
  app.mount(root)
  open.value = true
  await nextTick()
  await nextTick()
}
async function input(selector: string, value: string) {
  const element = root.querySelector<HTMLInputElement>(selector)!
  element.value = value
  element.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
}
async function select(label: string, value: string) {
  const element = root.querySelector<HTMLSelectElement>(
    `select[aria-label="${label}"]`,
  )!
  element.value = value
  element.dispatchEvent(new Event('change', { bubbles: true }))
  await nextTick()
}
async function fill() {
  await input('input[placeholder="例如 th_project"]', 'th_project')
  await input('input[placeholder="例如 泰国项目"]', '泰国项目')
  await select('请选择负责部门', 'department-a')
  await input('[data-testid="owner"]', 'owner')
  await select('请选择运维支持用户组', 'support')
}
function submit() {
  root
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
}
describe('project creation guidance and validation', () => {
  it('requires department selection and clears an old owner when department changes', async () => {
    await mount()
    const owner = root.querySelector<HTMLInputElement>('[data-testid="owner"]')!
    expect(owner.disabled).toBe(true)
    expect(root.textContent).toContain('3–64 位英文字母')
    await fill()
    expect(owner.value).toBe('owner')
    expect(owner.dataset.department).toBe('department-a')
    expect(owner.dataset.activeOnly).toBe('true')
    await select('请选择负责部门', 'department-b')
    expect(owner.value).toBe('')
    expect(owner.dataset.department).toBe('department-b')
  })
  it('blocks a stale cross-department owner before sending a project write', async () => {
    mocks.getUser.mockResolvedValue({
      id: 'owner',
      active: true,
      department_id: 'department-b',
    })
    await mount()
    await fill()
    submit()
    await vi.waitFor(() =>
      expect(root.textContent).toContain('业务负责人必须属于所选负责部门'),
    )
    expect(mocks.save).not.toHaveBeenCalled()
  })
  it('keeps valid underscore codes and surfaces server owner errors inline', async () => {
    mocks.save.mockRejectedValue(
      new ApiError('INVALID_INPUT', '业务负责人已停用', 'request-id', {
        owner_id: '业务负责人已停用，请重新选择',
      }),
    )
    await mount()
    await fill()
    submit()
    await vi.waitFor(() =>
      expect(mocks.save).toHaveBeenCalledWith(
        undefined,
        expect.objectContaining({
          code: 'th_project',
          department_id: 'department-a',
          owner_id: 'owner',
        }),
      ),
    )
    await vi.waitFor(() =>
      expect(root.textContent).toContain('业务负责人已停用，请重新选择'),
    )
    expect(root.textContent).toContain('请修正标红字段后重试')
  })
})
