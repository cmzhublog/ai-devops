/* eslint-disable vue/one-component-per-file -- Native controls keep real form submit behavior. */
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import {
  createApp,
  h,
  nextTick,
  shallowRef,
  type App,
  type PropType,
} from 'vue'
import ResourceGrantDialog from './ResourceGrantDialog.vue'
const mocks = vi.hoisted(() => ({
  grant: vi.fn(),
  list: vi.fn(),
  revoke: vi.fn(),
  release: vi.fn(),
  confirm: vi.fn(),
  changed: vi.fn(),
}))
vi.mock('../api/identity', () => ({
  listGroups: async () => ({
    items: [{ id: 'group', name: '授权组', member_ids: [] }],
  }),
}))
vi.mock('../api/resourceAccess', () => ({
  grantResource: mocks.grant,
  listResourceGrants: mocks.list,
  revokeResource: mocks.revoke,
  releasePersonalAsset: mocks.release,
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
  return {
    ...actual,
    message: { success: vi.fn() },
    Modal: modal,
    Select: defineComponent({
      props: {
        value: { type: String, default: '' },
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
              onChange: (e: Event) =>
                emit('update:value', (e.target as HTMLSelectElement).value),
            },
            [
              h('option', { value: '' }, '请选择'),
              ...props.options.map((option) =>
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
      emits: ['update:value'],
      setup:
        (_, { emit }) =>
        () =>
          h('input', {
            'data-user': '',
            onInput: (e: Event) =>
              emit('update:value', [(e.target as HTMLInputElement).value]),
          }),
    }),
  }
})
let app: App, root: HTMLDivElement
async function settle() {
  await new Promise((resolve) => setTimeout(resolve, 30))
  await nextTick()
}
beforeEach(async () => {
  for (const mock of Object.values(mocks)) mock.mockReset()
  mocks.list.mockResolvedValue({ items: [] })
  mocks.grant.mockResolvedValue({ id: 'grant' })
  mocks.release.mockResolvedValue(undefined)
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
  const target = shallowRef<{
    kind: 'assets'
    id: string
    name: string
    ownerId: string
    version: number
  } | null>(null)
  app = createApp({
    setup: () => () =>
      h(ResourceGrantDialog, {
        target: target.value,
        onChanged: mocks.changed,
      }),
  })
  app.mount(root)
  target.value = {
    kind: 'assets',
    id: 'asset',
    name: '个人服务器',
    ownerId: 'owner',
    version: 4,
  }
  await settle()
})
afterEach(() => {
  app.unmount()
  root.remove()
  vi.unstubAllGlobals()
})
it('sends exactly the selected user or group, never both', async () => {
  const user = root.querySelector<HTMLInputElement>('[data-user]')!
  user.value = 'user'
  user.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  root
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
  await settle()
  expect(mocks.grant).toHaveBeenLastCalledWith('assets', 'asset', {
    user_id: 'user',
    group_id: '',
    expires_at: '',
  })
  const subject = root.querySelector('select')!
  subject.value = 'group'
  subject.dispatchEvent(new Event('change', { bubbles: true }))
  await nextTick()
  const group = root.querySelectorAll('select')[1]!
  group.value = 'group'
  group.dispatchEvent(new Event('change', { bubbles: true }))
  await nextTick()
  root
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
  await settle()
  expect(mocks.grant).toHaveBeenLastCalledWith('assets', 'asset', {
    user_id: '',
    group_id: 'group',
    expires_at: '',
  })
})
it('requires a reason and confirms a versioned personal release', async () => {
  const button = [...root.querySelectorAll('button')].find((button) =>
    button.textContent?.includes('收回到资源池'),
  )!
  button.click()
  await settle()
  expect(mocks.confirm).not.toHaveBeenCalled()
  expect(mocks.release).not.toHaveBeenCalled()
  const reason = root.querySelector<HTMLInputElement>(
    'input[placeholder="填写收回原因"]',
  )!
  reason.value = '项目结束归还'
  reason.dispatchEvent(new Event('input', { bubbles: true }))
  await nextTick()
  button.click()
  await settle()
  expect(mocks.confirm).toHaveBeenCalledTimes(1)
  await mocks.confirm.mock.calls[0]![0].onOk()
  await settle()
  expect(mocks.release).toHaveBeenCalledWith('asset', {
    version: 4,
    reason: '项目结束归还',
  })
  expect(mocks.changed).toHaveBeenCalledTimes(1)
})
